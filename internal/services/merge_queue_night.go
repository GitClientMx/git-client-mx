package services

import (
	"context"
)

// Het nachtvenster voor de merge-wachtrij (roadmap 113). Met "Tests alleen in het nachtvenster" blijft een item dat
// overdag binnenkomt waiting, met de aanduiding "wacht tot 23:00"; de scheduler (111) maakt de wachtrij wakker als het
// venster opengaat. Alleen het begin van de test wacht: wat al test of klaarstaat blijft zoals het is, en Land blijft
// altijd handmatig. "Test now" laat één item toch meteen beginnen.

// NightOnlySettings bewaart per repository of de wachtrij alleen in het nachtvenster test; in de desktop-app de
// instellingen. Een implementatie van TestCommands die dit niet kent, houdt het uit.
type NightOnlySettings interface {
	NightOnlyTests(repository string) (bool, error)
	SetNightOnlyTests(repository string, only bool) error
}

// NightOnly zegt of de wachtrij van de repository in root alleen in het nachtvenster test.
func (q *MergeQueue) NightOnly(ctx context.Context, root string) (bool, error) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return false, err
	}

	return q.nightOnly(rq.main), nil
}

// SetNightOnly bewaart de keuze. Wat al test of klaarstaat, blijft zoals het is; wachtende items volgen de nieuwe keuze
// meteen: uit zet ze aan de beurt, aan houdt ze vast tot het venster.
func (q *MergeQueue) SetNightOnly(ctx context.Context, root string, only bool) error {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}
	settings, ok := q.tests.(NightOnlySettings)
	if !ok {
		return &Error{Code: CodeUnsupported, Detail: "a night window is only possible in the desktop app"}
	}
	if err := settings.SetNightOnlyTests(rq.main, only); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	q.changed(rq)

	return nil
}

// TestNow laat het wachtende item op path nu beginnen, ook buiten het nachtvenster. Het geldt alleen voor dit item en
// tot het opnieuw in de rij komt.
func (q *MergeQueue) TestNow(ctx context.Context, root, path string) error {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}

	q.mu.Lock()
	entry := rq.find(path)
	if entry != nil {
		entry.now = true
	}
	q.mu.Unlock()

	if entry == nil {
		return &Error{Code: CodeNotFound, Detail: path}
	}
	q.changed(rq)

	return nil
}

// TestRoundMode geeft de geplande testronde op main van de repository in root: "" (uit), "nightly" of "weekly".
func (q *MergeQueue) TestRoundMode(ctx context.Context, root string) (string, error) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return "", err
	}

	return q.testRoundMode(rq.main), nil
}

// SetTestRoundMode bewaart de keuze. De laatste ronde blijft onthouden, zodat omschakelen niet meteen een ronde start.
func (q *MergeQueue) SetTestRoundMode(ctx context.Context, root, mode string) error {
	if mode != TestRoundOff && mode != TestRoundNightly && mode != TestRoundWeekly {
		return invalidArgument("choose off, nightly or weekly")
	}
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}
	store, ok := q.tests.(TestRoundStore)
	if !ok {
		return &Error{Code: CodeUnsupported, Detail: "a scheduled test round is only possible in the desktop app"}
	}
	round, err := store.TestRound(rq.main)
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	round.Mode = mode
	if err := store.SetTestRound(rq.main, round); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	q.announce(rq)

	return nil
}

// testRoundMode is de keuze voor de repository met hoofdwerkmap main; zonder instellingen uit.
func (q *MergeQueue) testRoundMode(main string) string {
	store, ok := q.tests.(TestRoundStore)
	if !ok {
		return TestRoundOff
	}
	round, err := store.TestRound(main)
	if err != nil {
		return TestRoundOff
	}

	return round.Mode
}

// nightWindow is het nachtvenster van de instellingen; zonder instellingen de standaard.
func (q *MergeQueue) nightWindow() NightWindow {
	store, ok := q.tests.(ScheduleLimitsStore)
	if !ok {
		return DefaultNightWindow
	}

	return limitsFunc(store)().Window
}

// nightOnly is de keuze voor de repository met hoofdwerkmap main; zonder instellingen uit.
func (q *MergeQueue) nightOnly(main string) bool {
	settings, ok := q.tests.(NightOnlySettings)
	if !ok {
		return false
	}
	only, err := settings.NightOnlyTests(main)

	return err == nil && only
}

// nightHeld geeft een functie die zegt of een item nu moet wachten op het nachtvenster. Alleen onder q.mu aanroepen.
func (q *MergeQueue) nightHeld(rq *repoQueue) func(*queueEntry) bool {
	if !q.nightOnly(rq.main) {
		return func(*queueEntry) bool { return false }
	}
	_, inWindow := q.nightWindow().contains(q.now())

	return func(e *queueEntry) bool { return !inWindow && !e.now }
}

// markNightWaits zet bij elk wachtend item dat op het venster wacht het uur waarop het begint, en wist het bij de rest.
// Alleen onder q.mu aanroepen.
func (q *MergeQueue) markNightWaits(rq *repoQueue) {
	held, window := q.nightHeld(rq), q.nightWindow()
	for _, entry := range rq.items {
		entry.item.WaitsUntil = ""
		if entry.item.State == QueueWaiting && held(entry) {
			entry.item.WaitsUntil = window.startLabel()
		}
	}
}

// WakeNightQueue laat de wachtrij van root controleren of het nachtvenster openging, voor de scheduler: een wachtend
// item begint dan zonder dat iemand iets doet. Een functie en geen methode: Wails maakt van elke methode een binding.
func WakeNightQueue(ctx context.Context, q *MergeQueue, root string) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return
	}
	if _, inWindow := q.nightWindow().contains(q.now()); inWindow && q.nightOnly(rq.main) {
		q.schedule(rq)
	}
}
