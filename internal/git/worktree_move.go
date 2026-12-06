package git

import (
	"context"
	"fmt"
	"path/filepath"
)

// MoveWorktree verplaatst de gekoppelde werkmap path naar to. to mag nog niet bestaan: anders zet
// git de map erin. Met een lock weigert git.
func (r *Runner) MoveWorktree(ctx context.Context, root, path, to string) error {
	if !filepath.IsAbs(to) {
		return fmt.Errorf("git worktree move: path must be absolute: %s", to)
	}

	_, err := r.Run(ctx, root, "worktree", "move", "--", path, to)

	return err
}

// RepairWorktrees herstelt de verwijzingen tussen de repository en haar werkmappen, nadat een van
// beide met de hand verplaatst is. moved is de nieuwe plek van een verplaatste werkmap, of leeg.
func (r *Runner) RepairWorktrees(ctx context.Context, root, moved string) error {
	args := []string{"worktree", "repair"}
	if moved != "" {
		args = append(args, "--", moved)
	}

	_, err := r.Run(ctx, root, args...)

	return err
}
