package services

import (
	"context"
	"fmt"
	"sync"
	"time"

	"git-client-mx/internal/settings"
)

// De instelbare grenzen van de scheduler (roadmap 111): hoeveel agents tegelijk, hoeveel starts per dag, en het nachtvenster
// met zijn plekken per nacht. De app begint met de standaard; de gebruiker past ze aan in Instellingen.

// De standaard en de grenzen waarbinnen de gebruiker kiest.
const (
	DefaultNightStartHour = 23
	DefaultNightEndHour   = 6
	DefaultNightStarts    = 2

	MaxScheduledAgentsLimit = 8
	MaxScheduleDailyCap     = 50
	MaxNightStartsLimit     = 10
)

// NightWindow is het nachtvenster in hele uren van de lokale tijd; Start na End loopt over middernacht heen.
type NightWindow struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// DefaultNightWindow is 23:00 tot 06:00.
var DefaultNightWindow = NightWindow{Start: DefaultNightStartHour, End: DefaultNightEndHour}

// contains zegt of now in het venster valt, en geeft de datum waarop die nacht begon, als sleutel voor de telling.
func (w NightWindow) contains(now time.Time) (string, bool) {
	hour := now.Hour()
	if w.Start > w.End {
		switch {
		case hour >= w.Start:
			return now.Format(time.DateOnly), true
		case hour < w.End:
			return now.AddDate(0, 0, -1).Format(time.DateOnly), true
		}

		return "", false
	}
	if hour >= w.Start && hour < w.End {
		return now.Format(time.DateOnly), true
	}

	return "", false
}

// nextStart is het eerstvolgende moment dat het venster open is: nu als het al open is, anders het begin van vandaag. Is dat
// begin al voorbij (het venster van vandaag was al, bij een venster overdag), dan dat van morgen.
func (w NightWindow) nextStart(now time.Time) time.Time {
	if _, in := w.contains(now); in {
		return now
	}

	start := time.Date(now.Year(), now.Month(), now.Day(), w.Start, 0, 0, 0, now.Location())
	if !start.After(now) {
		start = start.AddDate(0, 0, 1)
	}

	return start
}

// startOf is het begin van het venster op de dag van day.
func (w NightWindow) startOf(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), w.Start, 0, 0, 0, day.Location())
}

// startLabel is het uur waarop het venster begint, zoals "23:00".
func (w NightWindow) startLabel() string {
	return fmt.Sprintf("%02d:00", w.Start)
}

// ScheduleLimits zijn de grenzen die de scheduler en zijn bronnen gebruiken, met de standaard ingevuld.
type ScheduleLimits struct {
	MaxAgents   int         `json:"maxAgents"`
	DailyCap    int         `json:"dailyCap"`
	Window      NightWindow `json:"window"`
	NightStarts int         `json:"nightStarts"`
	// PublishByItself laat de scheduler ook de publiceerroutine starten. Die pusht main en de tags naar buiten, dus staat dit
	// standaard uit en kiest de gebruiker het zelf.
	PublishByItself bool `json:"publishByItself"`
}

// DefaultScheduleLimits zijn de grenzen zonder instelling.
func DefaultScheduleLimits() ScheduleLimits {
	return ScheduleLimits{MaxAgents: DefaultMaxScheduledAgents, DailyCap: DefaultScheduleDailyCap, Window: DefaultNightWindow, NightStarts: DefaultNightStarts}
}

// limitsOf maakt van wat bewaard is de grenzen, met de standaard voor wat leeg of onzinnig is.
func limitsOf(stored settings.ScheduleLimits) ScheduleLimits {
	limits := DefaultScheduleLimits()
	limits.PublishByItself = stored.PublishByItself
	if stored.MaxAgents > 0 {
		limits.MaxAgents = min(stored.MaxAgents, MaxScheduledAgentsLimit)
	}
	if stored.DailyCap > 0 {
		limits.DailyCap = min(stored.DailyCap, MaxScheduleDailyCap)
	}
	if stored.NightStarts > 0 {
		limits.NightStarts = min(stored.NightStarts, MaxNightStartsLimit)
	}
	// Allebei 0 is "niet ingesteld": het venster 0 tot 0 bestaat niet.
	if stored.NightStart != stored.NightEnd && stored.NightStart >= 0 && stored.NightStart < 24 && stored.NightEnd >= 0 && stored.NightEnd < 24 {
		limits.Window = NightWindow{Start: stored.NightStart, End: stored.NightEnd}
	}

	return limits
}

// ScheduleLimitsStore is waar de grenzen staan: de instellingen van de app.
type ScheduleLimitsStore interface {
	ScheduleLimits() (settings.ScheduleLimits, error)
	SetScheduleLimits(limits settings.ScheduleLimits) error
}

// LimitsFrom geeft een functie die de grenzen bij elke aanroep uit store leest, voor de scheduler en zijn bronnen.
func LimitsFrom(store ScheduleLimitsStore) func() ScheduleLimits {
	return limitsFunc(store)
}

// limitsFunc geeft een functie die de grenzen bij elke aanroep uit store leest, zodat een wijziging meteen geldt. Zonder
// store (nil) zijn het altijd de standaardwaarden.
func limitsFunc(store ScheduleLimitsStore) func() ScheduleLimits {
	return func() ScheduleLimits {
		if store == nil {
			return DefaultScheduleLimits()
		}
		stored, err := store.ScheduleLimits()
		if err != nil {
			return DefaultScheduleLimits()
		}

		return limitsOf(stored)
	}
}

// ScheduleSettingsService laat de gebruiker de grenzen van de scheduler zien en aanpassen.
type ScheduleSettingsService struct {
	store ScheduleLimitsStore

	mu sync.Mutex
}

// NewScheduleSettingsService maakt de service.
func NewScheduleSettingsService(store ScheduleLimitsStore) *ScheduleSettingsService {
	return &ScheduleSettingsService{store: store}
}

// Limits geeft de grenzen die nu gelden, met de standaard ingevuld.
func (s *ScheduleSettingsService) Limits(_ context.Context) (ScheduleLimits, error) {
	return limitsFunc(s.store)(), nil
}

// SetLimits bewaart de grenzen. Een grens buiten zijn bereik, of een venster met gelijk begin en eind, wordt geweigerd.
func (s *ScheduleSettingsService) SetLimits(_ context.Context, limits ScheduleLimits) error {
	switch {
	case limits.MaxAgents < 1 || limits.MaxAgents > MaxScheduledAgentsLimit:
		return invalidArgument(fmt.Sprintf("run 1 to %d scheduled agents at a time", MaxScheduledAgentsLimit))
	case limits.DailyCap < 1 || limits.DailyCap > MaxScheduleDailyCap:
		return invalidArgument(fmt.Sprintf("allow 1 to %d scheduled starts a day", MaxScheduleDailyCap))
	case limits.NightStarts < 1 || limits.NightStarts > MaxNightStartsLimit:
		return invalidArgument(fmt.Sprintf("allow 1 to %d starts a night", MaxNightStartsLimit))
	case limits.Window.Start < 0 || limits.Window.Start > 23 || limits.Window.End < 0 || limits.Window.End > 23:
		return invalidArgument("give the night window in hours from 0 to 23")
	case limits.Window.Start == limits.Window.End:
		return invalidArgument("the night window cannot start and end at the same hour")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return toError(s.store.SetScheduleLimits(settings.ScheduleLimits{
		MaxAgents: limits.MaxAgents, DailyCap: limits.DailyCap, NightStart: limits.Window.Start, NightEnd: limits.Window.End, NightStarts: limits.NightStarts,
		PublishByItself: limits.PublishByItself,
	}))
}
