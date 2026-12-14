package services

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

func TestRoundDue(t *testing.T) {
	t.Parallel()

	nightly := settings.TestRound{Mode: TestRoundNightly, LastNight: "2026-12-14"}
	weekly := settings.TestRound{Mode: TestRoundWeekly, LastNight: "2026-12-07"}

	cases := []struct {
		name  string
		round settings.TestRound
		now   time.Time
		want  bool
	}{
		{"uit", settings.TestRound{}, at(15, 1, 0), false},
		{"overdag nooit", settings.TestRound{Mode: TestRoundNightly}, at(15, 12, 0), false},
		{"de eerste keer meteen in het venster", settings.TestRound{Mode: TestRoundNightly}, at(15, 1, 0), true},
		{"nachtelijks: dezelfde nacht niet twee keer", nightly, at(15, 1, 0), false},
		{"nachtelijks: de volgende nacht", nightly, at(15, 23, 30), true},
		{"wekelijks: na zes nachten nog niet", weekly, at(13, 23, 30), false},
		{"wekelijks: na zeven nachten wel", weekly, at(14, 23, 30), true},
	}
	for _, c := range cases {
		if got := roundDue(c.round, c.now, DefaultNightWindow); got != c.want {
			t.Errorf("%s: roundDue = %v, want %v", c.name, got, c.want)
		}
	}
}

// roundEnv is een merge-wachtrij met een testcommando, de routines, en de bron met een klok midden in de nacht.
type roundEnv struct {
	*queueEnv
	schedule *TestRoundSchedule
	records  chan ScheduleRecord
	reds     chan string
}

func newRoundEnv(t *testing.T, command string) *roundEnv {
	t.Helper()

	q := newQueueEnv(t, nil)
	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	routines := NewRoutineService(q.workspace, store, store, store, q.service, q.statuses, nil)
	e := &roundEnv{queueEnv: q, records: make(chan ScheduleRecord, 2), reds: make(chan string, 2)}
	e.schedule = NewTestRoundSchedule(q.queue, routines, NewRoutineSchedule(routines, q.service, nil), q.tests, nil, func(title, _ string) { e.reds <- title })
	e.schedule.now = func() time.Time { return at(15, 1, 0) }
	e.schedule.SetReporter(func(record ScheduleRecord) { e.records <- record })

	if err := q.tests.SetTestCommand(q.root, command); err != nil {
		t.Fatal(err)
	}
	if err := q.tests.SetTestRound(q.root, settings.TestRound{Mode: TestRoundNightly}); err != nil {
		t.Fatal(err)
	}

	return e
}

func (e *roundEnv) due() []string {
	e.t.Helper()

	items, err := e.schedule.Due(context.Background(), e.root)
	if err != nil {
		e.t.Fatal(err)
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}

	return ids
}

func (e *roundEnv) round() ScheduleRecord {
	e.t.Helper()

	if _, err := e.schedule.Start(context.Background(), e.root, testRoundItem); err != nil {
		e.t.Fatal(err)
	}
	select {
	case record := <-e.records:
		return record
	case <-time.After(30 * time.Second):
		e.t.Fatal("de testronde gaf geen uitslag")
	}

	return ScheduleRecord{}
}

func TestTestRoundPassesQuietly(t *testing.T) {
	t.Parallel()

	e := newRoundEnv(t, "exit 0")
	if got := e.due(); len(got) != 1 || got[0] != testRoundItem {
		t.Fatalf("Due = %v, alleen de ronde", got)
	}

	record := e.round()
	if record.Result != ScheduleTestPassed || record.Source != "test-round" {
		t.Fatalf("uitslag = %+v", record)
	}
	if got := e.due(); len(got) != 0 {
		t.Errorf("in dezelfde nacht komt er geen tweede ronde, en bij groen geen herstel: %v", got)
	}
	select {
	case title := <-e.reds:
		t.Errorf("groen geeft geen melding: %q", title)
	default:
	}
}

func TestTestRoundRedOffersTheFixRoutineOnce(t *testing.T) {
	t.Parallel()

	e := newRoundEnv(t, "exit 3")
	record := e.round()

	if record.Result != ScheduleTestRed || record.Detail == "" {
		t.Fatalf("uitslag = %+v", record)
	}
	select {
	case title := <-e.reds:
		if title != "The tests on main are red" {
			t.Errorf("melding = %q", title)
		}
	case <-time.After(time.Second):
		t.Fatal("rood geeft een melding")
	}
	if got := e.due(); len(got) != 1 || got[0] != testFixItem {
		t.Fatalf("Due = %v, na rood de herstelroutine en geen tweede ronde", got)
	}

	// Een routine die niet mag starten (gepauzeerd), wordt niet voorgesteld.
	if err := e.schedule.routines.Pause(context.Background(), e.root, BuiltinRoutineTests); err != nil {
		t.Fatal(err)
	}
	if got := e.due(); len(got) != 0 {
		t.Errorf("een gepauzeerde routine start niet: %v", got)
	}
}

func TestTestRoundNeedsATestCommandAndAMode(t *testing.T) {
	t.Parallel()

	e := newRoundEnv(t, "")
	if got := e.due(); len(got) != 0 {
		t.Errorf("zonder testcommando geen ronde: %v", got)
	}

	if err := e.tests.SetTestCommand(e.root, "exit 0"); err != nil {
		t.Fatal(err)
	}
	if err := e.tests.SetTestRound(e.root, settings.TestRound{}); err != nil {
		t.Fatal(err)
	}
	if got := e.due(); len(got) != 0 {
		t.Errorf("uit is uit: %v", got)
	}
}

func TestMergeQueueRemembersTheTestRoundMode(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()

	if mode, err := q.queue.TestRoundMode(ctx, q.root); err != nil || mode != TestRoundOff {
		t.Fatalf("TestRoundMode = %q, %v; standaard uit", mode, err)
	}
	if err := q.queue.SetTestRoundMode(ctx, q.root, TestRoundWeekly); err != nil {
		t.Fatal(err)
	}
	if list, err := q.queue.List(ctx, q.root); err != nil || list.TestRound != TestRoundWeekly {
		t.Errorf("de lijst zegt %q, %v; want weekly", list.TestRound, err)
	}
	if err := q.queue.SetTestRoundMode(ctx, q.root, "hourly"); err == nil {
		t.Error("een onbekende modus geeft een fout")
	}
}

// notRunCommand is een testcommando dat zegt wat scripts/queue-remote.sh zegt als de thuisserver uit is en lokaal draaien niet mag.
func notRunCommand() string {
	return `echo "==> GEEN TESTS GEDRAAID: de thuisserver is niet bereikbaar"; exit 75`
}

func TestTestRoundNotRunIsNotRed(t *testing.T) {
	t.Parallel()

	e := newRoundEnv(t, notRunCommand())
	record := e.round()

	if record.Result != ScheduleTestNotRun || record.Detail != "de thuisserver is niet bereikbaar" {
		t.Fatalf("uitslag = %+v", record)
	}
	select {
	case title := <-e.reds:
		t.Errorf("niet gedraaid geeft geen rode melding: %q", title)
	default:
	}
	if got := e.due(); len(got) != 0 {
		t.Errorf("geen herstelroutine na een ronde die niet liep, en nachtelijks pas de volgende nacht weer: %v", got)
	}
}

func TestTestRoundNotRunRetriesAWeeklyRoundTheNextNight(t *testing.T) {
	t.Parallel()

	e := newRoundEnv(t, notRunCommand())
	if err := e.tests.SetTestRound(e.root, settings.TestRound{Mode: TestRoundWeekly, LastNight: "2026-12-07"}); err != nil {
		t.Fatal(err)
	}
	e.schedule.now = func() time.Time { return at(15, 1, 0) }

	if record := e.round(); record.Result != ScheduleTestNotRun {
		t.Fatalf("uitslag = %+v", record)
	}

	round, _ := e.tests.TestRound(e.root)
	if round.LastNight != "2026-12-07" {
		t.Errorf("LastNight = %q; een wekelijkse ronde die niet liep blijft aan de beurt", round.LastNight)
	}
}

func TestTestRoundOtherExitCodeStaysRed(t *testing.T) {
	t.Parallel()

	// Code 75 zonder de tekst van het script is gewoon een falende test.
	e := newRoundEnv(t, "exit 75")

	if record := e.round(); record.Result != ScheduleTestRed {
		t.Errorf("uitslag = %+v", record)
	}
}
