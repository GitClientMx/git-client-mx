package services

import (
	"context"
	"path/filepath"

	"git-client-mx/internal/secretscan"
	"git-client-mx/internal/textutil"
)

// Wat een agent over zijn eigen werk kan nalezen (get_review_comments en scan_secrets van het MCP-endpoint). Het zijn
// functies en geen methoden: zo worden het geen bindings van de frontend.

// AgentReviewComment is een gesprek dat de gebruiker naar de agent stuurde, met de stand ervan.
type AgentReviewComment struct {
	Thread LocalThread
	Status LocalThreadStatus
}

// ReviewCommentsFor geeft de gesprekken bij de branch van de worktree waar path in ligt, de oudste eerst. Alleen wat de
// gebruiker met Send to agent verstuurde: de rest is nog van de gebruiker en kan nog veranderen.
func ReviewCommentsFor(ctx context.Context, s *LocalReviewService, path string) (string, []AgentReviewComment, error) {
	if path == "" || !filepath.IsAbs(path) {
		return "", nil, invalidArgument("worktree must be an absolute path")
	}

	root, worktree := s.workspace.worktreeOf(ctx, path)
	if root == "" {
		return "", nil, invalidArgument("not a worktree of a repository that is open in Git Client MX: " + textutil.Clip(path, 200))
	}
	_, branch, err := s.workspace.branchWorktree(ctx, root, worktree)
	if err != nil {
		return "", nil, err
	}

	threads, err := s.Threads(ctx, root, branch)
	if err != nil {
		return "", nil, err
	}
	tip, err := s.workspace.git.ResolveCommit(ctx, root, "refs/heads/"+branch)
	if err != nil {
		return "", nil, toError(err)
	}

	comments := []AgentReviewComment{}
	for i := range threads {
		if threads[i].Sent.IsZero() {
			continue
		}
		comments = append(comments, AgentReviewComment{Thread: threads[i], Status: s.status(ctx, root, tip, &threads[i])})
	}

	return branch, comments, nil
}

// WorktreeSecrets zijn de vondsten in het werk van een worktree: wat al in commits op zijn branch staat, en wat gestaged is
// maar nog niet gecommit. De waarden zelf zitten er niet in.
type WorktreeSecrets struct {
	Committed []SecretFinding
	Staged    []SecretFinding
	// Partial: niet elke commit is apart nagelopen.
	Partial bool
}

// ScanWorktreeSecrets zoekt geheimen in de worktree op path van de repository in root, of van een andere open repository als
// path daar een worktree van is. Net als ScanBranch houdt het geen
// rekening met wat de gebruiker in Changes afzette: dat is een keuze over zijn eigen index, niet over het werk van een agent.
func ScanWorktreeSecrets(ctx context.Context, s *SecretService, root, path string) (WorktreeSecrets, error) {
	// Een agent scant zijn eigen worktree, ook als de gebruiker net een andere repository bekijkt; record_intent en report_status
	// vinden hem net zo in de open repositories.
	if other, own := s.workspace.worktreeOf(ctx, path); other != "" && samePath(own, path) {
		root = other
	}
	worktree, err := s.liveWorktreePath(ctx, root, path)
	if err != nil {
		return WorktreeSecrets{}, err
	}

	committed, err := s.ScanBranch(ctx, root, worktree)
	if err != nil {
		return WorktreeSecrets{}, err
	}
	staged, err := s.stagedMatches(ctx, worktree)
	if err != nil {
		return WorktreeSecrets{}, err
	}

	return WorktreeSecrets{Committed: committed.Findings, Staged: presentSecrets(staged, nil).Findings, Partial: committed.Partial}, nil
}

// liveWorktreePath is de worktree op path zoals git hem kent; een andere map is een fout.
func (s *SecretService) liveWorktreePath(ctx context.Context, root, path string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}
	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return "", toError(err)
	}
	wt, ok := liveWorktree(worktrees, path)
	if !ok {
		return "", notAWorktree(path)
	}

	return wt.Path, nil
}

// stagedMatches geeft de vondsten in de gestagede diff van de werkmap dir.
func (s *SecretService) stagedMatches(ctx context.Context, dir string) ([]secretscan.Match, error) {
	return scanDiffOf(ctx, s.workspace.git, dir, "-c", "core.quotepath=false", "diff", "--cached", "-U0",
		"--no-color", "--no-ext-diff", "--no-textconv", "--no-renames")
}
