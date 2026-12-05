package services

import (
	"context"
	"strconv"
)

// MergeParent is een ouder van een merge-commit: de kant die als basis kan dienen bij het
// cherry-picken of reverten ervan.
type MergeParent struct {
	// Number telt vanaf 1, zoals git cherry-pick -m; 1 is de branch waarin gemerged werd.
	Number  int    `json:"number"`
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
}

// MergeParents zijn de ouders van merge-commit hash, op volgorde.
func (s *OperationService) MergeParents(ctx context.Context, root, hash string) ([]MergeParent, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}
	hashes, err := s.workspace.mergeParents(ctx, root, hash)
	if err != nil {
		return nil, err
	}

	parents := make([]MergeParent, 0, len(hashes))
	for i, parent := range hashes {
		parents = append(parents, MergeParent{Number: i + 1, Hash: parent, Subject: s.commitSubject(ctx, root, parent)})
	}

	return parents, nil
}

// CherryPickMerge past toe wat merge-commit hash bracht tegenover ouder mainline. Bij conflicten
// loopt de cherry-pick nog.
func (s *OperationService) CherryPickMerge(ctx context.Context, root, hash string, mainline int) error {
	if mainline < 1 {
		return invalidArgument("choose the parent of the merge commit")
	}

	return s.commitAction(ctx, root, hash, mainline, FailedPickCherryPick)
}

// RevertMerge maakt een commit die terugdraait wat merge-commit hash bracht tegenover ouder
// mainline. Git ziet de gemergede branch daarna nog als gemerged.
func (s *OperationService) RevertMerge(ctx context.Context, root, hash string, mainline int) error {
	if mainline < 1 {
		return invalidArgument("choose the parent of the merge commit")
	}

	return s.commitAction(ctx, root, hash, mainline, FailedPickRevert)
}

// mergeParents zijn de ouders van hash, dat een merge-commit moet zijn.
func (w *Workspace) mergeParents(ctx context.Context, root, hash string) ([]string, error) {
	if !w.git.CommitExists(ctx, root, hash) {
		return nil, &Error{Code: CodeNotFound, Detail: hash}
	}

	parents, err := w.git.Parents(ctx, root, hash)
	if err != nil {
		return nil, toError(err)
	}
	if len(parents) < 2 {
		return nil, invalidArgument("not a merge commit: " + hash)
	}

	return parents, nil
}

// requireMainline controleert dat hash past bij mainline: 0 voor een gewone commit, anders het
// nummer van een ouder van een merge-commit.
func (w *Workspace) requireMainline(ctx context.Context, root, hash string, mainline int) error {
	if mainline == 0 {
		return w.requireSingleParent(ctx, root, hash)
	}

	parents, err := w.mergeParents(ctx, root, hash)
	if err != nil {
		return err
	}
	if mainline > len(parents) {
		return invalidArgument("the merge commit has no parent " + strconv.Itoa(mainline))
	}

	return nil
}

// runPick voert de cherry-pick of revert van hash uit.
func (s *OperationService) runPick(ctx context.Context, root, hash string, mainline int, kind FailedPickKind) error {
	runner := s.workspace.git

	switch {
	case mainline > 0 && kind == FailedPickRevert:
		return runner.RevertMerge(ctx, root, hash, mainline)
	case mainline > 0:
		return runner.CherryPickMerge(ctx, root, hash, mainline)
	case kind == FailedPickRevert:
		return runner.Revert(ctx, root, hash)
	default:
		return runner.CherryPick(ctx, root, hash)
	}
}
