package services

import (
	"context"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

func (f *fakeTestCommands) NightOnlyTests(repository string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.night[pathKey(repository)], nil
}

func (f *fakeTestCommands) SetNightOnlyTests(repository string, only bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.night == nil {
		f.night = map[string]bool{}
	}
	f.night[pathKey(repository)] = only

	return nil
}

// nightEnv is een wachtrij die alleen 's nachts test, met een klok die de test zelf zet (overdag om 14:00).
func nightEnv(t *testing.T) (*queueEnv, *time.Time) {
	t.Helper()

	q := newQueueEnv(t, nil)
	clock := time.Date(2026, 12, 14, 14, 0, 0, 0, time.Local)
	q.queue.now = func() time.Time { return clock }
	if err := q.queue.SetNightOnly(context.Background(), q.root, true); err != nil {
		t.Fatal(err)
	}

	return q, &clock
}

func TestMergeQueueHoldsAnItemUntilTheNightWindow(t *testing.T) {
	t.Parallel()

	q, clock := nightEnv(t)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "uit one\n")

	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	list, err := q.queue.List(ctx, q.root)
	if err != nil {
		t.Fatal(err)
	}
	item := itemOf(t, list, "one")
	if !list.NightOnly || item.State != QueueWaiting || item.WaitsUntil != "23:00" || item.Rounds != 0 {
		t.Fatalf("overdag wacht het item op het venster: nightOnly=%v item=%+v", list.NightOnly, item)
	}

	// Het venster gaat open; de scheduler maakt de wachtrij wakker.
	*clock = time.Date(2026, 12, 14, 23, 0, 0, 0, time.Local)
	WakeNightQueue(ctx, q.queue, q.root)

	list = q.waitFor("one ready", itemState("one", QueueReady))
	if got := itemOf(t, list, "one").WaitsUntil; got != "" {
		t.Errorf("WaitsUntil = %q, na het begin wacht het item niet meer", got)
	}
}

func TestMergeQueueTestNowOverridesTheWindowForOneItem(t *testing.T) {
	t.Parallel()

	q, _ := nightEnv(t)
	ctx := context.Background()
	one, two := q.create("one"), q.create("two")
	q.commitIn(one, "b.txt", "uit one\n")
	q.commitIn(two, "c.txt", "uit two\n")
	for _, path := range []string{one, two} {
		if err := q.queue.Enqueue(ctx, q.root, path); err != nil {
			t.Fatal(err)
		}
	}

	if err := q.queue.TestNow(ctx, q.root, two); err != nil {
		t.Fatal(err)
	}

	list := q.waitFor("two ready", itemState("two", QueueReady))
	if item := itemOf(t, list, "one"); item.State != QueueWaiting || item.WaitsUntil != "23:00" {
		t.Errorf("alleen het gekozen item begint: %+v", item)
	}
	if err := q.queue.TestNow(ctx, q.root, "/niet/in/de/rij"); err == nil {
		t.Error("een onbekend item geeft een fout")
	}
}

func TestMergeQueueRemembersTheNightChoiceAndReleasesWaitingItems(t *testing.T) {
	t.Parallel()

	q, _ := nightEnv(t)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "uit one\n")
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	if err := q.queue.SetNightOnly(ctx, q.root, false); err != nil {
		t.Fatal(err)
	}
	if list, err := q.queue.List(ctx, q.root); err != nil || list.NightOnly {
		t.Errorf("List.NightOnly = %v, %v; uit na zetten", list.NightOnly, err)
	}
	q.waitFor("one ready", itemState("one", QueueReady))
}

func (f *fakeTestCommands) TestRound(repository string) (settings.TestRound, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.rounds[pathKey(repository)], nil
}

func (f *fakeTestCommands) SetTestRound(repository string, round settings.TestRound) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.rounds == nil {
		f.rounds = map[string]settings.TestRound{}
	}
	f.rounds[pathKey(repository)] = round

	return nil
}
