package services

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

// adversaryRunner is een nep-testcommando: het kijkt in de map waar het draait. Staat BROKEN in
// lib.go (de wijziging van de branch), dan faalt het; staat NOBUILD erin, dan faalt het met een
// compileerfout; staat het bestand testdata/alwaysfail in de map, dan faalt het overal.
type adversaryRunner struct {
	mu       sync.Mutex
	dirs     []string
	commands []string
}

func (r *adversaryRunner) run(_ context.Context, dir, command string, out io.Writer) (int, error) {
	r.mu.Lock()
	r.dirs = append(r.dirs, dir)
	r.commands = append(r.commands, command)
	r.mu.Unlock()

	data, _ := os.ReadFile(filepath.Join(dir, "lib.go")) //nolint:errcheck // Geen bestand is geen BROKEN.
	switch {
	case bytes.Contains(data, []byte("NOBUILD")):
		fmt.Fprint(out, "FAIL\texample.com/x [build failed]\n")

		return 1, nil
	case bytes.Contains(data, []byte("BROKEN")), fileExists(filepath.Join(dir, "testdata", "alwaysfail")):
		fmt.Fprint(out, "--- FAIL: TestBreak\nFAIL\n")

		return 1, nil
	}
	fmt.Fprint(out, "ok\texample.com/x\n")

	return 0, nil
}

func (r *adversaryRunner) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.dirs)
}

type adversaryEnv struct {
	*queueEnv
	service *AdversaryService
	runner  *adversaryRunner
	store   *settings.Store
	// target is de worktree van de agent-branch.
	target string
}

// newAdversaryEnv maakt een repository met een Go-module, en een agent-branch die lib.go wijzigt.
func newAdversaryEnv(t *testing.T, branchContent string) *adversaryEnv {
	t.Helper()

	runner := &adversaryRunner{}
	q := newQueueEnv(t, runner.run)
	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	a := &adversaryEnv{queueEnv: q, runner: runner, store: store}
	a.service = NewAdversaryService(q.workspace, q.service, q.statuses, store, q.queue, runner.run, q.notifier)

	q.commit("go.mod", "module example.com/x\n\ngo 1.21\n")
	q.commit("lib.go", "package x\n")
	a.target = q.create("one")
	q.commitIn(a.target, "lib.go", branchContent)

	return a
}

func (a *adversaryEnv) start() StartedTask {
	a.t.Helper()

	started, err := a.service.Start(context.Background(), a.root, a.target)
	if err != nil {
		a.t.Fatal(err)
	}

	return started
}

func (a *adversaryEnv) finish() AdversaryResult {
	a.t.Helper()

	state, err := a.service.Finish(context.Background(), a.root, a.target)
	if err != nil || state.Phase != AdversaryFinished || state.Result == nil {
		a.t.Fatalf("Finish = %+v, %v", state, err)
	}

	return *state.Result
}

// write zet een bestand in de worktree van de tegenspeler.
func writeIn(t *testing.T, dir, file, content string) {
	t.Helper()

	full := filepath.Join(dir, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

const breakTest = "package x\n\nimport \"testing\"\n\nfunc TestBreak(t *testing.T) {}\n\nfunc TestBreakEdge(t *testing.T) {}\n"

func TestAdversaryFindsATestThatFailsOnTheBranchAndPassesOnTheBase(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	started := a.start()
	breaker := started.Paths[0]

	// Een wegwerp-worktree op een eigen branch, vanaf de agent-branch; de branch zelf blijft heel.
	if !strings.HasPrefix(started.Name, "break-one-") || filepath.Base(breaker) != started.Name {
		t.Fatalf("started = %+v", started)
	}
	if !strings.Contains(started.Task, "FAILS on this change") || !strings.Contains(started.Task, "lib.go") || !strings.Contains(started.Task, "off limits") {
		t.Errorf("opdracht = %q", started.Task)
	}
	if state, _ := a.service.State(context.Background(), a.root, a.target); state.Phase != AdversaryRunning {
		t.Fatalf("State = %+v", state)
	}

	writeIn(t, breaker, "lib_test.go", breakTest)
	result := a.finish()

	if result.Verdict != VerdictFound || len(result.Files) != 1 || result.Files[0].Path != "lib_test.go" || result.Files[0].Content != breakTest {
		t.Fatalf("uitkomst = %+v", result)
	}
	check := result.Check
	if check == nil || check.Branch.Passed || check.Base == nil || !check.Base.Passed {
		t.Fatalf("controle = %+v", check)
	}
	if !strings.Contains(check.Command, `-run "^(TestBreak|TestBreakEdge)$" .`) {
		t.Errorf("commando = %q", check.Command)
	}

	// Het testcommando draaide op twee wegwerp-worktrees, nooit op een van de eigen worktrees.
	if a.runner.count() != 2 {
		t.Fatalf("draaiden = %v", a.runner.dirs)
	}
	for _, dir := range a.runner.dirs {
		if samePath(dir, a.target) || samePath(dir, breaker) || samePath(dir, a.root) {
			t.Errorf("tests draaiden in %s", dir)
		}
	}

	// Opgeruimd: de worktree, zijn branch, en de wegwerp-worktrees; de agent-branch is ongewijzigd.
	if fileExists(breaker) {
		t.Errorf("de worktree van de tegenspeler staat er nog: %s", breaker)
	}
	for _, dir := range a.runner.dirs {
		if fileExists(dir) {
			t.Errorf("wegwerp-worktree staat er nog: %s", dir)
		}
	}
	branches, err := a.workspace.git.Branches(context.Background(), a.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range branches {
		if strings.HasPrefix(b.Name, "agent/break-") {
			t.Errorf("branch %s staat er nog", b.Name)
		}
	}
	data, err := os.ReadFile(filepath.Join(a.target, "lib.go"))
	if err != nil || string(data) != "package x\n// BROKEN\n" {
		t.Errorf("lib.go = %q, %v", data, err)
	}
	if statusOut := a.statusOf(a.target); statusOut != "" {
		t.Errorf("de agent-worktree is veranderd: %q", statusOut)
	}
}

func (a *adversaryEnv) statusOf(dir string) string {
	a.t.Helper()

	out, err := a.workspace.git.Read(context.Background(), dir, "status", "--porcelain")
	if err != nil {
		a.t.Fatal(err)
	}

	return strings.TrimSpace(string(out))
}

func TestAdversaryNothingFoundWithoutTests(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	breaker := a.start().Paths[0]
	// Hij raakt productiecode aan: dat telt niet.
	writeIn(t, breaker, "lib.go", "package x\n// something else\n")

	result := a.finish()

	if result.Verdict != VerdictNothing || len(result.Files) != 0 || result.Check != nil || a.runner.count() != 0 {
		t.Fatalf("uitkomst = %+v, draaiden %d", result, a.runner.count())
	}
	if !slices.Equal(result.Ignored, []string{"lib.go"}) {
		t.Errorf("Ignored = %v", result.Ignored)
	}
}

func TestAdversaryProductionChangesAreIgnoredAndNotUsedInTheCheck(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	breaker := a.start().Paths[0]
	// Zijn aanpassing van lib.go haalt BROKEN weg; slaagt de test op de branch, dan zou hij zo
	// "slagen". De controle gebruikt alleen zijn testbestanden, dus de branch blijft falen.
	writeIn(t, breaker, "lib.go", "package x\n")
	writeIn(t, breaker, "lib_test.go", breakTest)
	writeIn(t, breaker, "testdata/case.txt", "x\n")
	writeIn(t, breaker, "notes.md", "hi\n")

	result := a.finish()

	if result.Verdict != VerdictFound {
		t.Fatalf("uitkomst = %+v", result)
	}
	if !slices.Equal(result.Ignored, []string{"lib.go", "notes.md"}) {
		t.Errorf("Ignored = %v", result.Ignored)
	}
	paths := []string{}
	for _, file := range result.Files {
		paths = append(paths, file.Path)
	}
	if !slices.Equal(paths, []string{"lib_test.go", "testdata/case.txt"}) {
		t.Errorf("bestanden = %v", paths)
	}
}

func TestAdversaryModifiedExistingTestsAreNotChecked(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	a.commitIn(a.target, "old_test.go", "package x\n")
	breaker := a.start().Paths[0]
	writeIn(t, breaker, "old_test.go", breakTest)

	result := a.finish()

	if result.Verdict != VerdictNothing || !slices.Equal(result.Modified, []string{"old_test.go"}) || len(result.Files) != 0 {
		t.Fatalf("uitkomst = %+v", result)
	}
}

func TestAdversaryOtherLanguagesAreUnverified(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	breaker := a.start().Paths[0]
	writeIn(t, breaker, "web/app.spec.ts", "it('breaks', () => { expect(1).toBe(2); });\n")

	result := a.finish()

	if result.Verdict != VerdictUnverified || result.Check != nil || a.runner.count() != 0 || len(result.Files) != 1 {
		t.Fatalf("uitkomst = %+v", result)
	}
	if !strings.Contains(result.Note, "not checked") {
		t.Errorf("Note = %q", result.Note)
	}
}

func TestAdversaryTestsThatPassOnTheBranchFindNothing(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// fine\n")
	writeIn(t, a.start().Paths[0], "lib_test.go", breakTest)

	result := a.finish()

	// Slaagt de test op de branch, dan breekt hij niets: de basis hoeft niet te draaien.
	if result.Verdict != VerdictNothing || a.runner.count() != 1 || result.Check == nil || result.Check.Base != nil {
		t.Fatalf("uitkomst = %+v, draaiden %d", result, a.runner.count())
	}
}

func TestAdversaryTestsThatFailOnBothAreUnverified(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	breaker := a.start().Paths[0]
	writeIn(t, breaker, "lib_test.go", breakTest)
	// Testdata gaat mee naar beide kanten; in de nep laat dit bestand de tests overal falen.
	writeIn(t, breaker, "testdata/alwaysfail", "x\n")

	result := a.finish()

	if result.Verdict != VerdictUnverified || result.Check == nil || result.Check.Base == nil || result.Check.Base.Passed || a.runner.count() != 2 {
		t.Fatalf("uitkomst = %+v", result)
	}
}

func TestAdversaryTestsThatDoNotCompileShowNothing(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// NOBUILD\n")
	writeIn(t, a.start().Paths[0], "lib_test.go", breakTest)

	result := a.finish()

	if result.Verdict != VerdictUnverified || result.Check == nil || !result.Check.Branch.BuildFailed || a.runner.count() != 1 {
		t.Fatalf("uitkomst = %+v", result)
	}
}

func TestAdversaryDoneReportChecksAndKeepsItOutOfTheQueue(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	breaker := a.start().Paths[0]
	writeIn(t, breaker, "lib_test.go", breakTest)
	// Ook een commit van de tegenspeler telt, maar komt niet in de wachtrij.
	a.commitIn(breaker, "extra_test.go", "package x\n\nimport \"testing\"\n\nfunc TestExtra(t *testing.T) {}\n")

	reporter := NewAgentReporter(a.workspace, a.statuses)
	if _, err := reporter.Report(context.Background(), breaker, AgentDone, "Found an edge case: lib breaks on empty input."); err != nil {
		t.Fatal(err)
	}

	var state AdversaryState
	deadline := time.Now().Add(30 * time.Second)
	for {
		var err error
		if state, err = a.service.State(context.Background(), a.root, a.target); err != nil {
			t.Fatal(err)
		}
		if state.Phase == AdversaryFinished {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("de tegenspeler werd niet gecontroleerd: %+v", state)
		}
		time.Sleep(20 * time.Millisecond)
	}

	result := state.Result
	if result.Verdict != VerdictFound || result.Report != "Found an edge case: lib breaks on empty input." || len(result.Files) != 2 {
		t.Fatalf("uitkomst = %+v", result)
	}
	list, err := a.queue.List(context.Background(), a.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range list.Items {
		if strings.Contains(item.Branch, "break-") {
			t.Errorf("de tegenspeler staat in de wachtrij: %+v", item)
		}
	}
}

func TestAdversaryStartRefusals(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	ctx := context.Background()

	if _, err := a.service.Start(ctx, a.root, a.root); err == nil {
		t.Error("de worktree van de basis kreeg een tegenspeler")
	} else {
		assertCode(t, err, CodeInvalidArgument)
	}

	// Een agent-worktree zonder eigen commits heeft niets om aan te vallen.
	empty := a.create("empty")
	if _, err := a.service.Start(ctx, a.root, empty); err == nil {
		t.Error("een branch zonder commits kreeg een tegenspeler")
	}

	started := a.start()
	if _, err := a.service.Start(ctx, a.root, a.target); err == nil {
		t.Error("een tweede tegenspeler tegelijk")
	} else {
		assertCode(t, err, CodeInvalidArgument)
	}

	// Discard ruimt op, zonder uitkomst; daarna kan het opnieuw.
	if err := a.service.Discard(ctx, a.root, a.target); err != nil {
		t.Fatal(err)
	}
	if fileExists(started.Paths[0]) {
		t.Errorf("de worktree staat er nog: %s", started.Paths[0])
	}
	if state, _ := a.service.State(ctx, a.root, a.target); state.Phase != AdversaryIdle {
		t.Errorf("State = %+v", state)
	}
	if _, err := a.service.Finish(ctx, a.root, a.target); err == nil {
		t.Error("Finish zonder tegenspeler")
	}
	a.clock()
	a.start()
}

// clock laat een seconde voorbijgaan, zodat een volgende tegenspeler een andere naam krijgt.
func (a *adversaryEnv) clock() {
	base := a.service.now()
	a.service.now = func() time.Time { return base.Add(time.Hour) }
}

func TestAdversaryTaskNamesTheBoundariesAndRedactsSecrets(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	if err := a.store.SetAgentBoundaries(a.root, []settings.AgentBoundary{
		{Pattern: "db/migrations/**", Reason: "never by an agent"},
		{Pattern: "secrets.env", Reason: "token ghp_abcdefghijklmnopqrstuvwx1234"},
	}); err != nil {
		t.Fatal(err)
	}

	task := a.start().Task

	if !strings.Contains(task, "db/migrations/** (never by an agent)") || strings.Contains(task, "ghp_abcdefghijklmnopqrstuvwx1234") {
		t.Errorf("opdracht = %q", task)
	}
	if !strings.Contains(task, "Do not change any production code") || !strings.Contains(task, "found nothing") {
		t.Errorf("opdracht mist de vaste regels: %q", task)
	}
}

func TestAdversaryNameFitsAWorktreeName(t *testing.T) {
	t.Parallel()

	name := adversaryName(strings.Repeat("a", 64), time.Date(2026, 11, 22, 10, 11, 12, 0, time.UTC))
	if len(name) > 64 || !worktreeName.MatchString(name) || !strings.HasSuffix(name, "-101112") {
		t.Errorf("naam = %q", name)
	}
}

func TestReadRegularRefusesEscapes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeIn(t, dir, "a_test.go", "x")
	if _, ok := readRegular(dir, "a_test.go"); !ok {
		t.Error("een gewoon bestand wordt geweigerd")
	}
	for _, file := range []string{"../a_test.go", "/etc/passwd", "missing_test.go", "."} {
		if _, ok := readRegular(dir, file); ok {
			t.Errorf("%q werd gelezen", file)
		}
	}
}

// Met een echte `go test`: de nieuwe test faalt op de branch en slaagt op de basis.
func TestAdversaryWithARealGoTest(t *testing.T) {
	t.Parallel()

	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go ontbreekt")
	}

	q := newQueueEnv(t, runShell)
	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	service := NewAdversaryService(q.workspace, q.service, q.statuses, store, q.queue, runShell, q.notifier)

	q.commit("go.mod", "module example.com/x\n\ngo 1.21\n")
	q.commit("add.go", "package x\n\nfunc Add(a, b int) int { return a + b }\n")
	target := q.create("one")
	q.commitIn(target, "add.go", "package x\n\nfunc Add(a, b int) int { return a - b }\n")

	ctx := context.Background()
	started, err := service.Start(ctx, q.root, target)
	if err != nil {
		t.Fatal(err)
	}
	writeIn(t, started.Paths[0], "add_test.go", "package x\n\nimport \"testing\"\n\nfunc TestAddAdds(t *testing.T) {\n\tif Add(2, 3) != 5 {\n\t\tt.Fatal(\"Add(2, 3) is not 5\")\n\t}\n}\n")

	state, err := service.Finish(ctx, q.root, target)
	if err != nil || state.Result == nil {
		t.Fatalf("Finish = %+v, %v", state, err)
	}
	result := state.Result
	if result.Verdict != VerdictFound || result.Check == nil || result.Check.Base == nil || !result.Check.Base.Passed || result.Check.Branch.Passed || result.Check.Branch.BuildFailed {
		t.Fatalf("uitkomst = %+v\nbranch: %s", result, outputOf(result))
	}
	if !strings.Contains(result.Check.Branch.Output, "Add(2, 3) is not 5") {
		t.Errorf("uitvoer = %q", result.Check.Branch.Output)
	}
}

func outputOf(result *AdversaryResult) string {
	if result.Check == nil {
		return ""
	}

	return result.Check.Branch.Output
}
