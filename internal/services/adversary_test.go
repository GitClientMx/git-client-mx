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
	// borrowed zegt per run welke van node_modules en vendor in de map stonden toen het commando draaide.
	borrowed []string
}

func (r *adversaryRunner) run(_ context.Context, dir, command string, out io.Writer) (int, error) {
	r.mu.Lock()
	r.dirs = append(r.dirs, dir)
	r.commands = append(r.commands, command)
	var present []string
	for _, name := range []string{"node_modules", "vendor"} {
		if fileExists(filepath.Join(dir, name)) {
			present = append(present, name)
		}
	}
	r.borrowed = append(r.borrowed, strings.Join(present, ","))
	r.mu.Unlock()

	data, _ := os.ReadFile(filepath.Join(dir, "lib.go")) //nolint:errcheck // Geen bestand is geen BROKEN.
	switch {
	case bytes.Contains(data, []byte("SYNTAX")):
		fmt.Fprint(out, "SyntaxError: Unexpected token\n")

		return 1, nil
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

	return newAdversaryEnvWith(t, branchContent, nil)
}

// newAdversaryEnvWith is newAdversaryEnv met meer bestanden op main, zoals een package.json of composer.json.
func newAdversaryEnvWith(t *testing.T, branchContent string, mainFiles map[string]string) *adversaryEnv {
	t.Helper()

	runner := &adversaryRunner{}
	q := newQueueEnv(t, runner.run)
	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	a := &adversaryEnv{queueEnv: q, runner: runner, store: store}
	a.service = NewAdversaryService(q.workspace, q.service, q.statuses, store, q.queue, runner.run, q.notifier)

	q.commit("go.mod", "module example.com/x\n\ngo 1.21\n")
	q.commit("lib.go", "package x\n")
	if len(mainFiles) > 0 {
		commitFiles(t, q.root, mainFiles)
	}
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

// restart doet alsof de app opnieuw start: een nieuwe AdversaryService op dezelfde repository, zonder ronden in het geheugen.
func (a *adversaryEnv) restart() *AdversaryService {
	a.t.Helper()

	return NewAdversaryService(a.workspace, a.queueEnv.service, a.statuses, a.store, a.queue, a.runner.run, a.notifier)
}

// gitOut geeft de uitvoer van een git-commando in de hoofdwerkmap.
func (a *adversaryEnv) gitOut(args ...string) string {
	a.t.Helper()

	out, err := a.workspace.git.Read(context.Background(), a.root, args...)
	if err != nil {
		a.t.Fatalf("git %v: %v", args, err)
	}

	return strings.TrimSpace(string(out))
}

// found laat een ronde eindigen met een test die op de branch faalt en op de basis slaagt.
func (a *adversaryEnv) found() AdversaryResult {
	a.t.Helper()

	writeIn(a.t, a.start().Paths[0], "lib_test.go", breakTest)

	return a.finish()
}

func TestAdversaryOutcomeSurvivesARestartAndKnowsWhetherTheBranchMoved(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	ctx := context.Background()
	head := a.gitOut("rev-parse", "agent/one")
	if result := a.found(); result.Verdict != VerdictFound {
		t.Fatalf("uitkomst = %+v", result)
	}

	// Na een herstart staat de uitkomst er nog, als bewaard en nog actueel.
	again := a.restart()
	state, err := again.State(ctx, a.root, a.target)
	if err != nil || state.Phase != AdversaryFinished || !state.Restored || !state.Current || state.Head != head {
		t.Fatalf("State na herstart = %+v, %v", state, err)
	}
	if state.Result == nil || state.Result.Verdict != VerdictFound || len(state.Result.Files) != 1 || state.Result.Files[0].Content != breakTest {
		t.Fatalf("uitkomst na herstart = %+v", state.Result)
	}

	// De agent werkt verder: de uitkomst blijft, maar hoort niet meer bij de stand van de branch.
	a.commitIn(a.target, "other.go", "package x\n")
	state, _ = again.State(ctx, a.root, a.target)
	if state.Current || state.Result == nil {
		t.Errorf("na een commit: %+v", state)
	}

	// Weggooien haalt ook de bewaarde uitkomst weg.
	if err := again.Discard(ctx, a.root, a.target); err != nil {
		t.Fatal(err)
	}
	if state, _ := a.restart().State(ctx, a.root, a.target); state.Phase != AdversaryIdle {
		t.Errorf("na Discard: %+v", state)
	}
}

func TestAdversaryStateIsIdleWithoutARoundOrASavedOutcome(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")

	if state, err := a.service.State(context.Background(), a.root, a.target); err != nil || state.Phase != AdversaryIdle || state.Restored {
		t.Errorf("State = %+v, %v", state, err)
	}
}

func TestAdversaryProposeCommitsTheFoundTestOnANewBranch(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	ctx := context.Background()
	head := a.gitOut("rev-parse", "agent/one")
	a.found()

	proposal, err := a.service.Propose(ctx, a.root, a.target)
	if err != nil || proposal.Branch != "adversary/one" || proposal.Commit == "" {
		t.Fatalf("Propose = %+v, %v", proposal, err)
	}

	// De voorstel-branch is de agent-branch zoals hij was, met de test erbij; de agent-branch zelf is niet veranderd.
	if got := a.gitOut("rev-parse", "adversary/one"); got != proposal.Commit {
		t.Errorf("branch staat op %s, verwacht %s", got, proposal.Commit)
	}
	if got := a.gitOut("rev-parse", "adversary/one^"); got != head {
		t.Errorf("ouder = %s, verwacht %s", got, head)
	}
	if got := a.gitOut("show", "adversary/one:lib_test.go"); got+"\n" != breakTest {
		t.Errorf("lib_test.go = %q", got)
	}
	if got := a.gitOut("show", "adversary/one:lib.go"); got != "package x\n// BROKEN" {
		t.Errorf("lib.go op de voorstel-branch = %q", got)
	}
	if got := a.gitOut("rev-parse", "agent/one"); got != head {
		t.Errorf("de agent-branch verschoof naar %s", got)
	}
	if got := a.gitOut("log", "-1", "--format=%s", "adversary/one"); !strings.HasPrefix(got, "test: proposal by the adversary reviewer for agent/one") {
		t.Errorf("bericht = %q", got)
	}

	// De naam van de voorstel-branch staat in de stand, ook na een herstart; een tweede voorstel mag niet.
	if state, _ := a.service.State(ctx, a.root, a.target); state.Proposal != "adversary/one" {
		t.Errorf("State.Proposal = %q", state.Proposal)
	}
	again := a.restart()
	if state, _ := again.State(ctx, a.root, a.target); state.Proposal != "adversary/one" {
		t.Errorf("State.Proposal na herstart = %q", state.Proposal)
	}
	if _, err := again.Propose(ctx, a.root, a.target); err == nil {
		t.Error("een tweede voorstel voor dezelfde uitkomst hoort te falen")
	}
}

func TestAdversaryProposeNeedsAFoundVerifiedTest(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Zonder ronde.
	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	if _, err := a.service.Propose(ctx, a.root, a.target); err == nil {
		t.Error("zonder ronde hoort Propose te falen")
	}

	// Een ronde zonder test is geen voorstel.
	a.start()
	if result := a.finish(); result.Verdict != VerdictNothing {
		t.Fatalf("uitkomst = %+v", result)
	}
	if _, err := a.service.Propose(ctx, a.root, a.target); err == nil {
		t.Error("bij nothing_found hoort Propose te falen")
	}
	if got := a.gitOut("branch", "--list", "adversary/*"); got != "" {
		t.Errorf("er is toch een branch gemaakt: %q", got)
	}
}

func TestAdversaryProposeRefusesATruncatedTest(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	big := breakTest + strings.Repeat("// padding to make the file longer than the stored limit\n", maxAdversaryFile/50+10)
	writeIn(t, a.start().Paths[0], "lib_test.go", big)
	result := a.finish()
	if result.Verdict != VerdictFound || len(result.Files) != 1 || !result.Files[0].Truncated {
		t.Fatalf("uitkomst = %+v", result)
	}

	if _, err := a.service.Propose(context.Background(), a.root, a.target); err == nil {
		t.Error("een afgekapt bestand hoort niet op een branch te komen")
	}
	if got := a.gitOut("branch", "--list", "adversary/*"); got != "" {
		t.Errorf("er is toch een branch gemaakt: %q", got)
	}
}

func TestAdversaryProposalBranchNamesDoNotCollide(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	ctx := context.Background()
	a.gitOut("branch", "adversary/one")
	a.found()

	proposal, err := a.service.Propose(ctx, a.root, a.target)
	if err != nil || proposal.Branch != "adversary/one-2" {
		t.Fatalf("Propose = %+v, %v", proposal, err)
	}
}

// ready zet de agent-branch in de wachtrij en wacht tot hij klaar staat.
func (a *adversaryEnv) ready() QueueItem {
	a.t.Helper()

	if err := a.queue.Enqueue(context.Background(), a.root, a.target); err != nil {
		a.t.Fatal(err)
	}
	list := a.waitFor("klaar", itemState("one", QueueReady))
	for _, item := range list.Items {
		if item.Name == "one" {
			return item
		}
	}
	a.t.Fatal("het item staat niet in de wachtrij")

	return QueueItem{}
}

func TestAdversaryGateBlocksLandUntilTheUserLandsAnyway(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	ctx := context.Background()
	before := a.gitOut("rev-parse", "HEAD")
	a.found()

	item := a.ready()
	if item.Adversary == nil || !item.Adversary.Blocking || len(item.Adversary.Files) != 1 || item.Adversary.Files[0] != "lib_test.go" || item.Adversary.Proposal != "" {
		t.Fatalf("item.Adversary = %+v", item.Adversary)
	}

	// Land weigert, en er landt niets.
	assertCode(t, a.queue.Land(ctx, a.root, a.target), CodeQueueAdversary)
	if got := a.gitOut("rev-parse", "HEAD"); got != before {
		t.Fatalf("de basis verschoof naar %s ondanks de poort", got)
	}
	if list, _ := a.queue.List(ctx, a.root); len(list.Items) != 1 || list.Items[0].State != QueueReady {
		t.Errorf("het item hoort klaar te blijven staan: %+v", list.Items)
	}

	// Een voorstel-branch maken haalt de poort niet weg, maar komt wel op de kaart.
	proposal, err := a.service.Propose(ctx, a.root, a.target)
	if err != nil {
		t.Fatal(err)
	}
	if got := a.waitFor("met voorstel", func(list MergeQueueList) bool {
		return len(list.Items) == 1 && list.Items[0].Adversary != nil && list.Items[0].Adversary.Proposal == proposal.Branch
	}); len(got.Items) != 1 {
		t.Fatalf("items = %+v", got.Items)
	}
	assertCode(t, a.queue.Land(ctx, a.root, a.target), CodeQueueAdversary)

	// De gebruiker kiest het toch: dan landt het, zoals elke merge.
	if err := a.queue.LandAnyway(ctx, a.root, a.target); err != nil {
		t.Fatal(err)
	}
	if got := a.gitOut("rev-parse", "HEAD"); got == before {
		t.Error("na LandAnyway is er niets geland")
	}
	if got := a.gitOut("show", "HEAD:lib.go"); got != "package x\n// BROKEN" {
		t.Errorf("lib.go in de basis = %q", got)
	}
}

func TestAdversaryGateIgnoresAnOutcomeAboutAnEarlierStateOfTheBranch(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	ctx := context.Background()
	a.found()

	// De agent ging na de ronde verder: wat de wachtrij nu landt, is niet wat de tegenspeler aanviel.
	a.commitIn(a.target, "other.go", "package x\n")
	item := a.ready()
	if item.Adversary != nil {
		t.Fatalf("een uitkomst over een eerdere stand hoort de poort niet te zijn: %+v", item.Adversary)
	}
	if err := a.queue.Land(ctx, a.root, a.target); err != nil {
		t.Fatalf("Land = %v", err)
	}
}

func TestAdversaryGateOnlyFollowsAFoundTest(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	ctx := context.Background()
	a.start()
	if result := a.finish(); result.Verdict != VerdictNothing {
		t.Fatalf("uitkomst = %+v", result)
	}

	if item := a.ready(); item.Adversary != nil {
		t.Fatalf("bij nothing_found hoort er geen poort te zijn: %+v", item.Adversary)
	}
	if err := a.queue.Land(ctx, a.root, a.target); err != nil {
		t.Fatalf("Land = %v", err)
	}
}

func TestAdversaryGateWithoutAnyRoundDoesNothing(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")

	if item := a.ready(); item.Adversary != nil {
		t.Fatalf("zonder ronde hoort er geen poort te zijn: %+v", item.Adversary)
	}
	if err := a.queue.Land(context.Background(), a.root, a.target); err != nil {
		t.Fatalf("Land = %v", err)
	}
}

const jsManifest = `{"scripts": {"test": "vitest"}}`

func TestAdversaryChecksJavaScriptTestsWithTheDependenciesOfTheAgent(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnvWith(t, "package x\n// BROKEN\n", map[string]string{"package.json": jsManifest})
	// De dependencies staan in de worktree van de agent, niet in de repository.
	writeIn(t, a.target, "node_modules/pkg/index.js", "module.exports = 1\n")
	breaker := a.start().Paths[0]
	writeIn(t, breaker, "lib.test.ts", "it('breaks', () => { expect(1).toBe(2); });\n")

	result := a.finish()

	if result.Verdict != VerdictFound || result.Check == nil || result.Check.Command != "npm test -- run lib.test.ts" {
		t.Fatalf("uitkomst = %+v, controle = %+v", result, result.Check)
	}
	if a.runner.count() != 2 || strings.Join(a.runner.borrowed, "|") != "node_modules|node_modules" {
		t.Fatalf("draaiden = %v, geleend = %v", a.runner.dirs, a.runner.borrowed)
	}

	// De map van de agent is heel gebleven, en de wegwerp-worktrees zijn weg.
	data, err := os.ReadFile(filepath.Join(a.target, "node_modules", "pkg", "index.js"))
	if err != nil || string(data) != "module.exports = 1\n" {
		t.Fatalf("node_modules van de agent = %q, %v", data, err)
	}
	for _, dir := range a.runner.dirs {
		if fileExists(dir) {
			t.Errorf("wegwerp-worktree staat er nog: %s", dir)
		}
	}
}

func TestAdversaryJavaScriptNeedsNodeModulesInTheAgentsWorktree(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnvWith(t, "package x\n// BROKEN\n", map[string]string{"package.json": jsManifest})
	breaker := a.start().Paths[0]
	writeIn(t, breaker, "lib.test.ts", "it('breaks', () => {});\n")

	result := a.finish()

	if result.Verdict != VerdictUnverified || result.Check != nil || a.runner.count() != 0 {
		t.Fatalf("uitkomst = %+v", result)
	}
	if !strings.Contains(result.Note, "no node_modules") || !strings.Contains(result.Note, "Install the dependencies") {
		t.Errorf("Note = %q", result.Note)
	}
}

func TestAdversaryJavaScriptThatDoesNotStartShowsNothing(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnvWith(t, "package x\n// SYNTAX\n", map[string]string{"package.json": jsManifest})
	writeIn(t, a.target, "node_modules/pkg/index.js", "x\n")
	writeIn(t, a.start().Paths[0], "lib.test.ts", "it('x', () => {});\n")

	result := a.finish()

	if result.Verdict != VerdictUnverified || result.Check == nil || !result.Check.Branch.BuildFailed || result.Check.Base != nil {
		t.Fatalf("uitkomst = %+v, controle = %+v", result, result.Check)
	}
	if !strings.Contains(result.Note, "do not compile or start") {
		t.Errorf("Note = %q", result.Note)
	}
}

func TestAdversaryJavaScriptNeedsAKnownTestScript(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnvWith(t, "package x\n// BROKEN\n", map[string]string{"package.json": `{"scripts": {"test": "echo no tests"}}`})
	writeIn(t, a.target, "node_modules/pkg/index.js", "x\n")
	writeIn(t, a.start().Paths[0], "lib.test.ts", "it('x', () => {});\n")

	result := a.finish()

	if result.Verdict != VerdictUnverified || a.runner.count() != 0 || !strings.Contains(result.Note, "not checked") {
		t.Fatalf("uitkomst = %+v", result)
	}
}

func TestAdversaryChecksPHPTestsWithPHPUnit(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnvWith(t, "package x\n// BROKEN\n", map[string]string{"composer.json": `{"require-dev": {"phpunit/phpunit": "^11"}}`})
	writeIn(t, a.target, "vendor/autoload.php", "<?php\n")
	writeIn(t, a.start().Paths[0], "tests/LibTest.php", "<?php\n")

	result := a.finish()

	if result.Verdict != VerdictFound || result.Check == nil || result.Check.Command != "php vendor/bin/phpunit tests/LibTest.php" {
		t.Fatalf("uitkomst = %+v, controle = %+v", result, result.Check)
	}
	if strings.Join(a.runner.borrowed, "|") != "vendor|vendor" {
		t.Errorf("geleend = %v", a.runner.borrowed)
	}

	// Zonder vendor in de worktree van de agent kan het niet.
	b := newAdversaryEnvWith(t, "package x\n// BROKEN\n", map[string]string{"composer.json": `{"require-dev": {"phpunit/phpunit": "^11"}}`})
	writeIn(t, b.start().Paths[0], "tests/LibTest.php", "<?php\n")
	if without := b.finish(); without.Verdict != VerdictUnverified || !strings.Contains(without.Note, "no vendor folder") || b.runner.count() != 0 {
		t.Errorf("zonder vendor: %+v", without)
	}
}

func TestAdversaryMixedLanguagesRunTogetherAndNameWhatWasSkipped(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnvWith(t, "package x\n// BROKEN\n", map[string]string{"package.json": jsManifest})
	writeIn(t, a.target, "node_modules/pkg/index.js", "x\n")
	breaker := a.start().Paths[0]
	writeIn(t, breaker, "lib_test.go", breakTest)
	writeIn(t, breaker, "lib.test.ts", "it('x', () => {});\n")
	writeIn(t, breaker, "tests/test_lib.py", "def test_x(): pass\n")

	result := a.finish()

	if result.Verdict != VerdictFound || result.Check == nil {
		t.Fatalf("uitkomst = %+v", result)
	}
	if !strings.HasPrefix(result.Check.Command, "go test -count=1 ") || !strings.HasSuffix(result.Check.Command, " && npm test -- run lib.test.ts") {
		t.Errorf("commando = %q", result.Check.Command)
	}
	if !strings.Contains(result.Note, "1 added test file(s) could not be run here and were not checked") {
		t.Errorf("Note = %q", result.Note)
	}
}

func TestAdversaryPythonAloneStaysUnverified(t *testing.T) {
	t.Parallel()

	a := newAdversaryEnv(t, "package x\n// BROKEN\n")
	writeIn(t, a.start().Paths[0], "tests/test_lib.py", "def test_x(): pass\n")

	result := a.finish()

	if result.Verdict != VerdictUnverified || a.runner.count() != 0 || !strings.Contains(result.Note, "not checked") {
		t.Fatalf("uitkomst = %+v", result)
	}
}

func TestLinkDependenciesAndUnlinkLeaveTheTargetAlone(t *testing.T) {
	t.Parallel()

	from, dir := t.TempDir(), t.TempDir()
	writeIn(t, from, "node_modules/pkg/index.js", "keep me\n")
	writeIn(t, from, "web/node_modules/x/y.js", "keep me too\n")

	made, err := linkDependencies(from, dir, []string{"node_modules", "web/node_modules"})
	if err != nil || len(made) != 2 {
		t.Fatalf("linkDependencies = %v, %v", made, err)
	}
	// Door de koppeling is de inhoud van de agent te lezen.
	if data, err := os.ReadFile(filepath.Join(dir, "web", "node_modules", "x", "y.js")); err != nil || string(data) != "keep me too\n" {
		t.Fatalf("door de koppeling = %q, %v", data, err)
	}

	if !unlinkAll(made) {
		t.Fatal("unlinkAll hoort te slagen")
	}
	if fileExists(filepath.Join(dir, "node_modules")) || fileExists(filepath.Join(dir, "web", "node_modules")) {
		t.Error("de koppelingen staan er nog")
	}
	for _, kept := range []string{"node_modules/pkg/index.js", "web/node_modules/x/y.js"} {
		if !fileExists(filepath.Join(from, filepath.FromSlash(kept))) {
			t.Errorf("%s van de agent is weg", kept)
		}
	}
	// Een koppeling die er niet meer is, is geen fout.
	if !unlinkAll(made) {
		t.Error("een tweede unlinkAll hoort niet te falen")
	}

	// Een pad dat de checkout zelf al heeft, wordt niet vervangen.
	writeIn(t, dir, "node_modules/own.js", "tracked\n")
	if made, err := linkDependencies(from, dir, []string{"node_modules"}); err != nil || len(made) != 0 {
		t.Errorf("bestaand pad: %v, %v", made, err)
	}
	if !fileExists(filepath.Join(dir, "node_modules", "own.js")) {
		t.Error("een bestaande map is vervangen")
	}
}

func TestRemoveNewCachesLeavesWhatWasThereAlone(t *testing.T) {
	t.Parallel()

	from, dir := t.TempDir(), t.TempDir()
	writeIn(t, from, "node_modules/.cache/old.txt", "keep\n")
	writeIn(t, from, "node_modules/pkg/index.js", "keep\n")

	made, err := linkDependencies(from, dir, []string{"node_modules"})
	if err != nil || len(made) != 1 {
		t.Fatalf("linkDependencies = %v, %v", made, err)
	}
	before := entriesOf(made)

	// De run maakt een cache en een eigen map aan.
	writeIn(t, dir, "node_modules/.vite/results.json", "{}\n")
	writeIn(t, dir, "node_modules/other/x.js", "x\n")
	removeNewCaches(made, before)

	if fileExists(filepath.Join(from, "node_modules", ".vite")) {
		t.Error(".vite van de run staat er nog")
	}
	for _, kept := range []string{"node_modules/.cache/old.txt", "node_modules/pkg/index.js", "node_modules/other/x.js"} {
		if !fileExists(filepath.Join(from, filepath.FromSlash(kept))) {
			t.Errorf("%s is weg", kept)
		}
	}
	if !unlinkAll(made) {
		t.Error("unlinkAll hoort te slagen")
	}
}
