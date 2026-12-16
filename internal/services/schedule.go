package services

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/settings"
)

// De scheduler (roadmap 111): één klok in de backend die bronnen laat starten wat volgens hun ritme aan de beurt is, ook
// terwijl het venster in de tray verborgen is. De bronnen (nu de routines) zeggen wat er mag draaien; de scheduler bewaakt
// wat voor alle bronnen samen geldt: het aantal agents tegelijk, de pauze uit de tray, een dagplafond, de wachttijd
// na het opstarten en wat er na een mislukte start gebeurt. Hij start alleen agents die voorstellen doen: landen blijft handmatig.

const (
	// DefaultMaxScheduledAgents is hoeveel door de scheduler gestarte agents tegelijk draaien.
	DefaultMaxScheduledAgents = 2
	// DefaultScheduleDailyCap is hoeveel starts de scheduler per dag doet, alle bronnen samen.
	DefaultScheduleDailyCap = 12
	// scheduleCatchUpAfter is hoe lang de scheduler na het opstarten wacht voor hij een gemiste beurt inhaalt: de app is
	// dan net open, en de machine heeft het druk met opstarten.
	scheduleCatchUpAfter = 2 * time.Minute
	// scheduleTick is hoe vaak de scheduler kijkt.
	scheduleTick = time.Minute
	// scheduleFailureLimit is hoeveel mislukte starts achter elkaar een bron laten pauzeren.
	scheduleFailureLimit = 3
	// scheduleBackoffBase en scheduleBackoffMax begrenzen de wachttijd na een mislukte start: base, 2×base, 4×base, tot max.
	scheduleBackoffBase = 10 * time.Minute
	scheduleBackoffMax  = 2 * time.Hour
	// maxScheduleHistory is hoeveel uitkomsten de scheduler onthoudt.
	maxScheduleHistory = 100
	// maxScheduleUpcoming is hoeveel geplande runs de scheduler onthoudt, alle repositories samen.
	maxScheduleUpcoming = 50
)

// Wat er van een gestarte run werd, voor ScheduleRecord.Outcome, naast de toestanden die een agent zelf meldt (working,
// waiting, done, blocked): wat de merge-wachtrij met zijn branch deed. Leeg zolang er niets bekend is.
const (
	ScheduleOutcomeMerged   = "merged"
	ScheduleOutcomeRejected = "rejected"
)

// De uitkomsten van een geplande start, voor ScheduleRecord.Result.
const (
	ScheduleStarted = "started"
	ScheduleFailed  = "failed"
	// ScheduleSuspended: de bron is na te veel mislukkingen gepauzeerd; hij start pas weer na een herstart van de app.
	ScheduleSuspended = "suspended"
	// ScheduleTestPassed en ScheduleTestRed zijn de uitkomsten van een geplande testronde op main (114).
	ScheduleTestPassed = "passed"
	ScheduleTestRed    = "red"
	// ScheduleTestNotRun: het testcommando zei zelf dat het niets kon draaien (de thuisserver was uit); dat is geen rode ronde.
	ScheduleTestNotRun = "not-run"
)

// ScheduledItem is iets wat een bron nu wil starten.
type ScheduledItem struct {
	ID    string
	Title string
	// Agents is hoeveel agents het start; het telt mee voor de limiet. Nul voor iets dat geen agent start, zoals een testronde.
	Agents int
}

// ScheduleLaunch is wat een start van een bron opleverde: de terminals van de agents, zodat de scheduler ziet wanneer ze
// klaar zijn, en hun worktrees, zodat de geschiedenis kan volgen wat er van de run werd. Allebei leeg voor iets dat geen
// agent start, zoals een testronde.
type ScheduleLaunch struct {
	Terminals []string
	Paths     []string
}

// ScheduleSource is een bron van geplande runs. Due geeft wat in de repository root aan de beurt is én mag starten (de
// bron beslist dat zelf, bijvoorbeeld op een pauze of een maximum aan open branches); Start start het. Lukt een deel van
// de start, dan geeft Start ook bij een fout terug wat er al liep.
type ScheduleSource interface {
	Name() string
	Due(ctx context.Context, root string) ([]ScheduledItem, error)
	Start(ctx context.Context, root, id string) (ScheduleLaunch, error)
}

// ScheduleForecast is een geplande run: wanneer, en wat er dan start. Een bron vult At, ID en Title; Root en Source vult de
// scheduler in.
type ScheduleForecast struct {
	At     time.Time `json:"at"`
	Root   string    `json:"root"`
	Source string    `json:"source"`
	ID     string    `json:"id"`
	Title  string    `json:"title"`
}

// ScheduleForecaster is een bron die kan zeggen wanneer hij weer iets start, voor de tray en het overzicht. Upcoming geeft
// per item dat een ritme of tijdstip heeft de eerstvolgende run; leeg is niets gepland. Een moment in het verleden telt als
// "nu aan de beurt".
type ScheduleForecaster interface {
	Upcoming(ctx context.Context, root string, now time.Time) []ScheduleForecast
}

// ScheduleBlocker is een bron die kan zeggen wat een ritme heeft maar toch niet vanzelf start, omdat de gebruiker het nog
// niet toestond. Zonder dit lijkt zo'n ritme op eentje dat gewoon nog niet aan de beurt is. Blocked geeft de titels.
type ScheduleBlocker interface {
	Blocked(ctx context.Context, root string) []string
}

// ScheduleRecord is één uitkomst in de geschiedenis.
type ScheduleRecord struct {
	At     time.Time `json:"at"`
	Root   string    `json:"root"`
	Source string    `json:"source"`
	ID     string    `json:"id"`
	Title  string    `json:"title"`
	Result string    `json:"result"`
	// Detail is bij een mislukking de reden.
	Detail string `json:"detail"`
	// Paths zijn de worktrees van de agents die de run startte; leeg voor wat geen agent start.
	Paths []string `json:"paths"`
	// Outcome is wat er van de gestarte run werd: de laatste melding van een van zijn agents (working, waiting, done,
	// blocked) of wat de merge-wachtrij met zijn branch deed (merged, rejected). Leeg zolang er niets bekend is.
	Outcome string `json:"outcome"`
}

// ScheduleOptions zijn de afhankelijkheden van de ScheduleService.
type ScheduleOptions struct {
	Sources []ScheduleSource
	// Repositories geeft de paden van de recente repositories.
	Repositories func() []string
	// Open opent een repository in de backend (zonder venster) en geeft zijn root.
	Open func(ctx context.Context, path string) (string, error)
	// Running zegt of de terminal met dit ID nog loopt.
	Running func(id string) bool
	// Paused zegt of de gebruiker de scheduler in de tray pauzeerde.
	Paused func() bool
	// Notify meldt iets wat de gebruiker moet weten: een start die steeds mislukt. Mag nil zijn.
	Notify func(title, body string)
	// Summarize krijgt eenmaal per dag, vanaf 08:00 en bij het eerste gebruik daarna, een samenvatting van wat de scheduler
	// sinds de vorige deed (de ochtendsamenvatting). Mag nil zijn; zonder uitkomsten komt er geen.
	Summarize func(title, body string)
	// Log bewaart de geschiedenis en de stand van de ochtendsamenvatting over een herstart heen. Mag nil zijn: dan begint de
	// scheduler bij elke start leeg.
	Log ScheduleLogStore
	// Each wordt elke tik voor elke repository aangeroepen, ook als er niets aan de beurt is: voor wat alleen een klok
	// nodig heeft, zoals het nachtvenster van de merge-wachtrij (113). Mag nil zijn.
	Each func(ctx context.Context, root string)
	// Started meldt elke uitkomst, voor een toast in het venster. Mag nil zijn.
	Started func(ScheduleRecord)
	// Limits geeft de grenzen bij elke tik, zodat een wijziging in Instellingen meteen geldt. Nil gebruikt MaxAgents en
	// DailyCap, en voor wat nul is de standaard.
	Limits    func() ScheduleLimits
	MaxAgents int
	DailyCap  int
}

// schedulerKey is een item van een bron in een repository.
type schedulerKey struct{ root, source, id string }

// schedulerState is wat de scheduler van één item onthoudt.
type schedulerState struct {
	failures int
	retryAt  time.Time
	// suspended: te veel mislukkingen achter elkaar.
	suspended bool
}

// ScheduleService laat bronnen op hun ritme starten. Hij is geen Wails-service: de frontend hoeft hem niet aan te roepen.
type ScheduleService struct {
	options ScheduleOptions
	now     func() time.Time
	started time.Time

	mu sync.Mutex
	// upcoming zijn de geplande runs van alle repositories volgens de laatste tik, de vroegste eerst.
	upcoming []ScheduleForecast
	states   map[schedulerKey]*schedulerState
	running  []string
	history  []ScheduleRecord
	// summarizedAt is tot welk moment de laatste samenvatting reikte; summaryDay de dag waarop hij kwam.
	summarizedAt time.Time
	summaryDay   string
	// day en today tellen de starts van de lokale dag; na een herstart komen ze uit de geschiedenis (restore).
	day   string
	today int
}

// NewScheduleService maakt een ScheduleService; de klok begint nu.
func NewScheduleService(options ScheduleOptions) *ScheduleService {
	s := &ScheduleService{options: options, now: time.Now, states: map[schedulerKey]*schedulerState{}}
	s.started = s.now()
	s.restore()
	if s.options.Limits == nil {
		s.options.Limits = func() ScheduleLimits {
			return ScheduleLimits{MaxAgents: s.options.MaxAgents, DailyCap: s.options.DailyCap}
		}
	}

	return s
}

// Run tikt elke minuut tot ctx klaar is. Een tik die faalt, schaadt de volgende niet.
func (s *ScheduleService) Run(ctx context.Context) {
	ticker := time.NewTicker(scheduleTick)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.Tick(ctx)
		}
	}
}

// Tick doet één ronde over alle recente repositories en bronnen.
func (s *ScheduleService) Tick(ctx context.Context) {
	now := s.now()
	s.summarize(now)
	if s.options.Paused != nil && s.options.Paused() {
		return
	}
	// Vlak na het opstarten niets: een gemiste beurt wordt ingehaald, maar niet terwijl de app nog opstart.
	if now.Sub(s.started) < scheduleCatchUpAfter {
		return
	}

	var upcoming []ScheduleForecast
	defer func() {
		slices.SortStableFunc(upcoming, func(a, b ScheduleForecast) int { return a.At.Compare(b.At) })
		s.mu.Lock()
		s.upcoming = upcoming[:min(len(upcoming), maxScheduleUpcoming)]
		s.mu.Unlock()
	}()

	for _, path := range s.options.Repositories() {
		if ctx.Err() != nil {
			return
		}

		root, err := s.options.Open(ctx, path)
		if err != nil {
			slog.Debug("scheduler: repository niet te openen", "path", path, "error", err)

			continue
		}

		if s.options.Each != nil {
			s.options.Each(ctx, root)
		}
		for _, source := range s.options.Sources {
			s.tickSource(ctx, root, source)

			if forecaster, ok := source.(ScheduleForecaster); ok {
				for _, forecast := range forecaster.Upcoming(ctx, root, now) {
					if !forecast.At.IsZero() {
						forecast.Root, forecast.Source = root, source.Name()
						upcoming = append(upcoming, forecast)
					}
				}
			}
		}
	}
}

func (s *ScheduleService) tickSource(ctx context.Context, root string, source ScheduleSource) {
	items, err := source.Due(ctx, root)
	if err != nil {
		slog.Warn("scheduler: wat aan de beurt is", "root", root, "source", source.Name(), "error", err)

		return
	}

	for _, item := range items {
		if ctx.Err() != nil || !s.start(ctx, root, source, item) {
			return
		}
	}
}

// start probeert item te starten. Het geeft onwaar als de scheduler voor nu klaar is (limiet of plafond bereikt), zodat
// de ronde stopt; een mislukte start van één item stopt de ronde niet.
func (s *ScheduleService) start(ctx context.Context, root string, source ScheduleSource, item ScheduledItem) bool {
	now := s.now()
	key := schedulerKey{root: root, source: source.Name(), id: item.ID}
	agents, limits := item.Agents, s.limits()

	s.mu.Lock()
	state := s.states[key]
	if state == nil {
		state = &schedulerState{}
		s.states[key] = state
	}
	s.rollDay(now)
	switch {
	case state.suspended || now.Before(state.retryAt):
		s.mu.Unlock()

		return true
	case s.today >= limits.DailyCap:
		s.mu.Unlock()

		return false
	case s.runningAgents()+agents > limits.MaxAgents:
		s.mu.Unlock()

		return false
	}
	// De plek is voor deze start, ook terwijl Start loopt; lukt het niet, dan geven we hem terug.
	s.today++
	s.mu.Unlock()

	launch, err := source.Start(ctx, root, item.ID)

	s.mu.Lock()
	record := ScheduleRecord{At: now, Root: root, Source: source.Name(), ID: item.ID, Title: item.Title, Result: ScheduleStarted, Paths: launch.Paths}
	// Wat al liep, telt mee voor de limiet, ook als de rest van de start mislukte.
	s.running = append(s.running, launch.Terminals...)
	if err != nil {
		s.today--
		s.fail(state, &record, err)
	} else {
		state.failures = 0
	}
	s.remember(record)
	s.mu.Unlock()

	if s.options.Started != nil {
		s.options.Started(record)
	}

	return true
}

// fail legt een mislukte start vast: wachttijd, en na te veel mislukkingen een pauze met een melding.
func (s *ScheduleService) fail(state *schedulerState, record *ScheduleRecord, err error) {
	state.failures++
	record.Result, record.Detail = ScheduleFailed, err.Error()
	state.retryAt = record.At.Add(backoff(state.failures))
	slog.Warn("scheduler: start mislukt", "root", record.Root, "id", record.ID, "error", err)

	if state.failures < scheduleFailureLimit {
		return
	}
	state.suspended = true
	record.Result = ScheduleSuspended
	if s.options.Notify != nil {
		title := fmt.Sprintf("The scheduled run of %s was paused", record.Title)
		body := fmt.Sprintf("It failed to start %d times in a row: %s", state.failures, err)
		// Notify mag niet onder het slot: het kan zelf terug in de scheduler komen.
		go s.options.Notify(title, body)
	}
}

// backoff is de wachttijd na de n-de mislukking achter elkaar.
func backoff(failures int) time.Duration {
	wait := scheduleBackoffBase << max(failures-1, 0)
	if wait <= 0 || wait > scheduleBackoffMax {
		return scheduleBackoffMax
	}

	return wait
}

// rollDay zet de teller op nul bij een nieuwe lokale dag. Aanroepen onder s.mu.
func (s *ScheduleService) rollDay(now time.Time) {
	if day := now.Format(time.DateOnly); day != s.day {
		s.day, s.today = day, 0
	}
}

// runningAgents telt de door de scheduler gestarte terminals die nog lopen en laat de rest los. Aanroepen onder s.mu.
func (s *ScheduleService) runningAgents() int {
	if s.options.Running != nil {
		s.running = slices.DeleteFunc(s.running, func(id string) bool { return !s.options.Running(id) })
	}

	return len(s.running)
}

// remember zet record achteraan de geschiedenis en bewaart die. Aanroepen onder s.mu.
func (s *ScheduleService) remember(record ScheduleRecord) {
	s.history = append(s.history, record)
	if len(s.history) > maxScheduleHistory {
		s.history = s.history[len(s.history)-maxScheduleHistory:]
	}
	s.save()
}

// ScheduleLogStore is waar de geschiedenis staat: de instellingen van de app.
type ScheduleLogStore interface {
	ScheduleLog() (settings.ScheduleLog, error)
	SetScheduleLog(log settings.ScheduleLog) error
}

// restore leest de bewaarde geschiedenis terug. Een fout daarbij is geen reden om niet te starten.
func (s *ScheduleService) restore() {
	if s.options.Log == nil {
		return
	}
	log, err := s.options.Log.ScheduleLog()
	if err != nil {
		slog.Warn("scheduler: geschiedenis lezen", "error", err)

		return
	}

	for _, run := range log.Runs {
		s.history = append(s.history, ScheduleRecord(run))
	}
	s.history = s.history[max(len(s.history)-maxScheduleHistory, 0):]
	s.summarizedAt, s.summaryDay = log.SummarizedAt, log.SummaryDay

	// Het dagplafond geldt over een herstart heen: wat vandaag al startte, telt weer mee. Een mislukte start gaf zijn plek
	// terug en staat hier dus niet bij.
	now := s.now()
	s.day, s.today = now.Format(time.DateOnly), 0
	for _, record := range s.history {
		if record.Result == ScheduleStarted && record.At.In(now.Location()).Format(time.DateOnly) == s.day {
			s.today++
		}
	}
}

// save bewaart de geschiedenis en de stand van de samenvatting. Aanroepen onder s.mu.
func (s *ScheduleService) save() {
	if s.options.Log == nil {
		return
	}

	log := settings.ScheduleLog{Runs: make([]settings.ScheduleRun, 0, len(s.history)), SummarizedAt: s.summarizedAt, SummaryDay: s.summaryDay}
	for _, record := range s.history {
		log.Runs = append(log.Runs, settings.ScheduleRun(record))
	}
	if err := s.options.Log.SetScheduleLog(log); err != nil {
		slog.Warn("scheduler: geschiedenis bewaren", "error", err)
	}
}

// Record zet een uitkomst die een bron zelf, buiten Start om, bepaalde in de geschiedenis en meldt hem aan het venster: de
// uitslag van een testronde die lang loopt.
func (s *ScheduleService) Record(record ScheduleRecord) {
	s.mu.Lock()
	s.remember(record)
	s.mu.Unlock()

	if s.options.Started != nil {
		s.options.Started(record)
	}
}

// History geeft de uitkomsten van de geplande starts, de nieuwste eerst.
func (s *ScheduleService) History() []ScheduleRecord {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := slices.Clone(s.history)
	slices.Reverse(out)

	return out
}

// summaryHour is vanaf welk uur de ochtendsamenvatting komt.
const summaryHour = 8

// summarize geeft de ochtendsamenvatting als het 08:00 geweest is en er vandaag nog geen kwam. Een app die om 08:00 niet
// draaide, haalt hem in bij de eerste tik daarna. Zonder uitkomsten sinds de vorige samenvatting komt er niets.
func (s *ScheduleService) summarize(now time.Time) {
	if s.options.Summarize == nil || now.Hour() < summaryHour {
		return
	}

	s.mu.Lock()
	day := now.Format(time.DateOnly)
	if s.summaryDay == day {
		s.mu.Unlock()

		return
	}
	s.summaryDay = day
	since := s.summarizedAt
	s.summarizedAt = now
	s.save()
	var started, failed, passed, red, notRun int
	for _, record := range s.history {
		if !record.At.After(since) {
			continue
		}
		switch record.Result {
		case ScheduleStarted:
			started++
		case ScheduleFailed, ScheduleSuspended:
			failed++
		case ScheduleTestPassed:
			passed++
		case ScheduleTestRed:
			red++
		case ScheduleTestNotRun:
			notRun++
		}
	}
	s.mu.Unlock()

	var parts []string
	for _, part := range []struct {
		count int
		text  string
	}{{started, "started"}, {failed, "could not start"}, {passed, "test rounds passed"}, {red, "test rounds red"}, {notRun, "test rounds not run"}} {
		if part.count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", part.count, part.text))
		}
	}
	if len(parts) > 0 {
		s.options.Summarize("Scheduled runs since yesterday", strings.Join(parts, ", "))
	}
}

// Next is het eerstvolgende geplande moment volgens de laatste tik, in welke repository ook, en wat er dan start; de
// nulwaarde is niets gepland.
func (s *ScheduleService) Next() (time.Time, string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.upcoming) == 0 {
		return time.Time{}, ""
	}

	return s.upcoming[0].At, s.upcoming[0].Title
}

// Upcoming zijn de geplande runs volgens de laatste tik, de vroegste eerst.
func (s *ScheduleService) Upcoming() []ScheduleForecast {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.upcoming)
}

// Watch volgt wat er van de gestarte runs wordt: de meldingen van hun agents en wat de merge-wachtrij met hun branch doet.
// Zo staat in de geschiedenis niet alleen dat een run startte, maar ook hoe hij afliep. statuses en queue mogen nil zijn.
func (s *ScheduleService) Watch(statuses *AgentStatuses, queue *MergeQueue) {
	if statuses != nil {
		statuses.observe(func(path string, status AgentStatus) { s.settle(path, string(status.State)) })
	}
	if queue != nil {
		queue.onLanded(func(_, _ string, item QueueItem) { s.settle(item.Path, ScheduleOutcomeMerged) })
		queue.onRejected(func(path string) { s.settle(path, ScheduleOutcomeRejected) })
	}
}

// settle zet outcome bij de nieuwste run die een agent in de worktree op path startte. Een gemergede run blijft gemerged:
// bij een taak met meer pogingen meldt een andere poging zich misschien later nog.
func (s *ScheduleService) settle(path, outcome string) {
	key := pathKey(path)

	s.mu.Lock()
	defer s.mu.Unlock()

	for i := len(s.history) - 1; i >= 0; i-- {
		record := &s.history[i]
		if !slices.ContainsFunc(record.Paths, func(p string) bool { return pathKey(p) == key }) {
			continue
		}
		if record.Outcome != outcome && record.Outcome != ScheduleOutcomeMerged {
			record.Outcome = outcome
			s.save()
		}

		return
	}
}

// RunningAgents is hoeveel door de scheduler gestarte agents nu lopen.
func (s *ScheduleService) RunningAgents() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.runningAgents()
}

// TerminalRunning zegt of de terminal met dit ID loopt. Een functie en geen methode: Wails maakt van elke methode van
// een service een binding, en de frontend heeft dit niet nodig.
func TerminalRunning(terminals *TerminalService, id string) bool {
	return slices.ContainsFunc(terminals.List(), func(t Terminal) bool { return t.ID == id && t.Running })
}

// ScheduleOverview is wat het overzicht "Scheduled" toont.
type ScheduleOverview struct {
	// Enabled is onwaar zonder scheduler (de servermodus): dan is er niets te zien.
	Enabled bool `json:"enabled"`
	// Paused is waar zolang de gebruiker de scheduler in de tray pauzeerde.
	Paused bool `json:"paused"`
	// Running is hoeveel door de scheduler gestarte agents nu lopen, van hoogstens Max.
	Running int `json:"running"`
	Max     int `json:"max"`
	// Upcoming zijn de geplande runs van alle repositories, de vroegste eerst; leeg als er niets gepland is.
	Upcoming []ScheduleForecast `json:"upcoming"`
	// Blocked zijn de titels van wat in de gevraagde repository een ritme heeft maar niet vanzelf start, omdat de gebruiker
	// dat nog niet toestond.
	Blocked []string `json:"blocked"`
	// History zijn de uitkomsten, de nieuwste eerst; ze blijven over een herstart van de app bewaard.
	History []ScheduleRecord `json:"history"`
}

// Overview geeft de stand van de scheduler voor het overzicht. Wat niet vanzelf mag starten is dat van de repository in root
// (leeg: niets), en wordt bij elke aanroep gevraagd in plaats van bij een tik onthouden: zo staat er niets van een andere
// repository, en is het weg zodra de gebruiker het toestond.
func (s *ScheduleService) Overview(ctx context.Context, root string) ScheduleOverview {
	paused := s.options.Paused != nil && s.options.Paused()

	var blocked []string
	if root != "" {
		for _, source := range s.options.Sources {
			if blocker, ok := source.(ScheduleBlocker); ok {
				blocked = append(blocked, blocker.Blocked(ctx, root)...)
			}
		}
	}

	return ScheduleOverview{
		Enabled: true, Paused: paused, Running: s.RunningAgents(), Max: s.limits().MaxAgents,
		Upcoming: s.Upcoming(), Blocked: blocked, History: s.History(),
	}
}

// ScheduleOverviewService geeft de frontend het overzicht van de scheduler. De scheduler zelf is geen Wails-service.
type ScheduleOverviewService struct {
	scheduler *ScheduleService
}

// NewScheduleOverviewService maakt de service. scheduler mag nil zijn (de servermodus).
func NewScheduleOverviewService(scheduler *ScheduleService) *ScheduleOverviewService {
	return &ScheduleOverviewService{scheduler: scheduler}
}

// Overview geeft de stand van de scheduler: wat er loopt, wat er gepland is en wat er gebeurde. root is de repository die
// de gebruiker open heeft (leeg: geen): alleen daarvan staat erbij wat niet vanzelf start.
func (s *ScheduleOverviewService) Overview(ctx context.Context, root string) ScheduleOverview {
	if s.scheduler == nil {
		return ScheduleOverview{Upcoming: []ScheduleForecast{}, Blocked: []string{}, History: []ScheduleRecord{}}
	}

	overview := s.scheduler.Overview(ctx, root)
	if overview.Upcoming == nil {
		overview.Upcoming = []ScheduleForecast{}
	}
	if overview.Blocked == nil {
		overview.Blocked = []string{}
	}
	if overview.History == nil {
		overview.History = []ScheduleRecord{}
	}
	// Een run van voor de paden, of een testronde, heeft er geen: de frontend krijgt een lege lijst, geen null.
	for i := range overview.History {
		if overview.History[i].Paths == nil {
			overview.History[i].Paths = []string{}
		}
	}

	return overview
}

// limits geeft de grenzen van nu, met de standaard voor wat nul is.
func (s *ScheduleService) limits() ScheduleLimits {
	limits := s.options.Limits()
	defaults := DefaultScheduleLimits()
	if limits.MaxAgents <= 0 {
		limits.MaxAgents = defaults.MaxAgents
	}
	if limits.DailyCap <= 0 {
		limits.DailyCap = defaults.DailyCap
	}

	return limits
}
