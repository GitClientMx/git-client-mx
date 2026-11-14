package services

import (
	"context"
	"strings"

	"git-client-mx/internal/git"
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

	// Om ongedaan te kunnen maken: HEAD ervoor, en of dit een merge afrondt.
	before, _ := s.workspace.git.Head(ctx, root)
	op, _ := s.workspace.operation(ctx, root)

	if err := s.workspace.git.Commit(ctx, root, message, amend); err != nil {
		return Head{}, toError(err)
	}

	head, err := s.workspace.git.Head(ctx, root)
	if err != nil {
		return Head{}, toError(err)
	}

	switch {
	case op.Kind != git.OperationNone:
		// Deze commit rondt een merge (of een stap van een rebase) af: die komt als geheel in de lijst.
		s.workspace.finishPending(ctx, root)
	case amend:
		s.workspace.recordHeadChange(ctx, root, UndoAmend, "Laatste commit aangepast: \""+subject(message)+"\"", before)
	default:
		s.workspace.recordHeadChange(ctx, root, UndoCommit, "Commit \""+subject(message)+"\"", before)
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
