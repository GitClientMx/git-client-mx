package services

import (
	"context"
	"slices"

	"git-client-mx/internal/git"
	"git-client-mx/internal/rebaseedit"
)

// Andere branches mee verplaatsen bij een interactieve rebase (git rebase --update-refs): de
// onderste branches van een stapel blijven zo op "hun" commit staan. Git laat een branch die in een
// worktree uitgecheckt is staan, en dus ook de branches van agents.

// undoRef is een branch die een rebase meeverplaatste, met waar hij stond en waar hij nu staat.
type undoRef struct {
	Name   string `json:"name"`
	Before string `json:"before"`
	After  string `json:"after,omitempty"`
}

// rangeBranches geeft de andere lokale branches op de commits van rng.
func (s *OperationService) rangeBranches(ctx context.Context, root string, rng git.RebaseRange) ([]git.RangeBranch, error) {
	commits := make([]string, 0, len(rng.Commits))
	for _, c := range rng.Commits {
		commits = append(commits, c.Hash)
	}

	branches, err := s.workspace.git.BranchesAt(ctx, root, commits)

	return branches, toError(err)
}

// moveAlong zet de branches uit names bij de stap van hun commit, en geeft waar ze nu staan. Een
// naam die niet (meer) meeverplaatst kan worden, is rebase_stale: de gebruiker zag iets anders.
func moveAlong(plan *rebaseedit.Plan, branches []git.RangeBranch, names []string) ([]undoRef, error) {
	refs := make([]undoRef, 0, len(names))
	for _, name := range names {
		at := slices.IndexFunc(branches, func(b git.RangeBranch) bool { return b.Name == name && !b.CheckedOut })
		if at < 0 || slices.ContainsFunc(refs, func(r undoRef) bool { return r.Name == name }) {
			return nil, &Error{Code: CodeRebaseStale}
		}
		step := slices.IndexFunc(plan.Steps, func(s rebaseedit.Step) bool { return s.Commit == branches[at].Commit })
		if step < 0 {
			return nil, &Error{Code: CodeRebaseStale}
		}
		plan.Steps[step].Branches = append(plan.Steps[step].Branches, name)
		refs = append(refs, undoRef{Name: name, Before: branches[at].Commit})
	}

	return refs, nil
}

// movedRefs vult in waar de branches nu staan, en laat weg wat niet verschoof.
func (w *Workspace) movedRefs(ctx context.Context, root string, refs []undoRef) []undoRef {
	if len(refs) == 0 {
		return nil
	}

	branches, err := w.git.Branches(ctx, root)
	if err != nil {
		return nil
	}

	var moved []undoRef
	for _, ref := range refs {
		at := slices.IndexFunc(branches, func(b git.Branch) bool { return !b.Remote && b.Name == ref.Name })
		if at >= 0 && branches[at].Commit != ref.Before {
			ref.After = branches[at].Commit
			moved = append(moved, ref)
		}
	}

	return moved
}

// refsUnmoved zegt of de meeverplaatste branches nog staan waar de rebase ze zette, zodat ze terug
// kunnen.
func (w *Workspace) refsUnmoved(ctx context.Context, root string, refs []undoRef) bool {
	return w.refsAt(ctx, root, refs, func(ref undoRef) string { return ref.After })
}

// refsAt zegt of elke branch van refs op de commit staat die want geeft, en nergens uitgecheckt is.
func (w *Workspace) refsAt(ctx context.Context, root string, refs []undoRef, want func(undoRef) string) bool {
	if len(refs) == 0 {
		return true
	}

	commits := make([]string, 0, len(refs))
	for _, ref := range refs {
		commits = append(commits, want(ref))
	}
	branches, err := w.git.BranchesAt(ctx, root, commits)
	if err != nil {
		return false
	}

	for _, ref := range refs {
		if !slices.ContainsFunc(branches, func(b git.RangeBranch) bool { return b.Name == ref.Name && b.Commit == want(ref) && !b.CheckedOut }) {
			return false
		}
	}

	return true
}
