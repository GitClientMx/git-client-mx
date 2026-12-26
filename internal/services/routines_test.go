package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

// routineEnv is een RoutineService op een echte tijdelijke repository, met een klok die per aanroep
// een minuut doorloopt, zodat elke run een eigen naam krijgt. Er start geen Claude Code: Run maakt
// alleen de worktree.
type routineEnv struct {
	*worktreeEnv
	service *RoutineService
	store   *settings.Store
	paused  []string
	clock   time.Time
}

func newRoutineEnv(t *testing.T) *routineEnv {
	t.Helper()

	w := newWorktreeEnv(t)
	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	r := &routineEnv{worktreeEnv: w, store: store, clock: time.Date(2026, 11, 21, 3, 0, 0, 0, time.UTC)}
	r.service = NewRoutineService(w.workspace, store, store, store, w.service, w.statuses, func(title, _ string) { r.paused = append(r.paused, title) })
	r.service.now = func() time.Time {
		r.clock = r.clock.Add(time.Minute)

		return r.clock
	}

	return r
}

func (r *routineEnv) list() RoutineList {
	r.t.Helper()

	list, err := r.service.List(context.Background(), r.root)
	if err != nil {
		r.t.Fatal(err)
	}

	return list
}

func (r *routineEnv) run(id string) StartedTask {
	r.t.Helper()

	started, err := r.service.Run(context.Background(), r.root, id)
	if err != nil {
		r.t.Fatalf("Run(%s): %v", id, err)
	}

	return started
}

// reject doet alsof de gebruiker de branch afwees in de wachtrij: dat is een gebeurtenis van 62.
func (r *routineEnv) reject(branch string) {
	r.t.Helper()

	events, err := r.store.LessonEvents(r.root)
	if err != nil {
		r.t.Fatal(err)
	}
	events = append(events, settings.LessonEvent{ID: branch, Kind: LessonRejected, Branch: branch})
	if err := r.store.SetLessonEvents(r.root, events); err != nil {
		r.t.Fatal(err)
	}
}

// propose doet alsof de agent een voorstel committe op de branch van de worktree op path.
func (r *routineEnv) propose(path string) {
	r.t.Helper()

	r.commitIn(path, "fix.txt", "fix\n")
}

func (r *routineEnv) info(id string) RoutineInfo {
	r.t.Helper()

	for _, info := range r.list().Routines {
		if info.ID == id {
			return info
		}
	}
	r.t.Fatalf("routine %s ontbreekt", id)

	return RoutineInfo{}
}

func TestRoutinesListHasTheReleaseRoutine(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	release := r.info(BuiltinRoutineRelease)

	if release.ID != BuiltinRoutineRelease || !release.Builtin || !release.CanRun || release.Schedule != ScheduleManual {
		t.Fatalf("release-routine = %+v", release)
	}
	if !strings.Contains(release.Task, "Never create or push a tag") {
		t.Errorf("de opdracht mag nooit taggen of pushen: %q", release.Task)
	}
}

func TestRoutinesListHasTheBuiltinRoutine(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	list := r.list()

	if len(list.Routines) != 5 || list.MaxOpen != settings.DefaultRoutineLimit || list.Open != 0 {
		t.Fatalf("lijst = %+v", list)
	}
	builtin := list.Routines[0]
	if builtin.ID != BuiltinRoutineTests || !builtin.Builtin || !builtin.CanRun || builtin.LastRun != nil {
		t.Errorf("ingebouwde routine = %+v", builtin)
	}
	if !strings.Contains(builtin.Task, "test suite") {
		t.Errorf("opdracht = %q", builtin.Task)
	}
}

func TestRoutineRunMakesAWorktreeAndWaitsForItsBranch(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	started := r.run(BuiltinRoutineTests)

	if len(started.Paths) != 1 || !strings.HasPrefix(started.Name, "routine-tests-") {
		t.Fatalf("started = %+v", started)
	}
	if !strings.Contains(started.Task, "only propose") || !strings.Contains(started.Task, "test suite") {
		t.Errorf("opdracht = %q", started.Task)
	}
	if branches := r.branchNames(); !slices.Contains(branches, "agent/"+started.Name) {
		t.Errorf("branches = %v", branches)
	}

	// Er is niets in main veranderd: de routine landt niets.
	if out := runInOut(t, r.root, "log", "--oneline"); strings.Contains(out, "\n") {
		t.Errorf("main heeft meer commits gekregen:\n%s", out)
	}

	info := r.info(BuiltinRoutineTests)
	if info.OpenBranch != "agent/"+started.Name || info.OpenState != "waiting" || info.CanRun || info.LastRun == nil {
		t.Errorf("info na run = %+v", info)
	}
	if !strings.Contains(info.WhyNot, "previous branch is still open") {
		t.Errorf("WhyNot = %q", info.WhyNot)
	}

	_, err := r.service.Run(context.Background(), r.root, BuiltinRoutineTests)
	assertCode(t, err, CodeRoutineBlocked)
}

func TestRoutineThatFoundNothingFreesItsSlotAndCleansUp(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	started := r.run(BuiltinRoutineTests)
	branch := "agent/" + started.Name

	// Zolang de agent niet klaar meldde, wacht de run.
	if info := r.info(BuiltinRoutineTests); info.OpenState != "waiting" || info.CanRun {
		t.Fatalf("voor de melding = %+v", info)
	}

	r.statuses.set(started.Paths[0], AgentDone, "no regression found")

	info := r.info(BuiltinRoutineTests)
	if info.OpenBranch != "" || !info.CanRun || info.LastResult != "nothing" || r.list().Open != 0 {
		t.Fatalf("na done zonder commits = %+v", info)
	}
	if slices.Contains(r.branchNames(), branch) {
		t.Errorf("de lege branch %s staat er nog", branch)
	}
	if _, err := os.Stat(started.Paths[0]); !os.IsNotExist(err) {
		t.Errorf("de lege worktree staat er nog: %v", err)
	}

	// De uitkomst blijft staan nu de branch weg is, en een nieuwe run kan.
	if info := r.info(BuiltinRoutineTests); info.LastResult != "nothing" {
		t.Errorf("LastResult na opruimen = %q", info.LastResult)
	}
	r.run(BuiltinRoutineTests)
}

func TestRoutineBranchWithCommitsKeepsItsSlotEvenWhenDone(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	started := r.run(BuiltinRoutineTests)
	r.propose(started.Paths[0])
	r.statuses.set(started.Paths[0], AgentDone, "fixed it")

	info := r.info(BuiltinRoutineTests)
	if info.OpenBranch != "agent/"+started.Name || info.OpenState != "proposed" || info.CanRun || info.LastResult != "proposed" {
		t.Fatalf("info = %+v", info)
	}
	if !slices.Contains(r.branchNames(), "agent/"+started.Name) {
		t.Error("de branch met commits is weggehaald")
	}
	if _, err := os.Stat(started.Paths[0]); err != nil {
		t.Errorf("de worktree met commits is weg: %v", err)
	}
}

func TestRoutineBranchWithUncommittedChangesIsNotCleanedUp(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	started := r.run(BuiltinRoutineTests)
	r.writeIn(started.Paths[0], "draft.txt", "half werk\n")
	r.statuses.set(started.Paths[0], AgentDone, "nothing to commit")

	info := r.info(BuiltinRoutineTests)
	if info.OpenState != "waiting" || info.CanRun || info.LastResult != "waiting" {
		t.Fatalf("info = %+v", info)
	}
	if !slices.Contains(r.branchNames(), "agent/"+started.Name) {
		t.Error("de branch met ongecommitte wijzigingen is weggehaald")
	}
	if got, err := os.ReadFile(filepath.Join(started.Paths[0], "draft.txt")); err != nil || string(got) != "half werk\n" {
		t.Errorf("het ongecommitte bestand is weg of veranderd: %q, %v", got, err)
	}
	if len(r.trashed) != 0 {
		t.Errorf("er ging iets naar de prullenbak: %v", r.trashed)
	}
}

func TestRoutineThatReportedBlockedIsCleanedUpAfterTheGracePeriod(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	started := r.run(BuiltinRoutineTests)
	branch := "agent/" + started.Name
	path := started.Paths[0]
	r.propose(path)
	r.writeIn(path, "draft.txt", "half werk\n")

	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	r.statuses.now = func() time.Time { return now }
	r.statuses.set(path, AgentBlocked, "tests cannot start")

	// Binnen de wachttijd kan de gebruiker de melding nog lezen.
	now = now.Add(routineBlockedGrace - time.Second)
	if info := r.info(BuiltinRoutineTests); info.CanRun || !slices.Contains(r.branchNames(), branch) {
		t.Fatalf("te vroeg opgeruimd: %+v", info)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("de worktree is te vroeg weg: %v", err)
	}

	now = now.Add(2 * time.Second)
	info := r.info(BuiltinRoutineTests)
	if info.OpenBranch != "" || !info.CanRun || r.list().Open != 0 {
		t.Fatalf("na de wachttijd = %+v", info)
	}
	if slices.Contains(r.branchNames(), branch) {
		t.Errorf("de branch %s staat er nog", branch)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("de worktree staat er nog: %v", err)
	}
	if len(r.trashed) != 1 || !samePath(r.trashed[0], path) {
		t.Errorf("het ongecommitte werk ging niet naar de prullenbak: %v", r.trashed)
	}
}

func TestRoutineThatGotAPromptAfterBlockedIsKept(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	started := r.run(BuiltinRoutineTests)
	branch := "agent/" + started.Name
	path := started.Paths[0]
	r.propose(path)
	r.writeIn(path, "draft.txt", "half werk\n")
	terminal, err := r.worktreeEnv.service.StartTaskInApp(context.Background(), r.root, path, "Fix the tests")
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	r.statuses.now = func() time.Time { return now }
	r.statuses.set(path, AgentBlocked, "tests cannot start")

	// De gebruiker antwoordt in de terminal; de agent meldt daarna niets meer.
	now = now.Add(time.Minute)
	r.terminals.promptSubmitted(terminal.ID, "Use the other test command")

	now = now.Add(2 * routineBlockedGrace)
	if info := r.info(BuiltinRoutineTests); info.CanRun || info.OpenBranch != branch {
		t.Fatalf("een beantwoorde run is opgeruimd: %+v", info)
	}
	if _, err := os.Stat(filepath.Join(path, "draft.txt")); err != nil {
		t.Errorf("de worktree met het ongecommitte werk is weg: %v", err)
	}
	if len(r.trashed) != 0 {
		t.Errorf("er ging iets naar de prullenbak: %v", r.trashed)
	}

	// Meldt de agent daarna opnieuw blocked en blijft het stil, dan is de run alsnog verlaten.
	r.statuses.set(path, AgentBlocked, "still cannot start")
	now = now.Add(2 * routineBlockedGrace)
	if info := r.info(BuiltinRoutineTests); !info.CanRun {
		t.Errorf("een nieuwe melding zonder antwoord wordt wel opgeruimd: %+v", info)
	}
}

func TestRoutineStillRunningClaudeCodeDoesNotStopItsCleanup(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	started := r.run(BuiltinRoutineTests)
	path := started.Paths[0]

	// De agent meldde done, maar zijn Claude Code staat nog open: de lock van de app blijft dan staan.
	lock := agentLockReason(LaunchedAgent{PID: 4242, Started: fakeStart})
	r.launcher.running[4242] = make(chan struct{})
	runIn(t, r.root, "worktree", "lock", "--reason", lock, path)
	r.statuses.set(path, AgentDone, "no regression found")

	info := r.info(BuiltinRoutineTests)
	if info.OpenBranch != "" || !info.CanRun || info.LastResult != "nothing" {
		t.Fatalf("na done met een openstaande Claude Code = %+v", info)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("de gelockte worktree staat er nog: %v", err)
	}
	// Alleen het slot weghalen is niet genoeg: op Windows houdt de werkmap van Claude Code de map vast.
	if !slices.Equal(r.launcher.stopped, []int{4242}) {
		t.Errorf("gestopt: %v, want [4242]", r.launcher.stopped)
	}
}

func TestRoutineCleansUpAfterTheSetupCommandLeftIgnoredFiles(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	started := r.run(BuiltinRoutineTests)
	path := started.Paths[0]

	// Zoals na npm ci in het setupcommando: genegeerde bestanden, geen wijzigingen.
	exclude := filepath.Join(r.root, ".git", "info", "exclude")
	if err := os.MkdirAll(filepath.Dir(exclude), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exclude, []byte("node_modules/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(path, "node_modules", "left-pad"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "node_modules", "left-pad", "index.js"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.statuses.set(path, AgentDone, "nothing to do")

	info := r.info(BuiltinRoutineTests)
	if info.OpenBranch != "" || !info.CanRun || info.LastResult != "nothing" {
		t.Fatalf("na done met genegeerde bestanden = %+v", info)
	}
	// De genegeerde bestanden zijn terug te halen uit de prullenbak.
	if len(r.trashed) != 1 || !samePath(r.trashed[0], path) {
		t.Errorf("prullenbak = %v", r.trashed)
	}
}

func TestRoutineStartsAgainWhenItsBranchWasMerged(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	first := r.run(BuiltinRoutineTests)
	r.propose(first.Paths[0])

	if info := r.info(BuiltinRoutineTests); info.OpenState != "proposed" || r.list().Open != 1 {
		t.Fatalf("na een voorstel = %+v", info)
	}

	runIn(t, r.root, "merge", "--ff-only", "agent/"+first.Name)
	if info := r.info(BuiltinRoutineTests); info.OpenBranch != "" || !info.CanRun || r.list().Open != 0 {
		t.Fatalf("na het mergen = %+v", info)
	}

	second := r.run(BuiltinRoutineTests)
	if second.Name == first.Name {
		t.Errorf("tweede run kreeg dezelfde naam %q", second.Name)
	}
}

func TestRoutineStartsAgainWhenItsBranchWasRejected(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	first := r.run(BuiltinRoutineTests)
	r.propose(first.Paths[0])
	r.reject("agent/" + first.Name)

	info := r.info(BuiltinRoutineTests)
	if info.OpenBranch != "" || !info.CanRun || info.Rejected != 1 || info.Paused {
		t.Errorf("na een afwijzing = %+v", info)
	}
}

func TestRoutineLimitCountsOpenBranchesOfAllRoutines(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	other := settings.Routine{ID: "deps", Title: "Update dependencies", Task: "Update one dependency and run the tests", Runs: []settings.RoutineRun{}}
	if err := r.store.SetRoutines(r.root, settings.RoutineSet{MaxOpen: 1, Routines: []settings.Routine{other}}); err != nil {
		t.Fatal(err)
	}

	r.run(BuiltinRoutineTests)

	list := r.list()
	if list.MaxOpen != 1 || list.Open != 1 {
		t.Fatalf("lijst = %+v", list)
	}
	_, err := r.service.Run(context.Background(), r.root, "deps")
	assertCode(t, err, CodeRoutineBlocked)
	if got := r.info("deps").WhyNot; !strings.Contains(got, "limit is 1") {
		t.Errorf("WhyNot = %q", got)
	}

	if err := r.service.SetMaxOpen(context.Background(), r.root, 2); err != nil {
		t.Fatal(err)
	}
	r.run("deps")

	if err := r.service.SetMaxOpen(context.Background(), r.root, 0); err == nil {
		t.Error("SetMaxOpen(0) gaf geen fout")
	}
}

func TestRoutinePausesAfterThreeRejectionsInARow(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	ctx := context.Background()
	if err := r.service.SetMaxOpen(ctx, r.root, 5); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		started := r.run(BuiltinRoutineTests)
		r.propose(started.Paths[0])
		r.reject("agent/" + started.Name)
	}
	if info := r.info(BuiltinRoutineTests); info.Paused || info.Rejected != 2 {
		t.Fatalf("na twee afwijzingen = %+v", info)
	}

	third := r.run(BuiltinRoutineTests)
	r.propose(third.Paths[0])
	r.reject("agent/" + third.Name)

	info := r.info(BuiltinRoutineTests)
	if !info.Paused || info.CanRun || !strings.Contains(info.PausedReason, "3 branches were all rejected") {
		t.Fatalf("na drie afwijzingen = %+v", info)
	}
	if len(r.paused) != 1 {
		t.Errorf("meldingen = %v, wil er één", r.paused)
	}
	// Nog eens kijken meldt niet nog eens.
	r.list()
	if len(r.paused) != 1 {
		t.Errorf("meldingen na nogmaals kijken = %v", r.paused)
	}

	_, err := r.service.Run(ctx, r.root, BuiltinRoutineTests)
	assertCode(t, err, CodeRoutineBlocked)

	if err := r.service.Resume(ctx, r.root, BuiltinRoutineTests); err != nil {
		t.Fatal(err)
	}
	if info := r.info(BuiltinRoutineTests); info.Paused || !info.CanRun || info.Rejected != 0 {
		t.Errorf("na hervatten = %+v", info)
	}
}

func TestRoutineMergedBranchBreaksTheRejectionStreak(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	if err := r.service.SetMaxOpen(context.Background(), r.root, 5); err != nil {
		t.Fatal(err)
	}

	one := r.run(BuiltinRoutineTests)
	r.propose(one.Paths[0])
	r.reject("agent/" + one.Name)
	two := r.run(BuiltinRoutineTests)
	r.propose(two.Paths[0])
	runIn(t, r.root, "merge", "--ff-only", "agent/"+two.Name)
	for range 2 {
		started := r.run(BuiltinRoutineTests)
		r.commitIn(started.Paths[0], started.Name+".txt", "x\n")
		r.reject("agent/" + started.Name)
	}

	if info := r.info(BuiltinRoutineTests); info.Paused || info.Rejected != 2 {
		t.Errorf("info = %+v", info)
	}
}

func TestRoutineTaskNamesTheBoundaries(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	if err := r.store.SetAgentBoundaries(r.root, []settings.AgentBoundary{{Pattern: "composer.lock", Reason: "Only I update dependencies"}}); err != nil {
		t.Fatal(err)
	}

	started := r.run(BuiltinRoutineTests)
	if !strings.Contains(started.Task, "composer.lock (Only I update dependencies)") {
		t.Errorf("opdracht noemt de grens niet: %q", started.Task)
	}
}

func TestRoutineEditAndPause(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	ctx := context.Background()

	if err := r.service.Edit(ctx, r.root, BuiltinRoutineTests, "Flaky tests", "Run the tests three times and report the flaky ones"); err != nil {
		t.Fatal(err)
	}
	info := r.info(BuiltinRoutineTests)
	if info.Title != "Flaky tests" || !strings.Contains(info.Task, "three times") || !info.Builtin {
		t.Errorf("na Edit = %+v", info)
	}
	started := r.run(BuiltinRoutineTests)
	if !strings.Contains(started.Task, "three times") {
		t.Errorf("opdracht = %q", started.Task)
	}

	for _, bad := range []struct{ title, task string }{{"", "do the work now"}, {"x", ""}, {"x", "one"}} {
		if err := r.service.Edit(ctx, r.root, BuiltinRoutineTests, bad.title, bad.task); err == nil {
			t.Errorf("Edit(%q, %q) gaf geen fout", bad.title, bad.task)
		}
	}
	assertCode(t, r.service.Edit(ctx, r.root, "missing", "x", "do the work now"), CodeNotFound)

	if err := r.service.Pause(ctx, r.root, BuiltinRoutineTests); err != nil {
		t.Fatal(err)
	}
	if info := r.info(BuiltinRoutineTests); !info.Paused || info.PausedReason != "You paused it." {
		t.Errorf("na Pause = %+v", info)
	}
}

func TestRoutineAddAndRemoveCustomRoutines(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	ctx := context.Background()

	id, err := r.service.Add(ctx, r.root, " Update deps ", "Update one dependency", ScheduleManual)
	if err != nil {
		t.Fatal(err)
	}
	if info := r.info(id); info.Builtin || info.Title != "Update deps" || !info.CanRun {
		t.Errorf("info = %+v", info)
	}

	if _, err := r.service.Add(ctx, r.root, "", "x", ScheduleManual); err == nil {
		t.Error("Add zonder titel gaf geen fout")
	}
	if _, err := r.service.Add(ctx, r.root, "x", "y", "weekly"); err == nil {
		t.Error("Add met een onbekend ritme gaf geen fout")
	}

	r.run(id)
	if err := r.service.Remove(ctx, r.root, id); err == nil {
		t.Error("een routine met een open branch is geschrapt")
	}
}

func TestRoutineRemoveDeletesWithoutOpenBranch(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	ctx := context.Background()
	id, err := r.service.Add(ctx, r.root, "Temp", "Do it", ScheduleManual)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.service.Remove(ctx, r.root, id); err != nil {
		t.Fatal(err)
	}
	if got := len(r.list().Routines); got != 5 {
		t.Errorf("routines = %d, wil 5", got)
	}
	assertCode(t, r.service.Remove(ctx, r.root, id), CodeNotFound)
}

func TestRoutineRemoveABuiltinAndRestoreIt(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	ctx := context.Background()

	if err := r.service.Remove(ctx, r.root, BuiltinRoutineRelease); err != nil {
		t.Fatal(err)
	}
	list := r.list()
	if len(list.Routines) != 4 || list.Routines[0].ID != BuiltinRoutineTests {
		t.Fatalf("na Remove: %+v", list.Routines)
	}
	if len(list.Removed) != 1 || list.Removed[0].ID != BuiltinRoutineRelease || list.Removed[0].Title != "Prepare a release" {
		t.Errorf("Removed = %+v", list.Removed)
	}
	// Ook na een tweede List en na het wijzigen van iets anders blijft hij weg: load zet hem niet terug.
	if err := r.service.Pause(ctx, r.root, BuiltinRoutineTests); err != nil {
		t.Fatal(err)
	}
	if got := len(r.list().Routines); got != 4 {
		t.Errorf("routines = %d, wil 4", got)
	}
	assertCode(t, r.service.Remove(ctx, r.root, BuiltinRoutineRelease), CodeNotFound)

	if err := r.service.Restore(ctx, r.root, BuiltinRoutineRelease); err != nil {
		t.Fatal(err)
	}
	list = r.list()
	if len(list.Routines) != 5 || len(list.Removed) != 0 || list.Routines[1].ID != BuiltinRoutineRelease || !list.Routines[1].CanRun {
		t.Errorf("na Restore: %+v", list)
	}
	assertCode(t, r.service.Restore(ctx, r.root, BuiltinRoutineRelease), CodeNotFound)
	assertCode(t, r.service.Restore(ctx, r.root, "r42"), CodeNotFound)
}

func TestRoutineRemoveABuiltinWithAnOpenBranchIsRefused(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	ctx := context.Background()

	r.run(BuiltinRoutineTests)
	assertCode(t, r.service.Remove(ctx, r.root, BuiltinRoutineTests), CodeInvalidArgument)

	list := r.list()
	if len(list.Routines) != 5 || len(list.Removed) != 0 {
		t.Errorf("na de geweigerde Remove: %+v", list)
	}
}

func TestDailyRoutineIsDueAfterADay(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	ctx := context.Background()
	if err := r.service.SetSchedule(ctx, r.root, BuiltinRoutineTests, ScheduleDaily); err != nil {
		t.Fatal(err)
	}
	if info := r.info(BuiltinRoutineTests); info.Schedule != ScheduleDaily || info.Due {
		t.Fatalf("meteen na het instellen: %+v", info)
	}

	r.clock = r.clock.Add(25 * time.Hour)
	if !r.info(BuiltinRoutineTests).Due {
		t.Fatal("na 25 uur niet aan de beurt")
	}

	started := r.run(BuiltinRoutineTests)
	r.statuses.set(started.Paths[0], AgentDone, "nothing")
	r.clock = r.clock.Add(25 * time.Hour)
	if info := r.info(BuiltinRoutineTests); !info.Due {
		t.Errorf("een dag na de run niet aan de beurt: %+v", info)
	}
}

func TestAfterMergeRoutineIsDueWhenMainMovesOn(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	ctx := context.Background()
	if err := r.service.SetSchedule(ctx, r.root, BuiltinRoutineTests, ScheduleAfterMerge); err != nil {
		t.Fatal(err)
	}
	if r.info(BuiltinRoutineTests).Due {
		t.Fatal("aan de beurt zonder merge")
	}

	r.commitIn(r.root, "merged.txt", "x")
	if !r.info(BuiltinRoutineTests).Due {
		t.Fatal("niet aan de beurt na een nieuwe commit op main")
	}

	r.run(BuiltinRoutineTests)
	if r.info(BuiltinRoutineTests).Due {
		t.Error("nog aan de beurt direct na de run")
	}
}

func TestDailyRoutineWithATimeIsDueAfterThatTime(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	ctx := context.Background()
	// De klok staat op 3:00 en loopt per aanroep een minuut op.
	if err := r.service.SetSchedule(ctx, r.root, BuiltinRoutineTests, "daily@06:30"); err != nil {
		t.Fatal(err)
	}
	if r.info(BuiltinRoutineTests).Due {
		t.Fatal("voor 6:30 aan de beurt")
	}

	r.clock = time.Date(2026, 11, 21, 6, 40, 0, 0, time.UTC)
	started := r.run(BuiltinRoutineTests)
	r.statuses.set(started.Paths[0], AgentDone, "nothing")
	if r.info(BuiltinRoutineTests).Due {
		t.Error("direct na de run van vandaag weer aan de beurt")
	}

	r.clock = time.Date(2026, 11, 22, 6, 0, 0, 0, time.UTC)
	if r.info(BuiltinRoutineTests).Due {
		t.Error("morgen voor 6:30 aan de beurt")
	}
	r.clock = time.Date(2026, 11, 22, 6, 35, 0, 0, time.UTC)
	if !r.info(BuiltinRoutineTests).Due {
		t.Error("morgen na 6:30 niet aan de beurt")
	}

	for _, bad := range []string{"daily@25:00", "daily@6:30", "daily@", "weekly"} {
		if err := r.service.SetSchedule(ctx, r.root, BuiltinRoutineTests, bad); err == nil {
			t.Errorf("ritme %q werd geaccepteerd", bad)
		}
	}
}

func TestPruneRoutineOnlyProposesAndNeverDeletes(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	info := r.info(BuiltinRoutinePrune)

	if info.Title != "Prune old releases" || !info.Builtin || !info.CanRun || info.Schedule != ScheduleManual {
		t.Errorf("routine = %+v", info)
	}
	for _, want := range []string{"prune.sh", "Never pass --delete", "make no commit"} {
		if !strings.Contains(info.Task, want) {
			t.Errorf("opdracht mist %q", want)
		}
	}
}

// De health-routine is de enige ingebouwde routine met een ritme van zichzelf: elke dag om 10:00, geteld vanaf het moment
// dat de repository hem voor het eerst ziet.
func TestHealthRoutineRunsEveryDayAtTen(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	ctx := context.Background()

	// De klok staat op 3:00: voor tienen is hij niet aan de beurt.
	info := r.info(BuiltinRoutineHealth)
	if info.Title != "Check and optimise the repository" || !info.Builtin || !info.CanRun || info.Schedule != "daily@10:00" || info.Due {
		t.Fatalf("routine = %+v", info)
	}

	r.clock = time.Date(2026, 11, 21, 10, 5, 0, 0, time.UTC)
	if !r.info(BuiltinRoutineHealth).Due {
		t.Fatal("na 10:00 niet aan de beurt")
	}
	started := r.run(BuiltinRoutineHealth)
	r.statuses.set(started.Paths[0], AgentDone, "nothing")
	if r.info(BuiltinRoutineHealth).Due {
		t.Error("direct na de run van vandaag weer aan de beurt")
	}
	r.clock = time.Date(2026, 11, 22, 10, 5, 0, 0, time.UTC)
	if !r.info(BuiltinRoutineHealth).Due {
		t.Error("de volgende dag na 10:00 niet aan de beurt")
	}

	// Het ritme is van de gebruiker: handmatig blijft handmatig, ook na een volgende List.
	if err := r.service.SetSchedule(ctx, r.root, BuiltinRoutineHealth, ScheduleManual); err != nil {
		t.Fatal(err)
	}
	if info := r.info(BuiltinRoutineHealth); info.Schedule != ScheduleManual || info.Due {
		t.Errorf("na handmatig: %+v", info)
	}
}

// Een repository die de routine pas na tienen voor het eerst ziet, start hem niet meteen: het ritme telt vanaf dat moment.
func TestHealthRoutineDoesNotStartWhenFirstSeenAfterTen(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	r.clock = time.Date(2026, 11, 21, 14, 0, 0, 0, time.UTC)

	if r.info(BuiltinRoutineHealth).Due {
		t.Fatal("aan de beurt op de dag dat hij voor het eerst gezien is, na 10:00")
	}
	r.clock = time.Date(2026, 11, 22, 10, 5, 0, 0, time.UTC)
	if !r.info(BuiltinRoutineHealth).Due {
		t.Error("de volgende dag na 10:00 niet aan de beurt")
	}
}

func TestHealthRoutineOptimisesWithoutThrowingAnythingAway(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	started := r.run(BuiltinRoutineHealth)

	wants := []string{"git count-objects -v", "git fsck", `Never run "git gc", "git prune"`, "never change the git configuration", "do not push or merge"}
	for _, task := range git.OptimiseTasks {
		wants = append(wants, "--task="+task)
	}
	for _, want := range wants {
		if !strings.Contains(started.Task, want) {
			t.Errorf("opdracht mist %q", want)
		}
	}
}

func TestPublishRoutineMayPushAndStartsOnlyOnRequest(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	info := r.info(BuiltinRoutinePublish)

	if info.Title != "Publish to GitHub and Codeberg" || !info.Builtin || !info.CanRun || info.Schedule != ScheduleManual || info.Due {
		t.Errorf("routine = %+v", info)
	}

	started := r.run(BuiltinRoutinePublish)
	for _, want := range []string{"sync-remotes.sh", "only the local branch main and tags", "Never force", "report it as blocked"} {
		if !strings.Contains(started.Task, want) {
			t.Errorf("opdracht mist %q", want)
		}
	}
	// Opdracht en regels noemen dezelfde ene branch.
	if strings.Contains(started.Task, "master") {
		t.Errorf("de opdracht laat een andere branch dan main toe: %q", started.Task)
	}
	if strings.Contains(started.Task, "do not push") {
		t.Errorf("de opdracht spreekt zichzelf tegen: %q", started.Task)
	}
}

func TestOnlyThePublishRoutineMayPush(t *testing.T) {
	t.Parallel()

	for _, routine := range builtinRoutines() {
		if routine.ID != BuiltinRoutinePublish && routineRules(routine) != proposeRules {
			t.Errorf("%s mag pushen", routine.ID)
		}
	}
	if own := (settings.Routine{ID: BuiltinRoutinePublish}); routineRules(own) != proposeRules {
		t.Error("een eigen routine mag pushen")
	}
}

// De opdracht noemt een script uit deze repository: verhuist het, dan moet de opdracht mee.
func TestPublishTaskNamesAScriptThatExists(t *testing.T) {
	t.Parallel()

	const script = "scripts/sync-remotes.sh"
	if !strings.Contains(builtinPublishTask, script) {
		t.Fatalf("de opdracht noemt %s niet", script)
	}
	if _, err := os.Stat(filepath.Join("..", "..", filepath.FromSlash(script))); err != nil {
		t.Error(err)
	}
}

// storeReleaseTask zet de bewaarde opdracht en BaseTask van de release-routine, zoals een oudere versie van de app
// ze achterliet.
func (r *routineEnv) storeReleaseTask(task, base string) {
	r.t.Helper()

	r.list() // de ingebouwde routines bewaren
	if err := r.service.update(context.Background(), r.root, func(set *settings.RoutineSet) error {
		i := slices.IndexFunc(set.Routines, func(routine settings.Routine) bool { return routine.ID == BuiltinRoutineRelease })
		set.Routines[i].Task, set.Routines[i].BaseTask = task, base

		return nil
	}); err != nil {
		r.t.Fatal(err)
	}
}

func TestBuiltinRoutineWithTheCurrentDefaultOffersNothing(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	for _, routine := range r.list().Routines {
		if routine.NewDefault != "" {
			t.Errorf("%s biedt %q aan", routine.ID, routine.NewDefault)
		}
	}
}

func TestBuiltinRoutineFromAnOlderAppOffersTheNewDefault(t *testing.T) {
	t.Parallel()

	// Van voor BaseTask: alleen de oude standaardtekst staat er.
	r := newRoutineEnv(t)
	r.storeReleaseTask("Prepare a release, the old way.", "")

	if got := r.info(BuiltinRoutineRelease).NewDefault; got != builtinReleaseTask {
		t.Fatalf("NewDefault = %q, wil de huidige standaardtekst", got)
	}
}

func TestOwnEditOfABuiltinRoutineOffersNothingUntilTheDefaultChanges(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	r := newRoutineEnv(t)
	if err := r.service.Edit(ctx, r.root, BuiltinRoutineRelease, "Prepare a release", "Prepare a release and add the signing step."); err != nil {
		t.Fatal(err)
	}
	if got := r.info(BuiltinRoutineRelease).NewDefault; got != "" {
		t.Fatalf("een eigen tekst op de huidige standaard bood %q aan", got)
	}

	// De app krijgt een nieuwe standaardtekst: de bewaarde BaseTask is dan de oude.
	r.storeReleaseTask("Prepare a release and add the signing step.", "the default of an older app")
	if got := r.info(BuiltinRoutineRelease).NewDefault; got != builtinReleaseTask {
		t.Fatalf("NewDefault = %q", got)
	}
}

func TestEditOfAnOlderBuiltinRoutineStillOffersTheNewDefault(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	r := newRoutineEnv(t)
	r.storeReleaseTask("Prepare a release, the old way.", "")

	// Alleen de titel aanpassen is de nieuwe standaardtekst nog niet gezien hebben.
	if err := r.service.Edit(ctx, r.root, BuiltinRoutineRelease, "Release", "Prepare a release, the old way. Also sign it."); err != nil {
		t.Fatal(err)
	}
	if got := r.info(BuiltinRoutineRelease).NewDefault; got != builtinReleaseTask {
		t.Fatalf("NewDefault = %q", got)
	}
}

func TestMarkDefaultSeenKeepsTheTaskAndStopsTheOffer(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	r := newRoutineEnv(t)
	r.storeReleaseTask("My own release steps.", "")

	if err := r.service.MarkDefaultSeen(ctx, r.root, BuiltinRoutineRelease); err != nil {
		t.Fatal(err)
	}
	release := r.info(BuiltinRoutineRelease)
	if release.NewDefault != "" || release.Task != "My own release steps." {
		t.Fatalf("na MarkDefaultSeen: %+v", release)
	}

	id, err := r.service.Add(ctx, r.root, "Own", "do the work now", ScheduleManual)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.service.MarkDefaultSeen(ctx, r.root, id); err == nil {
		t.Error("een eigen routine heeft geen standaardtekst")
	}
	assertCode(t, r.service.MarkDefaultSeen(ctx, r.root, "missing"), CodeNotFound)
}
