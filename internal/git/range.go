package git

import "context"

// RangeCommits geeft de eigen commits van head die nog niet in base zitten (`base..head`), de
// oudste eerst. Merge-commits blijven weg: bij een agent-branch is dat een merge van de basis
// erin, en die zegt niets over zijn werk.
func (r *Runner) RangeCommits(ctx context.Context, root, base, head string) ([]Commit, error) {
	if !ValidHash(base) || !ValidHash(head) {
		return nil, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "log", "--no-merges", "--reverse", "--topo-order", "--format="+logFormat, "--end-of-options", base+".."+head, "--")
	if err != nil {
		return nil, err
	}

	return parseCommits(out)
}
