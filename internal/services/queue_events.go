package services

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"git-client-mx/internal/textutil"
)

// Een agent die zijn branch done meldde, hoeft niet op de gebruiker te wachten om te horen hoe het afliep. De wachtrij houdt
// per worktree bij wat er met zijn branch gebeurde (landde hij, of faalde Land), en wekt wie wacht bij elke verandering. Met
// de MCP-tool wait_for_queue_event (AgentQueue.Wait) blijft de agent zelf luisteren tot er iets is om op te handelen: een
// falende proef, een conflict, een geslaagde of mislukte merge naar de basis. Zo hoeft de gebruiker een opdracht niet meer in
// zijn terminal te plakken en te bevestigen.

// QueueEventKind is wat er gebeurde waar de agent op wachtte.
type QueueEventKind string

const (
	// EventKindMerged is: de gebruiker zette de branch in de basis; het werk is klaar.
	EventKindMerged QueueEventKind = "merged"
	// EventKindLandFailed is: Land faalde, bijvoorbeeld omdat de tegenspeler een falende test vond of git weigerde.
	EventKindLandFailed QueueEventKind = "land_failed"
	// EventKindNeedsWork is: de proef faalde of botste; Feedback zegt wat te herstellen.
	EventKindNeedsWork QueueEventKind = "needs_work"
	// EventKindExhausted is: zoals needs_work, maar de agent mocht al zo vaak herstellen als de gebruiker toestond.
	EventKindExhausted QueueEventKind = "exhausted"
	// EventKindSeen is: de uitslag is al aan de agent doorgegeven; hij moet eerst herstellen en done melden.
	EventKindSeen QueueEventKind = "seen"
	// EventKindQueueError is: de wachtrij kon de branch niet testen, om een reden buiten de branch.
	EventKindQueueError QueueEventKind = "queue_error"
	// EventKindNotQueued is: de branch staat niet in de wachtrij; de agent meldt eerst done.
	EventKindNotQueued QueueEventKind = "not_queued"
	// EventKindTimeout is: er gebeurde niets binnen de wachttijd; de agent kan opnieuw wachten.
	EventKindTimeout QueueEventKind = "timeout"
)

const (
	// DefaultQueueWait is hoe lang Wait standaard op een event wacht. Een MCP-aanroep die uren duurt, houdt de verbinding en de
	// beurt van de agent vast; daarom is er een grens, en daarna meldt Wait "timeout" en kan de agent opnieuw wachten.
	DefaultQueueWait = 5 * time.Minute
	// MaxQueueWait is de langste wachttijd die een agent kan vragen.
	MaxQueueWait = 10 * time.Minute
)

// queueOutcome is wat er met een branch gebeurde nadat hij uit de rij ging of Land faalde.
type queueOutcome struct {
	kind   QueueEventKind
	branch string
	base   string
	detail string
	// head is de commit van de agent waar de uitkomst over gaat. Staat de worktree intussen op een andere commit, dan is het
	// een uitkomst van een vorige ronde: report_status done zet de nieuwe ronde in een eigen goroutine in de rij, en wie
	// meteen wacht, zou anders de oude "merged" horen.
	head string
}

// QueueEvent is het antwoord van wait_for_queue_event.
type QueueEvent struct {
	Kind     QueueEventKind `json:"kind"`
	Worktree string         `json:"worktree"`
	Base     string         `json:"base"`
	Branch   string         `json:"branch"`
	State    QueueState     `json:"state"`
	Position int            `json:"position"`
	// Feedback is de opdracht om te herstellen (needs_work en exhausted).
	Feedback string `json:"feedback"`
	// Detail is wat er bij merged, land_failed of queue_error te zeggen valt.
	Detail string `json:"detail"`
	// Attempt en Attempts: dit is herstelronde Attempt van hoogstens Attempts (needs_work en exhausted).
	Attempt  int `json:"attempt"`
	Attempts int `json:"attempts"`
}

const (
	// defaultNotQueuedGrace is hoe lang Wait een branch die nog niet in de rij staat de tijd geeft er te komen, en notQueuedRetry hoe
	// vaak hij intussen kijkt.
	defaultNotQueuedGrace = 5 * time.Second
	notQueuedRetry        = 250 * time.Millisecond
)

// notQueuedGrace is de wachttijd voor een branch die nog niet in de rij staat; de tests zetten hem korter.
func (q *MergeQueue) notQueuedGrace() time.Duration {
	if q.graceNotQueued != nil {
		return *q.graceNotQueued
	}

	return defaultNotQueuedGrace
}

// wakeChannel is een kanaal dat sluit bij de eerstvolgende verandering van de wachtrij. Haal het op voor je de toestand leest:
// een verandering daartussen sluit het kanaal al, en de lus leest dan opnieuw.
func (q *MergeQueue) wakeChannel() <-chan struct{} {
	q.wakeMu.Lock()
	defer q.wakeMu.Unlock()

	if q.wake == nil {
		q.wake = make(chan struct{})
	}

	return q.wake
}

// broadcast wekt iedereen die op wakeChannel wacht.
func (q *MergeQueue) broadcast() {
	q.wakeMu.Lock()
	defer q.wakeMu.Unlock()

	if q.wake != nil {
		close(q.wake)
	}
	q.wake = make(chan struct{})
}

// recordOutcome onthoudt wat er met de branch in worktree path gebeurde, tot een agent het hoort of de branch opnieuw in de
// rij komt, en wekt wie wacht.
func (q *MergeQueue) recordOutcome(path string, outcome queueOutcome) {
	q.mu.Lock()
	q.setOutcome(path, outcome)
	q.mu.Unlock()

	q.broadcast()
}

// setOutcome is recordOutcome voor wie q.mu al heeft; de wachtenden worden door de announce erna gewekt.
func (q *MergeQueue) setOutcome(path string, outcome queueOutcome) {
	if q.outcomes == nil {
		q.outcomes = map[string]queueOutcome{}
	}
	q.outcomes[pathKey(path)] = outcome
}

// takeOutcome geeft wat er met de branch in worktree path gebeurde, en vergeet het: elke uitslag hoort een agent één keer.
func (q *MergeQueue) takeOutcome(path string) (queueOutcome, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	outcome, ok := q.outcomes[pathKey(path)]
	delete(q.outcomes, pathKey(path))

	return outcome, ok
}

// forgetOutcome vergeet een oude uitslag van path, omdat de branch opnieuw in de rij komt. Alleen onder q.mu aanroepen.
func (q *MergeQueue) forgetOutcome(path string) {
	delete(q.outcomes, pathKey(path))
}

// waiting zegt of een agent met wait_for_queue_event op de uitslag van de branch in worktree path wacht.
func (q *MergeQueue) waiting(path string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	return q.waiters[pathKey(path)] > 0
}

// addWaiter telt een wachtende agent op (delta 1) of af (-1).
func (q *MergeQueue) addWaiter(path string, delta int) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.waiters == nil {
		q.waiters = map[string]int{}
	}
	key := pathKey(path)
	if q.waiters[key] += delta; q.waiters[key] <= 0 {
		delete(q.waiters, key)
	}
}

// land is Land, met of zonder de poort van de tegenspeler. Het onthoudt hoe het afliep voor de agent die erop wacht.
func (q *MergeQueue) land(ctx context.Context, root, path string, anyway bool) error {
	// Dat het gelukt is, legt landItem zelf vast, op het moment dat het item de rij verlaat.
	item, err := q.landItem(ctx, root, path, anyway)
	if err != nil && item.Path != "" && landFailureConcernsAgent(err) {
		q.recordOutcome(item.Path, queueOutcome{kind: EventKindLandFailed, branch: item.Branch, detail: err.Error(), head: item.Head})
	}

	return err
}

// landFailureConcernsAgent zegt of een mislukte Land iets is voor de agent. Een item dat niet klaarstond of intussen verschoof,
// begint vanzelf opnieuw: de wachtende agent hoort de uitslag van die nieuwe proef.
func landFailureConcernsAgent(err error) bool {
	var failure *Error
	if errors.As(err, &failure) {
		switch failure.Code {
		case CodeQueueNotReady, CodeQueueStale, CodeNotFound:
			return false
		}
	}

	return true
}

// Wait wacht tot er iets met de branch van de worktree waar path in ligt gebeurt waar de agent op moet handelen, hoogstens
// timeout lang (0 is DefaultQueueWait). Dat is een uitslag van de gebruiker (merged, land_failed), een proef die faalde of
// botste (needs_work), of dat de wachtrij de branch niet kon testen. Staat de branch nog te wachten, te testen of klaar, dan
// wacht Wait door: alleen de gebruiker beslist dan over de merge.
//
// Een falende proef geeft Wait aan de agent als de herstelronde van de gebruikersinstelling (AutoFeedback; zonder is dat
// DefaultAutoFeedback) nog niet op is, en één keer per uitslag: zo draait een agent niet eindeloos rondjes.
func (a *AgentQueue) Wait(ctx context.Context, path string, timeout time.Duration) (QueueEvent, error) {
	if path == "" || !filepath.IsAbs(path) {
		return QueueEvent{}, invalidArgument("worktree must be an absolute path")
	}
	root, worktree := a.queue.workspace.worktreeOf(ctx, path)
	if root == "" {
		return QueueEvent{}, invalidArgument("not a worktree of a repository that is open in Git Client MX: " + textutil.Clip(path, 200))
	}
	if timeout <= 0 {
		timeout = DefaultQueueWait
	}
	timeout = min(timeout, MaxQueueWait)

	a.queue.addWaiter(worktree, 1)
	defer a.queue.addWaiter(worktree, -1)

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	start := time.Now()

	for {
		// Eerst het kanaal, dan de toestand: een verandering tussen die twee wekt de lus meteen weer.
		wake := a.queue.wakeChannel()

		event, done, err := a.queue.eventFor(ctx, root, worktree)
		if err != nil {
			return QueueEvent{}, err
		}
		// report_status done zet de branch in de rij in een eigen goroutine: wie meteen daarna wacht, kan hem er even niet in zien.
		settling := done && event.Kind == EventKindNotQueued && time.Since(start) < a.queue.notQueuedGrace()
		if done && !settling {
			return event, nil
		}

		var retry <-chan time.Time
		if settling {
			retry = time.After(notQueuedRetry)
		}

		select {
		case <-retry:
		case <-wake:
		case <-timer.C:
			event.Kind = EventKindTimeout

			return event, nil
		case <-ctx.Done():
			return QueueEvent{}, &Error{Code: CodeInternal, Detail: fmt.Sprintf("stopped waiting: %v", ctx.Err())}
		}
	}
}

// eventFor is de toestand van de branch in worktree: done als de agent er nu iets mee moet, anders de toestand om mee te
// melden als de wachttijd om is.
func (q *MergeQueue) eventFor(ctx context.Context, root, worktree string) (QueueEvent, bool, error) {
	// Wat de gebruiker deed, gaat voor wat de rij nu zegt: een gelande branch staat er niet meer in.
	if outcome, ok := q.takeOutcome(worktree); ok && !q.outcomeIsOld(ctx, root, worktree, outcome) {
		event := QueueEvent{Kind: outcome.kind, Worktree: worktree, Branch: outcome.branch, Base: outcome.base, Detail: outcome.detail}

		return event, true, nil
	}

	list, err := q.List(ctx, root)
	if err != nil {
		return QueueEvent{}, false, err
	}
	event := QueueEvent{Worktree: worktree, Base: list.Base, Kind: EventKindNotQueued}

	position := slices.IndexFunc(list.Items, func(item QueueItem) bool { return samePath(item.Path, worktree) })
	if position < 0 {
		return event, true, nil
	}
	item := list.Items[position]
	event.Branch, event.State, event.Position = item.Branch, item.State, position+1

	switch item.State {
	case QueueConflict, QueueFailed:
	case QueueReady:
		return q.coverageEvent(root, worktree, list.Base, item, event)
	default:
		return event, false, nil
	}

	// Een proef die niet aan de branch ligt (de wachtrij zelf, of een voorganger): geen opdracht om te herstellen.
	if item.Feedback == "" {
		if item.Error == "" || len(item.Behind) > 0 {
			return event, false, nil
		}
		event.Kind, event.Detail = EventKindQueueError, item.Error

		return event, true, nil
	}

	event.Feedback = item.Feedback
	event.Kind, event.Attempt, event.Attempts = q.claimRepair(root, worktree)

	return event, true, nil
}

// coverageEvent is de ronde voor ongedekte regels (120) van een geslaagde proef: alleen als de gebruiker de wachtrij fouten
// vanzelf laat doorgeven, en één keer per done. Anders wacht de agent verder tot de gebruiker merget.
func (q *MergeQueue) coverageEvent(root, worktree, base string, item QueueItem, event QueueEvent) (QueueEvent, bool, error) {
	if !coverageRoundDue(item) || !q.autoOn(root) {
		return event, false, nil
	}
	kind, attempt, attempts := q.claimRepair(root, worktree)
	if kind != EventKindNeedsWork {
		return event, false, nil
	}
	event.Kind, event.Attempt, event.Attempts = kind, attempt, attempts
	event.Feedback = coveragePrompt(item.Branch, base, "", *item.Coverage)

	return event, true, nil
}

// autoOn zegt of de gebruiker de wachtrij van root fouten vanzelf aan agents laat doorgeven.
func (q *MergeQueue) autoOn(root string) bool {
	rq, _, err := q.queueOf(context.Background(), root)

	return err == nil && q.autoAttempts(rq.main) > 0
}

// outcomeIsOld zegt of de agent na outcome verder werkte: zijn worktree staat op een andere commit dan die waar de uitkomst over
// gaat. Is dat niet te lezen, dan telt de uitkomst: liever één keer te veel gehoord dan een merge gemist.
func (q *MergeQueue) outcomeIsOld(ctx context.Context, root, worktree string, outcome queueOutcome) bool {
	if outcome.head == "" {
		return false
	}
	wt, err := q.worktrees.find(ctx, root, worktree)

	return err == nil && wt.Head != "" && wt.Head != outcome.head
}

// claimRepair beslist of de agent van worktree de falende proef nu mag herstellen, en telt die ronde mee. Het geeft
// needs_work voor een nieuwe ronde, seen als de agent deze uitslag al kreeg en eerst moet herstellen, en exhausted als de
// gebruiker niet meer rondes toestaat.
func (q *MergeQueue) claimRepair(root, worktree string) (kind QueueEventKind, attempt, attempts int) {
	rq, _, err := q.queueOf(context.Background(), root)
	if err != nil {
		return EventKindSeen, 0, 0
	}
	attempts = q.autoAttempts(rq.main)
	if attempts <= 0 {
		attempts = DefaultAutoFeedback
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	entry := rq.find(worktree)
	switch {
	case entry == nil:
		return EventKindSeen, 0, attempts
	case entry.handed:
		// De wachtrij gaf deze uitslag al aan deze wachtende agent (sendAuto); de ronde is geteld.
		entry.handed = false

		return EventKindNeedsWork, entry.sent, attempts
	case !entry.fresh:
		return EventKindSeen, entry.sent, attempts
	case entry.sent >= attempts:
		entry.fresh = false

		return EventKindExhausted, entry.sent, attempts
	}
	entry.fresh = false
	entry.sent++

	return EventKindNeedsWork, entry.sent, attempts
}
