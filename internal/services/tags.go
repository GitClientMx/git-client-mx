package services

import (
	"context"
	"errors"
	"slices"

	"git-client-mx/internal/git"
)

// TagOnRemote is waar een tag op een remote staat.
type TagOnRemote struct {
	// Object is wat refs/tags/<naam> daar bevat; leeg als de remote de tag niet heeft. DeleteRemoteTag krijgt het terug.
	Object string `json:"object"`
	// Commit is de commit waar hij daar naar wijst.
	Commit string `json:"commit"`
	// Same is waar als de lokale tag hetzelfde object is.
	Same bool `json:"same"`
}

// DeleteTag verwijdert de lokale tag name; op de remotes blijft hij staan. Ongedaan maken zet hetzelfde object terug.
func (s *BranchService) DeleteTag(ctx context.Context, root, name string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	object, err := s.localTag(ctx, root, name)
	if err != nil {
		return err
	}
	if err := s.workspace.git.DeleteTag(ctx, root, name); err != nil {
		return toError(err)
	}

	s.workspace.record(ctx, root, undoRecord{Kind: UndoDeleteTag, Title: "Deleted tag \"" + name + "\"", Name: name, Before: object})

	return nil
}

// PushTag pusht de lokale tag name naar remote, zonder te forceren. Heeft de remote onder die naam een andere tag, dan
// is de fout tag_on_remote; heeft hij precies deze al, dan gebeurt er niets.
func (s *BranchService) PushTag(ctx context.Context, root, remote, name string) error {
	there, err := s.RemoteTag(ctx, root, remote, name)
	if err != nil {
		return err
	}
	if _, err := s.localTag(ctx, root, name); err != nil {
		return err
	}
	switch {
	case there.Same:
		return nil
	case there.Object != "":
		return &Error{Code: CodeTagOnRemote, Detail: name}
	}

	err = s.workspace.git.PushTag(ctx, root, remote, name, nil)
	// Niet push_rejected: die raadt aan te pullen, en daar helpt een geweigerde tag niet mee.
	if errors.Is(err, git.ErrPushRejected) {
		return &Error{Code: CodeTagRejected, Detail: name}
	}

	return toError(err)
}

// RemoteTag vraagt de remote waar tag name daar staat.
func (s *BranchService) RemoteTag(ctx context.Context, root, remote, name string) (TagOnRemote, error) {
	if err := s.requireTagName(ctx, root, remote, name); err != nil {
		return TagOnRemote{}, err
	}

	runner := s.workspace.git
	object, commit, err := runner.RemoteTag(ctx, root, remote, name)
	if err != nil {
		return TagOnRemote{}, toError(err)
	}
	local, err := runner.TagObject(ctx, root, name)
	if err != nil {
		return TagOnRemote{}, toError(err)
	}

	return TagOnRemote{Object: object, Commit: commit, Same: object != "" && object == local}, nil
}

// DeleteRemoteTag verwijdert tag name op remote, alleen als hij daar nog naar expect wijst (uit RemoteTag); anders is
// de fout stale_push. De lokale tag blijft.
func (s *BranchService) DeleteRemoteTag(ctx context.Context, root, remote, name, expect string) error {
	if !git.FullHash(expect) {
		return invalidArgument("not a full object hash")
	}
	if err := s.requireTagName(ctx, root, remote, name); err != nil {
		return err
	}

	err := s.workspace.git.DeleteRemoteTag(ctx, root, remote, name, expect)
	switch {
	case errors.Is(err, git.ErrLeaseStale):
		return &Error{Code: CodeStalePush}
	case errors.Is(err, git.ErrPushRejected):
		return &Error{Code: CodeTagRejected, Detail: name}
	}

	return toError(err)
}

// localTag geeft het object van de lokale tag name; not_found als hij er niet is.
func (s *BranchService) localTag(ctx context.Context, root, name string) (string, error) {
	object, err := s.workspace.git.TagObject(ctx, root, name)
	if err != nil {
		return "", toError(err)
	}
	if object == "" {
		return "", &Error{Code: CodeNotFound, Detail: name}
	}

	return object, nil
}

// requireTagName controleert dat remote bestaat en name een geldige tagnaam is.
func (s *BranchService) requireTagName(ctx context.Context, root, remote, name string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	runner := s.workspace.git
	remotes, err := runner.Remotes(ctx, root)
	if err != nil {
		return toError(err)
	}
	if !slices.Contains(remotes, remote) {
		return invalidArgument("unknown remote: " + remote)
	}
	if err := runner.CheckTagName(ctx, root, name); err != nil {
		if errors.Is(err, git.ErrInvalidTagName) {
			return &Error{Code: CodeInvalidTagName}
		}

		return toError(err)
	}

	return nil
}
