package services

import (
	"context"
	"errors"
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
	return s.commit(ctx, root, message, amend, false)
}

// CommitSkippingHooks is Commit zonder de hooks pre-commit en commit-msg (git commit --no-verify): voor
// een commit die een hook tegenhield en die de gebruiker toch wil maken, na een bevestiging van de gebruiker.
func (s *CommitService) CommitSkippingHooks(ctx context.Context, root, message string, amend bool) (Head, error) {
	return s.commit(ctx, root, message, amend, true)
}

func (s *CommitService) commit(ctx context.Context, root, message string, amend, skipHooks bool) (Head, error) {
	if err := s.workspace.require(root); err != nil {
		return Head{}, err
	}
	if strings.TrimSpace(message) == "" {
		return Head{}, invalidArgument("empty commit message")
	}

	// Om ongedaan te kunnen maken: HEAD ervoor, en of dit een merge afrondt.
	before, _ := s.workspace.git.Head(ctx, root)
	op, _ := s.workspace.operation(ctx, root)

	runner := s.workspace.git
	commit := runner.Commit
	if skipHooks {
		commit = runner.CommitSkippingHooks
	}
	if err := commit(ctx, root, message, amend); err != nil {
		return Head{}, s.hookFailure(ctx, root, toError(err))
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
		s.workspace.recordHeadChange(ctx, root, UndoAmend, "Amended last commit: \""+subject(message)+"\"", before)
	default:
		s.workspace.recordHeadChange(ctx, root, UndoCommit, "Commit \""+subject(message)+"\"", before)
	}

	return toHead(head), nil
}

// hookFailure maakt van een mislukte commit een CodeCommitHookFailed als een hook de oorzaak kan zijn: de
// fout is dan een gewone mislukking van git (geen identiteit, handtekening of lege commit) en er is een
// hook die een commit kan tegenhouden. Detail blijft wat de hook schreef.
func (s *CommitService) hookFailure(ctx context.Context, root string, err error) error {
	var serviceErr *Error
	if !errors.As(err, &serviceErr) || serviceErr.Code != CodeGitFailed {
		return err
	}

	hooks, hooksErr := s.workspace.git.ActiveCommitHooks(ctx, root)
	if hooksErr != nil || len(hooks) == 0 {
		return err
	}

	return &Error{Code: CodeCommitHookFailed, Detail: serviceErr.Detail, Remote: strings.Join(hooks, ", ")}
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
