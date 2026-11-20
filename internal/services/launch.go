package services

import "sync"

// De commandoregel (roadmap 59): `git-client-mx <map>` opent die map als tab in de lopende app, of start de app en opent hem
// daar. Wat de gebruiker in zijn terminal typte, komt hier als pad aan; de weergave haalt het op en opent de repository.

// EventLaunchOpen meldt dat er een map aan de app gegeven is terwijl hij draait; de weergave haalt hem dan op met
// LaunchService.Take. De data is leeg: het pad zelf gaat nooit door het event, zodat er maar één weg is om het op te halen.
const EventLaunchOpen = "launch:open"

// LaunchQueue houdt de map vast die de gebruiker aan de app gaf, tot de weergave hem ophaalt. Het is geen service: de
// app zelf zet er een pad in (Offer), de weergave haalt het eruit via LaunchService.
type LaunchQueue struct {
	mu       sync.Mutex
	path     string
	notifier Notifier
}

// NewLaunchQueue maakt een LaunchQueue. notifier mag nil zijn: dan is er geen event, alleen Take.
func NewLaunchQueue(notifier Notifier) *LaunchQueue {
	return &LaunchQueue{notifier: notifier}
}

// Offer zet path klaar en meldt het de weergave. Een tweede pad voor het eerste is opgehaald vervangt het: de laatste
// wens van de gebruiker telt.
func (q *LaunchQueue) Offer(path string) {
	if path == "" {
		return
	}

	q.mu.Lock()
	q.path = path
	q.mu.Unlock()

	if q.notifier != nil {
		q.notifier.Emit(EventLaunchOpen, "")
	}
}

// LaunchService geeft de weergave de map die de gebruiker via de commandoregel meegaf.
type LaunchService struct {
	queue *LaunchQueue
}

// NewLaunchService maakt een LaunchService voor queue.
func NewLaunchService(queue *LaunchQueue) *LaunchService {
	return &LaunchService{queue: queue}
}

// Take geeft de klaarstaande map, of "" als er geen is, en haalt hem weg: elke map wordt één keer geopend.
func (s *LaunchService) Take() string {
	s.queue.mu.Lock()
	defer s.queue.mu.Unlock()

	path := s.queue.path
	s.queue.path = ""

	return path
}
