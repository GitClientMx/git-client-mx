package settings

import (
	"slices"
	"time"
)

// Routines (docs/nice/agents-slimmer.md, 80): per repository opdrachten die de gebruiker met één
// knop als agent laat draaien en die hooguit een branch opleveren. Ze staan in de instellingen van
// de app, niet in de repository: een agent zou ze daar zelf kunnen aanpassen, zoals het
// testcommando en de grenzen.

// DefaultRoutineLimit is hoeveel open routine-branches een repository standaard mag hebben.
const DefaultRoutineLimit = 3

// RoutineRun is één keer dat een routine draaide: de worktree en de branch die ervoor kwamen.
type RoutineRun struct {
	Branch string `json:"branch"`
	Path   string `json:"path"`
	// Base is de commit waarvan de branch begon: staat de branch er nog op, dan heeft de agent niets
	// voorgesteld (of is hij er nog mee bezig).
	Base    string    `json:"base"`
	Started time.Time `json:"started"`
	// Nothing is waar als de agent klaar meldde zonder een commit: de routine vond niets. De run telt
	// dan niet meer als open (het slot is vrij) en de lege branch en worktree zijn opgeruimd.
	Nothing bool `json:"nothing"`
}

// Routine is een opdracht voor een achtergrond-agent.
type Routine struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Task is de opdracht voor Claude Code, door de gebruiker te bewerken.
	Task string `json:"task"`
	// Builtin is true voor een ingebouwde routine. Ook die is te schrappen (RoutineSet.Removed) en terug te zetten.
	Builtin bool `json:"builtin"`
	// Paused: de routine start niet meer, tot de gebruiker hem hervat. PausedReason zegt waarom.
	Paused       bool      `json:"paused"`
	PausedReason string    `json:"pausedReason"`
	PausedAt     time.Time `json:"pausedAt"`
	// ResumedAt: afwijzingen van vóór dit moment tellen niet meer mee voor het pauzeren.
	ResumedAt time.Time `json:"resumedAt"`
	// Schedule is het ritme: "" (alleen op verzoek), "daily", "daily@HH:MM" (elke dag na dat tijdstip) of "after_merge". De app start de routine
	// dan zelf, maar alleen terwijl hij open staat.
	Schedule string `json:"schedule"`
	// ScheduledAt is wanneer het ritme werd ingesteld; "daily" telt vanaf de laatste run of dit moment.
	ScheduledAt time.Time `json:"scheduledAt"`
	// SeenHead is de commit van de hoofdbranch bij de laatste run of bij het instellen van het ritme;
	// "after_merge" is aan de beurt als de hoofdbranch daarna verder is gekomen.
	SeenHead string `json:"seenHead"`
	// Runs zijn de laatste keren dat hij draaide, de oudste eerst.
	Runs []RoutineRun `json:"runs"`
}

// RoutineSet zijn de routines van een repository en hun grens.
type RoutineSet struct {
	// MaxOpen is hoeveel open routine-branches de repository hoogstens heeft; 0 is de standaard.
	MaxOpen  int       `json:"maxOpen"`
	Routines []Routine `json:"routines"`
	// Removed zijn de ID's van ingebouwde routines die de gebruiker schrapte: de lijst zet ze er niet
	// meer bij, tot hij ze terugzet.
	Removed []string `json:"removed,omitempty"`
}

// Routines geeft de routines van de repository met hoofdwerkmap repository.
func (s *Store) Routines(repository string) (RoutineSet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return RoutineSet{}, err
	}

	set := d.Routines[repositoryKey(repository)]
	set.Routines = cloneRoutines(set.Routines)
	set.Removed = slices.Clone(set.Removed)

	return set, nil
}

// SetRoutines bewaart de routines van de repository; een lege set haalt ze weg.
func (s *Store) SetRoutines(repository string, set RoutineSet) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return err
	}
	key := repositoryKey(repository)
	if set.MaxOpen == 0 && len(set.Routines) == 0 && len(set.Removed) == 0 {
		delete(d.Routines, key)
	} else {
		if d.Routines == nil {
			d.Routines = map[string]RoutineSet{}
		}
		set.Routines = cloneRoutines(set.Routines)
		set.Removed = slices.Clone(set.Removed)
		d.Routines[key] = set
	}

	return s.save(d)
}

// cloneRoutines kopieert routines met hun runs, zodat de aanroeper niets van de store deelt.
func cloneRoutines(routines []Routine) []Routine {
	out := slices.Clone(routines)
	for i := range out {
		out[i].Runs = slices.Clone(out[i].Runs)
	}

	return out
}
