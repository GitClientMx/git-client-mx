package services

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"
)

func TestMergeQueueIsReadyWhileTheReviewRuns(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	q.reviewer.gate = make(chan struct{})
	q.reviewer.finding = &QueueFinding{Severity: "warning", File: "b.txt", Line: 1, Message: "Looks risky"}
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")

	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	// De review hangt, en toch is het item ready: Land kan dus, met een bevestiging in de UI.
	item := itemOf(t, q.waitFor("ready", itemState("one", QueueReady)), "one")
	if item.ReviewState != ReviewRunning || item.Review != nil || item.ReviewMs != 0 {
		t.Errorf("tijdens de review: state %q, review %+v, %d ms", item.ReviewState, item.Review, item.ReviewMs)
	}

	// Een review met een bevinding na ready: het item blijft ready, de bevinding komt erbij.
	close(q.reviewer.gate)
	item = itemOf(t, q.waitFor("gereviewd", func(l MergeQueueList) bool { return itemOf(t, l, "one").ReviewState == ReviewDone }), "one")
	if item.State != QueueReady || item.Review == nil || len(item.Review.Findings) != 1 || item.Review.Findings[0].Message != "Looks risky" {
		t.Errorf("na de review: %s, %+v", item.State, item.Review)
	}
}

func TestMergeQueueNextItemDoesNotWaitForTheReview(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	q.reviewer.gate = make(chan struct{})
	ctx := context.Background()
	one, two := q.create("one"), q.create("two")
	q.commitIn(one, "b.txt", "b\n")
	q.commitIn(two, "c.txt", "c\n")

	for _, path := range []string{one, two} {
		if err := q.queue.Enqueue(ctx, q.root, path); err != nil {
			t.Fatal(err)
		}
	}

	// Beide zijn ready terwijl geen van beide reviews klaar is.
	list := q.waitFor("beide ready", func(l MergeQueueList) bool {
		return itemOf(t, l, "one").State == QueueReady && itemOf(t, l, "two").State == QueueReady
	})
	if one, two := itemOf(t, list, "one"), itemOf(t, list, "two"); one.ReviewState != ReviewRunning || two.ReviewState != ReviewRunning {
		t.Errorf("reviews: %q en %q", one.ReviewState, two.ReviewState)
	}
	close(q.reviewer.gate)
}

func TestMergeQueueRemoveStopsARunningReview(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	q.reviewer.gate = make(chan struct{})
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")

	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("ready", itemState("one", QueueReady))

	if err := q.queue.Remove(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	// De review eindigt met de context; er blijft niets hangen en niets komt terug.
	if list := q.waitFor("leeg", func(l MergeQueueList) bool { return len(l.Items) == 0 }); len(list.Items) != 0 {
		t.Errorf("rij = %+v", list.Items)
	}
}

func TestMergeQueueMeasuresEachPhase(t *testing.T) {
	t.Parallel()

	slow := func(ctx context.Context, _, _ string, _ io.Writer) (int, error) {
		select {
		case <-time.After(60 * time.Millisecond):
			return 0, nil
		case <-ctx.Done():
			return -1, ctx.Err()
		}
	}
	q := newQueueEnv(t, slow)
	q.reviewer.gate = make(chan struct{})
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")

	if err := q.queue.SetTestCommand(ctx, q.root, "traag"); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	item := itemOf(t, q.waitFor("ready", itemState("one", QueueReady)), "one")
	if item.Test == nil || item.Test.DurationMs < 60 || item.Test.CheckoutMs < 0 {
		t.Errorf("Test = %+v", item.Test)
	}

	time.Sleep(80 * time.Millisecond)
	close(q.reviewer.gate)
	item = itemOf(t, q.waitFor("gereviewd", func(l MergeQueueList) bool { return itemOf(t, l, "one").ReviewState == ReviewDone }), "one")
	if item.ReviewMs < 80 {
		t.Errorf("ReviewMs = %d, hoort de wachttijd te zijn", item.ReviewMs)
	}
}

// sharedBase is een bestand van main met vijf regels, zodat twee agents er elk een andere regel van
// kunnen veranderen (schone merge, wel overlap) of dezelfde (conflict).
const sharedBase = "a\nb\nc\nd\ne\n"

// skipEnv is een wachtrij met twee klare agents en de keuze om niet opnieuw te testen. one verandert
// de eerste regel van shared.txt; two schrijft twoContent in twoFile.
func skipEnv(t *testing.T, skip bool, twoFile, twoContent string) (*queueEnv, map[string]string) {
	t.Helper()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	q.commit("shared.txt", sharedBase)
	paths := map[string]string{}
	for _, name := range []string{"one", "two"} {
		paths[name] = q.create(name)
	}
	q.commitIn(paths["one"], "shared.txt", "A\nb\nc\nd\ne\n")
	q.commitIn(paths["two"], twoFile, twoContent)
	if err := q.tests.SetSkipRetest(q.root, skip); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one", "two"} {
		if err := q.queue.Enqueue(ctx, q.root, paths[name]); err != nil {
			t.Fatal(err)
		}
		q.waitFor(name+" ready", itemState(name, QueueReady))
	}

	return q, paths
}

func TestMergeQueueSkipsTheRetestWhenNothingOverlaps(t *testing.T) {
	t.Parallel()

	q, paths := skipEnv(t, true, "two.txt", "two\n")
	ctx := context.Background()
	before := itemOf(t, q.waitFor("lijst", func(l MergeQueueList) bool { return len(l.Items) == 2 }), "two")

	if err := q.queue.Land(ctx, q.root, paths["one"]); err != nil {
		t.Fatal(err)
	}
	landed := strings.TrimSpace(q.out("rev-parse", "HEAD"))

	list := q.waitFor("alleen two", func(l MergeQueueList) bool { return len(l.Items) == 1 })
	item := itemOf(t, list, "two")
	if item.State != QueueReady || item.SkippedRetestAfter != "agent/one" || item.Rounds != before.Rounds {
		t.Errorf("two = %+v", item)
	}
	if item.Base != landed || item.Merge == before.Merge {
		t.Errorf("Base %s (hoort %s), Merge %s (hoort een nieuwe)", item.Base, landed, item.Merge)
	}
	// De nieuwe proef-merge heeft de nieuwe basis als ouder, dus Land is een fast-forward.
	if parent := strings.Fields(q.out("rev-list", "--parents", "-n", "1", item.Merge))[1]; parent != landed {
		t.Errorf("eerste ouder van de nieuwe proef-merge = %s, hoort %s", parent, landed)
	}

	if err := q.queue.Land(ctx, q.root, paths["two"]); err != nil {
		t.Fatal(err)
	}
	if head := strings.TrimSpace(q.out("rev-parse", "HEAD")); head != item.Merge {
		t.Errorf("HEAD na Land = %s, hoort %s", head, item.Merge)
	}
	if q.out("ls-tree", "--name-only", "HEAD", "two.txt") == "" || !strings.HasPrefix(q.out("show", "HEAD:shared.txt"), "A\n") {
		t.Error("na beide landingen horen two.txt en de aangepaste shared.txt er te staan")
	}
}

func TestMergeQueueRetestsWhenTheFilesOverlap(t *testing.T) {
	t.Parallel()

	// Dezelfde file, een andere regel: git merget het schoon, maar de bestanden overlappen.
	q, paths := skipEnv(t, true, "shared.txt", "a\nb\nc\nd\nE\n")
	ctx := context.Background()

	if err := q.queue.Land(ctx, q.root, paths["one"]); err != nil {
		t.Fatal(err)
	}
	list := q.waitFor("two opnieuw gedaan", func(l MergeQueueList) bool {
		return len(l.Items) == 1 && l.Items[0].State == QueueReady && l.Items[0].Rounds == 2
	})
	if item := itemOf(t, list, "two"); item.SkippedRetestAfter != "" {
		t.Errorf("two is niet opnieuw getest maar overgeslagen: %+v", item)
	}
}

func TestMergeQueueRetestsWhenTheMergeConflicts(t *testing.T) {
	t.Parallel()

	// Dezelfde regel van hetzelfde bestand: overlap én een conflict op de nieuwe basis.
	q, paths := skipEnv(t, true, "shared.txt", "Z\nb\nc\nd\ne\n")
	ctx := context.Background()

	if err := q.queue.Land(ctx, q.root, paths["one"]); err != nil {
		t.Fatal(err)
	}
	list := q.waitFor("conflict", itemState("two", QueueConflict))
	if item := itemOf(t, list, "two"); item.SkippedRetestAfter != "" || item.Rounds != 2 {
		t.Errorf("two = %+v", item)
	}
}

func TestMergeQueueRetestsByDefault(t *testing.T) {
	t.Parallel()

	q, paths := skipEnv(t, false, "two.txt", "two\n")
	ctx := context.Background()

	if err := q.queue.Land(ctx, q.root, paths["one"]); err != nil {
		t.Fatal(err)
	}
	list := q.waitFor("two opnieuw gedaan", func(l MergeQueueList) bool {
		return len(l.Items) == 1 && l.Items[0].State == QueueReady && l.Items[0].Rounds == 2
	})
	if item := itemOf(t, list, "two"); item.SkippedRetestAfter != "" {
		t.Errorf("zonder de keuze hoort two opnieuw getest te zijn: %+v", item)
	}
}

func TestMergeQueueSecretSmellCanBeTurnedOff(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()

	if on, err := q.queue.SecretSmell(ctx, q.root); err != nil || !on {
		t.Fatalf("standaard: %v, %v; hoort aan", on, err)
	}
	if list, err := q.queue.List(ctx, q.root); err != nil || !list.SecretSmell {
		t.Fatalf("List.SecretSmell = %v, %v; hoort aan", list.SecretSmell, err)
	}
	if err := q.queue.SetSecretSmell(ctx, q.root, false); err != nil {
		t.Fatal(err)
	}
	if list, err := q.queue.List(ctx, q.root); err != nil || list.SecretSmell {
		t.Errorf("List.SecretSmell na uitzetten = %v, %v", list.SecretSmell, err)
	}
}

func TestWithoutSecretSmellsKeepsTheOthers(t *testing.T) {
	t.Parallel()

	smells := []QueueSmell{{Kind: SmellSecret, File: "a.go"}, {Kind: SmellSkippedTest, File: "b_test.go"}}
	got := withoutSecretSmells(smells)
	if len(got) != 1 || got[0].Kind != SmellSkippedTest || len(smells) != 2 {
		t.Errorf("got %+v, origineel %+v", got, smells)
	}
}

func TestMergeQueueRemembersTheSkipRetestChoice(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()

	if on, err := q.queue.SkipRetest(ctx, q.root); err != nil || on {
		t.Fatalf("standaard: %v, %v", on, err)
	}
	if err := q.queue.SetSkipRetest(ctx, q.root, true); err != nil {
		t.Fatal(err)
	}
	if list, err := q.queue.List(ctx, q.root); err != nil || !list.SkipRetest {
		t.Errorf("List.SkipRetest = %v, %v", list.SkipRetest, err)
	}
}
