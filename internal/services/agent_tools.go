package services

import (
	"context"
	"path/filepath"
	"strings"

	"git-client-mx/internal/textutil"
)

// Wat de assistent in de app nodig heeft om agents te starten en op te ruimen, zonder iets te veranderen: eerst controleren wat
// een plan zou doen (de proefaanroep), dan uitvoeren.

// AgentBranch is de branch van de agent-worktree met die naam.
func AgentBranch(name string) string {
	return agentBranchPrefix + name
}

// CheckAgentTask controleert een opdracht voor Claude Code zoals StartTask en CreateAgents dat doen, en geeft hem opgeschoond terug.
// Een lege opdracht is hier een fout: een agent die niets te doen heeft, start niemand voor.
func CheckAgentTask(task string) (string, error) {
	clean, err := validTask(task)
	if err != nil {
		return "", err
	}
	if clean == "" {
		return "", invalidArgument("give the agent a task")
	}

	return clean, nil
}

// CheckWorktreeName controleert de naam van een agent-worktree zoals Create dat doet.
func CheckWorktreeName(name string) error {
	if !worktreeName.MatchString(name) || reservedName.MatchString(name) {
		return &Error{Code: CodeInvalidWorktreeName}
	}

	return nil
}

// RunningAgents (een functie en geen methode: Wails maakt van elke methode van een service een binding) is hoeveel agent-worktrees van root nu een lock hebben: een Claude Code die er werkt, gestart door de app of door de
// gebruiker zelf. Een lock van een Claude Code die niet meer loopt, telt niet mee.
func RunningAgents(ctx context.Context, s *WorktreeService, root string) (int, error) {
	if err := s.workspace.require(root); err != nil {
		return 0, err
	}

	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return 0, toError(err)
	}
	if len(worktrees) == 0 {
		return 0, nil
	}

	running := 0
	for _, wt := range worktrees {
		if samePath(wt.Path, worktrees[0].Path) || wt.Bare {
			continue
		}
		s.releaseStaleLock(ctx, root, &wt)
		if wt.Locked && !wt.Prunable {
			running++
		}
	}

	return running, nil
}

// FindAgentWorktree zoekt een agent-worktree van root op naam (de map) of op absoluut pad, en geeft zijn pad en branch. Alleen worktrees onder
// .claude/worktrees: de hoofdwerkmap en andere worktrees zijn niet van de agents.
func FindAgentWorktree(ctx context.Context, s *WorktreeService, root, ref string) (path, branch string, err error) {
	if err := s.workspace.require(root); err != nil {
		return "", "", err
	}
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", "", invalidArgument("give the name or path of the worktree")
	}

	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return "", "", toError(err)
	}
	if len(worktrees) == 0 {
		return "", "", &Error{Code: CodeInternal, Detail: "git listed no worktrees"}
	}

	folder := filepath.Join(worktrees[0].Path, agentFolder)
	for _, wt := range worktrees {
		if wt.Bare || samePath(wt.Path, worktrees[0].Path) || !samePath(filepath.Dir(wt.Path), folder) {
			continue
		}
		if filepath.Base(wt.Path) == ref || (filepath.IsAbs(ref) && samePath(wt.Path, ref)) {
			return wt.Path, wt.Branch, nil
		}
	}

	return "", "", invalidArgument("no agent worktree with that name: " + textutil.Clip(ref, 100))
}
