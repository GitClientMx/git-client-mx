package services

import "context"

// Een agent die je aanmaakt met "Do not start it" heeft al een opdracht. Die moet er nog zijn als je
// hem later start (StartAgent, StartAgentInApp), ook na een herstart van de app: daarom staat hij per
// branch in de resultatenmap, naast de specs, tot Claude Code ermee gestart is.

// pendingTask is de opdracht van een agent die nog niet gestart is.
type pendingTask struct {
	Task string `json:"task"`
}

func pendingTaskKey(branch string) string { return "task:" + branch }

// savePendingTasks bewaart task bij elke branch, of vergeet een oude als er geen opdracht is: een
// branchnaam kan opnieuw gebruikt worden. Lukt het niet, dan blijft de agent aanmaken gewoon werken.
func (w *Workspace) savePendingTasks(ctx context.Context, root, task string, branches []string) {
	path, err := resultsPath(ctx, w, root, "pending-tasks")
	if err != nil {
		return
	}
	for _, branch := range branches {
		if task == "" {
			deleteResult(path, pendingTaskKey(branch))
		} else if err := saveResult(path, pendingTaskKey(branch), pendingTask{Task: task}); err != nil {
			return
		}
	}
}

// pendingTaskOf geeft de opdracht die bij branch bewaard is, of leeg.
func (w *Workspace) pendingTaskOf(ctx context.Context, root, branch string) string {
	if branch == "" {
		return ""
	}
	path, err := resultsPath(ctx, w, root, "pending-tasks")
	if err != nil {
		return ""
	}

	var value pendingTask
	if _, found := loadResult(path, pendingTaskKey(branch), &value); !found {
		return ""
	}

	return value.Task
}

// forgetPendingTask haalt de bewaarde opdracht van branch weg: Claude Code is ermee gestart.
func (w *Workspace) forgetPendingTask(ctx context.Context, root, branch string) {
	if branch == "" {
		return
	}
	path, err := resultsPath(ctx, w, root, "pending-tasks")
	if err != nil {
		return
	}
	deleteResult(path, pendingTaskKey(branch))
}
