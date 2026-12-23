package services

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

// fakeRoundSettings onthoudt per repository of testen na elke beurt aan staat, en het eigen commando voor rondes.
type fakeRoundSettings struct {
	mu       sync.Mutex
	on       map[string]bool
	commands map[string]settings.RoundCommand
}

func (f *fakeRoundSettings) RoundCommand(repository string) (settings.RoundCommand, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.commands[pathKey(repository)], nil
}

func (f *fakeRoundSettings) SetRoundCommand(repository string, command settings.RoundCommand) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.commands == nil {
		f.commands = map[string]settings.RoundCommand{}
	}
	if command.Command == "" {
		delete(f.commands, pathKey(repository))
	} else {
		f.commands[pathKey(repository)] = command
	}

	return nil
}

func (f *fakeRoundSettings) RoundTests(repository string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.on[pathKey(repository)], nil
}

func (f *fakeRoundSettings) SetRoundTests(repository string, on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.on == nil {
		f.on = map[string]bool{}
	}
	f.on[pathKey(repository)] = on

	return nil
}

// turnEnv is een wachtrij met dossier en rondes, met een testrunner die exit geeft en de commando's onthoudt.
type turnEnv struct {
	*queueEnv
	rounds   *RoundService
	settings *fakeRoundSettings
	exit     atomic.Int32
	mu       sync.Mutex
	commands []string
	// output is wat de testrunner schrijft.
	output atomic.Value
}

func newTurnEnv(t *testing.T) *turnEnv {
	t.Helper()

	r := &turnEnv{settings: &fakeRoundSettings{}}
	r.output.Store("test output\n")
	run := func(_ context.Context, _, command string, out io.Writer) (int, error) {
		r.mu.Lock()
		r.commands = append(r.commands, command)
		r.mu.Unlock()
		_, _ = io.WriteString(out, r.output.Load().(string))

		return int(r.exit.Load()), nil
	}
	q, dossiers := newDossierEnv(t, run, nil)
	r.queueEnv = q
	r.rounds = NewRoundService(q.workspace, q.queue, dossiers, r.settings, q.notifier)
	r.rounds.poll = 10 * time.Millisecond

	return r
}

func (r *turnEnv) roundsOf(path string) []AgentRound {
	r.t.Helper()

	rounds, err := r.rounds.Rounds(context.Background(), r.root, path)
	if err != nil {
		r.t.Fatal(err)
	}

	return rounds
}

func TestRoundRunsTheTouchedTestsAfterATurn(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	ctx := context.Background()
	commitFiles(t, r.root, map[string]string{"go.mod": "module x\n", "pkg/a.go": "package pkg\n", "pkg/a_test.go": "package pkg\n"})
	one := r.create("one")

	if _, err := r.workspace.takePromptSnapshot(ctx, one, "Maak pkg beter"); err != nil {
		t.Fatal(err)
	}
	// De agent committe één ding en liet een ander ongecommit staan; beide horen bij de ronde.
	r.commitIn(one, "notes.txt", "notities\n")
	r.writeIn(one, filepath.Join("pkg", "a.go"), "package pkg\n// beter\n")

	r.rounds.start(one, true)

	rounds := r.roundsOf(one)
	if len(rounds) != 1 {
		t.Fatalf("%d rondes, want 1: %+v", len(rounds), rounds)
	}
	round := rounds[0]
	if round.State != RoundPassed || !round.Related || round.Command != "go test ./pkg" {
		t.Errorf("ronde = %+v, want passed with the touched Go tests", round)
	}
	if round.Prompt != "Maak pkg beter" || round.Point == "" || round.Snapshot == "" || !round.Changed {
		t.Errorf("ronde = %+v, want the prompt, its point, the tested snapshot and a change", round)
	}
	if len(round.Commits) != 1 || round.Commits[0].Subject != "commit notes.txt" {
		t.Errorf("commits = %+v, want the one commit of the turn", round.Commits)
	}
	if !strings.Contains(round.Output, "test output") {
		t.Errorf("output = %q", round.Output)
	}
	if r.notifier.count() == 0 {
		t.Error("a round must be announced")
	}

	// Een rode ronde komt bovenaan.
	r.exit.Store(1)
	r.rounds.start(one, true)
	rounds = r.roundsOf(one)
	if len(rounds) != 2 || rounds[0].State != RoundFailed || rounds[0].ExitCode != 1 || rounds[1].State != RoundPassed {
		t.Fatalf("rondes = %+v, want failed then passed", rounds)
	}
}

func TestRoundWithoutAPromptOnlyCountsUncommittedWork(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	commitFiles(t, r.root, map[string]string{"go.mod": "module x\n", "pkg/a.go": "package pkg\n"})
	one := r.create("one")

	// Test now zonder dat de app een opdracht zag: niets veranderd is ook niets veranderd.
	r.rounds.start(one, true)
	rounds := r.roundsOf(one)
	if len(rounds) != 1 || rounds[0].Point != "" || rounds[0].Changed {
		t.Fatalf("rondes = %+v, want one round without a point and without a change", rounds)
	}

	r.writeIn(one, filepath.Join("pkg", "a.go"), "package pkg\n// beter\n")
	r.rounds.start(one, true)
	rounds = r.roundsOf(one)
	if len(rounds) != 2 || !rounds[0].Changed {
		t.Fatalf("rondes = %+v, want the uncommitted change in the newest round", rounds)
	}
}

func TestRoundFallsBackToTheQueueTestCommand(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	one := r.create("one")
	r.writeIn(one, "readme.txt", "geen code\n")

	// Zonder geraakte tests en zonder testcommando valt er niets te draaien.
	r.rounds.start(one, true)
	if got := r.roundsOf(one); len(got) != 1 || got[0].State != RoundNoTests || got[0].Problem == "" {
		t.Fatalf("rondes = %+v, want one without tests", got)
	}

	if err := r.tests.SetTestCommand(r.root, "make check"); err != nil {
		t.Fatal(err)
	}
	r.rounds.start(one, true)
	got := r.roundsOf(one)
	if len(got) != 2 || got[0].State != RoundPassed || got[0].Related || got[0].Command != "make check" {
		t.Fatalf("rondes = %+v, want the queue command", got)
	}
}

func TestRoundKeepsTheInstalledPackagesOfTheWorktree(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	one := r.create("one")
	if err := r.tests.SetTestCommand(r.root, "npm ci && npm test"); err != nil {
		t.Fatal(err)
	}

	r.rounds.start(one, true)
	if got := r.roundsOf(one); len(got) != 1 || got[0].Command != "npm ci && npm test" {
		t.Fatalf("rondes = %+v, want an install in a worktree without packages", got)
	}

	if err := os.Mkdir(filepath.Join(one, "node_modules"), 0o700); err != nil {
		t.Fatal(err)
	}
	r.rounds.start(one, true)
	if got := r.roundsOf(one); len(got) != 2 || got[0].Command != "npm test" {
		t.Fatalf("rondes = %+v, want the tests without npm ci", got)
	}
}

func TestRoundOnlyAfterATurnWhenTheRepositoryAsksForIt(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	ctx := context.Background()
	one := r.create("one")
	if err := r.tests.SetTestCommand(r.root, "make check"); err != nil {
		t.Fatal(err)
	}

	r.rounds.turnEnded(one)
	if got := r.roundsOf(one); len(got) != 0 {
		t.Fatalf("rondes = %+v, want none while it is off", got)
	}

	if err := r.rounds.SetRoundTests(ctx, r.root, true); err != nil {
		t.Fatal(err)
	}
	if on, err := r.rounds.RoundTestsOn(ctx, r.root); err != nil || !on {
		t.Fatalf("RoundTestsOn = %v, %v", on, err)
	}
	r.rounds.turnEnded(one)
	if got := r.roundsOf(one); len(got) != 1 || got[0].State != RoundPassed {
		t.Fatalf("rondes = %+v, want one green round", got)
	}
}

func TestRoundWaitsWhileTheMergeQueueTests(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	ctx := context.Background()
	one := r.create("one")
	if err := r.tests.SetTestCommand(r.root, "make check"); err != nil {
		t.Fatal(err)
	}
	rq, _, err := r.queue.queueOf(ctx, r.root)
	if err != nil {
		t.Fatal(err)
	}
	r.queue.mu.Lock()
	rq.running = 1
	r.queue.mu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		r.rounds.start(one, true)
	}()

	deadline := time.Now().Add(10 * time.Second)
	for {
		if got := r.roundsOf(one); len(got) == 1 && got[0].Waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the round must wait for the merge queue")
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.mu.Lock()
	ran := len(r.commands)
	r.mu.Unlock()
	if ran != 0 {
		t.Fatal("no tests may run alongside the merge queue")
	}

	r.queue.mu.Lock()
	rq.running = 0
	r.queue.mu.Unlock()
	<-done
	if got := r.roundsOf(one); got[0].State != RoundPassed || got[0].Waiting {
		t.Fatalf("ronde = %+v, want passed after the queue", got[0])
	}
}

func TestRoundStopsWhenTheAgentGetsANewPrompt(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	ctx := context.Background()
	one := r.create("one")
	if err := r.tests.SetTestCommand(r.root, "make check"); err != nil {
		t.Fatal(err)
	}
	rq, _, err := r.queue.queueOf(ctx, r.root)
	if err != nil {
		t.Fatal(err)
	}
	r.queue.mu.Lock()
	rq.running = 1
	r.queue.mu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		r.rounds.start(one, true)
	}()
	for len(r.roundsOf(one)) == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	r.rounds.stop(one)
	<-done

	if got := r.roundsOf(one); got[0].State != RoundStopped {
		t.Fatalf("ronde = %+v, want stopped", got[0])
	}
}

func TestRoundShotIsOnlyForARound(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	one := r.create("one")
	var appErr *Error
	if _, err := r.rounds.RoundShot(context.Background(), r.root, one, "../../config"); !errors.As(err, &appErr) || appErr.Code != CodeInvalidArgument {
		t.Fatalf("RoundShot with a path = %v, want invalid_argument", err)
	}
	if _, err := r.rounds.RoundShot(context.Background(), r.root, one, roundID(time.Now())); !errors.As(err, &appErr) || appErr.Code != CodeNotFound {
		t.Fatalf("RoundShot without a shot = %v, want not_found", err)
	}
}

func TestBackToGreenResetsUnpushedCommitsAndPutsTheFilesBack(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	ctx := context.Background()
	snapshots := NewSnapshotService(e.workspace, nil)

	// Groen: ongecommit werk na een beurt.
	e.write("a.txt", "een, groen\n")
	state, err := e.workspace.snapshotState(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	green, err := e.workspace.saveSnapshotNote(ctx, e.root, state, SnapshotRound, "")
	if err != nil || green == "" {
		t.Fatalf("green snapshot = %q, %v", green, err)
	}

	// Daarna commit de agent iets dat rood is, en laat nog meer staan.
	e.commit("b.txt", "rood\n")
	e.write("a.txt", "een, rood\n")

	// Gewoon terugspoelen weigert: de branch is verschoven.
	var appErr *Error
	if _, err := snapshots.Rewind(ctx, e.root, e.root, green); !errors.As(err, &appErr) || appErr.Code != CodeRewindHeadMoved {
		t.Fatalf("Rewind = %v, want rewind_head_moved", err)
	}

	if _, err := snapshots.BackToGreen(ctx, e.root, e.root, green); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", "een, groen\n")
	if _, err := os.Stat(filepath.Join(e.dir, "b.txt")); !os.IsNotExist(err) {
		t.Errorf("b.txt came after the green round and must be gone: %v", err)
	}
	head, err := e.workspace.git.Head(ctx, e.root)
	if err != nil || head.Commit != state.head.Commit {
		t.Fatalf("HEAD = %+v, %v, want the commit of the green round", head, err)
	}

	// Ongedaan maken kent zowel het terugzetten van de bestanden als dat van de branch.
	items, err := e.undo.List(ctx, e.root)
	if err != nil || len(items) < 2 || items[0].Kind != UndoRestoreSnapshot || items[1].Kind != UndoReset {
		t.Fatalf("undo = %+v, %v", items, err)
	}
}

func TestBackToGreenNeverRewritesPushedWork(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	ctx := context.Background()
	snapshots := NewSnapshotService(e.workspace, nil)

	state, err := e.workspace.snapshotState(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	green, err := e.workspace.saveSnapshotNote(ctx, e.root, state, SnapshotRound, "")
	if err != nil {
		t.Fatal(err)
	}
	e.commit("b.txt", "gepusht\n")
	// Alsof die commit gepusht is.
	e.git("update-ref", "refs/remotes/origin/main", "HEAD")

	var appErr *Error
	if _, err := snapshots.BackToGreen(ctx, e.root, e.root, green); !errors.As(err, &appErr) || appErr.Code != CodeGreenPublished {
		t.Fatalf("BackToGreen = %v, want green_published", err)
	}
	e.assertContent("b.txt", "gepusht\n")
}

func TestSendRoundFailureGivesTheAgentTheOutputAndTheLastGreenPrompt(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	ctx := context.Background()
	one := r.create("one")
	if err := r.tests.SetTestCommand(r.root, "make check"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.workspace.takePromptSnapshot(ctx, one, "Bouw de winkelwagen"); err != nil {
		t.Fatal(err)
	}
	r.rounds.start(one, true)
	r.exit.Store(2)
	r.rounds.start(one, true)

	rounds := r.roundsOf(one)
	var appErr *Error
	if _, err := r.rounds.SendRoundFailure(ctx, r.root, one, rounds[1].ID); !errors.As(err, &appErr) || appErr.Code != CodeInvalidArgument {
		t.Fatalf("a green round cannot be sent: %v", err)
	}
	delivery, err := r.rounds.SendRoundFailure(ctx, r.root, one, rounds[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"make check", "Exit code: 2", "test output", `"Bouw de winkelwagen"`, "do not skip"} {
		if !strings.Contains(delivery.Prompt, want) {
			t.Errorf("prompt misses %q:\n%s", want, delivery.Prompt)
		}
	}
	if delivery.Sent {
		t.Error("without a terminal nothing can be sent")
	}
}

func TestCompareRoundsFindsWhatIsNew(t *testing.T) {
	t.Parallel()

	round := func(id string, state RoundState, failed ...string) AgentRound {
		return AgentRound{ID: id, State: state, Failed: failed, Command: "make check"}
	}
	list := func(rounds ...AgentRound) []AgentRound {
		slices.Reverse(rounds)
		compareRounds(rounds)
		slices.Reverse(rounds)

		return rounds
	}

	got := list(
		round("1", RoundPassed), round("2", RoundFailed, "a", "b"), round("3", RoundStopped),
		round("4", RoundFailed, "b", "c"), round("5", RoundPassed),
	)
	for i, want := range []struct{ against, added, fixed string }{{"", "", ""}, {"1", "a,b", ""}, {"", "", ""}, {"2", "c", ""}, {"4", "", "b,c"}} {
		if r := got[i]; r.Against != want.against || strings.Join(r.NewFailed, ",") != want.added || strings.Join(r.Fixed, ",") != want.fixed {
			t.Errorf("ronde %s = tegen %q, nieuw %q, hersteld %q, want %+v", r.ID, r.Against, r.NewFailed, r.Fixed, want)
		}
	}

	// Zonder de namen van de vorige rode ronde is niet te zeggen wat nieuw is.
	for name, before := range map[string]AgentRound{
		"geen namen": round("1", RoundFailed), "te veel namen": {ID: "1", State: RoundFailed, Failed: []string{"a"}, FailedCut: true},
		"tijdslimiet": {ID: "1", State: RoundFailed, Failed: []string{"a"}, TimedOut: true},
	} {
		if r := list(before, round("2", RoundFailed, "b"))[1]; r.Against != "" || len(r.NewFailed) != 0 {
			t.Errorf("%s: tegen %q, nieuw %q", name, r.Against, r.NewFailed)
		}
	}

	// Een ander commando: de test draaide misschien niet meer mee.
	other := round("2", RoundPassed)
	other.Command = "go test ./x"
	if r := list(round("1", RoundFailed, "a"), other)[1]; len(r.Fixed) != 0 {
		t.Errorf("hersteld = %q, want niets bij een ander commando", r.Fixed)
	}
}

func TestRoundNamesItsFailingTestsAndCanBeCompared(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	ctx := context.Background()
	one := r.create("one")
	if err := r.tests.SetTestCommand(r.root, "make check"); err != nil {
		t.Fatal(err)
	}
	r.rounds.start(one, true)

	if _, err := r.workspace.takePromptSnapshot(ctx, one, "Kortingen"); err != nil {
		t.Fatal(err)
	}
	r.commitIn(one, "discount.txt", "10%\n")
	r.writeIn(one, "nieuw.txt", "nog niet toegevoegd\n")
	r.exit.Store(1)
	// De naam staat ver voor het eind van de uitvoer dat bewaard blijft.
	r.output.Store("--- FAIL: TestDiscount (0.00s)\nFAIL\tshop\t0.1s\n" + strings.Repeat("ruis\n", 2*maxRoundOutput))
	r.rounds.start(one, true)

	round := r.roundsOf(one)[0]
	if strings.Join(round.NewFailed, ",") != "shop TestDiscount" || strings.Contains(round.Output, "TestDiscount") {
		t.Fatalf("nieuw falend = %q", round.NewFailed)
	}
	delivery, err := r.rounds.SendRoundFailure(ctx, r.root, one, round.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(delivery.Prompt, "shop TestDiscount  (new: did not fail in the round before)") {
		t.Errorf("prompt noemt de nieuwe test niet:\n%s", delivery.Prompt)
	}

	// "Show diff": wat de ronde veranderde, gecommit of niet.
	diff, err := NewHistoryService(r.workspace).Compare(ctx, r.root, round.Point, round.Snapshot, CompareDirect)
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, file := range diff.Files {
		files = append(files, file.Path)
	}
	if slices.Sort(files); strings.Join(files, ",") != "discount.txt,nieuw.txt" {
		t.Errorf("bestanden van de ronde = %q", files)
	}
}

func TestRoundSaysWhenTheTestsCouldNotStart(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	r.rounds.cmd = true
	one := r.create("one")
	r.writeIn(one, "readme.txt", "geen code\n")

	// Een Linux-commando in cmd.exe: niet eens proberen.
	if err := r.tests.SetTestCommand(r.root, "SLOTS=2 bash test.sh"); err != nil {
		t.Fatal(err)
	}
	r.rounds.start(one, true)
	got := r.roundsOf(one)
	if len(got) != 1 || got[0].State != RoundNotStarted || !strings.Contains(got[0].Problem, "cmd.exe") || len(r.commands) != 0 {
		t.Fatalf("rondes = %+v, commando's %q, want not started and nothing run", got, r.commands)
	}
	if _, err := r.rounds.SendRoundFailure(context.Background(), r.root, one, got[0].ID); !isCode(err, CodeInvalidArgument) {
		t.Errorf("SendRoundFailure = %v, want invalid argument: the agent cannot fix this", err)
	}

	// Een programma dat er niet is.
	if err := r.tests.SetTestCommand(r.root, "bestaat-niet"); err != nil {
		t.Fatal(err)
	}
	r.exit.Store(exitNotFoundCmd)
	r.rounds.start(one, true)
	if got = r.roundsOf(one); got[0].State != RoundNotStarted || got[0].Problem == "" {
		t.Errorf("ronde = %+v, want not started", got[0])
	}
}

func TestMarkNotStarted(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		cmd   bool
		round AgentRound
		want  RoundState
	}{
		"oude ronde met een Linux-commando": {true, AgentRound{State: RoundFailed, ExitCode: 1, Command: "A=1 B=2 bash test.sh"}, RoundNotStarted},
		"hetzelfde commando in sh":          {false, AgentRound{State: RoundFailed, ExitCode: 1, Command: "A=1 B=2 bash test.sh"}, RoundFailed},
		"= in een argument":                 {true, AgentRound{State: RoundFailed, ExitCode: 1, Command: "go test -count=1 ./..."}, RoundFailed},
		"niet gevonden":                     {false, AgentRound{State: RoundFailed, ExitCode: exitNotFound, Command: "x"}, RoundNotStarted},
		"wel falende tests":                 {false, AgentRound{State: RoundFailed, ExitCode: exitNotFound, Command: "x", Failed: []string{"TestA"}}, RoundFailed},
		"groen":                             {true, AgentRound{State: RoundPassed, Command: "A=1 x"}, RoundPassed},
	} {
		s := &RoundService{cmd: test.cmd}
		s.markNotStarted(&test.round)
		if test.round.State != test.want {
			t.Errorf("%s: %s, want %s", name, test.round.State, test.want)
		}
	}
}
