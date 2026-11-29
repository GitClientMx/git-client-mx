package services

import (
	"context"
	"testing"
	"time"
)

// watchService is een ForgeService met een poller die in milliseconden vraagt, en een notifier die de meldingen telt.
func watchService(e *env, f *requestForge) (*ForgeService, *fakeNotifier) {
	notifier := &fakeNotifier{}
	service := requestService(e, f, "")
	service.notifier = notifier
	service.poll = activityPoll{running: 10 * time.Millisecond, idle: 10 * time.Millisecond, boosted: 10 * time.Millisecond, boost: time.Minute}

	return service, notifier
}

func (f *requestForge) setTasks(tasks string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.tasks = tasks
}

func TestWatchActivityMeldsTheFirstAnswerAndOnlyChangesAfterThat(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.tasks, f.issues, f.open = activityTasks, activityIssues, activityPulls
	e, _ := requestRepo(t, f)
	service, notifier := watchService(e, f)

	if err := service.WatchActivity(e.root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { service.UnwatchActivity(e.root) })

	notifier.waitForMore(0, 5*time.Second)
	if notifier.count() != 1 {
		t.Fatalf("na de eerste vraag %d meldingen, want 1", notifier.count())
	}
	if got, _ := notifier.events[0].(ForgeChanged); got.Root != e.root {
		t.Errorf("melding = %+v, want root %q", notifier.events[0], e.root)
	}

	// Zonder verandering blijft het stil, ook al vraagt de poller steeds opnieuw.
	time.Sleep(150 * time.Millisecond)
	if notifier.count() != 1 {
		t.Errorf("%d meldingen zonder verandering, want 1", notifier.count())
	}

	f.setTasks(`{"workflow_runs":[{"name":"Go","status":"success","head_sha":"aaa","head_branch":"main","url":"https://forge.example/team/app/actions/runs/2","workflow_id":"ci.yml","event":"push"}]}`)
	notifier.waitForMore(1, 5*time.Second)
	if notifier.count() != 2 {
		t.Errorf("na een verandering %d meldingen, want 2", notifier.count())
	}
}

func TestWatchActivityStopsAfterUnwatch(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.tasks, f.issues, f.open = activityTasks, activityIssues, activityPulls
	e, _ := requestRepo(t, f)
	service, notifier := watchService(e, f)

	if err := service.WatchActivity(e.root); err != nil {
		t.Fatal(err)
	}
	// Een tweede Watch voor dezelfde repository start geen tweede poller.
	if err := service.WatchActivity(e.root); err != nil {
		t.Fatal(err)
	}
	notifier.waitForMore(0, 5*time.Second)
	service.UnwatchActivity(e.root)

	// Een vraag kan nog onderweg zijn; wacht tot het stil is en kijk dan of het stil blijft.
	time.Sleep(100 * time.Millisecond)
	f.mu.Lock()
	asked := f.listed
	f.mu.Unlock()
	time.Sleep(150 * time.Millisecond)
	f.mu.Lock()
	later := f.listed
	f.mu.Unlock()

	if later != asked {
		t.Errorf("de forge kreeg na Unwatch nog %d vragen", later-asked)
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	if len(service.watches) != 0 {
		t.Errorf("watches = %d, want 0", len(service.watches))
	}
}

func TestWatchActivityOfAnUnknownRepositoryFails(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	e, _ := requestRepo(t, f)
	service, _ := watchService(e, f)

	if err := service.WatchActivity(t.TempDir()); err == nil {
		t.Error("WatchActivity van een map die geen geopende repository is gaf geen fout")
	}
}

func TestBoostActivityWakesThePollerAndSpeedsItUp(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.tasks, f.issues, f.open = activityTasks, activityIssues, activityPulls
	e, _ := requestRepo(t, f)
	service, notifier := watchService(e, f)
	// Rustig: zonder boost vraagt de poller pas na een uur opnieuw.
	service.poll = activityPoll{running: time.Hour, idle: time.Hour, boosted: 10 * time.Millisecond, boost: time.Minute}

	if err := service.WatchActivity(e.root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { service.UnwatchActivity(e.root) })
	notifier.waitForMore(0, 5*time.Second)

	f.setTasks(`{"workflow_runs":[{"name":"Go","status":"success","head_sha":"aaa","head_branch":"main","url":"https://forge.example/team/app/actions/runs/2","workflow_id":"ci.yml","event":"push"}]}`)
	service.BoostActivity(e.root)

	notifier.waitForMore(1, 5*time.Second)
	if notifier.count() != 2 {
		t.Errorf("na een boost %d meldingen, want 2: de poller werd niet wakker", notifier.count())
	}
}

func TestBoostActivityWithoutAPollerDoesNothing(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	e, _ := requestRepo(t, f)
	service, _ := watchService(e, f)

	service.BoostActivity(e.root)

	service.mu.Lock()
	defer service.mu.Unlock()
	if len(service.watches) != 0 {
		t.Errorf("watches = %d, want 0", len(service.watches))
	}
}

func TestFreshActivityIgnoresTheCache(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.tasks, f.issues, f.open = activityTasks, activityIssues, activityPulls
	e, _ := requestRepo(t, f)
	service := requestService(e, f, "")

	if _, err := service.repositoryActivity(context.Background(), e.root, false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.repositoryActivity(context.Background(), e.root, true); err != nil {
		t.Fatal(err)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listed != 4 {
		t.Errorf("de forge kreeg %d vragen om issues en taken, want 4 (twee keer elk: ook de verse vraag ging erheen)", f.listed)
	}
}

// Een schrijfactie laat de poller meteen opnieuw vragen, ook als hij een uur pauzeert: de forge loopt een paar seconden
// achter (GitHub toonde een nieuwe issue pas na zo'n vijf seconden), dus het antwoord van meteen erna kan de wijziging
// missen. Zonder dit zag de gebruiker een nieuwe issue pas na het einde van de pauze.
func TestAWriteActionMakesThePollerAskAgainAtOnce(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.issues = activityIssues
	e, _ := requestRepo(t, f)
	notifier := &fakeNotifier{}
	service := requestService(e, f, "geheim")
	service.notifier = notifier
	service.poll = activityPoll{running: time.Hour, idle: time.Hour, boosted: 10 * time.Millisecond, boost: time.Minute}

	if err := service.WatchActivity(e.root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { service.UnwatchActivity(e.root) })
	notifier.waitForMore(0, 5*time.Second)

	// De forge heeft de issue intussen gesloten; zonder boost hoort de poller dat pas na een uur.
	f.mu.Lock()
	f.issues = "[]"
	f.mu.Unlock()

	if _, err := service.CloseIssue(context.Background(), e.root, 7, ""); err != nil {
		t.Fatal(err)
	}

	notifier.waitForMore(1, 5*time.Second)
	if notifier.count() != 2 {
		t.Errorf("na een schrijfactie %d meldingen, want 2: de poller vroeg niet opnieuw", notifier.count())
	}
}
