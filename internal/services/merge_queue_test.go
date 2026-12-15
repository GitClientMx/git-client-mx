package services

import (
	"context"
	"io"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

// fakeTestCommands bewaart de testcommando's in het geheugen.
type fakeTestCommands struct {
	mu           sync.Mutex
	commands     map[string]string
	attempts     map[string]int
	skip         map[string]bool
	night        map[string]bool
	rounds       map[string]settings.TestRound
	secretOff    map[string]bool
	quick        map[string]bool
	depth        map[string]int
	environments map[string]settings.TestEnvironment
}

func (f *fakeTestCommands) QuickRound(repository string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.quick[pathKey(repository)], nil
}

func (f *fakeTestCommands) SetQuickRound(repository string, on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.quick == nil {
		f.quick = map[string]bool{}
	}
	f.quick[pathKey(repository)] = on

	return nil
}

func (f *fakeTestCommands) SecretSmell(repository string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return !f.secretOff[pathKey(repository)], nil
}

func (f *fakeTestCommands) SetSecretSmell(repository string, on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.secretOff == nil {
		f.secretOff = map[string]bool{}
	}
	f.secretOff[pathKey(repository)] = !on

	return nil
}

func (f *fakeTestCommands) SkipRetest(repository string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.skip[pathKey(repository)], nil
}

func (f *fakeTestCommands) SetSkipRetest(repository string, skip bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.skip == nil {
		f.skip = map[string]bool{}
	}
	f.skip[pathKey(repository)] = skip

	return nil
}

func (f *fakeTestCommands) TestEnvironment(repository string) (settings.TestEnvironment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.environments[pathKey(repository)], nil
}

func (f *fakeTestCommands) SetTestEnvironment(repository string, environment settings.TestEnvironment) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.environments == nil {
		f.environments = map[string]settings.TestEnvironment{}
	}
	f.environments[pathKey(repository)] = environment

	return nil
}

func (f *fakeTestCommands) TestCommand(repository string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.commands[pathKey(repository)], nil
}

func (f *fakeTestCommands) SetTestCommand(repository, command string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.commands == nil {
		f.commands = map[string]string{}
	}
	f.commands[pathKey(repository)] = command

	return nil
}

func (f *fakeTestCommands) AutoFeedbackAttempts(repository string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.attempts[pathKey(repository)], nil
}

func (f *fakeTestCommands) SetAutoFeedbackAttempts(repository string, attempts int) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.attempts == nil {
		f.attempts = map[string]int{}
	}
	f.attempts[pathKey(repository)] = attempts

	return nil
}

// fakeReviewer geeft altijd dezelfde review, en onthoudt wat hij moest nakijken. Is gate gezet, dan
// wacht elke review tot gate dicht gaat (of de context eindigt); finding vervangt de bevinding.
type fakeReviewer struct {
	mu      sync.Mutex
	reviews []string
	// smells zijn per review de smells die hij meekreeg.
	smells  [][]QueueSmell
	gate    chan struct{}
	finding *QueueFinding
}

func (f *fakeReviewer) ReviewBranch(ctx context.Context, _, base, head, branch string, smells []QueueSmell) (QueueReview, error) {
	f.mu.Lock()
	f.reviews = append(f.reviews, branch+" "+base+".."+head)
	f.smells = append(f.smells, smells)
	gate, finding := f.gate, QueueFinding{Severity: "info", File: "b.txt", Message: "ok"}
	if f.finding != nil {
		finding = *f.finding
	}
	f.mu.Unlock()

	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return QueueReview{}, ctx.Err()
		}
	}

	return QueueReview{Summary: "Looks fine", Findings: []QueueFinding{finding}}, nil
}

type queueEnv struct {
	*worktreeEnv
	queue    *MergeQueue
	tests    *fakeTestCommands
	reviewer *fakeReviewer
}

func newQueueEnv(t *testing.T, run CommandRunner) *queueEnv {
	t.Helper()

	w := newWorktreeEnv(t)
	w.service.trials = filepath.Join(t.TempDir(), "trials")
	q := &queueEnv{worktreeEnv: w, tests: &fakeTestCommands{}, reviewer: &fakeReviewer{}}
	q.queue = NewMergeQueue(w.workspace, w.service, w.statuses, q.tests, run, q.reviewer, w.notifier)

	return q
}

// waitFor wacht tot de wachtrij aan want voldoet, en geeft hem dan. Elke List start vier
// git-processen; daarom kijkt waitFor pas opnieuw na een nieuw event (de wachtrij meldt elke
// verandering) of na een seconde, en niet zo vaak als hij kan. Dat laatste maakte de tests die
// tegelijk lopen op Windows merkbaar trager.
func (q *queueEnv) waitFor(what string, want func(MergeQueueList) bool) MergeQueueList {
	q.t.Helper()

	deadline := time.Now().Add(30 * time.Second)
	for {
		// Eerst tellen: een event tijdens List geeft dan meteen een nieuwe kijk.
		seen := q.notifier.count()
		list, err := q.queue.List(context.Background(), q.root)
		if err != nil {
			q.t.Fatal(err)
		}
		if want(list) {
			return list
		}
		if time.Now().After(deadline) {
			q.t.Fatalf("de wachtrij werd niet %s: %+v", what, list.Items)
		}
		q.notifier.waitForMore(seen, time.Second)
	}
}

func itemState(name string, state QueueState) func(MergeQueueList) bool {
	return func(list MergeQueueList) bool {
		for _, item := range list.Items {
			if item.Name == name {
				return item.State == state
			}
		}

		return false
	}
}

func itemOf(t *testing.T, list MergeQueueList, name string) QueueItem {
	t.Helper()

	for _, item := range list.Items {
		if item.Name == name {
			return item
		}
	}
	t.Fatalf("geen %s in de wachtrij: %+v", name, list.Items)

	return QueueItem{}
}

// printFile is een testcommando dat file laat zien, of faalt als het er niet is.
func printFile(file string) string {
	if runtime.GOOS == "windows" {
		return "type " + file
	}

	return "cat " + file
}

func TestMergeQueueTestsTheTrialMergeAndLandsExactlyThat(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "uit one\n")
	agentHead := strings.TrimSpace(q.out("-C", one, "rev-parse", "HEAD"))
	mainHead := strings.TrimSpace(q.out("rev-parse", "HEAD"))

	// Het testcommando draait in de proef-merge: daar staat b.txt van de agent.
	if err := q.queue.SetTestCommand(ctx, q.root, printFile("b.txt")); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	list := q.waitFor("klaar", itemState("one", QueueReady))
	item := itemOf(t, list, "one")
	if list.Base != "main" && list.Base != "master" {
		t.Errorf("Base = %q", list.Base)
	}
	if item.Base != mainHead || item.Head != agentHead || item.Merge == "" || item.Branch != "agent/one" {
		t.Errorf("item = %+v", item)
	}
	if item.Test == nil || !item.Test.Passed || item.Test.ExitCode != 0 || !strings.Contains(item.Test.Output, "uit one") {
		t.Errorf("Test = %+v", item.Test)
	}
	// De review komt na ready, als hij er niet al is: hij houdt het item niet tegen.
	item = itemOf(t, q.waitFor("gereviewd", func(l MergeQueueList) bool { return itemOf(t, l, "one").ReviewState == ReviewDone }), "one")
	if item.Review == nil || item.Review.Summary != "Looks fine" {
		t.Errorf("Review = %+v", item.Review)
	}

	// Klaarzetten veranderde niets: main en de agent staan nog waar ze stonden, en de proefwerkmap
	// is weer weg, ook uit de lijst van git.
	if head := strings.TrimSpace(q.out("rev-parse", "HEAD")); head != mainHead {
		t.Errorf("HEAD van main na klaarzetten = %s", head)
	}
	if head := strings.TrimSpace(q.out("-C", one, "rev-parse", "HEAD")); head != agentHead {
		t.Errorf("HEAD van de agent na klaarzetten = %s", head)
	}
	if left := leftoverTrials(t, q.service.trials); len(left) > 0 {
		t.Errorf("wegwerp-proefmappen over: %v", left)
	}
	if worktrees := q.out("worktree", "list"); strings.Count(worktrees, "trials") > 1 {
		t.Errorf("meer dan de ene blijvende proefwerkmap in git worktree list:\n%s", worktrees)
	}

	// Land zet precies de geteste commit in main, met Undo erbij.
	if err := q.queue.Land(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	if head := strings.TrimSpace(q.out("rev-parse", "HEAD")); head != item.Merge {
		t.Errorf("HEAD na Land = %s, hoort de geteste %s te zijn", head, item.Merge)
	}
	if subject := strings.TrimSpace(q.out("log", "-1", "--format=%s")); subject != "Merge branch 'agent/one'" {
		t.Errorf("bericht = %q", subject)
	}
	undo, err := NewUndoService(q.workspace).List(ctx, q.root)
	if err != nil || len(undo) == 0 || !strings.HasPrefix(undo[0].Title, `Merged "agent/one" into`) {
		t.Errorf("Undo = %+v, %v", undo, err)
	}
	if list := q.waitFor("leeg", func(l MergeQueueList) bool { return len(l.Items) == 0 }); len(list.Items) != 0 {
		t.Errorf("na Land nog in de rij: %+v", list.Items)
	}
}

func TestMergeQueueReportsConflictsAndFailedTests(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	one, two := q.create("one"), q.create("two")
	q.commitIn(one, "a.txt", "one\n")
	q.commit("a.txt", "main\n")
	q.commitIn(two, "c.txt", "c\n")

	if err := q.queue.SetTestCommand(ctx, q.root, "exit 3"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{one, two} {
		if err := q.queue.Enqueue(ctx, q.root, path); err != nil {
			t.Fatal(err)
		}
	}

	list := q.waitFor("klaar met beide", func(l MergeQueueList) bool {
		return itemState("one", QueueConflict)(l) && itemState("two", QueueFailed)(l)
	})
	if got := itemOf(t, list, "one"); !reflect.DeepEqual(got.Conflicts, []string{"a.txt"}) || got.Test != nil || got.Merge != "" {
		t.Errorf("one = %+v", got)
	}
	if got := itemOf(t, list, "two"); got.Test == nil || got.Test.Passed || got.Test.ExitCode != 3 {
		t.Errorf("two.Test = %+v", got.Test)
	}

	// Mergen kan alleen als het klaar is.
	assertCode(t, q.queue.Land(ctx, q.root, two), CodeQueueNotReady)

	// Na een gerepareerde test: opnieuw, en nu klaar.
	if err := q.queue.SetTestCommand(ctx, q.root, "exit 0"); err != nil {
		t.Fatal(err)
	}
	q.waitFor("klaar na de reparatie", itemState("two", QueueReady))
}

func TestMergeQueueFindsSmellsInTheTrialMerge(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	q.commit("old_test.go", "package x\n")
	one, two := q.create("one"), q.create("two")

	// De agent zet een test uit en haalt een testbestand weg.
	q.commitIn(one, "sync_test.go", "package x\n\nfunc TestSync(t *testing.T) {\n\tt.Skip(\"later\")\n}\n")
	runIn(t, one, "rm", "--quiet", "old_test.go")
	runIn(t, one, "commit", "--quiet", "-m", "weg")
	q.commitIn(two, "c.txt", "c\n")
	// Wat main intussen zelf deed, is niet van de agent: dat telt niet.
	q.commit("main_test.go", "package x\n\nfunc TestMain(t *testing.T) { t.Skip() }\n")

	for _, path := range []string{one, two} {
		if err := q.queue.Enqueue(ctx, q.root, path); err != nil {
			t.Fatal(err)
		}
	}
	list := q.waitFor("klaar met beide", func(l MergeQueueList) bool {
		return itemState("one", QueueReady)(l) && itemState("two", QueueReady)(l)
	})

	// Tekenen houden de merge niet tegen: one is gewoon klaar. De overgeslagen test staat voor het
	// verwijderde bestand, ook al vond git dat eerst.
	want := []QueueSmell{
		{Kind: SmellSkippedTest, Pattern: "t.Skip", File: "sync_test.go", Line: 4, Text: `t.Skip("later")`},
		{Kind: SmellRemovedTest, File: "old_test.go"},
	}
	if got := itemOf(t, list, "one").Smells; !reflect.DeepEqual(got, want) {
		t.Errorf("one.Smells = %+v", got)
	}
	// Zonder tekenen een lege lijst, geen nil: de frontend rekent op een array.
	if got := itemOf(t, list, "two").Smells; got == nil || len(got) != 0 {
		t.Errorf("two.Smells = %#v", got)
	}

	// Claude krijgt dezelfde tekens mee voor zijn oordeel, ook voor wat de review van two meegaf: leeg.
	q.reviewer.mu.Lock()
	gotSmells := slices.Clone(q.reviewer.smells)
	q.reviewer.mu.Unlock()
	if !slices.ContainsFunc(gotSmells, func(given []QueueSmell) bool { return reflect.DeepEqual(given, want) }) {
		t.Errorf("the reviewer got %+v, want one review with %+v", gotSmells, want)
	}

	// Opnieuw beginnen gooit de oude tekenen weg.
	entry := &queueEntry{item: QueueItem{State: QueueReady, Smells: want}}
	entry.restart()
	if entry.item.Smells == nil || len(entry.item.Smells) != 0 {
		t.Errorf("Smells na restart = %#v", entry.item.Smells)
	}
}

func TestMergeQueueStartsOverWhenTheBaseMoves(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")

	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	first := itemOf(t, q.waitFor("klaar", itemState("one", QueueReady)), "one")
	if first.Test != nil {
		t.Errorf("zonder testcommando hoort er geen test te zijn: %+v", first.Test)
	}

	// main verschuift: wat klaarstaat, is niet meer wat er zou landen.
	q.commit("d.txt", "d\n")
	assertCode(t, q.queue.Land(ctx, q.root, one), CodeQueueStale)

	again := itemOf(t, q.waitFor("opnieuw klaar", itemState("one", QueueReady)), "one")
	if again.Base == first.Base || again.Merge == first.Merge {
		t.Errorf("opnieuw getest tegen dezelfde basis: %+v", again)
	}
	if err := q.queue.Land(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
}

func TestMergeQueueRemoveStopsARunningTest(t *testing.T) {
	t.Parallel()

	started := make(chan struct{}, 1)
	stopped := make(chan struct{}, 1)
	blocking := func(ctx context.Context, _, _ string, _ io.Writer) (int, error) {
		started <- struct{}{}
		<-ctx.Done()
		stopped <- struct{}{}

		return -1, ctx.Err()
	}
	q := newQueueEnv(t, blocking)
	ctx := context.Background()
	one, two := q.create("one"), q.create("two")
	q.commitIn(one, "b.txt", "b\n")
	q.commitIn(two, "c.txt", "c\n")

	if err := q.queue.SetTestCommand(ctx, q.root, "wacht"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{one, two} {
		if err := q.queue.Enqueue(ctx, q.root, path); err != nil {
			t.Fatal(err)
		}
	}

	// Eén voor één: alleen one test, two wacht.
	<-started
	list := q.waitFor("one aan de beurt", itemState("one", QueueTesting))
	if got := itemOf(t, list, "two"); got.State != QueueWaiting {
		t.Errorf("two = %s, hoort te wachten", got.State)
	}
	// De klok van de kaart begint bij de testronde, niet bij het in de rij zetten.
	if got := itemOf(t, list, "one"); got.StartedAt.Before(got.QueuedAt) {
		t.Errorf("one: StartedAt = %v, voor QueuedAt %v", got.StartedAt, got.QueuedAt)
	}
	if got := itemOf(t, list, "two"); !got.StartedAt.IsZero() {
		t.Errorf("two wacht maar heeft StartedAt %v", got.StartedAt)
	}

	if err := q.queue.Remove(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("de test van one stopte niet")
	}
	// Daarna is two aan de beurt; one komt niet terug.
	<-started
	list = q.waitFor("two aan de beurt", itemState("two", QueueTesting))
	if len(list.Items) != 1 {
		t.Errorf("rij = %+v", list.Items)
	}
	assertCode(t, q.queue.Remove(ctx, q.root, one), CodeNotFound)
	if err := q.queue.Remove(ctx, q.root, two); err != nil {
		t.Fatal(err)
	}
	<-stopped

	// De proefwerkmappen gaan weg, net nadat de test stopte.
	deadline := time.Now().Add(10 * time.Second)
	for {
		left := leftoverTrials(t, q.service.trials)
		if len(left) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("proefwerkmappen over: %v", left)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestMergeQueueEnqueueRules(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	empty := q.create("empty")

	assertCode(t, q.queue.Enqueue(ctx, q.root, q.root), CodeInvalidArgument)
	assertCode(t, q.queue.Enqueue(ctx, q.root, empty), CodeNothingToMerge)
	assertCode(t, q.queue.Enqueue(ctx, q.root, filepath.Join(q.root, "elders")), CodeInvalidArgument)
	assertCode(t, q.queue.Retry(ctx, q.root, empty), CodeNotFound)
	assertCode(t, q.queue.Land(ctx, q.root, empty), CodeNotFound)

	for name, command := range map[string]string{
		"twee regels": "go test\nrm -rf /",
		"te lang":     strings.Repeat("x", MaxTestCommand+1),
	} {
		if err := q.queue.SetTestCommand(ctx, q.root, command); err == nil {
			t.Errorf("%s: SetTestCommand lukte", name)
		}
	}
	if err := q.queue.SetTestCommand(ctx, q.root, "  task test  "); err != nil {
		t.Fatal(err)
	}
	if command, err := q.queue.TestCommand(ctx, q.root); err != nil || command != "task test" {
		t.Errorf("TestCommand = %q, %v", command, err)
	}
}

func TestAgentThatReportsDoneJoinsTheQueue(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")

	if _, err := NewAgentReporter(q.workspace, q.statuses).Report(ctx, one, AgentDone, "Klaar"); err != nil {
		t.Fatal(err)
	}
	q.waitFor("met one erin", func(l MergeQueueList) bool { return len(l.Items) == 1 && l.Items[0].Name == "one" })

	// Working zet niets in de rij.
	two := q.create("two")
	q.commitIn(two, "c.txt", "c\n")
	if _, err := NewAgentReporter(q.workspace, q.statuses).Report(ctx, two, AgentWorking, "Bezig"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if list, err := q.queue.List(ctx, q.root); err != nil || len(list.Items) != 1 {
		t.Errorf("rij na working = %+v, %v", list.Items, err)
	}
}

// Een done-melding komt van een MCP-client en start het testcommando op de branch: een worktree die de gebruiker zelf
// uitcheckte (een PR ter review, buiten .claude/worktrees) gaat dus niet vanzelf in de rij.
func TestDoneFromAWorktreeOutsideTheAgentFolderDoesNotStartTests(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()

	review := filepath.Join(t.TempDir(), "review")
	q.out("worktree", "add", "--quiet", "-b", "pr/review", review, "HEAD")
	q.commitIn(review, "b.txt", "b\n")

	if _, err := NewAgentReporter(q.workspace, q.statuses).Report(ctx, review, AgentDone, "Klaar"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if list, err := q.queue.List(ctx, q.root); err != nil || len(list.Items) != 0 {
		t.Errorf("rij na done buiten .claude/worktrees = %+v, %v", list.Items, err)
	}

	// Met de hand kan het wel: de gebruiker kiest het zelf.
	if err := q.queue.Enqueue(ctx, q.root, review); err != nil {
		t.Errorf("Enqueue met de hand: %v", err)
	}
}

func TestTrialWorktreesStayOutOfTheCockpit(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	trial := filepath.Join(q.service.trials, "abc")
	q.out("worktree", "add", "--quiet", "--detach", trial, "HEAD")

	for _, info := range q.list().Worktrees {
		if samePath(info.Path, trial) {
			t.Errorf("proefwerkmap in de cockpit: %+v", info)
		}
	}
}

// out draait git in de hoofdwerkmap en geeft de uitvoer.
func (q *queueEnv) out(args ...string) string {
	q.t.Helper()

	out, err := git.NewRunner().Run(context.Background(), q.root, args...)
	if err != nil {
		q.t.Fatalf("git %v: %v", args, err)
	}

	return string(out)
}

func TestTailWriterKeepsTheEnd(t *testing.T) {
	t.Parallel()

	w := &tailWriter{limit: 10}
	for range 5 {
		_, _ = w.Write([]byte("0123456789"))
	}
	_, _ = w.Write([]byte("einde"))
	if got := w.String(); got != "…\n56789einde" {
		t.Errorf("tailWriter = %q", got)
	}

	short := &tailWriter{limit: 10}
	_, _ = short.Write([]byte("kort"))
	if got := short.String(); got != "kort" {
		t.Errorf("tailWriter kort = %q", got)
	}
}
