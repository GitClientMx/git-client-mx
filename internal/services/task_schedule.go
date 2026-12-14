package services

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/settings"
)

// Taken met een tijdstip (roadmap 112): de scheduler (111) start een taak uit de rij op het moment dat hij zelf koos.
// Zonder StartAt start een taak nooit vanzelf.

const (
	// StartAtWindow laat de taak starten op de eerstvolgende vrije plek in het nachtvenster.
	StartAtWindow = "window"
	// startAtPrefix begint een eenmalig tijdstip: "at:2026-12-15T02:30", in lokale tijd.
	startAtPrefix = "at:"
	startAtLayout = "2006-01-02T15:04"
	// nightWindowStart en nightWindowEnd begrenzen het nachtvenster (lokale tijd); het loopt over middernacht heen.
	nightWindowStart = 23
	nightWindowEnd   = 6
	// DefaultNightStarts is hoeveel taken het venster per nacht start.
	DefaultNightStarts = 2
)

// parseStartAt controleert StartAt. Voor "at:" geeft het het tijdstip; anders de nulwaarde.
func parseStartAt(startAt string) (time.Time, error) {
	switch {
	case startAt == "" || startAt == StartAtWindow:
		return time.Time{}, nil
	case strings.HasPrefix(startAt, startAtPrefix):
		at, err := time.ParseInLocation(startAtLayout, strings.TrimPrefix(startAt, startAtPrefix), time.Local)
		if err != nil {
			return time.Time{}, invalidArgument("give the start time as at:YYYY-MM-DDTHH:MM")
		}

		return at, nil
	}

	return time.Time{}, invalidArgument("start at a time, in the night window, or leave it empty")
}

// inNightWindow zegt of now in het nachtvenster valt, en geeft de datum waarop die nacht begon, als sleutel voor de telling.
func inNightWindow(now time.Time) (string, bool) {
	switch hour := now.Hour(); {
	case hour >= nightWindowStart:
		return now.Format(time.DateOnly), true
	case hour < nightWindowEnd:
		return now.AddDate(0, 0, -1).Format(time.DateOnly), true
	}

	return "", false
}

// taskDue zegt of de taak nu aan de beurt is, los van de limieten van de scheduler.
func taskDue(task settings.QueuedTask, now time.Time, nightStarts, perNight int) bool {
	if task.Error != "" {
		return false
	}
	if task.StartAt == StartAtWindow {
		_, in := inNightWindow(now)

		return in && nightStarts < perNight
	}
	at, err := parseStartAt(task.StartAt)

	return err == nil && !at.IsZero() && !now.Before(at)
}

// TaskSchedule is de bron van de taakrij voor de scheduler.
type TaskSchedule struct {
	queue     *TaskQueueService
	worktrees *WorktreeService
	now       func() time.Time

	mu sync.Mutex
	// nights telt per nacht (de datum waarop hij begon) hoeveel taken het venster startte; alleen in het geheugen.
	nights map[string]int
}

// NewTaskSchedule maakt de bron.
func NewTaskSchedule(queue *TaskQueueService, worktrees *WorktreeService) *TaskSchedule {
	return &TaskSchedule{queue: queue, worktrees: worktrees, now: time.Now, nights: map[string]int{}}
}

// Name is de naam van de bron in de geschiedenis.
func (*TaskSchedule) Name() string { return "tasks" }

// Due geeft de eerstvolgende taak die aan de beurt is: de rij gaat in volgorde, dus een taak achter een niet-geplande
// taak mag wel voor.
func (t *TaskSchedule) Due(ctx context.Context, root string) ([]ScheduledItem, error) {
	tasks, err := t.queue.List(ctx, root)
	if err != nil {
		return nil, err
	}

	now := t.now()
	night, _ := inNightWindow(now)
	t.mu.Lock()
	started := t.nights[night]
	t.mu.Unlock()

	i := slices.IndexFunc(tasks, func(task settings.QueuedTask) bool { return taskDue(task, now, started, DefaultNightStarts) })
	if i < 0 {
		return nil, nil
	}

	return []ScheduledItem{{ID: tasks[i].ID, Title: tasks[i].Title, Agents: tasks[i].Attempts}}, nil
}

// Start start de taak. Mislukt het maken van de worktrees, dan blijft de taak staan met de fout, en start hij niet nog
// eens tot de gebruiker hem aanpast; de scheduler telt dat niet als een mislukte start van de bron.
func (t *TaskSchedule) Start(ctx context.Context, root, id string) ([]string, error) {
	started, err := t.queue.Start(ctx, root, id)
	if err != nil {
		if mark := t.queue.markFailed(ctx, root, id, err.Error()); mark != nil {
			return nil, mark
		}

		return nil, err
	}

	if night, in := inNightWindow(t.now()); in {
		t.mu.Lock()
		t.nights[night]++
		t.mu.Unlock()
	}

	terminals := make([]string, 0, len(started.Paths))
	for _, path := range started.Paths {
		terminal, err := t.worktrees.StartTaskInApp(ctx, root, path, started.Task)
		if err != nil {
			return terminals, err
		}
		terminals = append(terminals, terminal.ID)
	}

	return terminals, nil
}

// markFailed zet de fout bij de taak met dit ID.
func (s *TaskQueueService) markFailed(ctx context.Context, root, id, reason string) error {
	return s.update(ctx, root, func(tasks []settings.QueuedTask) ([]settings.QueuedTask, error) {
		i := slices.IndexFunc(tasks, func(task settings.QueuedTask) bool { return task.ID == id })
		if i >= 0 {
			tasks[i].Error = reason
		}

		return tasks, nil
	})
}

// nextNightStart is het eerstvolgende moment dat het nachtvenster open is: nu als het al open is, anders vanavond om 23:00.
func nextNightStart(now time.Time) time.Time {
	if _, in := inNightWindow(now); in {
		return now
	}

	return time.Date(now.Year(), now.Month(), now.Day(), nightWindowStart, 0, 0, 0, now.Location())
}

// Next is de eerstvolgende start van een taak met een tijdstip: het vroegste "at:" of het begin van het nachtvenster.
func (t *TaskSchedule) Next(ctx context.Context, root string, now time.Time) (time.Time, string) {
	tasks, err := t.queue.List(ctx, root)
	if err != nil {
		return time.Time{}, ""
	}

	var next time.Time
	var title string
	for _, task := range tasks {
		if task.Error != "" {
			continue
		}

		at, _ := parseStartAt(task.StartAt)
		if task.StartAt == StartAtWindow {
			at = nextNightStart(now)
		}
		if !at.IsZero() && (next.IsZero() || at.Before(next)) {
			next, title = at, task.Title
		}
	}

	return next, title
}
