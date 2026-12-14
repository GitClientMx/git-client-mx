package services

import (
	"context"
	"slices"
	"time"
)

// RoutineSchedule is de bron van de routines (80) voor de scheduler (111): wat volgens zijn ritme aan de beurt is,
// start de backend zelf, in een terminal in de app, zoals Run now het via de frontend deed.
type RoutineSchedule struct {
	routines  *RoutineService
	worktrees *WorktreeService
	limits    func() ScheduleLimits
}

// NewRoutineSchedule maakt de bron. limits zegt of de publiceerroutine ook vanzelf mag starten; nil is de standaard (nee).
func NewRoutineSchedule(routines *RoutineService, worktrees *WorktreeService, limits func() ScheduleLimits) *RoutineSchedule {
	if limits == nil {
		limits = DefaultScheduleLimits
	}

	return &RoutineSchedule{routines: routines, worktrees: worktrees, limits: limits}
}

// startsByItself zegt of de scheduler de routine met dit ID mag starten. De publiceerroutine pusht naar buiten en doet dat alleen
// als de gebruiker dat in Instellingen aanzette.
func (r *RoutineSchedule) startsByItself(id string) bool {
	return id != BuiltinRoutinePublish || r.limits().PublishByItself
}

// Name is de naam van de bron in de geschiedenis.
func (*RoutineSchedule) Name() string { return "routines" }

// Due geeft de routines die aan de beurt zijn en mogen starten. De publiceerroutine staat er alleen bij als de gebruiker
// in Instellingen koos dat hij vanzelf mag draaien: hij pusht naar buiten, en een ritme alleen is daarvoor niet genoeg.
func (r *RoutineSchedule) Due(ctx context.Context, root string) ([]ScheduledItem, error) {
	list, err := r.routines.List(ctx, root)
	if err != nil {
		return nil, err
	}

	var due []ScheduledItem
	for _, routine := range list.Routines {
		if routine.Due && r.startsByItself(routine.ID) {
			due = append(due, ScheduledItem{ID: routine.ID, Title: routine.Title, Agents: 1})
		}
	}

	return due, nil
}

// Start maakt de worktree van de routine en start Claude Code erin. Mislukt het starten, dan staat de run wel in de
// instellingen: de branch telt als open, en de routine start niet nog eens tot de gebruiker hem opruimt.
func (r *RoutineSchedule) Start(ctx context.Context, root, id string) (ScheduleLaunch, error) {
	started, err := r.routines.Run(ctx, root, id)
	if err != nil {
		return ScheduleLaunch{}, err
	}

	return startAgents(ctx, r.worktrees, root, started)
}

// startAgents start Claude Code in de worktrees van started, elk in een terminal in de app. Het stopt bij de eerste
// terminal die niet start, en geeft dan wat al liep met de fout. De worktrees staan er al: ze horen altijd bij de run.
func startAgents(ctx context.Context, worktrees *WorktreeService, root string, started StartedTask) (ScheduleLaunch, error) {
	launch := ScheduleLaunch{Terminals: make([]string, 0, len(started.Paths)), Paths: slices.Clone(started.Paths)}
	for _, path := range started.Paths {
		terminal, err := worktrees.StartTaskInApp(ctx, root, path, started.Task)
		if err != nil {
			return launch, err
		}
		launch.Terminals = append(launch.Terminals, terminal.ID)
	}

	return launch, nil
}

// Blocked geeft de routines met een ritme die niet vanzelf starten omdat de gebruiker dat niet toestond: nu alleen de
// publiceerroutine. Gepauzeerd telt niet, want dan start hij ook met toestemming niet.
func (r *RoutineSchedule) Blocked(ctx context.Context, root string) []string {
	list, err := r.routines.List(ctx, root)
	if err != nil {
		return nil
	}

	var blocked []string
	for _, routine := range list.Routines {
		if routine.Schedule != "" && !routine.Paused && !r.startsByItself(routine.ID) {
			blocked = append(blocked, routine.Title)
		}
	}

	return blocked
}

// Upcoming is per routine met een ritme op de klok de eerstvolgende run: "daily@HH:MM" op dat uur, "daily" een dag na de
// laatste run. Gepauzeerde routines, de publiceerroutine (tenzij hij vanzelf mag) en "after_merge" tellen niet mee.
func (r *RoutineSchedule) Upcoming(ctx context.Context, root string, now time.Time) []ScheduleForecast {
	list, err := r.routines.List(ctx, root)
	if err != nil {
		return nil
	}

	var upcoming []ScheduleForecast
	for _, routine := range list.Routines {
		if routine.Paused || !r.startsByItself(routine.ID) {
			continue
		}
		hour, minute, timed, ok := parseDaily(routine.Schedule)
		if !ok {
			continue
		}

		at := now
		switch {
		case timed:
			at = time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
			if !at.After(now) && !routine.Due {
				at = at.AddDate(0, 0, 1)
			}
		case routine.LastRun != nil && routine.LastRun.Add(dailyInterval).After(now):
			at = routine.LastRun.Add(dailyInterval)
		}
		upcoming = append(upcoming, ScheduleForecast{At: at, ID: routine.ID, Title: routine.Title})
	}

	return upcoming
}
