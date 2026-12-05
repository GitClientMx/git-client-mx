package services

import (
	"context"

	"git-client-mx/internal/git"
)

// SquashMessage is het voorgestelde bericht voor SquashMerge van ref in into (een branch; leeg is
// de huidige). Leeg als er niets te mergen is.
func (s *OperationService) SquashMessage(ctx context.Context, root, ref, into string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}
	if err := s.requireRef(ctx, root, ref); err != nil {
		return "", err
	}
	if into == "" {
		into = "HEAD"
	} else if err := s.requireRef(ctx, root, into); err != nil {
		return "", err
	}

	message, err := s.workspace.git.SquashMessage(ctx, root, ref, into)

	return message, toError(err)
}

// SquashMerge zet alles van ref als één commit met message op de huidige branch. Het is alles of
// niets: bij conflicten (squash_conflict), niets te mergen of een mislukte commit, zoals door een
// hook, is de repository daarna zoals ervoor. Wat al gestaged is, zou in de commit belanden; dan
// is de fout local_changes.
func (s *OperationService) SquashMerge(ctx context.Context, root, ref, message string) error {
	if s.mergeGuard != nil {
		if err := s.mergeGuard(ctx, root, ref); err != nil {
			return err
		}
	}

	message = cleanMergeMessage(message)
	if err := validMergeMessage(message); err != nil {
		return err
	}
	release, err := s.start(ctx, root, ref)
	if err != nil {
		return err
	}
	defer release()

	runner := s.workspace.git
	status, err := runner.Status(ctx, root)
	if err != nil {
		return toError(err)
	}
	for _, f := range status.Files {
		if f.Conflict != git.ConflictNone {
			return &Error{Code: CodeConflict}
		}
		if f.Staged != git.ChangeNone {
			return &Error{Code: CodeLocalChanges, Detail: "there are staged changes: they would end up in the squash commit"}
		}
	}

	before, _ := runner.Head(ctx, root)
	err = s.squash(ctx, root, ref, message)
	s.workspace.afterOperation(ctx, root, UndoMerge, "Squash merged \""+ref+"\" into "+headLabel(before), before, err)

	return err
}

// squash voert de merge en de commit uit, en zet bij een mislukking terug wat de merge veranderde.
// De aanroeper zorgde dat er niets gestaged was.
func (s *OperationService) squash(ctx context.Context, root, ref, message string) error {
	runner := s.workspace.git

	if err := runner.SquashMerge(ctx, root, ref); err != nil {
		conflicted, statusErr := s.workspace.hasConflicts(ctx, root)
		if statusErr == nil && conflicted {
			return s.undoSquash(ctx, root, &Error{Code: CodeSquashConflict})
		}
		// Weigerde git vooraf, zoals om een bestand dat overschreven zou worden, dan is er niets veranderd.
		return toError(err)
	}

	staged, err := runner.HasStagedChanges(ctx, root)
	if err != nil {
		return s.undoSquash(ctx, root, toError(err))
	}
	if !staged {
		return &Error{Code: CodeNothingToMerge}
	}

	if err := runner.Commit(ctx, root, message, false); err != nil {
		return s.undoSquash(ctx, root, toError(err))
	}

	return nil
}

// undoSquash zet terug en geeft reason; lukt het terugzetten niet, dan die fout, want dan staat de
// squash er nog half.
func (s *OperationService) undoSquash(ctx context.Context, root string, reason error) error {
	// Ook na een afgebroken aanroep opruimen.
	if err := s.workspace.git.UndoSquash(context.WithoutCancel(ctx), root); err != nil {
		return toError(err)
	}

	return reason
}
