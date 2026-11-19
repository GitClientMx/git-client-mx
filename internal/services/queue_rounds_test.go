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
