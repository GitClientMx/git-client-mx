package services

import "context"

// RoutineSchedule is de bron van de routines (80) voor de scheduler (111): wat volgens zijn ritme aan de beurt is,
// start de backend zelf, in een terminal in de app, zoals Run now het via de frontend deed.
type RoutineSchedule struct {
	routines  *RoutineService
	worktrees *WorktreeService
}

// NewRoutineSchedule maakt de bron.
func NewRoutineSchedule(routines *RoutineService, worktrees *WorktreeService) *RoutineSchedule {
	return &RoutineSchedule{routines: routines, worktrees: worktrees}
}

// Name is de naam van de bron in de geschiedenis.
func (*RoutineSchedule) Name() string { return "routines" }

// Due geeft de routines die aan de beurt zijn en mogen starten. De publiceerroutine staat er nooit bij: die pusht
// naar buiten, en dat doet de gebruiker liever zelf met Run now, ook als hij een ritme zonder bevestiging kreeg.
func (r *RoutineSchedule) Due(ctx context.Context, root string) ([]ScheduledItem, error) {
	list, err := r.routines.List(ctx, root)
	if err != nil {
		return nil, err
	}

	var due []ScheduledItem
	for _, routine := range list.Routines {
		if routine.Due && routine.ID != BuiltinRoutinePublish {
			due = append(due, ScheduledItem{ID: routine.ID, Title: routine.Title, Agents: 1})
		}
	}

	return due, nil
}

// Start maakt de worktree van de routine en start Claude Code erin. Mislukt het starten, dan staat de run wel in de
// instellingen: de branch telt als open, en de routine start niet nog eens tot de gebruiker hem opruimt.
func (r *RoutineSchedule) Start(ctx context.Context, root, id string) ([]string, error) {
	started, err := r.routines.Run(ctx, root, id)
	if err != nil {
		return nil, err
	}

	terminals := make([]string, 0, len(started.Paths))
	for _, path := range started.Paths {
		terminal, err := r.worktrees.StartTaskInApp(ctx, root, path, started.Task)
		if err != nil {
			return terminals, err
		}
		terminals = append(terminals, terminal.ID)
	}

	return terminals, nil
}
