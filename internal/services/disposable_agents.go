package services

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"git-client-mx/internal/redact"
)

// Wegwerp-agents: een Claude Code in een eigen worktree die de app maakt, volgt en weer opruimt, zoals de tegenspeler
// (68) en de schrijver van een reproductie (77). Zijn werk komt nooit in de merge-wachtrij.

// disposableAgent is wat een ronde met zo'n agent altijd heeft; de rondes nemen het op.
type disposableAgent struct {
	root   string
	path   string
	branch string
	// report is het laatste wat de agent meldde, ook als hij nog niet done was.
	report *AgentStatus
	// finish leest de uitkomst als de agent done meldt.
	finish func()
}

// disposableAgents zijn de agents van één service, op hun worktree. mu is het slot van die service: het bewaakt ook de
// rondes zelf.
type disposableAgents struct {
	mu     *sync.Mutex
	byPath map[string]*disposableAgent
}

// add neemt agent op; de aanroeper houdt mu vast.
func (a *disposableAgents) add(agent *disposableAgent) {
	if a.byPath == nil {
		a.byPath = map[string]*disposableAgent{}
	}
	a.byPath[pathKey(agent.path)] = agent
}

// drop vergeet agent; de aanroeper houdt mu vast.
func (a *disposableAgents) drop(agent *disposableAgent) {
	delete(a.byPath, pathKey(agent.path))
}

// owns zegt of path de worktree van een van deze agents is.
func (a *disposableAgents) owns(path string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.byPath[pathKey(path)] != nil
}

// observe onthoudt wat een agent meldt, en laat bij done zijn uitkomst lezen, op de achtergrond.
func (a *disposableAgents) observe(path string, status AgentStatus) {
	a.mu.Lock()
	agent := a.byPath[pathKey(path)]
	if agent != nil {
		status.Message = redact.Secrets(status.Message)
		agent.report = &status
	}
	a.mu.Unlock()

	if agent != nil && status.State == AgentDone {
		go agent.finish()
	}
}

// discard stopt de agent en haalt zijn worktree en branch weg. Wat niet lukt, blijft staan voor de gebruiker (de
// cockpit toont hem), met een regel in het log onder label.
func (a *disposableAgents) discard(worktrees *WorktreeService, statuses *AgentStatuses, agent *disposableAgent, label string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	workspace := worktrees.workspace
	if worktrees.terminals != nil {
		worktrees.terminals.closeIn(agent.path)
	}
	// De lock van de app staat erop zolang Claude Code liep; zonder weigert git de verwijdering.
	_ = workspace.git.UnlockWorktree(ctx, agent.root, agent.path) //nolint:errcheck // Niet gelockt is ook goed.
	removeTrialWorktree(workspace.git, agent.root, agent.path)
	statuses.forget(agent.path)

	if err := NewBranchService(workspace).Delete(ctx, agent.root, agent.branch, true); err != nil {
		slog.Warn(label+": branch niet weggehaald", "branch", agent.branch, "error", err)
	}
}
