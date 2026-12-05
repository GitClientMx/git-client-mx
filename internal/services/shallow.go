package services

import (
	"context"
	"strconv"

	"git-client-mx/internal/git"
)

// Shallow zegt of root een shallow clone is.
func (s *SyncService) Shallow(ctx context.Context, root string) (bool, error) {
	if err := s.workspace.require(root); err != nil {
		return false, err
	}

	shallow, err := s.workspace.git.IsShallow(ctx, root)

	return shallow, toError(err)
}

// Deepen haalt depth commits meer historie op, of met depth 0 alles, van de remote van de huidige
// branch (anders origin). Is de historie al compleet, dan gebeurt er niets. Voortgang en annuleren
// gaan zoals bij Fetch.
func (s *SyncService) Deepen(ctx context.Context, root string, depth int) error {
	if depth < 0 || depth > git.MaxCloneDepth {
		return invalidArgument("give a depth from 1 to " + strconv.Itoa(git.MaxCloneDepth) + ", or 0 for the whole history")
	}

	release, err := s.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	runner := s.workspace.git
	shallow, err := runner.IsShallow(ctx, root)
	if err != nil || !shallow {
		return toError(err)
	}
	remote, err := runner.RemoteName(ctx, root)
	if err != nil {
		return toError(err)
	}
	if remote == "" {
		return &Error{Code: CodeNoRemote}
	}

	return toError(runner.Deepen(ctx, root, remote, depth, s.progress(root, SyncFetch)))
}
