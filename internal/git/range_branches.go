package git

import (
	"context"
	"slices"
)

// RangeBranch is een andere lokale branch die op een commit van een te herschrijven bereik staat.
type RangeBranch struct {
	Name   string
	Commit string
	// CheckedOut: de branch staat in een worktree uitgecheckt; een rebase verplaatst hem niet.
	CheckedOut bool
}

// BranchesAt geeft de lokale branches die op een van commits staan, behalve de huidige, op naam.
func (r *Runner) BranchesAt(ctx context.Context, root string, commits []string) ([]RangeBranch, error) {
	branches, err := r.Branches(ctx, root)
	if err != nil {
		return nil, err
	}
	worktrees, err := r.Worktrees(ctx, root)
	if err != nil {
		return nil, err
	}

	var found []RangeBranch
	for _, b := range branches {
		if b.Remote || b.Current || !slices.Contains(commits, b.Commit) {
			continue
		}
		found = append(found, RangeBranch{
			Name:       b.Name,
			Commit:     b.Commit,
			CheckedOut: slices.ContainsFunc(worktrees, func(w Worktree) bool { return w.Branch == b.Name }),
		})
	}

	return found, nil
}
