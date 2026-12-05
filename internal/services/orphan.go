package services

import (
	"context"

	"git-client-mx/internal/git"
)

// CreateOrphan maakt een branch zonder geschiedenis en gaat erheen. Met keepFiles blijven de bestanden
// gestaged staan; anders gaan de gevolgde bestanden uit de werkmap, en dat kan alleen zonder
// wijzigingen daarin (local_changes). De vorige branch blijft zoals hij was.
func (s *BranchService) CreateOrphan(ctx context.Context, root, name string, keepFiles bool) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	if _, err := s.workspace.git.CheckBranchName(ctx, root, name); err != nil {
		return toError(err)
	}
	op, err := s.workspace.operation(ctx, root)
	if err != nil {
		return toError(err)
	}
	if op.Kind != git.OperationNone {
		return &Error{Code: CodeOperationInProgress, Detail: string(op.Kind)}
	}
	if !keepFiles {
		if err := s.workspace.requireClean(ctx, root); err != nil {
			return err
		}
	}

	return toError(s.workspace.git.OrphanBranch(ctx, root, name, keepFiles))
}

// Branch maakt een branch op de commit waarop de stash gemaakt is, gaat erheen, zet de stash daar
// terug en gooit hem weg (git stash branch). Zo komt een stash die niet meer past toch terug. Dat
// kan alleen zonder wijzigingen in gevolgde bestanden (local_changes).
func (s *StashService) Branch(ctx context.Context, root string, index int, hash, name string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	if _, err := s.workspace.git.CheckBranchName(ctx, root, name); err != nil {
		return toError(err)
	}
	if err := s.workspace.requireClean(ctx, root); err != nil {
		return err
	}

	return toError(s.workspace.git.StashBranch(ctx, root, name, index, hash))
}

// requireClean weigert met local_changes als er wijzigingen in gevolgde bestanden zijn.
func (w *Workspace) requireClean(ctx context.Context, root string) error {
	dirty, err := w.hasTrackedChanges(ctx, root)
	if err != nil {
		return toError(err)
	}
	if dirty {
		return &Error{Code: CodeLocalChanges, Detail: "commit or stash your changes first"}
	}

	return nil
}
