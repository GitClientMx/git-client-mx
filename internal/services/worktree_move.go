package services

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Move verplaatst de gekoppelde werkmap path naar de map to, die nog niet bestaat (git worktree
// move). Niet de hoofdwerkmap, niet een die als tab open is en niet een met een lock.
func (s *WorktreeService) Move(ctx context.Context, root, path, to string) error {
	wt, err := s.find(ctx, root, path)
	if err != nil {
		return err
	}
	s.releaseStaleLock(ctx, root, &wt)

	to = filepath.Clean(strings.TrimSpace(to))
	switch {
	case samePath(wt.Path, root) || s.workspace.IsOpen(wt.Path):
		return invalidArgument("this worktree is open in the app; close its tab first")
	case wt.Locked:
		return &Error{Code: CodeWorktreeLocked, Detail: wt.LockReason}
	case !filepath.IsAbs(to):
		return invalidArgument("the new folder must be an absolute path")
	}
	if _, err := os.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return toError(err)
		}

		return invalidArgument("the folder already exists: " + to)
	}

	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return toError(err)
	}
	if samePath(worktrees[0].Path, wt.Path) {
		return invalidArgument("the main worktree cannot be moved")
	}

	if err := s.workspace.git.MoveWorktree(ctx, root, wt.Path, to); err != nil {
		return toError(err)
	}
	s.statuses.forget(wt.Path)

	return nil
}

// Repair herstelt de verwijzingen van de werkmappen (git worktree repair). moved is de map waar een
// met de hand verplaatste werkmap nu staat; leeg herstelt wat git zelf kan vinden.
func (s *WorktreeService) Repair(ctx context.Context, root, moved string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	moved = strings.TrimSpace(moved)
	if moved != "" {
		moved = filepath.Clean(moved)
		if !filepath.IsAbs(moved) {
			return invalidArgument("the folder must be an absolute path")
		}
		if info, err := os.Stat(moved); err != nil || !info.IsDir() {
			return &Error{Code: CodeNotFound, Detail: moved + " is not a folder"}
		}
	}

	return toError(s.workspace.git.RepairWorktrees(ctx, root, moved))
}
