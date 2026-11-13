package services

import (
	"context"
	"strings"
)

// CommitService maakt commits.
type CommitService struct {
	workspace *Workspace
}

// NewCommitService maakt een CommitService.
func NewCommitService(workspace *Workspace) *CommitService {
	return &CommitService{workspace: workspace}
}

// Commit maakt een commit van wat gestaged is, of past met amend de laatste commit aan. Het
// resultaat is de nieuwe HEAD.
func (s *CommitService) Commit(ctx context.Context, root, message string, amend bool) (Head, error) {
	if err := s.workspace.require(root); err != nil {
		return Head{}, err
	}
	if strings.TrimSpace(message) == "" {
		return Head{}, invalidArgument("empty commit message")
	}

	if err := s.workspace.git.Commit(ctx, root, message, amend); err != nil {
		return Head{}, toError(err)
	}

	head, err := s.workspace.git.Head(ctx, root)
	if err != nil {
		return Head{}, toError(err)
	}

	return toHead(head), nil
}

// LastMessage geeft het bericht van de laatste commit, om bij amend mee te beginnen. Leeg op
// een branch zonder commits.
func (s *CommitService) LastMessage(ctx context.Context, root string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}

	message, err := s.workspace.git.LastCommitMessage(ctx, root)

	return message, toError(err)
}
