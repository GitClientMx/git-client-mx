package services

import (
	"context"
	"testing"
)

// TestMergeQueueCountsTestRounds: elke keer dat de wachtrij een branch klaarzet, telt als ronde,
// ook als hij opnieuw begint omdat de basis verschoof of na Retry. Best-of-N vergelijkt daarmee
// hoeveel rondes een poging nodig had.
func TestMergeQueueCountsTestRounds(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")

	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	if got := itemOf(t, q.waitFor("klaar", itemState("one", QueueReady)), "one").Rounds; got != 1 {
		t.Errorf("rondes na de eerste keer = %d", got)
	}

	// De basis verschuift: een tweede ronde.
	q.commit("d.txt", "d\n")
	q.waitFor("opnieuw klaar", func(list MergeQueueList) bool {
		item := itemOf(t, list, "one")

		return item.State == QueueReady && item.Rounds == 2
	})

	// Retry: een derde.
	if err := q.queue.Retry(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("voor de derde keer klaar", func(list MergeQueueList) bool {
		item := itemOf(t, list, "one")

		return item.State == QueueReady && item.Rounds == 3
	})
}

// TestMergeQueueKeepsTheTipOfEveryRound: de wachtrij onthoudt de tip per ronde, maar een ronde met dezelfde tip (de basis
// verschoof, of Retry zonder nieuwe commit) komt er niet nog eens bij.
func TestMergeQueueKeepsTheTipOfEveryRound(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")

	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	first := itemOf(t, q.waitFor("klaar", itemState("one", QueueReady)), "one")
	if len(first.RoundTips) != 1 || first.RoundTips[0] != first.Head {
		t.Fatalf("tips na ronde 1 = %v, kop = %s", first.RoundTips, first.Head)
	}

	// Een tweede ronde zonder nieuwe commit: dezelfde tip.
	if err := q.queue.Retry(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("ronde 2", func(list MergeQueueList) bool {
		item := itemOf(t, list, "one")

		return item.State == QueueReady && item.Rounds == 2
	})
	// En een commit erbij: een nieuwe tip, met de oude ervoor.
	q.commitIn(one, "c.txt", "c\n")
	if err := q.queue.Retry(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	last := itemOf(t, q.waitFor("ronde 3", func(list MergeQueueList) bool {
		item := itemOf(t, list, "one")

		return item.State == QueueReady && item.Rounds == 3
	}), "one")
	if len(last.RoundTips) != 2 || last.RoundTips[0] != first.Head || last.RoundTips[1] != last.Head || last.Head == first.Head {
		t.Errorf("tips = %v, eerste kop %s, laatste kop %s", last.RoundTips, first.Head, last.Head)
	}
}

func TestWithRoundTipKeepsAtMostTheNewestOnes(t *testing.T) {
	t.Parallel()

	var tips []string
	for i := range maxRoundTips + 5 {
		tips = withRoundTip(tips, string(rune('a'+i%26))+string(rune('A'+i/26)))
	}
	if len(tips) != maxRoundTips || tips[len(tips)-1] != "yA" {
		t.Errorf("tips = %v", tips)
	}
	if again := withRoundTip(tips, tips[len(tips)-1]); len(again) != maxRoundTips {
		t.Errorf("dezelfde tip nog eens: %d", len(again))
	}
}
