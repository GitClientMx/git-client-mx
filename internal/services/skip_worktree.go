package services

import "context"

// SkipWorktree negeert lokale wijzigingen in gevolgde bestanden (git update-index --skip-worktree).
// Dat blijft in deze werkmap tot TrackAgain; er wordt niets gecommit.
func (s *ChangesService) SkipWorktree(ctx context.Context, root string, paths []string) error {
	return s.setSkipWorktree(ctx, root, paths, true)
}

// TrackAgain laat git de wijzigingen in deze bestanden weer zien.
func (s *ChangesService) TrackAgain(ctx context.Context, root string, paths []string) error {
	return s.setSkipWorktree(ctx, root, paths, false)
}

func (s *ChangesService) setSkipWorktree(ctx context.Context, root string, paths []string, skip bool) error {
	if err := s.check(root, paths); err != nil {
		return err
	}

	return toError(s.workspace.git.SetSkipWorktree(ctx, root, paths, skip))
}

// SkippedFiles geeft de bestanden waarvan git de lokale wijzigingen nu negeert.
func (s *ChangesService) SkippedFiles(ctx context.Context, root string) ([]string, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	paths, err := s.workspace.git.SkippedFiles(ctx, root)
	if err != nil {
		return nil, toError(err)
	}

	return nonNil(paths), nil
}
