package services

import (
	"context"
	"fmt"
	"log/slog"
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

// taskDue zegt of de taak nu aan de beurt is, los van de limieten van de scheduler.
func taskDue(task settings.QueuedTask, now time.Time, window NightWindow, nightStarts, perNight int) bool {
	if task.Error != "" {
		return false
	}
	if task.StartAt == StartAtWindow {
		_, in := window.contains(now)

		return in && nightStarts < perNight
	}
	at, err := parseStartAt(task.StartAt)

	return err == nil && !at.IsZero() && !now.Before(at)
}

// TaskSchedule is de bron van de taakrij voor de scheduler.
type TaskSchedule struct {
	queue     *TaskQueueService
	worktrees *WorktreeService
	limits    func() ScheduleLimits
	now       func() time.Time

	mu sync.Mutex
	// nights telt per nacht (de datum waarop hij begon) hoeveel taken het venster startte; alleen in het geheugen.
	nights map[string]int
	// report: zie SetReporter.
	report func(ScheduleRecord)
}

// NewTaskSchedule maakt de bron. limits geeft het nachtvenster en de plekken per nacht; nil is de standaard.
func NewTaskSchedule(queue *TaskQueueService, worktrees *WorktreeService, limits func() ScheduleLimits) *TaskSchedule {
	if limits == nil {
		limits = DefaultScheduleLimits
	}

	return &TaskSchedule{queue: queue, worktrees: worktrees, limits: limits, now: time.Now, nights: map[string]int{}}
}

// Name is de naam van de bron in de geschiedenis.
func (*TaskSchedule) Name() string { return "tasks" }

// Due geeft de eerstvolgende taak die aan de beurt is: de rij gaat in volgorde, dus een taak achter een niet-geplande
// taak mag wel voor. Een taak die nooit binnen de limiet van de scheduler past, krijgt de reden en telt niet mee.
func (t *TaskSchedule) Due(ctx context.Context, root string) ([]ScheduledItem, error) {
	tasks, err := t.queue.List(ctx, root)
	if err != nil {
		return nil, err
	}

	now, limits := t.now(), t.limits()
	night, _ := limits.Window.contains(now)
	t.mu.Lock()
	started := t.nights[night]
	t.mu.Unlock()

	for _, task := range tasks {
		if !taskDue(task, now, limits.Window, started, limits.NightStarts) {
			continue
		}
		// Meer pogingen dan er agents tegelijk mogen draaien past nooit: de scheduler zou elke tik op deze taak wachten en de
		// taken erachter nooit bereiken. De taak krijgt de reden en de rij gaat verder.
		if limits.MaxAgents > 0 && task.Attempts > limits.MaxAgents {
			t.reject(ctx, root, task, limits.MaxAgents)

			continue
		}

		return []ScheduledItem{{ID: task.ID, Title: task.Title, Agents: task.Attempts}}, nil
	}

	return nil, nil
}

// reject zet bij de taak waarom hij niet vanzelf kan starten en meldt dat in de geschiedenis. Hij start niet meer tot de
// gebruiker hem aanpast, zoals na een mislukte start.
func (t *TaskSchedule) reject(ctx context.Context, root string, task settings.QueuedTask, maxAgents int) {
	reason := fmt.Sprintf("it needs %d agents at the same time and the scheduler runs at most %d: lower its attempts, or raise the limit in Settings and save the task again", task.Attempts, maxAgents)
	if err := t.queue.markFailed(ctx, root, task.ID, reason); err != nil {
		slog.Warn("scheduler: taak die niet past", "id", task.ID, "error", err)

		return
	}

	t.mu.Lock()
	report := t.report
	t.mu.Unlock()

	if report != nil {
		report(ScheduleRecord{At: t.now(), Root: root, Source: t.Name(), ID: task.ID, Title: task.Title, Result: ScheduleFailed, Detail: reason})
	}
}

// SetReporter zet waar een taak die niet kan starten gemeld wordt: de geschiedenis van de scheduler.
func (t *TaskSchedule) SetReporter(report func(ScheduleRecord)) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.report = report
}

// Start start de taak. Mislukt het maken van de worktrees, dan blijft de taak staan met de fout, en start hij niet nog
// eens tot de gebruiker hem aanpast; de scheduler telt dat niet als een mislukte start van de bron.
func (t *TaskSchedule) Start(ctx context.Context, root, id string) (ScheduleLaunch, error) {
	started, err := t.queue.Start(ctx, root, id)
	if err != nil {
		if mark := t.queue.markFailed(ctx, root, id, err.Error()); mark != nil {
			return ScheduleLaunch{}, mark
		}

		return ScheduleLaunch{}, err
	}

	if night, in := t.limits().Window.contains(t.now()); in {
		t.mu.Lock()
		t.nights[night]++
		t.mu.Unlock()
	}

	return startAgents(ctx, t.worktrees, root, started)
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

// Upcoming zijn de starts van de taken met een tijdstip: hun "at:" of het begin van het nachtvenster, in de volgorde van de rij.
func (t *TaskSchedule) Upcoming(ctx context.Context, root string, now time.Time) []ScheduleForecast {
	tasks, err := t.queue.List(ctx, root)
	if err != nil {
		return nil
	}

	window := t.limits().Window
	var upcoming []ScheduleForecast
	for _, task := range tasks {
		if task.Error != "" {
			continue
		}

		at, _ := parseStartAt(task.StartAt)
		if task.StartAt == StartAtWindow {
			at = window.nextStart(now)
		}
		if !at.IsZero() {
			upcoming = append(upcoming, ScheduleForecast{At: at, ID: task.ID, Title: task.Title})
		}
	}

	return upcoming
}
