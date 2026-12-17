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
	"testing"
)

func (f *fakeTestCommands) SpeculativeDepth(repository string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return max(f.depth[pathKey(repository)], 1), nil
}

func (f *fakeTestCommands) SetSpeculativeDepth(repository string, depth int) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.depth == nil {
		f.depth = map[string]int{}
	}
	f.depth[pathKey(repository)] = depth

	return nil
}

// chainRunner is het testcommando van de merge-trein-tests. one test een boom zonder c.txt (de ronde van one), two een boom met
// c.txt. De ronde van one wacht tot gate dicht gaat; failOne en failTwo laten een ronde falen.
type chainRunner struct {
	mu      sync.Mutex
	gate    chan struct{}
	failOne bool
	failTwo bool
	// runs telt de rondes per soort boom: one, two of three.
	runs map[string]int
}

func newChainRunner() *chainRunner {
	return &chainRunner{gate: make(chan struct{}), runs: map[string]int{}}
}

func (r *chainRunner) run(ctx context.Context, dir, _ string, _ io.Writer) (int, error) {
	has := func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, name))

		return err == nil
	}
	kind := "one"
	switch {
	case has("d.txt"):
		kind = "three"
	case has("c.txt"):
		kind = "two"
	}

	r.mu.Lock()
	r.runs[kind]++
	gate, failOne, failTwo := r.gate, r.failOne, r.failTwo
	r.mu.Unlock()

	if kind == "one" {
		select {
		case <-gate:
		case <-ctx.Done():
			return -1, ctx.Err()
		}
		if failOne {
			return 1, nil
		}
	}
	if kind == "two" && failTwo {
		return 1, nil
	}

	return 0, nil
}

func (r *chainRunner) count(kind string) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.runs[kind]
}

// chainEnv is een wachtrij met diepte depth en één item per naam in names (one, two, three), die elk een eigen bestand
// schrijven: one b.txt, two c.txt, three d.txt. Ze staan nog niet in de rij.
func chainEnv(t *testing.T, depth int, runner *chainRunner, names ...string) (*queueEnv, map[string]string) {
	t.Helper()

	q := newQueueEnv(t, runner.run)
	ctx := context.Background()
	if err := q.tests.SetSpeculativeDepth(q.root, depth); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.SetTestCommand(ctx, q.root, "tests"); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"one": "b.txt", "two": "c.txt", "three": "d.txt"}
	paths := map[string]string{}
	for _, name := range names {
		paths[name] = q.create(name)
		q.commitIn(paths[name], files[name], name+"\n")
	}

	return q, paths
}

func enqueueAll(t *testing.T, q *queueEnv, paths map[string]string, names ...string) {
	t.Helper()

	for _, name := range names {
		if err := q.queue.Enqueue(context.Background(), q.root, paths[name]); err != nil {
			t.Fatal(err)
		}
	}
}

func hasCode(err error, code string) bool {
	var failure *Error

	return errors.As(err, &failure) && failure.Code == code
}

func TestMergeQueueTestsAheadOnTheTrialMergeOfThePredecessor(t *testing.T) {
	t.Parallel()

	runner := newChainRunner()
	q, paths := chainEnv(t, 2, runner, "one", "two")
	ctx := context.Background()
	enqueueAll(t, q, paths, "one", "two")

	// one test nog (de ronde hangt), two is al klaar, en steunt op de proef-merge van one.
	list := q.waitFor("two klaar op one", func(l MergeQueueList) bool {
		return itemState("one", QueueTesting)(l) && itemState("two", QueueReady)(l)
	})
	one, two := itemOf(t, list, "one"), itemOf(t, list, "two")
	if !slices.Equal(two.Behind, []string{"agent/one"}) || len(one.Behind) != 0 {
		t.Errorf("Behind: one %v, two %v", one.Behind, two.Behind)
	}
	if one.Merge == "" || two.Base != one.Merge {
		t.Errorf("two moet op de proef-merge van one steunen: one.Merge %q, two.Base %q", one.Merge, two.Base)
	}
	// De proef-merge van two heeft die van one als eerste ouder: zo is Land straks een fast-forward.
	if parent := strings.Fields(q.out("rev-list", "--parents", "-n", "1", two.Merge))[1]; parent != one.Merge {
		t.Errorf("eerste ouder van de proef-merge van two = %s, hoort %s", parent, one.Merge)
	}
	if err := q.queue.Land(ctx, q.root, paths["two"]); !hasCode(err, CodeQueueNotReady) {
		t.Errorf("Land van two terwijl one nog test: %v", err)
	}

	close(runner.gate)
	q.waitFor("one klaar", itemState("one", QueueReady))
	if err := q.queue.Land(ctx, q.root, paths["two"]); !hasCode(err, CodeQueueNotReady) {
		t.Errorf("Land van two vóór one: %v", err)
	}

	if err := q.queue.Land(ctx, q.root, paths["one"]); err != nil {
		t.Fatal(err)
	}
	landed := strings.TrimSpace(q.out("rev-parse", "HEAD"))
	if landed != one.Merge && landed != itemOf(t, q.waitFor("lijst", func(l MergeQueueList) bool { return len(l.Items) == 1 }), "two").Base {
		t.Errorf("HEAD na Land van one = %s", landed)
	}

	// two is nu gewoon klaar op de nieuwe basis, zonder nieuwe ronde.
	list = q.waitFor("alleen two", func(l MergeQueueList) bool { return len(l.Items) == 1 })
	two = itemOf(t, list, "two")
	if two.State != QueueReady || len(two.Behind) != 0 || two.Rounds != 1 || two.Base != landed {
		t.Errorf("two na Land van one = %+v", two)
	}
	if err := q.queue.Land(ctx, q.root, paths["two"]); err != nil {
		t.Fatal(err)
	}
	if head := strings.TrimSpace(q.out("rev-parse", "HEAD")); head != two.Merge {
		t.Errorf("HEAD na Land van two = %s, hoort de geteste %s", head, two.Merge)
	}
	if q.out("ls-tree", "--name-only", "HEAD", "b.txt") == "" || q.out("ls-tree", "--name-only", "HEAD", "c.txt") == "" {
		t.Error("na beide landingen horen b.txt en c.txt in main te staan")
	}
	if runner.count("one") != 1 || runner.count("two") != 1 {
		t.Errorf("rondes: one %d, two %d, elk hoort één te zijn", runner.count("one"), runner.count("two"))
	}
}

func TestMergeQueueTestsOneAtATimeByDefault(t *testing.T) {
	t.Parallel()

	runner := newChainRunner()
	q, paths := chainEnv(t, 1, runner, "one", "two")
	enqueueAll(t, q, paths, "one", "two")

	// Zonder diepte wacht two tot one klaar is, zoals altijd.
	list := q.waitFor("one test", itemState("one", QueueTesting))
	if two := itemOf(t, list, "two"); two.State != QueueWaiting || len(two.Behind) != 0 {
		t.Errorf("two = %+v", two)
	}

	close(runner.gate)
	list = q.waitFor("beide klaar", func(l MergeQueueList) bool {
		return itemState("one", QueueReady)(l) && itemState("two", QueueReady)(l)
	})
	if two := itemOf(t, list, "two"); len(two.Behind) != 0 || two.Base != itemOf(t, list, "one").Base {
		t.Errorf("two = %+v", two)
	}
}

func TestMergeQueueRestartsTheChainWhenThePredecessorFails(t *testing.T) {
	t.Parallel()

	runner := newChainRunner()
	runner.failOne = true
	q, paths := chainEnv(t, 2, runner, "one", "two")
	mainHead := strings.TrimSpace(q.out("rev-parse", "HEAD"))
	enqueueAll(t, q, paths, "one", "two")

	q.waitFor("two klaar op one", func(l MergeQueueList) bool {
		return itemState("one", QueueTesting)(l) && itemState("two", QueueReady)(l)
	})
	close(runner.gate)

	// one faalt: wat op one steunde, klopt niet meer en begint opnieuw op de echte basis.
	list := q.waitFor("one faalt en two opnieuw klaar", func(l MergeQueueList) bool {
		two := itemOf(t, l, "two")

		return itemState("one", QueueFailed)(l) && two.State == QueueReady && two.Rounds == 2
	})
	two := itemOf(t, list, "two")
	if len(two.Behind) != 0 || two.Base != mainHead {
		t.Errorf("two na de val van one: Behind %v, Base %s (hoort %s)", two.Behind, two.Base, mainHead)
	}
	if err := q.queue.Land(context.Background(), q.root, paths["two"]); err != nil {
		t.Fatal(err)
	}
	if q.out("ls-tree", "--name-only", "HEAD", "b.txt") != "" {
		t.Error("b.txt van het mislukte one hoort niet in main te staan")
	}
}

func TestMergeQueueFailureBehindAPredecessorIsProvisional(t *testing.T) {
	t.Parallel()

	runner := newChainRunner()
	runner.failTwo = true
	q, paths := chainEnv(t, 2, runner, "one", "two")
	ctx := context.Background()

	var mu sync.Mutex
	var told []string
	q.queue.onFinished(func(item QueueItem) {
		mu.Lock()
		defer mu.Unlock()
		told = append(told, item.Name+":"+string(item.State))
	})
	enqueueAll(t, q, paths, "one", "two")

	// two faalt terwijl one nog test: voorlopig, want het kan aan one liggen. Er is dus nog niets gemeld.
	list := q.waitFor("two voorlopig rood", itemState("two", QueueFailed))
	if two := itemOf(t, list, "two"); !slices.Equal(two.Behind, []string{"agent/one"}) {
		t.Errorf("Behind = %v", two.Behind)
	}
	// Ook met de hand is er niets te sturen zolang het aan one kan liggen.
	if two := itemOf(t, list, "two"); two.Feedback != "" {
		t.Errorf("opdracht bij een voorlopig rood: %q", two.Feedback)
	}
	mu.Lock()
	if len(told) != 0 {
		t.Errorf("gemeld terwijl de uitslag voorlopig is: %v", told)
	}
	mu.Unlock()

	close(runner.gate)
	q.waitFor("one klaar", itemState("one", QueueReady))
	if err := q.queue.Land(ctx, q.root, paths["one"]); err != nil {
		t.Fatal(err)
	}

	// one landde met precies die proef-merge: het rood van two is nu definitief, en nu komt de melding. Geen nieuwe ronde.
	list = q.waitFor("alleen two", func(l MergeQueueList) bool { return len(l.Items) == 1 })
	if two := itemOf(t, list, "two"); two.State != QueueFailed || len(two.Behind) != 0 || two.Rounds != 1 {
		t.Errorf("two = %+v", two)
	}
	if two := itemOf(t, list, "two"); !strings.Contains(two.Feedback, "The tests failed") {
		t.Errorf("opdracht nu het rood definitief is = %q", two.Feedback)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(told, "two:failed") || !slices.Contains(told, "one:ready") {
		t.Errorf("gemeld: %v", told)
	}
}

func TestMergeQueueConflictBehindAPredecessorIsProvisional(t *testing.T) {
	t.Parallel()

	runner := newChainRunner()
	q, paths := chainEnv(t, 2, runner, "one", "two")
	ctx := context.Background()
	// two schrijft ook b.txt: dat botst met one, niet met main.
	q.commitIn(paths["two"], "b.txt", "two\n")
	enqueueAll(t, q, paths, "one", "two")

	// Zolang one niet geland is, kan het conflict aan one liggen: er is dan niets om aan de agent te geven.
	list := q.waitFor("two botst op one", itemState("two", QueueConflict))
	two := itemOf(t, list, "two")
	if !slices.Equal(two.Behind, []string{"agent/one"}) {
		t.Errorf("Behind = %v", two.Behind)
	}
	if two.Feedback != "" {
		t.Errorf("opdracht bij een voorlopig conflict: %q", two.Feedback)
	}

	close(runner.gate)
	q.waitFor("one klaar", itemState("one", QueueReady))
	if err := q.queue.Land(ctx, q.root, paths["one"]); err != nil {
		t.Fatal(err)
	}

	// one staat nu in main: het conflict is met main, en de opdracht mag dat zeggen.
	list = q.waitFor("alleen two", func(l MergeQueueList) bool { return len(l.Items) == 1 })
	two = itemOf(t, list, "two")
	if two.State != QueueConflict || len(two.Behind) != 0 {
		t.Errorf("two = %+v", two)
	}
	if !strings.Contains(two.Feedback, "conflicts with "+list.Base) {
		t.Errorf("opdracht na de landing = %q", two.Feedback)
	}
}

func TestMergeQueueChainIsAsLongAsTheDepth(t *testing.T) {
	t.Parallel()

	runner := newChainRunner()
	q, paths := chainEnv(t, 2, runner, "one", "two", "three")
	ctx := context.Background()
	enqueueAll(t, q, paths, "one", "two", "three")

	// Diepte 2: one en two (op one), three wacht tot de keten korter wordt.
	list := q.waitFor("two klaar op one", func(l MergeQueueList) bool {
		return itemState("one", QueueTesting)(l) && itemState("two", QueueReady)(l)
	})
	if three := itemOf(t, list, "three"); three.State != QueueWaiting || runner.count("three") != 0 {
		t.Errorf("three = %+v", three)
	}

	close(runner.gate)
	q.waitFor("one klaar", itemState("one", QueueReady))
	if err := q.queue.Land(ctx, q.root, paths["one"]); err != nil {
		t.Fatal(err)
	}

	// Nu mag three, op de proef-merge van two.
	list = q.waitFor("three klaar op two", func(l MergeQueueList) bool {
		return itemState("two", QueueReady)(l) && itemState("three", QueueReady)(l)
	})
	if three := itemOf(t, list, "three"); !slices.Equal(three.Behind, []string{"agent/two"}) || three.Base != itemOf(t, list, "two").Merge {
		t.Errorf("three = %+v", three)
	}
	for _, name := range []string{"two", "three"} {
		if err := q.queue.Land(ctx, q.root, paths[name]); err != nil {
			t.Fatalf("Land van %s: %v", name, err)
		}
	}
	for _, file := range []string{"b.txt", "c.txt", "d.txt"} {
		if q.out("ls-tree", "--name-only", "HEAD", file) == "" {
			t.Errorf("%s hoort in main te staan", file)
		}
	}
}

func TestMergeQueueRoundsInOtherSlotsUseTheirOwnTrialFolder(t *testing.T) {
	t.Parallel()

	first := persistentTrialDir("/trials", "/repo", false, 0)
	second := persistentTrialDir("/trials", "/repo", false, 1)
	wsl := persistentTrialDir("/trials", "/repo", true, 2)

	if first == second || !strings.HasPrefix(filepath.Base(second), filepath.Base(first)) || !strings.HasSuffix(second, "-s1") {
		t.Errorf("slot 0 %s, slot 1 %s", first, second)
	}
	if !strings.HasSuffix(wsl, "-wsl-s2") {
		t.Errorf("wsl %s", wsl)
	}
	if slot := trialSlot(withTrialSlot(context.Background(), 2)); slot != 2 || trialSlot(context.Background()) != 0 {
		t.Errorf("slot = %d", slot)
	}
}

func TestMergeQueueSpeculativeDepthIsValidatedAndRemembered(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()

	if list, err := q.queue.List(ctx, q.root); err != nil || list.SpeculativeDepth != 1 {
		t.Fatalf("standaard = %d, %v", list.SpeculativeDepth, err)
	}
	for _, bad := range []int{0, -1, MaxSpeculativeDepth + 1} {
		if err := q.queue.SetSpeculativeDepth(ctx, q.root, bad); err == nil {
			t.Errorf("diepte %d hoort geweigerd te worden", bad)
		}
	}
	if err := q.queue.SetSpeculativeDepth(ctx, q.root, 2); err != nil {
		t.Fatal(err)
	}
	if list, err := q.queue.List(ctx, q.root); err != nil || list.SpeculativeDepth != 2 {
		t.Errorf("na instellen = %d, %v", list.SpeculativeDepth, err)
	}
}
