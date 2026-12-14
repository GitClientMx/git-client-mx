package services

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

// fakeGoldenComparer geeft altijd hetzelfde antwoord en onthoudt wat hij te lezen kreeg.
type fakeGoldenComparer struct {
	mu     sync.Mutex
	answer settings.GoldenCompare
	err    error
	inputs []GoldenCompareInput
}

func (f *fakeGoldenComparer) CompareGolden(_ context.Context, _ string, input GoldenCompareInput) (settings.GoldenCompare, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.inputs = append(f.inputs, input)

	return f.answer, f.err
}

func (f *fakeGoldenComparer) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.inputs)
}

// goldenEnv is een repository met één afgeronde taak: de branch agent/feat voegde f.txt toe en landde, en de promptbibliotheek kent hem.
type goldenEnv struct {
	*queueEnv
	store    *settings.Store
	golden   *GoldenService
	comparer *fakeGoldenComparer
	base     string
}

func newGoldenEnv(t *testing.T, run CommandRunner) *goldenEnv {
	t.Helper()

	q := newQueueEnv(t, run)
	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	comparer := &fakeGoldenComparer{answer: settings.GoldenCompare{Verdict: GoldenSame, Note: "Same change."}}
	g := &goldenEnv{
		queueEnv: q, store: store, comparer: comparer,
		golden: NewGoldenService(q.workspace, q.service, q.statuses, q.queue, nil, store, comparer),
		base:   q.revParse("HEAD"),
	}

	g.git("checkout", "-q", "-b", "agent/feat")
	g.write("f.txt", "new\n")
	g.git("add", "-A")
	g.git("commit", "-q", "-m", "feat")
	g.git("checkout", "-q", "main")

	g.records(settings.PromptRecord{ID: "p1", Branch: "agent/feat", Base: g.base, Task: "Add f.txt with the word new", Outcome: PromptMerged, Finished: time.Now()})

	return g
}

// records bewaart deze opdrachten als de promptbibliotheek.
func (g *goldenEnv) records(records ...settings.PromptRecord) {
	g.t.Helper()

	if err := g.store.SetPromptRecords(g.root, records); err != nil {
		g.t.Fatal(err)
	}
}

// mark zet de opdracht met id in de set.
func (g *goldenEnv) mark(id string) {
	g.t.Helper()

	if err := g.golden.Mark(context.Background(), g.root, id); err != nil {
		g.t.Fatal(err)
	}
}

// repeat laat de set draaien en doet in de worktree van de herhaling wat change zegt, zonder te committen; Finish oordeelt dan.
func (g *goldenEnv) repeat(change func(dir string)) settings.GoldenResult {
	g.t.Helper()

	ctx := context.Background()
	started, err := g.golden.Start(ctx, g.root, "reworded a rule")
	if err != nil {
		g.t.Fatal(err)
	}
	if len(started) != 1 || len(started[0].Paths) != 1 || !strings.HasSuffix(started[0].Task, "report your status as done.") {
		g.t.Fatalf("gestart = %+v", started)
	}
	if change != nil {
		change(started[0].Paths[0])
	}

	state, err := g.golden.Finish(ctx, g.root)
	if err != nil {
		g.t.Fatal(err)
	}
	if state.Phase != GoldenFinished || state.Result == nil || len(state.Result.Results) != 1 {
		g.t.Fatalf("stand = %+v", state)
	}

	return state.Result.Results[0]
}

// writeFile zet een bestand in dir.
func writeFile(t *testing.T, dir, file, content string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGoldenEligibleAndOverlap(t *testing.T) {
	t.Parallel()

	good := settings.PromptRecord{Outcome: PromptMerged, Base: strings.Repeat("a", 40), Task: "Do it"}
	for name, record := range map[string]settings.PromptRecord{
		"open":              {Outcome: PromptOpen, Base: good.Base, Task: good.Task},
		"met herstelronde":  {Outcome: PromptMerged, Rounds: 1, Base: good.Base, Task: good.Task},
		"buiten de queue":   {Outcome: PromptMerged, Outside: true, Base: good.Base, Task: good.Task},
		"zonder beginstand": {Outcome: PromptMerged, Task: good.Task},
		"zonder opdracht":   {Outcome: PromptMerged, Base: good.Base, Task: "  "},
	} {
		if goldenEligible(record) {
			t.Errorf("%s: hoort niet in aanmerking te komen", name)
		}
	}
	if !goldenEligible(good) {
		t.Error("een schone, gemergede opdracht met beginstand hoort in aanmerking te komen")
	}

	for name, test := range map[string]struct {
		reference, files []string
		want             int
	}{
		"alles":           {[]string{"a", "b"}, []string{"b", "a", "c"}, 100},
		"de helft":        {[]string{"a", "b"}, []string{"a"}, 50},
		"een van de drie": {[]string{"a", "b", "c"}, []string{"a"}, 33},
		"niets":           {[]string{"a"}, []string{"x"}, 0},
		"lege referentie": {nil, []string{"x"}, 100},
	} {
		if got := overlapOf(test.reference, test.files); got != test.want {
			t.Errorf("%s: %d, wil %d", name, got, test.want)
		}
	}
}

func TestGoldenMarkFreezesTheReference(t *testing.T) {
	t.Parallel()

	g := newGoldenEnv(t, nil)
	ctx := context.Background()
	g.mark("p1")
	g.mark("p1")

	// De branch mag veranderen of weg zijn: de referentie is bevroren.
	g.git("branch", "-D", "agent/feat")

	tasks, err := g.store.GoldenTasks(g.root)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("taken = %+v, %v", tasks, err)
	}
	task := tasks[0]
	if task.Base != g.base || !slices.Equal(task.RefFiles, []string{"f.txt"}) || !strings.Contains(task.RefDiff, "+new") {
		t.Errorf("taak = %+v", task)
	}

	set, err := g.golden.List(ctx, g.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Tasks) != 1 || len(set.Candidates) != 0 || set.Bar != DefaultGoldenBar || set.Tasks[0].RefFiles[0] != "f.txt" {
		t.Errorf("set = %+v", set)
	}

	if err := g.golden.Unmark(ctx, g.root, task.ID); err != nil {
		t.Fatal(err)
	}
	set, _ = g.golden.List(ctx, g.root)
	// De opdracht is weer een kandidaat; of de referentie nog te vinden is, blijkt pas bij Mark.
	if len(set.Tasks) != 0 || len(set.Candidates) != 1 || set.Candidates[0].PromptID != "p1" {
		t.Errorf("na Unmark: %+v", set)
	}
}

func TestGoldenMarkFindsTheMergeWhenTheBranchIsGone(t *testing.T) {
	t.Parallel()

	g := newGoldenEnv(t, nil)
	g.git("merge", "-q", "--no-ff", "-m", "Merge branch 'agent/feat'", "agent/feat")
	g.git("branch", "-D", "agent/feat")

	g.mark("p1")

	tasks, _ := g.store.GoldenTasks(g.root)
	if len(tasks) != 1 || !slices.Equal(tasks[0].RefFiles, []string{"f.txt"}) {
		t.Fatalf("taken = %+v", tasks)
	}
}

func TestGoldenMarkRefusesWhatItCannotCompare(t *testing.T) {
	t.Parallel()

	g := newGoldenEnv(t, nil)
	ctx := context.Background()
	g.git("branch", "-D", "agent/feat")
	g.records(
		settings.PromptRecord{ID: "gone", Branch: "agent/feat", Base: g.base, Task: "Add f.txt", Outcome: PromptMerged},
		settings.PromptRecord{ID: "repaired", Branch: "agent/feat", Base: g.base, Task: "Add f.txt", Outcome: PromptMerged, Rounds: 2},
	)

	for _, id := range []string{"gone", "repaired", "unknown"} {
		if err := g.golden.Mark(ctx, g.root, id); err == nil {
			t.Errorf("%s: hoort een fout te geven", id)
		}
	}
	if tasks, _ := g.store.GoldenTasks(g.root); len(tasks) != 0 {
		t.Errorf("een geweigerde taak kwam toch in de set: %+v", tasks)
	}
}

func TestGoldenMarkStopsAtTheLimit(t *testing.T) {
	t.Parallel()

	g := newGoldenEnv(t, nil)
	var records []settings.PromptRecord
	for i := range MaxGoldenTasks + 1 {
		records = append(records, settings.PromptRecord{
			ID: "p" + strconv.Itoa(i), Branch: "agent/feat", Base: g.base, Task: "Task " + strconv.Itoa(i), Outcome: PromptMerged,
		})
	}
	g.records(records...)

	for _, record := range records[:MaxGoldenTasks] {
		g.mark(record.ID)
	}
	if err := g.golden.Mark(context.Background(), g.root, records[MaxGoldenTasks].ID); err == nil {
		t.Error("de elfde taak hoort geweigerd te worden")
	}
}

func TestGoldenRunPassesWhenTheRepeatDoesTheSame(t *testing.T) {
	t.Parallel()

	g := newGoldenEnv(t, nil)
	g.mark("p1")

	result := g.repeat(func(dir string) { writeFile(t, dir, "f.txt", "new, in other words\n") })

	if result.Verdict != GoldenPass || len(result.Reasons) != 0 || result.Overlap != 100 || result.Tests != "none" {
		t.Errorf("uitslag = %+v", result)
	}
	if result.Compare == nil || result.Compare.Verdict != GoldenSame {
		t.Errorf("oordeel van Claude = %+v", result.Compare)
	}
	if g.comparer.calls() != 1 {
		t.Fatalf("Claude kreeg %d aanroepen", g.comparer.calls())
	}
	input := g.comparer.inputs[0]
	if input.Task != "Add f.txt with the word new" || !strings.Contains(input.RefDiff, "+new") || !strings.Contains(input.ReplayDiff, "in other words") ||
		!slices.Equal(input.ReplayFiles, []string{"f.txt"}) {
		t.Errorf("wat Claude kreeg = %+v", input)
	}

	// De uitslag is bewaard en alles is opgeruimd.
	set, err := g.golden.List(context.Background(), g.root)
	if err != nil || len(set.Runs) != 1 {
		t.Fatalf("uitslagen = %+v, %v", set.Runs, err)
	}
	if run := set.Runs[0]; run.Passed != 1 || run.Cause != "reworded a rule" || run.Bar != DefaultGoldenBar || len(run.Results) != 1 {
		t.Errorf("run = %+v", run)
	}
	for _, name := range g.branchNames() {
		if strings.Contains(name, "golden") {
			t.Errorf("branch %q is blijven staan", name)
		}
	}
}

func TestGoldenRunFailsWhenClaudeSaysItIsSomethingElse(t *testing.T) {
	t.Parallel()

	g := newGoldenEnv(t, nil)
	g.comparer.answer = settings.GoldenCompare{Verdict: GoldenDifferent, Note: "It deletes the file instead."}
	g.mark("p1")

	result := g.repeat(func(dir string) { writeFile(t, dir, "f.txt", "other\n") })

	if result.Verdict != GoldenFail || len(result.Reasons) != 1 || !strings.Contains(result.Reasons[0], "deletes the file") {
		t.Errorf("uitslag = %+v", result)
	}
	if result.Overlap != 100 {
		t.Errorf("de mechanische controles klopten, overlap = %d", result.Overlap)
	}
}

func TestGoldenRunKeepsTheMechanicalVerdictWhenClaudeIsNotAvailable(t *testing.T) {
	t.Parallel()

	g := newGoldenEnv(t, nil)
	g.comparer.err = errors.New("no API key")
	g.mark("p1")

	result := g.repeat(func(dir string) { writeFile(t, dir, "f.txt", "new\n") })

	if result.Verdict != GoldenPass || result.Compare == nil || result.Compare.Verdict != GoldenUnknown || !strings.Contains(result.Compare.Note, "no API key") {
		t.Errorf("uitslag = %+v, oordeel = %+v", result, result.Compare)
	}
}

func TestGoldenRunSkipsClaudeWhenTheMechanicalChecksFail(t *testing.T) {
	t.Parallel()

	g := newGoldenEnv(t, nil)
	g.mark("p1")

	result := g.repeat(func(dir string) { writeFile(t, dir, "other.txt", "x\n") })

	if result.Verdict != GoldenFail || result.Overlap != 0 || !slices.Equal(result.Files, []string{"other.txt"}) {
		t.Errorf("uitslag = %+v", result)
	}
	if len(result.Reasons) != 1 || !strings.Contains(result.Reasons[0], "0% of the files") {
		t.Errorf("redenen = %v", result.Reasons)
	}
	if g.comparer.calls() != 0 || result.Compare != nil {
		t.Errorf("Claude werd toch gevraagd: %d aanroepen, %+v", g.comparer.calls(), result.Compare)
	}
}

func TestGoldenRunFailsWhenTheAgentChangedNothing(t *testing.T) {
	t.Parallel()

	g := newGoldenEnv(t, nil)
	g.mark("p1")

	result := g.repeat(nil)

	if result.Verdict != GoldenFail || len(result.Reasons) != 1 || result.Reasons[0] != "The agent changed nothing." || g.comparer.calls() != 0 {
		t.Errorf("uitslag = %+v", result)
	}
}

func TestGoldenRunFailsWhenTheRepositoryTestsFail(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var commands []string
	g := newGoldenEnv(t, func(_ context.Context, _, command string, out io.Writer) (int, error) {
		mu.Lock()
		defer mu.Unlock()

		commands = append(commands, command)
		_, _ = io.WriteString(out, "FAIL\n")

		return 1, nil
	})
	if err := g.tests.SetTestCommand(g.root, "run-tests"); err != nil {
		t.Fatal(err)
	}
	g.mark("p1")

	result := g.repeat(func(dir string) { writeFile(t, dir, "f.txt", "new\n") })

	mu.Lock()
	defer mu.Unlock()

	if result.Verdict != GoldenFail || result.Tests != "failed" || !slices.Contains(result.Reasons, "The tests fail on the repeat.") {
		t.Errorf("uitslag = %+v", result)
	}
	if len(commands) != 1 || commands[0] != "run-tests" || g.comparer.calls() != 0 {
		t.Errorf("commando's = %v, Claude-aanroepen = %d", commands, g.comparer.calls())
	}
}

// testProbe is een testcommando dat bijhoudt hoeveel runs er tegelijk liepen.
type testProbe struct {
	mu          sync.Mutex
	active, max int
	calls       int
}

func (p *testProbe) run(_ context.Context, _, _ string, _ io.Writer) (int, error) {
	p.mu.Lock()
	p.active++
	p.calls++
	p.max = max(p.max, p.active)
	p.mu.Unlock()

	time.Sleep(80 * time.Millisecond)

	p.mu.Lock()
	p.active--
	p.mu.Unlock()

	return 0, nil
}

func (p *testProbe) counts() (calls, most int) {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.calls, p.max
}

func TestGoldenRunsOneTestRunAtATime(t *testing.T) {
	t.Parallel()

	probe := &testProbe{}
	g := newGoldenEnv(t, probe.run)
	if err := g.tests.SetTestCommand(g.root, "run-tests"); err != nil {
		t.Fatal(err)
	}
	g.records(
		settings.PromptRecord{ID: "p1", Branch: "agent/feat", Base: g.base, Task: "Add f.txt", Outcome: PromptMerged},
		settings.PromptRecord{ID: "p2", Branch: "agent/feat", Base: g.base, Task: "Add f.txt again", Outcome: PromptMerged},
		settings.PromptRecord{ID: "p3", Branch: "agent/feat", Base: g.base, Task: "Add f.txt once more", Outcome: PromptMerged},
	)
	g.mark("p1")
	g.mark("p2")
	g.mark("p3")

	ctx := context.Background()
	started, err := g.golden.Start(ctx, g.root, "")
	if err != nil || len(started) != 3 {
		t.Fatalf("gestart = %+v, %v", started, err)
	}
	// Alle agents zijn klaar op hetzelfde moment: zonder slot starten de testruns tegelijk.
	for _, item := range started {
		writeFile(t, item.Paths[0], "f.txt", "new\n")
	}

	state, err := g.golden.Finish(ctx, g.root)
	if err != nil || state.Result == nil || len(state.Result.Results) != 3 {
		t.Fatalf("stand = %+v, %v", state, err)
	}

	calls, most := probe.counts()
	if calls != 3 || most != 1 {
		t.Errorf("%d testruns, hoogstens %d tegelijk; wil 3 en 1", calls, most)
	}
	for _, result := range state.Result.Results {
		if result.Tests != "passed" || result.Verdict != GoldenPass {
			t.Errorf("uitslag = %+v", result)
		}
	}
}

func TestGoldenTestsWaitForTheMergeQueue(t *testing.T) {
	t.Parallel()

	probe := &testProbe{}
	g := newGoldenEnv(t, probe.run)
	if err := g.tests.SetTestCommand(g.root, "run-tests"); err != nil {
		t.Fatal(err)
	}
	g.golden.testPoll = 10 * time.Millisecond
	g.mark("p1")

	ctx := context.Background()

	// De merge-wachtrij test: een ronde loopt.
	rq, _, err := g.queue.queueOf(ctx, g.root)
	if err != nil {
		t.Fatal(err)
	}
	setRunning := func(n int) {
		g.queue.mu.Lock()
		defer g.queue.mu.Unlock()

		rq.running = n
	}
	setRunning(1)

	started, err := g.golden.Start(ctx, g.root, "")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, started[0].Paths[0], "f.txt", "new\n")

	done := make(chan GoldenRunState, 1)
	go func() {
		state, _ := g.golden.Finish(ctx, g.root)
		done <- state
	}()

	// De herhaling staat te wachten, en er is nog geen test gedraaid.
	deadline := time.Now().Add(10 * time.Second)
	for {
		state, _ := g.golden.State(ctx, g.root)
		if len(state.Replays) == 1 && state.Replays[0].Waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("de herhaling wacht niet op de tests: %+v", state)
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(150 * time.Millisecond)
	if calls, _ := probe.counts(); calls != 0 {
		t.Fatalf("de tests draaiden terwijl de merge-wachtrij testte: %d keer", calls)
	}

	// Zodra de wachtrij klaar is, draaien ze.
	setRunning(0)

	select {
	case state := <-done:
		if state.Result == nil || state.Result.Results[0].Tests != "passed" {
			t.Errorf("stand = %+v", state)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("de herhaling bleef wachten nadat de merge-wachtrij klaar was")
	}
	if calls, _ := probe.counts(); calls != 1 {
		t.Errorf("%d testruns, wil 1", calls)
	}
}

func TestGoldenStartRefusesAnEmptySetAndASecondRunAndDiscardCleansUp(t *testing.T) {
	t.Parallel()

	g := newGoldenEnv(t, nil)
	ctx := context.Background()

	if _, err := g.golden.Start(ctx, g.root, ""); err == nil {
		t.Fatal("een lege set hoort niet te starten")
	}
	g.mark("p1")

	if _, err := g.golden.Start(ctx, g.root, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := g.golden.Start(ctx, g.root, ""); err == nil {
		t.Error("een tweede run tegelijk hoort geweigerd te worden")
	}

	state, err := g.golden.State(ctx, g.root)
	if err != nil || state.Phase != GoldenRunning || len(state.Replays) != 1 || state.Replays[0].Judged {
		t.Fatalf("stand = %+v, %v", state, err)
	}

	if err := g.golden.Discard(ctx, g.root); err != nil {
		t.Fatal(err)
	}
	if state, _ := g.golden.State(ctx, g.root); state.Phase != GoldenIdle {
		t.Errorf("na Discard: %+v", state)
	}
	if set, _ := g.golden.List(ctx, g.root); len(set.Runs) != 0 {
		t.Errorf("een afgebroken run bewaart geen uitslag: %+v", set.Runs)
	}
	for _, name := range g.branchNames() {
		if strings.Contains(name, "golden") {
			t.Errorf("branch %q is blijven staan", name)
		}
	}
}

func TestGoldenStartFailsCleanlyWhenTheStartingPointIsGone(t *testing.T) {
	t.Parallel()

	g := newGoldenEnv(t, nil)
	g.mark("p1")

	tasks, _ := g.store.GoldenTasks(g.root)
	tasks[0].Base = strings.Repeat("0", 40)
	if err := g.store.SetGoldenTasks(g.root, tasks); err != nil {
		t.Fatal(err)
	}

	if _, err := g.golden.Start(context.Background(), g.root, ""); err == nil {
		t.Fatal("een beginstand die er niet meer is, hoort te falen")
	}
	for _, name := range g.branchNames() {
		if strings.Contains(name, "golden") {
			t.Errorf("branch %q is blijven staan", name)
		}
	}
}

func TestGoldenSetBar(t *testing.T) {
	t.Parallel()

	g := newGoldenEnv(t, nil)
	ctx := context.Background()

	for _, bar := range []int{0, 101, -5} {
		if err := g.golden.SetBar(ctx, g.root, bar); err == nil {
			t.Errorf("%d hoort geweigerd te worden", bar)
		}
	}
	if err := g.golden.SetBar(ctx, g.root, 90); err != nil {
		t.Fatal(err)
	}
	if set, _ := g.golden.List(ctx, g.root); set.Bar != 90 {
		t.Errorf("drempel = %d", set.Bar)
	}
}
