package services

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

func TestNightWindowContains(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		window NightWindow
		hour   int
		night  string
		in     bool
	}{
		{"over middernacht, voor middernacht", NightWindow{22, 5}, 23, "2026-12-15", true},
		{"over middernacht, na middernacht", NightWindow{22, 5}, 4, "2026-12-14", true},
		{"over middernacht, op het eind", NightWindow{22, 5}, 5, "", false},
		{"overdag binnen het venster", NightWindow{1, 5}, 3, "2026-12-15", true},
		{"overdag voor het venster", NightWindow{1, 5}, 0, "", false},
		{"overdag op het eind", NightWindow{1, 5}, 5, "", false},
	}
	for _, c := range cases {
		if night, in := c.window.contains(at(15, c.hour, 30)); night != c.night || in != c.in {
			t.Errorf("%s: contains = %q, %v; want %q, %v", c.name, night, in, c.night, c.in)
		}
	}
}

func TestNightWindowNextStart(t *testing.T) {
	t.Parallel()

	window := NightWindow{Start: 1, End: 5}

	if next := window.nextStart(at(15, 12, 0)); !next.Equal(at(16, 1, 0)) {
		t.Errorf("na het venster van vandaag begint het morgen: %v", next)
	}
	if next := window.nextStart(at(15, 0, 30)); !next.Equal(at(15, 1, 0)) {
		t.Errorf("voor het venster begint het vandaag: %v", next)
	}
	if next := window.nextStart(at(15, 3, 0)); !next.Equal(at(15, 3, 0)) {
		t.Errorf("binnen het venster is het nu: %v", next)
	}
	if label := (NightWindow{Start: 7}).startLabel(); label != "07:00" {
		t.Errorf("startLabel = %q", label)
	}
}

func TestLimitsOfFillsTheDefaults(t *testing.T) {
	t.Parallel()

	if got := limitsOf(settings.ScheduleLimits{}); got != DefaultScheduleLimits() {
		t.Errorf("leeg = %+v, want de standaard", got)
	}

	got := limitsOf(settings.ScheduleLimits{MaxAgents: 4, DailyCap: 99, NightStart: 1, NightEnd: 5, NightStarts: 3})
	want := ScheduleLimits{MaxAgents: 4, DailyCap: MaxScheduleDailyCap, Window: NightWindow{1, 5}, NightStarts: 3}
	if got != want {
		t.Errorf("limitsOf = %+v, want %+v", got, want)
	}

	// Een venster met gelijk begin en eind of buiten de dag is onzin: dan de standaard.
	if got := limitsOf(settings.ScheduleLimits{NightStart: 3, NightEnd: 3}); got.Window != DefaultNightWindow {
		t.Errorf("gelijk begin en eind: %+v", got.Window)
	}
	if got := limitsOf(settings.ScheduleLimits{NightStart: 25, NightEnd: 3}); got.Window != DefaultNightWindow {
		t.Errorf("buiten de dag: %+v", got.Window)
	}
}

func TestScheduleSettingsServiceValidatesAndRemembers(t *testing.T) {
	t.Parallel()

	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	service := NewScheduleSettingsService(store)
	ctx := context.Background()

	if got, err := service.Limits(ctx); err != nil || got != DefaultScheduleLimits() {
		t.Fatalf("Limits = %+v, %v; standaard", got, err)
	}

	valid := ScheduleLimits{MaxAgents: 3, DailyCap: 20, Window: NightWindow{Start: 0, End: 7}, NightStarts: 4}
	if err := service.SetLimits(ctx, valid); err != nil {
		t.Fatal(err)
	}
	if got, _ := service.Limits(ctx); got != valid {
		t.Errorf("Limits = %+v, want %+v (een venster dat om 0:00 begint is geldig)", got, valid)
	}

	for name, bad := range map[string]ScheduleLimits{
		"geen agents":           {MaxAgents: 0, DailyCap: 5, Window: DefaultNightWindow, NightStarts: 1},
		"te veel agents":        {MaxAgents: MaxScheduledAgentsLimit + 1, DailyCap: 5, Window: DefaultNightWindow, NightStarts: 1},
		"geen dagplafond":       {MaxAgents: 1, DailyCap: 0, Window: DefaultNightWindow, NightStarts: 1},
		"geen nachtplekken":     {MaxAgents: 1, DailyCap: 5, Window: DefaultNightWindow, NightStarts: 0},
		"venster buiten de dag": {MaxAgents: 1, DailyCap: 5, Window: NightWindow{Start: 24, End: 3}, NightStarts: 1},
		"venster van nul uur":   {MaxAgents: 1, DailyCap: 5, Window: NightWindow{Start: 4, End: 4}, NightStarts: 1},
	} {
		if err := service.SetLimits(ctx, bad); err == nil {
			t.Errorf("%s moet geweigerd worden", name)
		}
	}
	if got, _ := service.Limits(ctx); got != valid {
		t.Errorf("een geweigerde wijziging mag niets veranderen: %+v", got)
	}
}

func TestScheduleUsesTheLimitsOfTheMoment(t *testing.T) {
	t.Parallel()

	e := newScheduleEnv(item("a"), item("b"), item("c"))
	max := 1
	e.options.Limits = func() ScheduleLimits { return ScheduleLimits{MaxAgents: max} }
	e.tick()

	if len(e.source.started) != 1 {
		t.Fatalf("met een limiet van 1: %v", e.source.started)
	}

	max = 3
	e.tick()
	if len(e.source.started) != 3 {
		t.Errorf("een hogere limiet geldt bij de volgende tik: %v", e.source.started)
	}
	if got := e.Overview(context.Background(), "").Max; got != 3 {
		t.Errorf("het overzicht noemt de limiet van nu: %d", got)
	}
}

func TestTaskScheduleFollowsTheNightWindowAndStartsPerNight(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	queue, _ := newQueueService(w)
	ctx := context.Background()
	limits := ScheduleLimits{Window: NightWindow{Start: 13, End: 15}, NightStarts: 1}
	schedule := NewTaskSchedule(queue, w.service, func() ScheduleLimits { return limits })
	schedule.now = func() time.Time { return at(15, 14, 0) }

	if _, err := queue.Add(ctx, w.root, TaskInput{Title: "Night", Task: "In the window", Attempts: 1, StartAt: StartAtWindow}); err != nil {
		t.Fatal(err)
	}
	if due, _ := schedule.Due(ctx, w.root); len(due) != 1 {
		t.Fatalf("14:00 valt in een venster van 13 tot 15: %+v", due)
	}

	schedule.now = func() time.Time { return at(15, 16, 0) }
	if due, _ := schedule.Due(ctx, w.root); len(due) != 0 {
		t.Errorf("16:00 valt erbuiten: %+v", due)
	}
}

func TestScheduleHistorySurvivesARestart(t *testing.T) {
	t.Parallel()

	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	e := newScheduleEnv(item("a"))
	e.options.Log = store
	var summaries []string
	e.options.Summarize = func(_, body string) { summaries = append(summaries, body) }
	e.tick()

	// Na 08:00 komt de samenvatting, en die wordt onthouden.
	e.clock = at(15, 8, 5)
	e.tick()
	if len(summaries) != 1 {
		t.Fatalf("samenvatting = %v", summaries)
	}

	// Een nieuwe scheduler met dezelfde instellingen, zoals na een herstart van de app.
	again := newScheduleEnv(item("a"))
	again.options.Log = store
	again.restore()
	again.options.Summarize = func(_, body string) { summaries = append(summaries, body) }
	again.clock = at(15, 9, 0)

	history := again.History()
	if len(history) != 2 || history[0].Result != ScheduleStarted || history[0].Title != "Routine a" || !history[0].At.Equal(at(15, 8, 5)) {
		t.Fatalf("de geschiedenis komt terug: %+v", history)
	}
	again.tick()
	if len(summaries) != 1 {
		t.Errorf("dezelfde ochtend geen tweede samenvatting na een herstart: %v", summaries)
	}
}

func TestScheduleDailyCapSurvivesARestart(t *testing.T) {
	t.Parallel()

	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	e := newScheduleEnv(item("a"))
	e.options.Log = store
	e.options.DailyCap = 2
	e.tick()
	e.tick()
	if len(e.source.started) != 2 {
		t.Fatalf("twee starts tot het plafond: %v", e.source.started)
	}

	// Een nieuwe scheduler met dezelfde instellingen, zoals na een herstart van de app: de agents van daarnet lopen niet meer.
	again := newScheduleEnv(item("a"))
	again.options.Log = store
	again.options.DailyCap = 2
	again.restore()
	again.tick()
	if len(again.source.started) != 0 {
		t.Fatalf("het plafond van vandaag is al bereikt: %v", again.source.started)
	}

	again.advance(24 * time.Hour)
	again.tick()
	if len(again.source.started) != 1 {
		t.Errorf("de volgende dag begint de teller opnieuw: %v", again.source.started)
	}
}

func TestScheduleHistoryKeepsTheNewest(t *testing.T) {
	t.Parallel()

	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	runs := make([]settings.ScheduleRun, 0, maxScheduleHistory+5)
	for i := range maxScheduleHistory + 5 {
		runs = append(runs, settings.ScheduleRun{At: at(14, 3, 0).Add(time.Duration(i) * time.Minute), ID: "x", Result: ScheduleStarted})
	}
	if err := store.SetScheduleLog(settings.ScheduleLog{Runs: runs}); err != nil {
		t.Fatal(err)
	}

	e := newScheduleEnv()
	e.options.Log = store
	e.restore()

	history := e.History()
	if len(history) != maxScheduleHistory || !history[0].At.Equal(runs[len(runs)-1].At) {
		t.Errorf("%d uitkomsten, de nieuwste eerst: %v", len(history), history[0].At)
	}
}

func TestRoutineScheduleOffersThePublishRoutineOnlyWhenAllowed(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	ctx := context.Background()
	if err := r.service.SetSchedule(ctx, r.root, BuiltinRoutinePublish, ScheduleDaily); err != nil {
		t.Fatal(err)
	}
	// De health-routine heeft een ritme van zichzelf; hier gaat het alleen om de publiceerroutine.
	if err := r.service.SetSchedule(ctx, r.root, BuiltinRoutineHealth, ScheduleManual); err != nil {
		t.Fatal(err)
	}
	r.clock = r.clock.Add(2 * dailyInterval)

	allowed := false
	schedule := NewRoutineSchedule(r.service, r.worktreeEnv.service, func() ScheduleLimits { return ScheduleLimits{PublishByItself: allowed} })

	due, err := schedule.Due(ctx, r.root)
	if err != nil || len(due) != 0 {
		t.Fatalf("zonder toestemming staat de publiceerroutine er niet bij: %+v, %v", due, err)
	}
	if upcoming := schedule.Upcoming(ctx, r.root, r.clock); len(upcoming) != 0 {
		t.Errorf("en wordt ook niet gepland: %+v", upcoming)
	}

	allowed = true
	due, err = schedule.Due(ctx, r.root)
	if err != nil || len(due) != 1 || due[0].ID != BuiltinRoutinePublish {
		t.Errorf("met toestemming wel: %+v, %v", due, err)
	}
}

func TestRoutineScheduleReportsWhatIsBlocked(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	ctx := context.Background()
	allowed := false
	schedule := NewRoutineSchedule(r.service, r.worktreeEnv.service, func() ScheduleLimits { return ScheduleLimits{PublishByItself: allowed} })

	if blocked := schedule.Blocked(ctx, r.root); len(blocked) != 0 {
		t.Fatalf("zonder ritme is niets geblokkeerd: %v", blocked)
	}

	if err := r.service.SetSchedule(ctx, r.root, BuiltinRoutinePublish, "daily@13:00"); err != nil {
		t.Fatal(err)
	}
	if blocked := schedule.Blocked(ctx, r.root); len(blocked) != 1 || blocked[0] != "Publish to GitHub and Codeberg" {
		t.Errorf("de publiceerroutine met een ritme maar zonder toestemming is geblokkeerd: %v", blocked)
	}

	allowed = true
	if blocked := schedule.Blocked(ctx, r.root); len(blocked) != 0 {
		t.Errorf("met toestemming niet meer: %v", blocked)
	}
}

func TestScheduleSettingsServiceRemembersPublishByItself(t *testing.T) {
	t.Parallel()

	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	service := NewScheduleSettingsService(store)
	ctx := context.Background()

	if got, _ := service.Limits(ctx); got.PublishByItself {
		t.Fatal("standaard uit")
	}

	limits := DefaultScheduleLimits()
	limits.PublishByItself = true
	if err := service.SetLimits(ctx, limits); err != nil {
		t.Fatal(err)
	}
	if got, _ := service.Limits(ctx); !got.PublishByItself {
		t.Error("de keuze blijft bewaard")
	}
}
