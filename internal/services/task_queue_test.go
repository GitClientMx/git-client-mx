package services

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

func newQueueService(w *worktreeEnv) (*TaskQueueService, *settings.Store) {
	store := settings.NewStore(filepath.Join(w.t.TempDir(), "settings.json"))

	return NewTaskQueueService(w.workspace, store, w.service), store
}

func titles(tasks []settings.QueuedTask) []string {
	out := make([]string, 0, len(tasks))
	for _, task := range tasks {
		out = append(out, task.Title)
	}

	return out
}

func TestTaskQueueKeepsTasksInOrderAndInTheSettings(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	service, store := newQueueService(w)
	ctx := context.Background()

	var added []settings.QueuedTask
	for _, title := range []string{"Add schema", "Write docs", "Fix login"} {
		task, err := service.Add(ctx, w.root, TaskInput{Title: title, Task: "Please do " + title + " properly", Attempts: 1})
		if err != nil {
			t.Fatal(err)
		}
		added = append(added, task)
	}

	if err := service.Move(ctx, w.root, added[2].ID, -2); err != nil {
		t.Fatal(err)
	}
	if err := service.Move(ctx, w.root, added[0].ID, 10); err != nil {
		t.Fatal(err)
	}
	if err := service.Edit(ctx, w.root, added[1].ID, TaskInput{Title: "Write more docs", Task: "Write the docs for the schema", Attempts: 2}); err != nil {
		t.Fatal(err)
	}

	list, err := service.List(ctx, w.root)
	if err != nil {
		t.Fatal(err)
	}
	if got := titles(list); !slices.Equal(got, []string{"Fix login", "Write more docs", "Add schema"}) {
		t.Errorf("order = %v", got)
	}
	if list[1].Attempts != 2 || list[1].Task != "Write the docs for the schema" || list[1].ID != added[1].ID {
		t.Errorf("edited task = %+v", list[1])
	}

	// Een nieuwe service met dezelfde instellingen, zoals na een herstart.
	reopened := NewTaskQueueService(w.workspace, store, w.service)
	again, err := reopened.List(ctx, w.root)
	if err != nil || !slices.Equal(titles(again), titles(list)) {
		t.Errorf("after reopening: %v, %v", titles(again), err)
	}

	if err := service.Remove(ctx, w.root, added[2].ID); err != nil {
		t.Fatal(err)
	}
	assertCode(t, service.Remove(ctx, w.root, added[2].ID), CodeNotFound)
}

func TestTaskQueueRefusesBadTasks(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	service, _ := newQueueService(w)
	ctx := context.Background()

	for name, input := range map[string]TaskInput{
		"no title":      {Task: "Do the thing properly", Attempts: 1},
		"long title":    {Title: strings.Repeat("x", MaxTaskTitle+1), Task: "Do the thing properly", Attempts: 1},
		"no task":       {Title: "Empty", Attempts: 1},
		"one-word task": {Title: "Update", Task: "update", Attempts: 1},
		"no attempts":   {Title: "Zero", Task: "Do the thing properly", Attempts: 0},
		"too many":      {Title: "Many", Task: "Do the thing properly", Attempts: MaxAttempts + 1},
	} {
		if _, err := service.Add(ctx, w.root, input); err == nil {
			t.Errorf("%s: want a refusal", name)
		}
	}

	for i := range MaxQueuedTasks {
		if _, err := service.Add(ctx, w.root, TaskInput{Title: "Task " + strings.Repeat("a", i%5), Task: "Do the thing properly", Attempts: 1}); err != nil {
			t.Fatal(err)
		}
	}
	_, err := service.Add(ctx, w.root, TaskInput{Title: "One too many", Task: "Do the thing properly", Attempts: 1})
	assertCode(t, err, CodeTaskQueueFull)
}

func TestTaskQueueStartMakesTheWorktreesAndRemovesTheTask(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	service, _ := newQueueService(w)
	ctx := context.Background()

	first, err := service.Add(ctx, w.root, TaskInput{Title: "Add the DB schema!", Task: "Add the schema for users", Attempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Add(ctx, w.root, TaskInput{Title: "Compare", Task: "Try two ways to cache this", Attempts: 2}); err != nil {
		t.Fatal(err)
	}

	started, err := service.Start(ctx, w.root, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if started.Name != "add-the-db-schema" || started.Task != "Add the schema for users" || len(started.Paths) != 1 {
		t.Errorf("started = %+v", started)
	}
	if list := w.list(); findWorktree(t, list, "add-the-db-schema").Branch != "agent/add-the-db-schema" {
		t.Errorf("worktrees = %+v", list.Worktrees)
	}

	rest, _ := service.List(ctx, w.root)
	if got := titles(rest); !slices.Equal(got, []string{"Compare"}) {
		t.Errorf("queue after Start = %v", got)
	}

	// Meer pogingen: een groep van worktrees.
	second, err := service.Start(ctx, w.root, rest[0].ID)
	if err != nil || len(second.Paths) != 2 || second.Name != "compare" {
		t.Errorf("second = %+v, %v", second, err)
	}
	if list := w.list(); len(list.Groups) != 1 || list.Groups[0].Name != "compare" {
		t.Errorf("groups = %+v", list.Groups)
	}
}

func TestTaskQueueStartKeepsTheTaskWhenTheNameIsTaken(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	service, _ := newQueueService(w)
	ctx := context.Background()

	first, _ := service.Add(ctx, w.root, TaskInput{Title: "Same name", Task: "Do the first thing", Attempts: 1})
	second, _ := service.Add(ctx, w.root, TaskInput{Title: "same  NAME", Task: "Do the second thing", Attempts: 1})

	if _, err := service.Start(ctx, w.root, first.ID); err != nil {
		t.Fatal(err)
	}
	_, err := service.Start(ctx, w.root, second.ID)
	assertCode(t, err, CodeWorktreeExists)

	// De taak staat er nog, om een andere titel te geven.
	list, _ := service.List(ctx, w.root)
	if len(list) != 1 || list[0].ID != second.ID {
		t.Errorf("queue = %v", titles(list))
	}
	assertCode(t, func() error { _, err := service.Start(ctx, w.root, "bestaat-niet"); return err }(), CodeNotFound)
}

func TestTaskName(t *testing.T) {
	t.Parallel()

	for title, want := range map[string]string{
		"Add the DB schema!":             "add-the-db-schema",
		"  --Fix: login/logout (v2)  ":   "fix-login-logout-v2",
		"Ünïcode only: ééé":              "n-code-only",
		"???":                            "task",
		strings.Repeat("abcdefghij ", 8): "abcdefghij-abcdefghij-abcdefghij-abcdefg",
		"nul":                            "nul",
	} {
		if got := taskName(title); got != want {
			t.Errorf("taskName(%q) = %q, want %q", title, got, want)
		}
	}
}
