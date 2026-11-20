package services

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/git"
)

type bisectEnv struct {
	*queueEnv
	bisect *BisectService
	// hashes zijn de commits van bisectEnv, de oudste eerst; hashes[0] is a.txt van openRepo.
	hashes []string
}

// newBisectEnv maakt een rij commits op main: 1 tot en met n na de eerste commit van openRepo.
// Vanaf commit bug staat bug.txt in de werkmap, en commits in skip hebben skip.txt: die zijn niet
// te testen. run is het testcommando zoals de wachtrij het draait; nil is de echte shell.
//
// De commits komen er in één keer in met git fast-import: commit voor commit kost op Windows
// tientallen processen, en daarmee seconden per test.
func newBisectEnv(t *testing.T, n, bug int, skip []int, run CommandRunner) *bisectEnv {
	t.Helper()

	e := &bisectEnv{queueEnv: newQueueEnv(t, run)}
	e.bisect = NewBisectService(e.workspace, e.queue, e.notifier)
	first := strings.TrimSpace(e.out("rev-parse", "HEAD"))

	var stream strings.Builder
	data := func(text string) { fmt.Fprintf(&stream, "data %d\n%s\n", len(text), text) }
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&stream, "commit refs/heads/main\ncommitter Test <test@example.invalid> %d +0000\n", 1_700_000_000+i*60)
		data(fmt.Sprintf("commit %d", i))
		if i == 1 {
			fmt.Fprintf(&stream, "from %s\n", first)
		}
		stream.WriteString("M 100644 inline n.txt\n")
		data(fmt.Sprintf("%d\n", i))
		if i == bug {
			stream.WriteString("M 100644 inline bug.txt\n")
			data("bug\n")
		}
		if slices.Contains(skip, i) {
			stream.WriteString("M 100644 inline skip.txt\n")
			data("skip\n")
		} else if slices.Contains(skip, i-1) {
			stream.WriteString("D skip.txt\n")
		}
	}
	if _, err := git.NewRunner().RunInput(context.Background(), e.root, []byte(stream.String()), "fast-import", "--quiet"); err != nil {
		t.Fatal(err)
	}
	// fast-import zet alleen de branch; de werkmap en de index gaan mee met reset.
	e.git("reset", "--quiet", "--hard", "main")
	e.hashes = strings.Fields(e.out("rev-list", "--reverse", "main"))

	return e
}

// state is de stand van de bisect; de test faalt als die niet te lezen is.
func (e *bisectEnv) state() BisectState {
	e.t.Helper()

	state, err := e.bisect.State(context.Background(), e.root)
	if err != nil {
		e.t.Fatal(err)
	}

	return state
}

// waitForRun wacht tot de automatische bisect aan want voldoet.
func (e *bisectEnv) waitForRun(what string, want func(BisectRun) bool) BisectState {
	e.t.Helper()

	deadline := time.Now().Add(60 * time.Second)
	for {
		seen := e.notifier.count()
		state := e.state()
		if state.Run != nil && want(*state.Run) {
			return state
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("de automatische bisect werd niet %s: %+v", what, state.Run)
		}
		e.notifier.waitForMore(seen, time.Second)
	}
}

func finished(run BisectRun) bool { return !run.Running }

// index is de plaats van hash in de rij, of -1.
func (e *bisectEnv) index(hash string) int {
	return slices.Index(e.hashes, hash)
}

func (e *bisectEnv) branch() string {
	e.t.Helper()

	return strings.TrimSpace(e.out("rev-parse", "--abbrev-ref", "HEAD"))
}

func TestBisectByHandWithSkip(t *testing.T) {
	t.Parallel()

	e := newBisectEnv(t, 12, 9, nil, nil)
	ctx := context.Background()
	e.git("tag", "v1", e.hashes[2])

	if err := e.bisect.Start(ctx, e.root, "main", "v1"); err != nil {
		t.Fatal(err)
	}
	status, err := e.changes.Status(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if op := status.Operation; op.Kind != OperationBisect || op.Branch != "main" || op.Commit == "" || op.Subject == "" {
		t.Errorf("operation = %+v", op)
	}

	skipped := false
	for steps := 0; ; steps++ {
		state := e.state()
		if state.Phase == BisectFound {
			if state.FirstBad.Hash != e.hashes[9] || state.FirstBad.Subject != "commit 9" {
				t.Errorf("first bad = %+v, want commit 9", state.FirstBad)
			}
			if !skipped || len(state.Skipped) != 1 || state.Bad != e.hashes[9] {
				t.Errorf("marks: %+v", state)
			}

			break
		}
		if state.Phase != BisectTesting || state.StepsLeft < 1 || state.Start != "main" || steps > 8 {
			t.Fatalf("step %d: %+v", steps, state)
		}

		verdict := BisectGood
		switch {
		case !skipped:
			verdict, skipped = BisectSkip, true
		case e.index(state.Current.Hash) >= 9:
			verdict = BisectBad
		}
		if err := e.bisect.Mark(ctx, e.root, verdict, state.Current.Hash); err != nil {
			t.Fatalf("Mark %s %s: %v", verdict, state.Current.Hash, err)
		}
	}

	if err := e.bisect.Stop(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	if state := e.state(); state.Phase != BisectNone {
		t.Errorf("after Stop: %+v", state)
	}
	if branch := e.branch(); branch != "main" {
		t.Errorf("after Stop on %s, want main", branch)
	}
}

func TestBisectStartsWithOneSide(t *testing.T) {
	t.Parallel()

	e := newBisectEnv(t, 6, 4, nil, nil)
	ctx := context.Background()

	// Alleen fout: de app wacht op een goede commit, en HEAD blijft op main.
	if err := e.bisect.Start(ctx, e.root, e.hashes[6], ""); err != nil {
		t.Fatal(err)
	}
	if state := e.state(); state.Phase != BisectNeedsGood || state.Bad != e.hashes[6] || e.branch() != "main" {
		t.Errorf("only bad: %+v on %s", state, e.branch())
	}
	if err := e.bisect.Mark(ctx, e.root, BisectGood, e.hashes[1][:10]); err != nil {
		t.Fatal(err)
	}
	if state := e.state(); state.Phase != BisectTesting || !slices.Equal(state.Good, []string{e.hashes[1]}) {
		t.Errorf("after good: %+v", state)
	}
	if err := e.bisect.Stop(ctx, e.root); err != nil {
		t.Fatal(err)
	}

	// Alleen goed: andersom.
	if err := e.bisect.Start(ctx, e.root, "", e.hashes[1]); err != nil {
		t.Fatal(err)
	}
	if state := e.state(); state.Phase != BisectNeedsBad || len(state.Good) != 1 {
		t.Errorf("only good: %+v", state)
	}
	if err := e.bisect.Mark(ctx, e.root, BisectBad, e.hashes[6]); err != nil {
		t.Fatal(err)
	}
	if state := e.state(); state.Phase != BisectTesting {
		t.Errorf("after bad: %+v", state)
	}
}

func TestBisectRefuses(t *testing.T) {
	t.Parallel()

	e := newBisectEnv(t, 4, 3, nil, nil)
	ctx := context.Background()

	for _, rev := range []string{"--output=x", "HEAD~1", "main..v1", "v9"} {
		assertCode(t, e.bisect.Start(ctx, e.root, rev, ""), CodeUnknownRevision)
	}
	assertCode(t, e.bisect.Start(ctx, e.root, "", ""), CodeInvalidArgument)
	assertCode(t, e.bisect.Mark(ctx, e.root, BisectGood, e.hashes[1]), CodeNoOperation)
	assertCode(t, e.bisect.Stop(ctx, e.root), CodeNoOperation)

	// Een gewijzigd gevolgd bestand zou meeverhuizen naar elke commit die getest wordt.
	e.write("n.txt", "changed\n")
	assertCode(t, e.bisect.Start(ctx, e.root, "main", e.hashes[1]), CodeLocalChanges)
	if state := e.state(); state.Phase != BisectNone {
		t.Errorf("started anyway: %+v", state)
	}
	e.git("checkout", "--", "n.txt")

	// Een niet-gevolgd bestand is geen bezwaar; git beschermt het zelf.
	e.write("new.txt", "new\n")
	if err := e.bisect.Start(ctx, e.root, "main", e.hashes[1]); err != nil {
		t.Fatal(err)
	}
	assertCode(t, e.bisect.Start(ctx, e.root, "main", e.hashes[1]), CodeOperationInProgress)
	assertCode(t, e.bisect.Mark(ctx, e.root, "maybe", e.hashes[2]), CodeInvalidArgument)
	assertCode(t, e.bisect.Mark(ctx, e.root, BisectGood, "-n"), CodeInvalidArgument)
	assertCode(t, e.bisect.Run(ctx, e.root), CodeInvalidArgument)
	// Tijdens een bisect start de app geen merge of rebase.
	assertCode(t, e.operations.Merge(ctx, e.root, "main", false), CodeOperationInProgress)
}

// bisectTestCommand faalt met 125 als skip.txt er is, met 1 als bug.txt er is, en slaagt anders.
func bisectTestCommand() string {
	if runtime.GOOS == "windows" {
		return "if exist skip.txt (exit 125) else if exist bug.txt (exit 1) else (echo fine)"
	}

	return "if [ -e skip.txt ]; then exit 125; elif [ -e bug.txt ]; then exit 1; else echo fine; fi"
}

func TestBisectRunsTheTestCommand(t *testing.T) {
	t.Parallel()

	e := newBisectEnv(t, 16, 11, []int{7, 9, 13}, nil)
	ctx := context.Background()

	if err := e.queue.SetTestCommand(ctx, e.root, bisectTestCommand()); err != nil {
		t.Fatal(err)
	}
	if err := e.bisect.Start(ctx, e.root, "main", e.hashes[1]); err != nil {
		t.Fatal(err)
	}
	if state := e.state(); state.TestCommand != bisectTestCommand() {
		t.Errorf("test command = %q", state.TestCommand)
	}
	if err := e.bisect.Run(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	assertCode(t, e.bisect.Run(ctx, e.root), CodeBusy)

	state := e.waitForRun("klaar", finished)
	if state.Phase != BisectFound || state.FirstBad.Hash != e.hashes[11] {
		t.Fatalf("phase %s, first bad %s (want %s); run %+v", state.Phase, state.FirstBad.Hash, e.hashes[11], state.Run)
	}
	run := state.Run
	if run.Problem != "" || run.Cancelled || len(run.Steps) == 0 {
		t.Errorf("run = %+v", run)
	}
	for _, step := range run.Steps {
		i := e.index(step.Commit)
		want := BisectGood
		switch {
		case slices.Contains([]int{7, 9, 13}, i):
			want = BisectSkip
		case i >= 11:
			want = BisectBad
		}
		if step.Verdict != want || step.Subject != fmt.Sprintf("commit %d", i) {
			t.Errorf("step %d (exit %d): %s, want %s", i, step.ExitCode, step.Verdict, want)
		}
		if want == BisectGood && !strings.Contains(step.Output, "fine") {
			t.Errorf("output of step %d = %q", i, step.Output)
		}
	}

	if err := e.bisect.Stop(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	if e.branch() != "main" || e.state().Run != nil {
		t.Errorf("after Stop: on %s, run %+v", e.branch(), e.state().Run)
	}
}

func TestBisectRunStopsAtExitCodesFrom128(t *testing.T) {
	t.Parallel()

	// Zoals cmd.exe met 9009 zegt dat het commando niet bestaat.
	notFound := func(context.Context, string, string, io.Writer) (int, error) { return 9009, nil }
	e := newBisectEnv(t, 6, 4, nil, notFound)
	ctx := context.Background()

	if err := e.queue.SetTestCommand(ctx, e.root, "does-not-exist"); err != nil {
		t.Fatal(err)
	}
	if err := e.bisect.Start(ctx, e.root, "main", e.hashes[0]); err != nil {
		t.Fatal(err)
	}
	before := e.state().Current.Hash
	if err := e.bisect.Run(ctx, e.root); err != nil {
		t.Fatal(err)
	}

	state := e.waitForRun("gestopt", finished)
	if !strings.Contains(state.Run.Problem, "9009") || len(state.Run.Steps) != 1 || state.Run.Steps[0].Verdict != "" {
		t.Errorf("run = %+v", state.Run)
	}
	// Niets gemarkeerd: de bisect staat nog bij dezelfde commit.
	if state.Phase != BisectTesting || state.Current.Hash != before || len(state.Good) != 1 {
		t.Errorf("state = %+v", state)
	}
}

func TestBisectCancelAndStopDuringARun(t *testing.T) {
	t.Parallel()

	started := make(chan struct{}, 2)
	blocking := func(ctx context.Context, _, _ string, out io.Writer) (int, error) {
		fmt.Fprintln(out, "testing")
		started <- struct{}{}
		<-ctx.Done()

		return -1, ctx.Err()
	}
	e := newBisectEnv(t, 8, 5, nil, blocking)
	ctx := context.Background()

	if err := e.queue.SetTestCommand(ctx, e.root, "wait"); err != nil {
		t.Fatal(err)
	}
	if err := e.bisect.Start(ctx, e.root, "main", e.hashes[0]); err != nil {
		t.Fatal(err)
	}

	// Afbreken: de lus stopt, de bisect loopt door.
	if err := e.bisect.Run(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	<-started
	e.waitForRun("bezig met uitvoer", func(run BisectRun) bool {
		return run.Running && len(run.Steps) == 1 && strings.Contains(run.Steps[0].Output, "testing")
	})
	if err := e.bisect.CancelRun(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	state := e.state()
	if state.Run.Running || !state.Run.Cancelled || state.Run.Problem != "" || state.Phase != BisectTesting {
		t.Errorf("after cancel: %+v, run %+v", state, state.Run)
	}

	// Stop tijdens een run: eerst de lus, dan terug naar main.
	if err := e.bisect.Run(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := e.bisect.Stop(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	if state := e.state(); state.Phase != BisectNone || state.Run != nil || e.branch() != "main" {
		t.Errorf("after Stop: %+v on %s", state, e.branch())
	}
}

func TestBisectStartedInTheTerminal(t *testing.T) {
	t.Parallel()

	e := newBisectEnv(t, 6, 4, nil, nil)
	ctx := context.Background()

	e.git("bisect", "start")
	e.git("bisect", "bad")
	e.git("bisect", "good", e.hashes[1])

	status, err := e.changes.Status(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(e.out("rev-parse", "HEAD"))
	if op := status.Operation; op.Kind != OperationBisect || op.Branch != "main" || op.Commit != head {
		t.Errorf("operation = %+v, want bisect at %s", op, head)
	}
	state := e.state()
	if state.Phase != BisectTesting || state.Current.Hash != head || state.Bad != e.hashes[6] || state.TermBad != "bad" {
		t.Errorf("state = %+v", state)
	}
}

func TestBisectStopStaysWhenTheBranchIsGone(t *testing.T) {
	t.Parallel()

	e := newBisectEnv(t, 6, 4, nil, nil)
	ctx := context.Background()

	// Eerst gewoon: terug naar de branch, ook met een naam buiten ASCII.
	e.git("switch", "--quiet", "-c", "werk-café")
	if err := e.bisect.Start(ctx, e.root, "werk-café", e.hashes[1]); err != nil {
		t.Fatal(err)
	}
	if err := e.bisect.Stop(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	if branch := e.branch(); branch != "werk-café" {
		t.Fatalf("after Stop on %s, want werk-café", branch)
	}

	// Dan zonder die branch: HEAD blijft staan.
	if err := e.bisect.Start(ctx, e.root, "werk-café", e.hashes[1]); err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(e.out("rev-parse", "HEAD"))
	// git branch -D weigert een branch waarop een bisect begon; update-ref niet.
	e.git("update-ref", "-d", "refs/heads/werk-café")

	if err := e.bisect.Stop(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	if state := e.state(); state.Phase != BisectNone {
		t.Errorf("still bisecting: %+v", state)
	}
	if now := strings.TrimSpace(e.out("rev-parse", "HEAD")); now != head {
		t.Errorf("HEAD moved from %s to %s", head, now)
	}
}

func TestBisectStopKeepsBlockingChanges(t *testing.T) {
	t.Parallel()

	e := newBisectEnv(t, 6, 4, nil, nil)
	ctx := context.Background()

	if err := e.bisect.Start(ctx, e.root, "main", e.hashes[1]); err != nil {
		t.Fatal(err)
	}
	// n.txt verschilt tussen de commit die getest wordt en main: terug zou de wijziging overschrijven.
	if err := os.WriteFile(filepath.Join(e.root, "n.txt"), []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	assertCode(t, e.bisect.Stop(ctx, e.root), CodeLocalChanges)
	if state := e.state(); state.Phase != BisectTesting {
		t.Errorf("after refused Stop: %+v", state)
	}
	e.assertContent("n.txt", "mine\n")
}

func TestBisectKeepsItsLogAfterStopAndReplaysIt(t *testing.T) {
	t.Parallel()

	e := newBisectEnv(t, 12, 9, nil, nil)
	ctx := context.Background()
	e.git("tag", "v1", e.hashes[2])

	// Zonder bisect en zonder bewaard logboek is er niets.
	if _, err := e.bisect.Log(ctx, e.root); errorCode(err) != CodeNotFound {
		t.Errorf("Log zonder bisect = %v; want %s", err, CodeNotFound)
	}
	if err := e.bisect.Replay(ctx, e.root); errorCode(err) != CodeNotFound {
		t.Errorf("Replay zonder logboek = %v; want %s", err, CodeNotFound)
	}
	if e.state().SavedLog {
		t.Error("SavedLog zonder gestopte bisect")
	}

	if err := e.bisect.Start(ctx, e.root, "main", "v1"); err != nil {
		t.Fatal(err)
	}
	first := e.state()
	if err := e.bisect.Mark(ctx, e.root, BisectGood, first.Current.Hash); err != nil {
		t.Fatal(err)
	}
	before := e.state()

	log, err := e.bisect.Log(ctx, e.root)
	if err != nil || !strings.Contains(log, "git bisect start") || !strings.Contains(log, "git bisect good") {
		t.Fatalf("Log = %q, %v", log, err)
	}

	// Replay midden in een bisect mag niet.
	if err := e.bisect.Replay(ctx, e.root); errorCode(err) != CodeOperationInProgress {
		t.Errorf("Replay tijdens een bisect = %v; want %s", err, CodeOperationInProgress)
	}

	if err := e.bisect.Stop(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	if state := e.state(); state.Phase != BisectNone || !state.SavedLog {
		t.Fatalf("na Stop: %+v", state)
	}
	if saved, err := e.bisect.Log(ctx, e.root); err != nil || saved != log {
		t.Errorf("bewaard logboek = %q, %v; want %q", saved, err, log)
	}

	// Replay zet de bisect terug zoals hij was: dezelfde oordelen en dezelfde commit om te testen.
	if err := e.bisect.Replay(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	after := e.state()
	if after.Phase != before.Phase || after.Current.Hash != before.Current.Hash || after.Bad != before.Bad || !slices.Equal(after.Good, before.Good) {
		t.Errorf("na Replay: %+v; want %+v", after, before)
	}
}

func TestBisectRunsTheTestCommandWithoutCheckingOut(t *testing.T) {
	t.Parallel()

	e := newBisectEnv(t, 16, 11, []int{7, 9, 13}, nil)
	ctx := context.Background()

	if err := e.queue.SetTestCommand(ctx, e.root, bisectTestCommand()); err != nil {
		t.Fatal(err)
	}
	// Een bisect uit de terminal die de werkmap met rust laat. De werkmap staat op de nieuwste commit
	// (daar staat bug.txt) en heeft een eigen wijziging: voor de test mag geen van beide uitmaken.
	e.git("bisect", "start", "--no-checkout")
	e.git("bisect", "bad")
	e.git("bisect", "good", e.hashes[1])
	if err := os.WriteFile(filepath.Join(e.root, "n.txt"), []byte("eigen wijziging\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	headBefore := strings.TrimSpace(e.out("rev-parse", "HEAD"))
	statusBefore := e.out("status", "--porcelain")

	state := e.state()
	if !state.NoCheckout || state.Phase != BisectTesting {
		t.Fatalf("state = %+v", state)
	}
	if err := e.bisect.Run(ctx, e.root); err != nil {
		t.Fatalf("Run bij --no-checkout: %v", err)
	}

	state = e.waitForRun("klaar", finished)
	if state.Phase != BisectFound || state.FirstBad.Hash != e.hashes[11] {
		t.Fatalf("phase %s, first bad %s (want %s); run %+v", state.Phase, state.FirstBad.Hash, e.hashes[11], state.Run)
	}
	for _, step := range state.Run.Steps {
		i := e.index(step.Commit)
		want := BisectGood
		switch {
		case slices.Contains([]int{7, 9, 13}, i):
			want = BisectSkip
		case i >= 11:
			want = BisectBad
		}
		if step.Verdict != want {
			t.Errorf("step %d (exit %d): %s, want %s; de commit is in de kopie getest, niet in de werkmap", i, step.ExitCode, step.Verdict, want)
		}
		if !strings.Contains(step.Output, "temporary copy") {
			t.Errorf("output of step %d = %q", i, step.Output)
		}
	}

	// De werkmap is niet aangeraakt: dezelfde HEAD, dezelfde wijzigingen, en de eigen wijziging staat er nog.
	if head := strings.TrimSpace(e.out("rev-parse", "HEAD")); head != headBefore {
		t.Errorf("HEAD = %s, was %s", head, headBefore)
	}
	if status := e.out("status", "--porcelain"); status != statusBefore {
		t.Errorf("status = %q, was %q", status, statusBefore)
	}
	if data, _ := os.ReadFile(filepath.Join(e.root, "n.txt")); string(data) != "eigen wijziging\n" { //nolint:errcheck // Een test.
		t.Errorf("n.txt = %q", data)
	}
}
