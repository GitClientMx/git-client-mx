package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

func at(day, hour, minute int) time.Time {
	return time.Date(2026, 12, day, hour, minute, 0, 0, time.Local)
}

func TestParseStartAt(t *testing.T) {
	t.Parallel()

	for _, valid := range []string{"", StartAtWindow, "at:2026-12-15T02:30"} {
		if _, err := parseStartAt(valid); err != nil {
			t.Errorf("parseStartAt(%q) = %v", valid, err)
		}
	}
	for _, invalid := range []string{"at:", "at:morgen", "at:2026-12-15", "nu", "window "} {
		if _, err := parseStartAt(invalid); err == nil {
			t.Errorf("parseStartAt(%q) moet falen", invalid)
		}
	}
}

func TestNightWindow(t *testing.T) {
	t.Parallel()

	cases := []struct {
		when  time.Time
		night string
		in    bool
	}{
		{at(14, 22, 59), "", false},
		{at(14, 23, 0), "2026-12-14", true},
		{at(15, 0, 30), "2026-12-14", true},
		{at(15, 5, 59), "2026-12-14", true},
		{at(15, 6, 0), "", false},
		{at(15, 12, 0), "", false},
	}
	for _, c := range cases {
		if night, in := DefaultNightWindow.contains(c.when); night != c.night || in != c.in {
			t.Errorf("inNightWindow(%v) = %q, %v; want %q, %v", c.when, night, in, c.night, c.in)
		}
	}
}

func TestTaskDue(t *testing.T) {
	t.Parallel()

	manual := settings.QueuedTask{}
	timed := settings.QueuedTask{StartAt: "at:2026-12-15T02:30"}
	window := settings.QueuedTask{StartAt: StartAtWindow}
	failed := settings.QueuedTask{StartAt: "at:2026-12-15T02:30", Error: "name exists"}

	cases := []struct {
		name   string
		task   settings.QueuedTask
		now    time.Time
		nights int
		want   bool
	}{
		{"zonder tijdstip nooit", manual, at(15, 3, 0), 0, false},
		{"voor het tijdstip", timed, at(15, 2, 29), 0, false},
		{"op het tijdstip", timed, at(15, 2, 30), 0, true},
		{"na het tijdstip: een gemiste beurt", timed, at(16, 9, 0), 0, true},
		{"venster overdag", window, at(15, 12, 0), 0, false},
		{"venster 's nachts", window, at(15, 1, 0), 0, true},
		{"venster vol", window, at(15, 1, 0), DefaultNightStarts, false},
		{"mislukte taak wacht op een aanpassing", failed, at(15, 3, 0), 0, false},
	}
	for _, c := range cases {
		if got := taskDue(c.task, c.now, DefaultNightWindow, c.nights, DefaultNightStarts); got != c.want {
			t.Errorf("%s: taskDue = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestTaskScheduleOffersTheFirstDueTaskAndKeepsTheFailure(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	queue, _ := newQueueService(w)
	ctx := context.Background()
	limits := DefaultScheduleLimits()
	limits.MaxAgents = 3
	schedule := NewTaskSchedule(queue, w.service, func() ScheduleLimits { return limits })
	schedule.now = func() time.Time { return at(15, 3, 0) }

	manual, err := queue.Add(ctx, w.root, TaskInput{Title: "Manual", Task: "Do it by hand", Attempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	timed, err := queue.Add(ctx, w.root, TaskInput{Title: "Timed", Task: "Do it at night", Attempts: 3, StartAt: "at:2026-12-15T02:30"})
	if err != nil {
		t.Fatal(err)
	}

	due, err := schedule.Due(ctx, w.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 1 || due[0].ID != timed.ID || due[0].Agents != 3 {
		t.Fatalf("Due = %+v; alleen de taak met een tijdstip, voor drie agents", due)
	}

	if err := queue.markFailed(ctx, w.root, timed.ID, "name exists"); err != nil {
		t.Fatal(err)
	}
	if due, _ := schedule.Due(ctx, w.root); len(due) != 0 {
		t.Errorf("een mislukte taak start niet nog eens: %+v", due)
	}

	// Aanpassen geeft hem een nieuwe kans.
	if err := queue.Edit(ctx, w.root, timed.ID, TaskInput{Title: "Timed", Task: "Do it at night", Attempts: 1, StartAt: "at:2026-12-15T02:30"}); err != nil {
		t.Fatal(err)
	}
	if due, _ := schedule.Due(ctx, w.root); len(due) != 1 {
		t.Errorf("na het aanpassen weer aan de beurt: %+v", due)
	}

	list, _ := queue.List(ctx, w.root)
	if len(list) != 2 || list[0].ID != manual.ID || list[1].Error != "" {
		t.Errorf("rij = %+v", list)
	}
}

func TestTaskScheduleSkipsATaskThatNeverFitsTheAgentLimit(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	queue, _ := newQueueService(w)
	ctx := context.Background()
	schedule := NewTaskSchedule(queue, w.service, nil)
	schedule.now = func() time.Time { return at(15, 3, 0) }
	var reported []ScheduleRecord
	schedule.SetReporter(func(record ScheduleRecord) { reported = append(reported, record) })

	big, err := queue.Add(ctx, w.root, TaskInput{Title: "Big", Task: "Try it three ways", Attempts: DefaultMaxScheduledAgents + 1, StartAt: "at:2026-12-15T02:30"})
	if err != nil {
		t.Fatal(err)
	}
	small, err := queue.Add(ctx, w.root, TaskInput{Title: "Small", Task: "Try it once", Attempts: 1, StartAt: "at:2026-12-15T02:45"})
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		due, err := schedule.Due(ctx, w.root)
		if err != nil {
			t.Fatal(err)
		}
		if len(due) != 1 || due[0].ID != small.ID {
			t.Fatalf("Due = %+v; de taak die niet past houdt de volgende niet tegen", due)
		}
	}

	list, _ := queue.List(ctx, w.root)
	if len(list) != 2 || list[0].ID != big.ID || !strings.Contains(list[0].Error, "at most 2") || list[1].Error != "" {
		t.Errorf("de taak die niet past krijgt de reden: %+v", list)
	}
	if len(reported) != 1 || reported[0].ID != big.ID || reported[0].Result != ScheduleFailed || reported[0].Detail == "" || reported[0].Source != "tasks" {
		t.Errorf("een keer in de geschiedenis: %+v", reported)
	}
}
