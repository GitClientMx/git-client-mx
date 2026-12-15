package services

import (
	"slices"
	"sync"

	"git-client-mx/internal/events"
	"git-client-mx/internal/git"
)

// Events gaan twee kanten op: naar de frontend via een Notifier, en tussen de services via listeners. De namen, de definities
// en de losse data van de events naar de frontend staan in package events; versturen gaat met Emit op de definitie.

// Notifier stuurt een event naar de frontend: events.Notifier, hier onder de naam die de services gebruiken.
type Notifier = events.Notifier

// De definities van de events waarvan de data bij het domein van een service hoort. Package events kan die types niet
// importeren, dus staan ze hier; de andere definities staan in package events.
var (
	// TerminalPromptEvent: zie events.NameTerminalPrompt.
	TerminalPromptEvent = events.Define[TerminalPrompt](events.NameTerminalPrompt)
	// ScheduleStartedEvent: zie events.NameScheduleStarted.
	ScheduleStartedEvent = events.Define[ScheduleRecord](events.NameScheduleStarted)
	// BisectRunChangedEvent: zie events.NameBisectRunChanged.
	BisectRunChangedEvent = events.Define[BisectRunEvent](events.NameBisectRunChanged)
)

// silent is de Notifier van een service die niets te melden heeft.
type silent struct{}

// Emit doet niets.
func (silent) Emit(string, any) {}

// notifierOrSilent maakt van een ontbrekende Notifier een die niets doet. Elke constructor gebruikt hem, zodat de
// services zelf niet op nil hoeven te letten.
func notifierOrSilent(notifier Notifier) Notifier {
	if notifier == nil {
		return silent{}
	}

	return notifier
}

// progressEvents meldt de voortgang van operation in root als events.NameSyncProgress.
func progressEvents(notifier Notifier, root string, operation SyncOperation) func(git.Progress) {
	return func(p git.Progress) {
		events.SyncProgressEvent.Emit(notifier, SyncProgress{Root: root, Operation: operation, Phase: p.Phase, Percent: p.Percent, Text: p.Text})
	}
}

// listeners zijn de functies in de backend die bij een gebeurtenis aangeroepen willen worden. De nulwaarde is leeg en
// klaar voor gebruik. Het slot is van de lijst zelf: wie all onder zijn eigen slot aanroept, krijgt de lijst van dat moment,
// en roept de functies daarna buiten zijn slot aan.
type listeners[F any] struct {
	mu  sync.Mutex
	fns []F
}

// add zet fn bij de lijst.
func (l *listeners[F]) add(fn F) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.fns = append(l.fns, fn)
}

// all geeft een kopie van de lijst.
func (l *listeners[F]) all() []F {
	l.mu.Lock()
	defer l.mu.Unlock()

	return slices.Clone(l.fns)
}
