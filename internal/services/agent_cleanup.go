package services

import (
	"context"
	"log/slog"
	"path/filepath"
	"time"
)

// Opruimen bij het sluiten van de tab van een agent: het vinkje in die vraag haalt ook zijn worktree en branch weg.

// CleanupBlock is waarom de worktree van een agent nu niet weg kan.
type CleanupBlock string

const (
	// CleanupAllowed betekent dat niets het tegenhoudt.
	CleanupAllowed CleanupBlock = ""
	// CleanupRepositoryClosed betekent dat de repository waaruit de agent startte, niet meer open is.
	CleanupRepositoryClosed CleanupBlock = "repository_closed"
	// CleanupWorktreeOpen betekent dat de worktree zelf als repository open is.
	CleanupWorktreeOpen CleanupBlock = "worktree_open"
	// CleanupAgentRunning betekent dat er nog een andere agent in werkt.
	CleanupAgentRunning CleanupBlock = "agent_running"
	// CleanupQueued betekent dat de branch in de merge-wachtrij staat.
	CleanupQueued CleanupBlock = "queued"
)

// AgentCleanup is wat er bij een agent-terminal op te ruimen valt.
type AgentCleanup struct {
	// Name is de naam van de worktree; leeg als er niets op te ruimen is (geen agent-worktree, of al weg).
	Name string `json:"name"`
	// Root is de repository waaruit de agent startte, Path zijn worktree.
	Root string `json:"root"`
	Path string `json:"path"`
	// Branch is leeg bij een detached HEAD; Base is de branch waartegen Ahead telt.
	Branch string `json:"branch"`
	Base   string `json:"base"`
	// Changed telt de bestanden die niet gecommit zijn, Ahead de commits die niet in Base staan.
	Changed int `json:"changed"`
	Ahead   int `json:"ahead"`
	// Tabs zijn de andere terminals in de worktree, zoals een startcommando; die sluiten mee.
	Tabs    []string     `json:"tabs"`
	Blocked CleanupBlock `json:"blocked"`
}

// cleanupAttempts en cleanupPause: zo lang wacht CleanUpAgent tot de lock van een net gestopte Claude Code los is en
// Windows de map vrijgeeft.
const (
	cleanupAttempts = 50
	cleanupPause    = 200 * time.Millisecond
)

// AgentCleanupFor zegt wat er op te ruimen valt als de gebruiker de terminal id sluit.
func (s *WorktreeService) AgentCleanupFor(ctx context.Context, id string) (AgentCleanup, error) {
	none := AgentCleanup{Tabs: []string{}}
	if s.terminals == nil {
		return none, nil
	}
	session, ok := s.terminals.agentSession(id)
	if !ok {
		return none, nil
	}

	plan := AgentCleanup{Name: filepath.Base(session.path), Root: session.root, Path: session.path, Tabs: session.others}
	if !s.workspace.IsOpen(session.root) {
		plan.Blocked = CleanupRepositoryClosed

		return plan, nil
	}

	runner := s.workspace.git
	worktrees, err := runner.Worktrees(ctx, session.root)
	if err != nil {
		return none, toError(err)
	}
	wt, ok := liveWorktree(worktrees, session.path)
	// Alleen een agent-worktree: nooit de hoofdwerkmap of een map die de gebruiker zelf koos.
	if !ok || samePath(wt.Path, worktrees[0].Path) || !insidePath(wt.Path, filepath.Join(worktrees[0].Path, agentFolder)) {
		return none, nil
	}
	s.releaseStaleLock(ctx, session.root, &wt)
	plan.Path, plan.Branch = wt.Path, wt.Branch

	head, err := runner.Head(ctx, session.root)
	if err != nil {
		return none, toError(err)
	}
	plan.Base = headLabel(head)
	if plan.Changed, plan.Ahead, err = s.unsavedWork(ctx, session.root, wt.Path); err != nil {
		return none, err
	}

	switch {
	case samePath(wt.Path, session.root) || s.workspace.IsOpen(wt.Path):
		plan.Blocked = CleanupWorktreeOpen
	case session.otherAgent || (wt.Locked && wt.LockReason != session.lock):
		plan.Blocked = CleanupAgentRunning
	case s.isQueued(wt.Path):
		plan.Blocked = CleanupQueued
	}

	return plan, nil
}

// CleanUpAgent haalt de worktree van een agent en zijn branch weg, nadat zijn terminals gesloten zijn. seen is wat de
// gebruiker in de vraag zag: kwam er daarna nog werk bij, dan blijft alles staan. Ongecommit werk gaat zoals bij Remove
// naar de prullenbak, en Undo brengt de branch terug.
func (s *WorktreeService) CleanUpAgent(ctx context.Context, seen AgentCleanup) error {
	if err := s.waitForUnlock(ctx, seen.Root, seen.Path); err != nil {
		return err
	}
	if s.isQueued(seen.Path) {
		return invalidArgument("the branch is in the merge queue; take it out first")
	}
	changed, ahead, err := s.unsavedWork(ctx, seen.Root, seen.Path)
	if err != nil {
		return err
	}
	if changed > seen.Changed || ahead > seen.Ahead {
		return invalidArgument("the agent added work after you were asked; remove the worktree from the Worktrees view")
	}

	// ForceBranch: wat niet in de basis staat, heeft de gebruiker in de vraag gezien.
	removal := WorktreeRemoval{DeleteBranch: true, Force: changed > 0, ForceBranch: true}
	for attempt := 1; ; attempt++ {
		err = s.Remove(ctx, seen.Root, seen.Path, removal)
		if err == nil || attempt == cleanupAttempts {
			return err
		}
		// Is de worktree al uit git, dan helpt opnieuw proberen niet. Anders hield een proces dat nog aan het stoppen was de
		// map vast.
		if _, findErr := s.find(ctx, seen.Root, seen.Path); findErr != nil {
			return err
		}
		if waitErr := pause(ctx, cleanupPause); waitErr != nil {
			return err
		}
	}
}

// stopAgent sluit de terminals in de worktree op path, stopt de Claude Code die de app er startte en haalt zijn lock weg.
// Zonder dat houdt een Claude Code die na done of blocked openstaat de worktree vast: met de lock, en op Windows ook met
// zijn werkmap. Een lock van iemand anders blijft staan.
func (s *WorktreeService) stopAgent(ctx context.Context, root, path string) {
	if s.terminals != nil {
		s.terminals.closeIn(path)
	}

	wt, err := s.find(ctx, root, path)
	if err != nil || !wt.Locked {
		return
	}
	if _, _, ok := parseAgentLock(wt.LockReason); !ok {
		return
	}
	if err := s.stopOwnAgent(wt); err != nil {
		// Liever een lock die blijft dan een worktree die verdwijnt onder een agent die nog loopt.
		slog.Warn("agent niet gestopt", "path", wt.Path, "error", err)

		return
	}
	if err := s.workspace.git.UnlockWorktree(ctx, root, wt.Path); err != nil {
		slog.Warn("worktree-lock niet weggehaald", "path", wt.Path, "error", err)
	}
}

// unsavedWork telt wat er met de worktree op path verloren zou gaan, tegenover de branch van root.
func (s *WorktreeService) unsavedWork(ctx context.Context, root, path string) (changed, ahead int, err error) {
	wt, err := s.find(ctx, root, path)
	if err != nil {
		return 0, 0, err
	}
	runner := s.workspace.git
	status, err := runner.Status(ctx, wt.Path)
	if err != nil {
		return 0, 0, toError(err)
	}
	head, err := runner.Head(ctx, root)
	if err != nil {
		return 0, 0, toError(err)
	}
	if head.Commit != "" && wt.Head != "" {
		if ahead, _, err = runner.Divergence(ctx, root, head.Commit, wt.Head); err != nil {
			return 0, 0, toError(err)
		}
	}

	return len(status.Files), ahead, nil
}

// waitForUnlock wacht tot de worktree op path geen lock meer heeft: Claude Code stopt na het sluiten van zijn terminal
// niet meteen. Blijft de lock, dan werkt er nog iemand.
func (s *WorktreeService) waitForUnlock(ctx context.Context, root, path string) error {
	for attempt := 1; ; attempt++ {
		wt, err := s.find(ctx, root, path)
		if err != nil {
			return err
		}
		s.releaseStaleLock(ctx, root, &wt)
		if !wt.Locked {
			return nil
		}
		if attempt == cleanupAttempts {
			return &Error{Code: CodeWorktreeLocked, Detail: wt.LockReason}
		}
		if err := pause(ctx, cleanupPause); err != nil {
			return toError(err)
		}
	}
}

func (s *WorktreeService) isQueued(path string) bool {
	return s.queued != nil && s.queued(path)
}

// pause wacht d, of tot ctx stopt.
func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// agentSession is wat TerminalService van een agent-terminal weet.
type agentSession struct {
	root, path string
	// lock is de lock die de app voor deze Claude Code op de worktree zette.
	lock string
	// others zijn de andere terminals in dezelfde map; otherAgent zegt dat daar nog een Claude Code in loopt.
	others     []string
	otherAgent bool
}

// agentSession geeft de gegevens van de terminal id, als daar een Claude Code in draait of draaide die vanuit een
// repository gestart is.
func (s *TerminalService) agentSession(id string) (agentSession, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t := s.find(id)
	if t == nil || t.root == "" {
		return agentSession{}, false
	}

	session := agentSession{
		root:   t.root,
		path:   t.info.Path,
		lock:   agentLockReason(LaunchedAgent{PID: t.pty.PID(), Started: t.pty.Started()}),
		others: []string{},
	}
	for _, other := range s.terminals {
		if other == t || !samePath(other.info.Path, t.info.Path) {
			continue
		}
		session.others = append(session.others, other.info.ID)
		if other.info.Running && other.info.Command == "" && !other.info.Shell {
			session.otherAgent = true
		}
	}

	return session, true
}

// bindRoot onthoudt vanuit welke repository de Claude Code in de terminal id startte.
func (s *TerminalService) bindRoot(id, root string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if t := s.find(id); t != nil {
		t.root = root
	}
}

// holds zegt of de worktree op path in een merge-wachtrij staat.
func (q *MergeQueue) holds(path string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	for _, rq := range q.queues {
		if rq.find(path) != nil {
			return true
		}
	}

	return false
}
