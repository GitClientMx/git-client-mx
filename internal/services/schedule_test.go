package services

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

// fakeSchedule is een bron die altijd dezelfde items aan de beurt noemt, en een klok die de test zelf verzet.
type fakeSchedule struct {
	items []ScheduledItem
	// fail is de fout die Start geeft; nil laat hem slagen.
	fail    error
	started []string
	next    int
}

func (*fakeSchedule) Name() string { return "fake" }

func (f *fakeSchedule) Due(context.Context, string) ([]ScheduledItem, error) {
	return f.items, nil
}

func (f *fakeSchedule) Start(_ context.Context, _, id string) (ScheduleLaunch, error) {
	if f.fail != nil {
		return ScheduleLaunch{}, f.fail
	}
	f.next++
	f.started = append(f.started, id)

	return ScheduleLaunch{Terminals: []string{fmt.Sprintf("terminal-%d", f.next)}, Paths: []string{fmt.Sprintf("/repo/.claude/worktrees/%s-%d", id, f.next)}}, nil
}

// first is de vroegste geplande run uit upcoming: het moment en de titel, of de nulwaarde.
func first(upcoming []ScheduleForecast) (time.Time, string) {
	if len(upcoming) == 0 {
		return time.Time{}, ""
	}
	earliest := slices.MinFunc(upcoming, func(a, b ScheduleForecast) int { return a.At.Compare(b.At) })

	return earliest.At, earliest.Title
}

type scheduleEnv struct {
	*ScheduleService
	source   *fakeSchedule
	clock    time.Time
	finished map[string]bool
	paused   bool
	notices  chan string
	events   []ScheduleRecord
}

func newScheduleEnv(items ...ScheduledItem) *scheduleEnv {
	e := &scheduleEnv{
		source:   &fakeSchedule{items: items},
		clock:    time.Date(2026, 12, 14, 3, 0, 0, 0, time.Local),
		finished: map[string]bool{},
		notices:  make(chan string, 4),
	}
	e.ScheduleService = NewScheduleService(ScheduleOptions{
		Sources:      []ScheduleSource{e.source},
		Repositories: func() []string { return []string{"/repo"} },
		Open:         func(_ context.Context, path string) (string, error) { return path, nil },
		Running:      func(id string) bool { return !e.finished[id] },
		Paused:       func() bool { return e.paused },
		Notify:       func(title, _ string) { e.notices <- title },
		Started:      func(record ScheduleRecord) { e.events = append(e.events, record) },
	})
	e.now = func() time.Time { return e.clock }
	e.started = e.clock
	// Voorbij de wachttijd na het opstarten, tenzij een test juist die wil zien.
	e.advance(scheduleCatchUpAfter)

	return e
}

func (e *scheduleEnv) advance(d time.Duration) { e.clock = e.clock.Add(d) }

func (e *scheduleEnv) tick() { e.Tick(context.Background()) }

func item(id string) ScheduledItem { return ScheduledItem{ID: id, Title: "Routine " + id, Agents: 1} }

func TestScheduleWaitsAfterStartup(t *testing.T) {
	t.Parallel()

	e := newScheduleEnv(item("a"))
	e.started = e.clock
	e.tick()

	if len(e.source.started) != 0 {
		t.Fatalf("vlak na het opstarten start niets: %v", e.source.started)
	}

	e.advance(scheduleCatchUpAfter)
	e.tick()

	if !slices.Equal(e.source.started, []string{"a"}) {
		t.Errorf("na de wachttijd haalt hij de gemiste beurt in: %v", e.source.started)
	}
}

func TestScheduleLimitsAgentsAtTheSameTime(t *testing.T) {
	t.Parallel()

	e := newScheduleEnv(item("a"), item("b"), item("c"))
	e.tick()

	if !slices.Equal(e.source.started, []string{"a", "b"}) {
		t.Fatalf("hoogstens %d tegelijk: %v", DefaultMaxScheduledAgents, e.source.started)
	}
	if got := e.RunningAgents(); got != 2 {
		t.Errorf("RunningAgents() = %d, want 2", got)
	}

	e.finished["terminal-1"] = true
	e.tick()

	if !slices.Equal(e.source.started, []string{"a", "b", "a"}) {
		t.Errorf("een vrije plek wordt gevuld: %v", e.source.started)
	}
}

func TestScheduleCountsTheAgentsOfAnItem(t *testing.T) {
	t.Parallel()

	three := item("three")
	three.Agents = 3
	e := newScheduleEnv(three)
	e.tick()

	if len(e.source.started) != 0 {
		t.Errorf("drie agents passen niet in een limiet van %d: %v", DefaultMaxScheduledAgents, e.source.started)
	}
}

func TestSchedulePauseStopsStarting(t *testing.T) {
	t.Parallel()

	e := newScheduleEnv(item("a"))
	e.paused = true
	e.tick()

	if len(e.source.started) != 0 {
		t.Fatalf("gepauzeerd start niets: %v", e.source.started)
	}

	e.paused = false
	e.tick()

	if len(e.source.started) != 1 {
		t.Errorf("na hervatten start hij: %v", e.source.started)
	}
}

func TestScheduleBacksOffAfterAFailedStart(t *testing.T) {
	t.Parallel()

	e := newScheduleEnv(item("a"))
	e.source.fail = errors.New("claude not found")
	e.tick()

	history := e.History()
	if len(history) != 1 || history[0].Result != ScheduleFailed || history[0].Detail != "claude not found" {
		t.Fatalf("geschiedenis = %+v", history)
	}

	// Binnen de wachttijd probeert hij het niet nog eens.
	e.advance(scheduleBackoffBase - time.Minute)
	e.tick()
	if got := len(e.History()); got != 1 {
		t.Fatalf("binnen de wachttijd mag niets gebeuren, %d uitkomsten", got)
	}

	// Erna wel, en een geslaagde start zet de teller op nul.
	e.advance(2 * time.Minute)
	e.source.fail = nil
	e.tick()
	if !slices.Equal(e.source.started, []string{"a"}) {
		t.Fatalf("na de wachttijd start hij: %v", e.source.started)
	}
	if e.states[schedulerKey{root: "/repo", source: "fake", id: "a"}].failures != 0 {
		t.Error("een geslaagde start zet de mislukkingen op nul")
	}
}

func TestSchedulePausesAfterThreeFailuresAndNotifiesOnce(t *testing.T) {
	t.Parallel()

	e := newScheduleEnv(item("a"))
	e.source.fail = errors.New("claude not found")

	for range scheduleFailureLimit {
		e.tick()
		e.advance(scheduleBackoffMax)
	}

	history := e.History()
	if len(history) != scheduleFailureLimit || history[0].Result != ScheduleSuspended {
		t.Fatalf("de laatste uitkomst is een pauze: %+v", history)
	}
	select {
	case title := <-e.notices:
		if title != "The scheduled run of Routine a was paused" {
			t.Errorf("melding = %q", title)
		}
	case <-time.After(time.Second):
		t.Fatal("een gepauzeerde bron geeft een melding")
	}

	e.source.fail = nil
	e.tick()
	if len(e.source.started) != 0 || len(e.History()) != scheduleFailureLimit {
		t.Errorf("een gepauzeerde bron start niet meer: %v", e.source.started)
	}
}

func TestScheduleDailyCapResetsOnANewDay(t *testing.T) {
	t.Parallel()

	e := newScheduleEnv(item("a"))
	e.options.DailyCap = 2
	for range 4 {
		e.tick()
		// Elke start is meteen klaar, zodat alleen het plafond de rest tegenhoudt.
		for _, id := range []string{"terminal-1", "terminal-2", "terminal-3", "terminal-4"} {
			e.finished[id] = true
		}
	}

	if len(e.source.started) != 2 {
		t.Fatalf("het dagplafond is 2: %v", e.source.started)
	}

	e.clock = time.Date(2026, 12, 15, 3, 0, 0, 0, time.Local)
	e.tick()

	if len(e.source.started) != 3 {
		t.Errorf("de volgende dag telt opnieuw: %v", e.source.started)
	}
}

func TestScheduleReportsEveryOutcome(t *testing.T) {
	t.Parallel()

	e := newScheduleEnv(item("a"))
	e.tick()

	if len(e.events) != 1 || e.events[0].Result != ScheduleStarted || e.events[0].Title != "Routine a" {
		t.Errorf("events = %+v", e.events)
	}
}

func TestScheduleBackoffGrowsAndStops(t *testing.T) {
	t.Parallel()

	want := []time.Duration{10 * time.Minute, 20 * time.Minute, 40 * time.Minute, 80 * time.Minute, 2 * time.Hour, 2 * time.Hour}
	for i, w := range want {
		if got := backoff(i + 1); got != w {
			t.Errorf("backoff(%d) = %v, want %v", i+1, got, w)
		}
	}
	if got := backoff(200); got != scheduleBackoffMax {
		t.Errorf("backoff(200) = %v, een overloop mag niet", got)
	}
}

func TestRoutineScheduleNeverOffersThePublishRoutine(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	ctx := context.Background()
	for _, id := range []string{BuiltinRoutineTests, BuiltinRoutinePublish} {
		if err := r.service.SetSchedule(ctx, r.root, id, ScheduleDaily); err != nil {
			t.Fatal(err)
		}
	}

	// Een ritme telt vanaf het moment waarop het gezet is.
	r.clock = r.clock.Add(2 * dailyInterval)

	due, err := NewRoutineSchedule(r.service, r.worktreeEnv.service, nil).Due(ctx, r.root)
	if err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, d := range due {
		ids = append(ids, d.ID)
	}
	if !slices.Equal(ids, []string{BuiltinRoutineTests}) {
		t.Errorf("Due = %v, de publiceerroutine pusht naar buiten en hoort er niet bij", ids)
	}
}

func TestScheduleCallsEachForEveryRepositoryEvenWithNothingDue(t *testing.T) {
	t.Parallel()

	e := newScheduleEnv()
	var roots []string
	e.options.Each = func(_ context.Context, root string) { roots = append(roots, root) }
	e.tick()

	if !slices.Equal(roots, []string{"/repo"}) {
		t.Errorf("Each kreeg %v", roots)
	}

	e.paused = true
	e.tick()
	if len(roots) != 1 {
		t.Errorf("gepauzeerd doet de scheduler niets, ook geen Each: %v", roots)
	}
}

// forecastSource is een bron die zegt wanneer hij weer iets start.
type forecastSource struct {
	fakeSchedule
	at    time.Time
	title string
}

func (f *forecastSource) Name() string { return "forecast" }

func (f *forecastSource) Upcoming(context.Context, string, time.Time) []ScheduleForecast {
	if f.at.IsZero() {
		return nil
	}

	return []ScheduleForecast{{At: f.at, ID: f.title, Title: f.title}}
}

func TestScheduleKeepsTheEarliestForecast(t *testing.T) {
	t.Parallel()

	e := newScheduleEnv()
	soon := &forecastSource{at: at(15, 3, 0), title: "Soon"}
	later := &forecastSource{at: at(16, 3, 0), title: "Later"}
	none := &forecastSource{}
	e.options.Sources = []ScheduleSource{later, none, soon}

	if next, _ := e.Next(); !next.IsZero() {
		t.Fatalf("voor de eerste tik is er niets gepland: %v", next)
	}
	e.tick()

	if next, title := e.Next(); !next.Equal(soon.at) || title != "Soon" {
		t.Errorf("Next = %v, %q; want %v, Soon", next, title, soon.at)
	}

	upcoming := e.Upcoming()
	if len(upcoming) != 2 || upcoming[0].Title != "Soon" || upcoming[1].Title != "Later" {
		t.Fatalf("Upcoming = %+v, de vroegste eerst", upcoming)
	}
	if upcoming[0].Root != "/repo" || upcoming[0].Source != "forecast" || upcoming[0].ID != "Soon" {
		t.Errorf("de scheduler vult de repository en de bron in: %+v", upcoming[0])
	}
}

func TestTaskScheduleForecast(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	queue, _ := newQueueService(w)
	ctx := context.Background()
	schedule := NewTaskSchedule(queue, w.service, nil)
	now := at(14, 10, 0)

	if upcoming := schedule.Upcoming(ctx, w.root, now); len(upcoming) != 0 {
		t.Fatalf("een lege rij plant niets: %+v", upcoming)
	}
	for _, input := range []TaskInput{
		{Title: "Manual", Task: "By hand", Attempts: 1},
		{Title: "Night", Task: "At night", Attempts: 1, StartAt: StartAtWindow},
		{Title: "Timed", Task: "At six", Attempts: 1, StartAt: "at:2026-12-14T18:00"},
	} {
		if _, err := queue.Add(ctx, w.root, input); err != nil {
			t.Fatal(err)
		}
	}

	upcoming := schedule.Upcoming(ctx, w.root, now)
	if len(upcoming) != 2 || upcoming[0].Title != "Night" || !upcoming[0].At.Equal(at(14, 23, 0)) || upcoming[1].Title != "Timed" {
		t.Errorf("Upcoming = %+v; elke taak met een tijdstip, in de volgorde van de rij, zonder de handmatige", upcoming)
	}
	if next, title := first(upcoming); !next.Equal(at(14, 18, 0)) || title != "Timed" {
		t.Errorf("de vroegste = %v, %q; want 18:00, Timed", next, title)
	}
	if next := DefaultNightWindow.nextStart(now); !next.Equal(at(14, 23, 0)) {
		t.Errorf("nextStart overdag = %v, want 23:00", next)
	}
	if next := DefaultNightWindow.nextStart(at(15, 2, 0)); !next.Equal(at(15, 2, 0)) {
		t.Errorf("nextStart in het venster = %v, want nu", next)
	}
}

func TestTestRoundForecast(t *testing.T) {
	t.Parallel()

	e := newRoundEnv(t, "exit 0")
	ctx := context.Background()

	// Nachtelijks, nog geen ronde: vannacht zelf als het venster open is, anders vanavond.
	if next, title := first(e.schedule.Upcoming(ctx, e.root, at(15, 1, 0))); !next.Equal(at(15, 1, 0)) || title != "Test round on main" {
		t.Errorf("in het venster: %v, %q", next, title)
	}
	if next, _ := first(e.schedule.Upcoming(ctx, e.root, at(14, 10, 0))); !next.Equal(at(14, 23, 0)) {
		t.Errorf("overdag: %v, want 23:00", next)
	}

	// Wekelijks, ronde van de nacht van 7 dec.: de eerstvolgende is 14 dec. om 23:00.
	if err := e.tests.SetTestRound(e.root, settings.TestRound{Mode: TestRoundWeekly, LastNight: "2026-12-07"}); err != nil {
		t.Fatal(err)
	}
	if next, _ := first(e.schedule.Upcoming(ctx, e.root, at(9, 10, 0))); !next.Equal(at(14, 23, 0)) {
		t.Errorf("wekelijks: %v, want 14 dec. 23:00", next)
	}

	if err := e.tests.SetTestRound(e.root, settings.TestRound{}); err != nil {
		t.Fatal(err)
	}
	if upcoming := e.schedule.Upcoming(ctx, e.root, at(14, 10, 0)); len(upcoming) != 0 {
		t.Errorf("uit plant niets: %+v", upcoming)
	}
}

func TestRoutineScheduleForecast(t *testing.T) {
	t.Parallel()

	r := newRoutineEnv(t)
	ctx := context.Background()
	schedule := NewRoutineSchedule(r.service, r.worktreeEnv.service, nil)
	now := r.clock

	// Alleen de health-routine heeft een ritme van zichzelf: om 10:00. De klok staat op 3:00, dus vandaag nog.
	upcoming := schedule.Upcoming(ctx, r.root, now)
	if len(upcoming) != 1 || upcoming[0].ID != BuiltinRoutineHealth || upcoming[0].At.Hour() != 10 || upcoming[0].At.Minute() != 0 || upcoming[0].At.Day() != now.Day() {
		t.Fatalf("zonder ingesteld ritme alleen de health-routine om 10:00: %+v", upcoming)
	}
	if err := r.service.SetSchedule(ctx, r.root, BuiltinRoutineHealth, ScheduleManual); err != nil {
		t.Fatal(err)
	}
	if upcoming := schedule.Upcoming(ctx, r.root, now); len(upcoming) != 0 {
		t.Fatalf("zonder ritme niets gepland: %+v", upcoming)
	}
	if err := r.service.SetSchedule(ctx, r.root, BuiltinRoutineTests, "daily@23:30"); err != nil {
		t.Fatal(err)
	}
	if err := r.service.SetSchedule(ctx, r.root, BuiltinRoutinePublish, "daily@00:01"); err != nil {
		t.Fatal(err)
	}

	upcoming = schedule.Upcoming(ctx, r.root, now)
	if len(upcoming) != 1 || upcoming[0].ID != BuiltinRoutineTests || upcoming[0].At.Hour() != 23 || upcoming[0].At.Minute() != 30 {
		t.Errorf("Upcoming = %+v; de publiceerroutine telt niet mee", upcoming)
	}
}

func TestScheduleSummarizesOncePerMorning(t *testing.T) {
	t.Parallel()

	e := newScheduleEnv(item("a"))
	var titles, bodies []string
	e.options.Summarize = func(title, body string) { titles, bodies = append(titles, title), append(bodies, body) }
	e.source.fail = errors.New("claude not found")

	// Nacht: een mislukte en een geslaagde start. Voor 08:00 komt er nog niets.
	e.tick()
	e.source.fail = nil
	e.advance(scheduleBackoffBase + time.Minute)
	e.tick()
	if len(titles) != 0 {
		t.Fatalf("voor 08:00 geen samenvatting: %v", titles)
	}

	e.clock = at(14, 8, 5)
	e.tick()
	e.advance(time.Minute)
	e.tick()
	if len(titles) != 1 || bodies[0] != "1 started, 1 could not start" {
		t.Fatalf("samenvatting = %v %v, één keer per ochtend", titles, bodies)
	}

	// De volgende ochtend zonder nieuwe uitkomsten: niets.
	e.clock = at(15, 9, 0)
	e.tick()
	if len(titles) != 1 {
		t.Errorf("zonder nieuwe uitkomsten geen samenvatting: %v", titles)
	}
}

func TestScheduleOverview(t *testing.T) {
	t.Parallel()

	if overview := NewScheduleOverviewService(nil).Overview(context.Background(), ""); overview.Enabled || overview.History == nil || overview.Upcoming == nil {
		t.Errorf("zonder scheduler is er niets en geen nil-lijst: %+v", overview)
	}

	e := newScheduleEnv(item("a"))
	e.options.Sources = []ScheduleSource{e.source, &forecastSource{at: at(15, 3, 0), title: "Soon"}}
	e.tick()
	e.paused = true

	overview := NewScheduleOverviewService(e.ScheduleService).Overview(context.Background(), "/repo")
	if !overview.Enabled || !overview.Paused || overview.Running != 1 || overview.Max != DefaultMaxScheduledAgents {
		t.Errorf("stand = %+v", overview)
	}
	if len(overview.Upcoming) != 1 || overview.Upcoming[0].Title != "Soon" || !overview.Upcoming[0].At.Equal(at(15, 3, 0)) {
		t.Errorf("gepland = %+v", overview.Upcoming)
	}
	if len(overview.History) != 1 || overview.History[0].Result != ScheduleStarted {
		t.Errorf("geschiedenis = %+v", overview.History)
	}
}

// blockedSource is een bron die per repository zegt wat niet vanzelf start.
type blockedSource struct {
	fakeSchedule
	titles map[string][]string
}

func (b *blockedSource) Blocked(_ context.Context, root string) []string { return b.titles[root] }

func TestScheduleOverviewNamesWhatIsBlockedInTheAskedRepositoryOnly(t *testing.T) {
	t.Parallel()

	e := newScheduleEnv()
	source := &blockedSource{titles: map[string][]string{"/repo": {"Publish"}, "/other": {"Publish elsewhere"}}}
	e.options.Sources = []ScheduleSource{source}
	ctx := context.Background()

	// Zonder tik: het wordt bij de vraag bepaald, niet onthouden.
	if blocked := e.Overview(ctx, "/repo").Blocked; !slices.Equal(blocked, []string{"Publish"}) {
		t.Errorf("alleen van de gevraagde repository: %v", blocked)
	}
	if blocked := e.Overview(ctx, "").Blocked; len(blocked) != 0 {
		t.Errorf("zonder repository niets: %v", blocked)
	}

	// Toegestaan: de volgende vraag ziet het meteen, zonder op een tik te wachten.
	source.titles["/repo"] = nil
	if blocked := NewScheduleOverviewService(e.ScheduleService).Overview(ctx, "/repo").Blocked; blocked == nil || len(blocked) != 0 {
		t.Errorf("na toestaan een lege lijst, geen nil: %v", blocked)
	}
}

func TestScheduleFollowsWhatBecameOfARun(t *testing.T) {
	t.Parallel()

	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	e := newScheduleEnv(item("a"))
	e.options.Log = store
	statuses := NewAgentStatuses(nil)
	e.Watch(statuses, nil)
	e.tick()

	path := "/repo/.claude/worktrees/a-1"
	outcome := func() string { return e.History()[0].Outcome }
	if got := e.History()[0].Paths; !slices.Equal(got, []string{path}) {
		t.Fatalf("Paths = %v, de worktree van de gestarte agent", got)
	}

	statuses.set("/repo/.claude/worktrees/elsewhere", AgentDone, "Not started by the scheduler")
	if got := outcome(); got != "" {
		t.Errorf("een andere worktree verandert niets: %q", got)
	}

	for _, state := range []AgentState{AgentWorking, AgentBlocked, AgentDone} {
		statuses.set(path, state, "Report")
		if got := outcome(); got != string(state) {
			t.Errorf("na %s is de uitkomst %q", state, got)
		}
	}

	e.settle(path, ScheduleOutcomeMerged)
	statuses.set(path, AgentDone, "Done again")
	if got := outcome(); got != ScheduleOutcomeMerged {
		t.Errorf("gemerged blijft gemerged: %q", got)
	}

	again := newScheduleEnv()
	again.options.Log = store
	again.restore()
	if history := again.History(); len(history) != 1 || history[0].Outcome != ScheduleOutcomeMerged || !slices.Equal(history[0].Paths, []string{path}) {
		t.Errorf("de uitkomst blijft na een herstart bewaard: %+v", history)
	}
}

func TestScheduleOverviewGivesEmptyPathsInsteadOfNil(t *testing.T) {
	t.Parallel()

	e := newScheduleEnv()
	e.Record(ScheduleRecord{At: e.clock, Root: "/repo", Source: "test-round", ID: testRoundItem, Title: "Test round on main", Result: ScheduleTestPassed})

	history := NewScheduleOverviewService(e.ScheduleService).Overview(context.Background(), "/repo").History
	if len(history) != 1 || history[0].Paths == nil {
		t.Errorf("een run zonder agents heeft een lege lijst paden: %+v", history)
	}
}
