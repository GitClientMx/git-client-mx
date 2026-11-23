package services

import (
	"context"
	"reflect"
	"time"
)

// De poller van de tab Repository. Eén goroutine per geopende repository vraagt de forge met een eigen ritme en meldt met
// EventForgeChanged dat er iets veranderde. De frontend hoeft zelf niet te pollen: hij haalt het nieuwe antwoord op als de
// melding komt, en dat komt dan uit de cache die de poller net vulde.

// EventForgeChanged meldt dat de activiteit van de forge achter een repository veranderde; de data is een ForgeChanged.
const EventForgeChanged = "forge:changed"

// ForgeChanged zegt van welke repository de activiteit (runs, issues of pull requests) veranderde.
type ForgeChanged struct {
	Root string `json:"root"`
}

// activityPoll is het ritme van de poller.
type activityPoll struct {
	// running is de pauze zolang er een run loopt: een push wil je zien afronden.
	running time.Duration
	// idle is de pauze als niets loopt, en na een weigering of beperking van de forge: anoniem is de limiet krap.
	idle time.Duration
	// boosted is de pauze na BoostActivity, tot de boost voorbij is.
	boosted time.Duration
	// boost is hoe lang BoostActivity snel laat vragen.
	boost time.Duration
}

var defaultActivityPoll = activityPoll{
	running: 15 * time.Second,
	idle:    90 * time.Second,
	boosted: 5 * time.Second,
	boost:   3 * time.Minute,
}

// activityWatch is de poller van één repository.
type activityWatch struct {
	cancel context.CancelFunc
	// wake maakt de poller wakker uit zijn pauze, na een boost.
	wake chan struct{}
	// boostUntil is tot wanneer er snel gevraagd wordt. Onder ForgeService.mu.
	boostUntil time.Time
}

// WatchActivity laat de forge achter root pollen en meldt een verandering met EventForgeChanged. Een tweede aanroep voor
// dezelfde repository doet niets: de frontend telt zelf wie meekijkt en roept UnwatchActivity aan als dat er niemand meer is.
// De poller stopt ook als de repository sluit.
func (s *ForgeService) WatchActivity(root string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, running := s.watches[root]; running {
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	watch := &activityWatch{cancel: cancel, wake: make(chan struct{}, 1)}
	s.watches[root] = watch

	go s.watchLoop(ctx, root, watch)

	return nil
}

// UnwatchActivity stopt de poller van root. Zonder poller doet het niets.
func (s *ForgeService) UnwatchActivity(root string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if watch, ok := s.watches[root]; ok {
		watch.cancel()
		delete(s.watches, root)
	}
}

// BoostActivity laat de poller van root een tijd lang snel vragen, en meteen nu: na een push wil je weten wanneer de run
// begint. Zonder poller doet het niets.
func (s *ForgeService) BoostActivity(root string) {
	s.mu.Lock()
	watch, ok := s.watches[root]
	if ok {
		watch.boostUntil = s.now().Add(s.poll.boost)
	}
	s.mu.Unlock()

	if !ok {
		return
	}

	select {
	case watch.wake <- struct{}{}:
	default:
	}
}

func (s *ForgeService) watchLoop(ctx context.Context, root string, watch *activityWatch) {
	var (
		last RepositoryActivity
		have bool
	)

	defer func() {
		s.mu.Lock()
		// Alleen de eigen poller weghalen: na Unwatch en Watch kan er al een nieuwe staan.
		if s.watches[root] == watch {
			delete(s.watches, root)
		}
		s.mu.Unlock()
	}()

	for {
		// Een repository die sluit, laat geen poller achter.
		if s.workspace.require(root) != nil {
			return
		}

		activity, err := s.repositoryActivity(ctx, root, true)
		if ctx.Err() != nil {
			return
		}

		if err == nil && (!have || !reflect.DeepEqual(last, activity)) {
			last, have = activity, true
			if s.notifier != nil {
				s.notifier.Emit(EventForgeChanged, ForgeChanged{Root: root})
			}
		}

		timer := time.NewTimer(s.pause(watch, activity))

		select {
		case <-ctx.Done():
			timer.Stop()

			return
		case <-watch.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// pause is hoe lang de poller wacht voor hij opnieuw vraagt.
func (s *ForgeService) pause(watch *activityWatch, activity RepositoryActivity) time.Duration {
	s.mu.Lock()
	boosted := s.now().Before(watch.boostUntil)
	s.mu.Unlock()

	switch {
	case activity.Reason != "":
		// De forge weigerde of remde ons af: niet harder aandringen, ook niet na een boost.
		return s.poll.idle
	case boosted:
		return s.poll.boosted
	case activity.Running:
		return s.poll.running
	default:
		return s.poll.idle
	}
}
