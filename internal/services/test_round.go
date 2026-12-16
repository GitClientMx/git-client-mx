package services

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/settings"
)

// De geplande testronde op main (roadmap 114): 's nachts, of 's nachts in de eerste nacht van de week, draait de scheduler
// (111) het testcommando van de repository op de HEAD van main, zonder merge. De uitslag komt in de geschiedenis van de
// scheduler. Is hij rood, dan komt er een melding en vraagt de bron de scheduler om de ingebouwde routine "Fix newly
// failing tests" te starten, binnen zijn gewone grenzen: niet gepauzeerd, geen open branch, het maximum aan open
// routine-branches. Het testcommando draait zoals bij de merge-wachtrij (dezelfde omgeving, dezelfde time-out).

// De modi van een testronde.
const (
	TestRoundOff     = ""
	TestRoundNightly = "nightly"
	TestRoundWeekly  = "weekly"
)

// testsNotRunExit is de exitcode waarmee scripts/queue-remote.sh zegt dat het niets heeft kunnen draaien (QUEUE_LOCAL_FALLBACK=0 en de
// thuisserver is uit). Dat is geen rode ronde: er is niets getest, en de herstelroutine hoort er niet van te starten.
const testsNotRunExit = 75

// weeklyNights is na hoeveel nachten een wekelijkse ronde weer aan de beurt is.
const weeklyNights = 7

// De ID's van wat deze bron aan de scheduler voorstelt.
const (
	testRoundItem = "round"
	testFixItem   = "fix"
)

// TestRoundStore is waar de keuze staat: de instellingen van de app.
type TestRoundStore interface {
	TestRound(repository string) (settings.TestRound, error)
	SetTestRound(repository string, round settings.TestRound) error
}

// TestRoundSchedule is de bron van de geplande testronde voor de scheduler.
type TestRoundSchedule struct {
	queue    *MergeQueue
	routines *RoutineService
	fix      *RoutineSchedule
	store    TestRoundStore
	limits   func() ScheduleLimits
	now      func() time.Time

	mu      sync.Mutex
	running map[string]bool
	report  func(ScheduleRecord)
	onRed   func(title, body string)
}

// NewTestRoundSchedule maakt de bron. onRed (mag nil zijn) meldt een rode ronde aan de gebruiker. limits geeft het
// nachtvenster; nil is de standaard.
func NewTestRoundSchedule(queue *MergeQueue, routines *RoutineService, fix *RoutineSchedule, store TestRoundStore, limits func() ScheduleLimits, onRed func(title, body string)) *TestRoundSchedule {
	if limits == nil {
		limits = DefaultScheduleLimits
	}

	return &TestRoundSchedule{queue: queue, routines: routines, fix: fix, store: store, limits: limits, now: time.Now, running: map[string]bool{}, onRed: onRed}
}

// SetReporter zet waar de uitslag van een lopende ronde heen gaat: de geschiedenis van de scheduler.
func (t *TestRoundSchedule) SetReporter(report func(ScheduleRecord)) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.report = report
}

// Name is de naam van de bron in de geschiedenis.
func (*TestRoundSchedule) Name() string { return "test-round" }

// roundDue zegt of de ronde nu aan de beurt is: in het nachtvenster, en nog niet in deze nacht (nightly) of minder dan
// weeklyNights nachten geleden (weekly). Een nacht waarin de ronde het al probeerde maar niets kon draaien, telt ook als
// geweest: de volgende poging is de volgende nacht.
func roundDue(round settings.TestRound, now time.Time, window NightWindow) bool {
	night, in := window.contains(now)
	if !in || round.Mode == TestRoundOff || round.LastNight == night || round.TriedNight == night {
		return false
	}
	if round.LastNight == "" || round.Mode == TestRoundNightly {
		return true
	}

	last, err := time.ParseInLocation(time.DateOnly, round.LastNight, time.Local)
	current, errNow := time.ParseInLocation(time.DateOnly, night, time.Local)

	return err != nil || errNow != nil || !current.Before(last.AddDate(0, 0, weeklyNights))
}

// Due stelt de ronde zelf voor als hij aan de beurt is, en het herstellen van een rode ronde als de routine kan starten.
func (t *TestRoundSchedule) Due(ctx context.Context, root string) ([]ScheduledItem, error) {
	main, err := t.queue.workspace.mainWorktree(ctx, root)
	if err != nil {
		return nil, err
	}
	round, err := t.store.TestRound(main)
	if err != nil || round.Mode == TestRoundOff {
		return nil, toError(err)
	}

	var due []ScheduledItem
	t.mu.Lock()
	running := t.running[main]
	t.mu.Unlock()

	if round.Red && t.fixCanStart(ctx, root) {
		due = append(due, ScheduledItem{ID: testFixItem, Title: "Fix newly failing tests after the red test round", Agents: 1})
	}
	if command, _ := t.queue.testCommand(main); !running && command != "" && roundDue(round, t.now(), t.limits().Window) { //nolint:errcheck // Zonder instellingen: geen testcommando, dus geen ronde.
		due = append(due, ScheduledItem{ID: testRoundItem, Title: "Test round on main", Agents: 0})
	}

	return due, nil
}

// fixCanStart zegt of de routine "Fix newly failing tests" nu mag starten.
func (t *TestRoundSchedule) fixCanStart(ctx context.Context, root string) bool {
	list, err := t.routines.List(ctx, root)
	if err != nil {
		return false
	}
	for _, routine := range list.Routines {
		if routine.ID == BuiltinRoutineTests {
			return routine.CanRun
		}
	}

	return false
}

// Start doet wat Due voorstelde. De ronde loopt op de achtergrond: de scheduler wacht er niet op, en de uitslag gaat
// naar de reporter.
func (t *TestRoundSchedule) Start(ctx context.Context, root, id string) (ScheduleLaunch, error) {
	main, err := t.queue.workspace.mainWorktree(ctx, root)
	if err != nil {
		return ScheduleLaunch{}, err
	}

	if id == testFixItem {
		// Rood blijft staan tot de routine echt loopt: een start die mislukt, probeert de scheduler na zijn wachttijd opnieuw.
		launch, err := t.fix.Start(ctx, root, BuiltinRoutineTests)
		if err == nil || len(launch.Paths) > 0 {
			t.settle(main, func(round *settings.TestRound) { round.Red = false })
		}

		return launch, err
	}

	head, err := t.queue.workspace.git.Head(ctx, main)
	if err != nil {
		return ScheduleLaunch{}, toError(err)
	}
	round, err := t.store.TestRound(main)
	if err != nil {
		return ScheduleLaunch{}, toError(err)
	}
	previousNight := round.LastNight
	// De nacht telt vanaf het begin: een herstart van de app midden in de ronde start er geen tweede.
	round.LastNight, _ = t.limits().Window.contains(t.now())
	if err := t.store.SetTestRound(main, round); err != nil {
		return ScheduleLaunch{}, toError(err)
	}

	t.mu.Lock()
	t.running[main] = true
	t.mu.Unlock()
	go t.runRound(root, main, head.Commit, previousNight)

	return ScheduleLaunch{}, nil
}

// runRound draait de tests en legt de uitslag vast.
func (t *TestRoundSchedule) runRound(root, main, commit, previousNight string) {
	record := ScheduleRecord{At: t.now(), Root: root, Source: t.Name(), ID: testRoundItem, Title: "Test round on main", Result: ScheduleTestPassed}

	test, err := t.queue.testCommit(context.Background(), root, commit)
	switch {
	case err != nil:
		record.Result, record.Detail = ScheduleFailed, err.Error()
	case test == nil:
		record.Result, record.Detail = ScheduleFailed, "there is no test command"
	case notRun(test):
		record.Result, record.Detail = ScheduleTestNotRun, notRunReason(test)
	case !test.Passed:
		record.Result, record.Detail = ScheduleTestRed, redDetail(test)
	}

	// Rood staat bij de instellingen en niet in het geheugen: na een herstart van de app start de herstelroutine nog.
	t.settle(main, func(round *settings.TestRound) {
		round.Red = record.Result == ScheduleTestRed
		if record.Result == ScheduleTestNotRun {
			retryNextNight(round, previousNight)
		}
	})

	t.mu.Lock()
	t.running[main] = false
	report := t.report
	t.mu.Unlock()

	if report != nil {
		report(record)
	}
	if record.Result == ScheduleTestRed && t.onRed != nil {
		t.onRed("The tests on main are red", record.Detail)
	}
}

// notRun zegt of het testcommando zelf meldde dat het niets kon draaien.
func notRun(test *QueueTest) bool {
	return test.ExitCode == testsNotRunExit && !test.Passed && strings.Contains(test.Output, "GEEN TESTS GEDRAAID")
}

// notRunReason is de reden uit de uitvoer van het testcommando, zonder het voorvoegsel.
func notRunReason(test *QueueTest) string {
	for _, line := range strings.Split(test.Output, "\n") {
		if reason, found := strings.CutPrefix(strings.TrimSpace(line), "==> GEEN TESTS GEDRAAID:"); found {
			return strings.TrimSpace(reason)
		}
	}

	return "the test command could not run the tests"
}

// retryNextNight zet de laatste nacht terug op wat hij was, zodat een wekelijkse ronde die niet liep de volgende nacht opnieuw
// aan de beurt is in plaats van pas over een week. De nacht van de poging blijft als TriedNight staan: anders is de ronde
// de volgende tik alweer aan de beurt, zolang het venster open is. Een nachtelijkse ronde probeert het sowieso de volgende
// nacht weer.
func retryNextNight(round *settings.TestRound, previousNight string) {
	if round.Mode != TestRoundWeekly {
		return
	}
	round.TriedNight, round.LastNight = round.LastNight, previousNight
}

// settle past de bewaarde stand van de ronde aan. Een fout daarbij is geen reden om de uitslag niet te melden.
func (t *TestRoundSchedule) settle(main string, edit func(round *settings.TestRound)) {
	round, err := t.store.TestRound(main)
	if err != nil {
		slog.Warn("scheduler: stand van de testronde lezen", "error", err)

		return
	}
	edit(&round)
	if err := t.store.SetTestRound(main, round); err != nil {
		slog.Warn("scheduler: stand van de testronde bewaren", "error", err)
	}
}

// redDetail zegt in een zin wat er rood was.
func redDetail(test *QueueTest) string {
	if test.TimedOut {
		return fmt.Sprintf("%q timed out", test.Command)
	}

	return fmt.Sprintf("%q failed with exit code %d", test.Command, test.ExitCode)
}

// Upcoming is het begin van de eerstvolgende testronde: de eerstvolgende nacht waarin hij aan de beurt is.
func (t *TestRoundSchedule) Upcoming(ctx context.Context, root string, now time.Time) []ScheduleForecast {
	main, err := t.queue.workspace.mainWorktree(ctx, root)
	if err != nil {
		return nil
	}
	round, err := t.store.TestRound(main)
	if err != nil || round.Mode == TestRoundOff {
		return nil
	}

	// Hoogstens acht nachten vooruit: een wekelijkse ronde is dan aan de beurt. Elke stap is het eerstvolgende begin van het
	// venster na de vorige: na middernacht in een open venster is dat vanavond, niet morgenavond.
	window := t.limits().Window
	start := window.nextStart(now)
	for range weeklyNights + 1 {
		if roundDue(round, start, window) {
			return []ScheduleForecast{{At: start, ID: testRoundItem, Title: "Test round on main"}}
		}

		next := window.startOf(start)
		if !next.After(start) {
			next = next.AddDate(0, 0, 1)
		}
		start = next
	}

	return nil
}
