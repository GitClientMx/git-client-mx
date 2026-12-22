package mcp

import (
	"context"
	"fmt"
	"strings"

	"git-client-mx/internal/services"
)

// Agents starten en opruimen. Alleen voor de assistent in de app (assistantOnly): een MCP-client krijgt ze nooit, ook niet als de groep aan
// staat. Een agent die agents start is een vorkbom met een opdrachttekst, en de gebruiker keurt hier het plan goed, met de opdracht erin.

// groupAgents is de groep acties voor agents, zoals in settings.MCPActions.
const groupAgents = "agents"

// maxRunningAgents is hoeveel agents tegelijk mogen werken als de assistent er een start, de agents die de gebruiker zelf startte meegeteld.
const maxRunningAgents = 3

// QueueEnqueuer zet een agent-branch in de merge-wachtrij; zonder ontbreekt queue_branch.
type QueueEnqueuer interface {
	Enqueue(ctx context.Context, root, path string) error
}

// agentActionTools zijn er alleen als de worktrees er zijn; queue_branch ook met de wachtrij.
func (t *Tools) agentActionTools() []tool {
	list := []tool{
		{
			Tool: Tool{
				Name: "start_agent",
				Description: "Start Claude Code on a task in a new agent worktree (branch agent/<name>) made from a base branch, in a terminal inside the app. " +
					"With attempts 2 or 3 the same task runs in that many worktrees (<name>-1, <name>-2, ...) so the user can pick the best. " +
					"The task is the first prompt of the agent: say what to do, where to look and when it is done, and tell it to report with report_status and not to push. " +
					"At most 3 agents run at the same time. Returns at once; the agent works on its own. Read list_worktrees later to see how it goes.",
				InputSchema: schema(map[string]any{
					"name":     stringProperty("Name of the worktree: letters, digits, dots, dashes and underscores"),
					"task":     stringProperty("The task for the agent, in a few sentences or more"),
					"base":     stringProperty("The local branch to start from; leave out for the branch that is open in the app"),
					"attempts": map[string]any{"type": "integer", "minimum": 1, "maximum": services.MaxAttempts, "description": "Run the task this many times in separate worktrees (default 1)"},
				}, "name", "task"),
			},
			group:         groupAgents,
			assistantOnly: true,
			run:           t.startAgent,
		},
		{
			Tool: Tool{
				Name:        "remove_worktree",
				Description: "Remove an agent worktree that no agent is working in, after its work is merged or no longer needed. It refuses when the worktree has uncommitted changes. With delete_branch the branch goes too (the app refuses when it has commits that are nowhere else). Pass the name of the worktree, as list_worktrees shows it.",
				InputSchema: schema(map[string]any{
					"worktree":      stringProperty("The name of the agent worktree"),
					"delete_branch": map[string]any{"type": "boolean", "description": "Also delete its branch"},
				}, "worktree"),
				Destructive: true,
			},
			group:         groupAgents,
			assistantOnly: true,
			run:           t.removeWorktree,
		},
	}

	if t.services.QueueOps != nil {
		list = append(list, tool{
			Tool: Tool{
				Name: "queue_branch",
				Description: "Put the branch of an agent worktree in the merge queue, where the app tests it against the current branch. Nothing is merged by this: " +
					"landing a branch stays with the user. It needs commits of its own that are not in the base branch.",
				InputSchema: schema(map[string]any{"worktree": stringProperty("The name of the agent worktree")}, "worktree"),
			},
			group:         groupAgents,
			assistantOnly: true,
			run:           t.queueBranch,
		})
	}

	return list
}

// checkRunning weigert als er na het starten van attempts agents meer dan maxRunningAgents zouden werken.
func (t *Tools) checkRunning(ctx context.Context, root string, attempts int) error {
	running, err := services.RunningAgents(ctx, t.services.Worktrees, root)
	if err != nil {
		return err
	}
	if running+attempts > maxRunningAgents {
		return toolError(fmt.Sprintf("At most %d agents run at the same time and %d already run, so %d more is too many. Wait for one to finish or start fewer.", maxRunningAgents, running, attempts))
	}

	return nil
}

func (t *Tools) startAgent(ctx context.Context, c call) (any, error) {
	var in struct {
		Name     string `json:"name"`
		Task     string `json:"task"`
		Base     string `json:"base"`
		Attempts int    `json:"attempts"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	task, err := services.CheckAgentTask(in.Task)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if err := services.CheckWorktreeName(name); err != nil {
		return nil, err
	}
	attempts := in.Attempts
	if attempts == 0 {
		attempts = 1
	}
	if attempts < 1 || attempts > services.MaxAttempts {
		return nil, toolError(fmt.Sprintf("attempts is 1 to %d", services.MaxAttempts))
	}
	if err := t.checkRunning(ctx, c.root, attempts); err != nil {
		return nil, err
	}

	title, branches := "Start an agent", "Branch: "+services.AgentBranch(name)
	if attempts > 1 {
		title = fmt.Sprintf("Start %d agents on the same task", attempts)
		branches = fmt.Sprintf("Branches: %s-1 to %s-%d", services.AgentBranch(name), services.AgentBranch(name), attempts)
	}
	base := strings.TrimSpace(in.Base)
	if base == "" {
		base = "the branch open in the app"
	}
	request := ConfirmRequest{Title: title, Details: []string{branches, "Base: " + base}, QuoteLabel: "Task", Quote: task}

	guard := func(ctx context.Context) error { return t.checkRunning(ctx, c.root, attempts) }

	return t.actGuarded(ctx, c, groupAgents, "start_agent", request, guard, func() (any, error) {
		return t.launchAgents(ctx, c.root, services.NewAgents{Name: name, Base: strings.TrimSpace(in.Base), Attempts: attempts, Task: task})
	})
}

type startedAgent struct {
	Worktree string `json:"worktree"`
	Branch   string `json:"branch"`
}

// launchAgents maakt de worktrees en start Claude Code erin. Lukt het starten van de eerste niet (bijvoorbeeld zonder terminal, of Claude Code
// is niet gevonden), dan haalt het de nieuwe lege worktrees weer weg, zodat er niets achterblijft; lukt een latere niet, dan blijven de
// gestarte staan en meldt het wat er niet lukte.
func (t *Tools) launchAgents(ctx context.Context, root string, request services.NewAgents) (any, error) {
	paths, err := t.services.Worktrees.CreateAgents(ctx, root, request)
	if err != nil {
		return nil, err
	}

	// Een agent start pas na het setupcommando, en dat kan langer duren dan de client wacht. Geeft die het op, dan start de agent
	// toch, zoals de gebruiker toestond, in plaats van dat er een lege worktree achterblijft.
	ctx = context.WithoutCancel(ctx)

	var started []startedAgent
	var failure error
	for _, path := range paths {
		if _, err := t.services.Worktrees.StartTaskInApp(ctx, root, path, request.Task); err != nil {
			failure = err

			break
		}
		name := lastElement(path)
		started = append(started, startedAgent{Worktree: name, Branch: services.AgentBranch(name)})
	}

	if failure == nil {
		return map[string]any{"started": started}, nil
	}

	var leftOver []string
	for _, path := range paths[len(started):] {
		if err := t.services.Worktrees.Remove(ctx, root, path, services.WorktreeRemoval{DeleteBranch: true}); err != nil {
			leftOver = append(leftOver, lastElement(path))
		}
	}

	if len(started) == 0 {
		if len(leftOver) > 0 {
			return nil, toolError(describe(failure) + "\nThe worktrees " + strings.Join(leftOver, ", ") + " were made but could not be removed again; the user can remove them in the app.")
		}

		return nil, failure
	}

	return map[string]any{"started": started, "failed": describe(failure), "not_started_left_over": leftOver}, nil
}

func (t *Tools) removeWorktree(ctx context.Context, c call) (any, error) {
	var in struct {
		Worktree     string `json:"worktree"`
		DeleteBranch bool   `json:"delete_branch"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	path, branch, err := services.FindAgentWorktree(ctx, t.services.Worktrees, c.root, in.Worktree)
	if err != nil {
		return nil, err
	}

	name := lastElement(path)
	request := ConfirmRequest{Title: "Remove the agent worktree " + name, Details: []string{"Branch: " + branch}, Danger: true}
	if in.DeleteBranch {
		request.Details = append(request.Details, "The branch is deleted too (Undo brings it back).")
	}
	request.Details = append(request.Details, "Refused when it has uncommitted changes or an agent is working in it.")

	return t.act(ctx, c, groupAgents, "remove_worktree", request, func() (any, error) {
		if err := t.services.Worktrees.Remove(ctx, c.root, path, services.WorktreeRemoval{DeleteBranch: in.DeleteBranch}); err != nil {
			return nil, err
		}

		return map[string]any{"removed": name, "branch_deleted": in.DeleteBranch && branch != ""}, nil
	})
}

func (t *Tools) queueBranch(ctx context.Context, c call) (any, error) {
	var in struct {
		Worktree string `json:"worktree"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	path, branch, err := services.FindAgentWorktree(ctx, t.services.Worktrees, c.root, in.Worktree)
	if err != nil {
		return nil, err
	}

	request := ConfirmRequest{
		Title:   "Put " + branch + " in the merge queue",
		Details: []string{"The app tests it against the current branch. Landing it stays with you."},
	}

	return t.act(ctx, c, groupAgents, "queue_branch", request, func() (any, error) {
		if err := t.services.QueueOps.Enqueue(ctx, c.root, path); err != nil {
			return nil, err
		}

		return map[string]any{"queued": branch}, nil
	})
}

// lastElement is de naam van de map van een pad, met / of \ als scheiding.
func lastElement(path string) string {
	path = strings.TrimRight(path, "/\\")
	if i := strings.LastIndexAny(path, "/\\"); i >= 0 {
		return path[i+1:]
	}

	return path
}
