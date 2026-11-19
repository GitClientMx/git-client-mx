package git

import (
	"context"
	"errors"
	"testing"
)

func TestRangeCommits(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	ctx := context.Background()
	commit(t, dir, "a.txt", "a\n")
	git(t, dir, "switch", "--quiet", "-c", "agent/one")
	first := commit(t, dir, "b.txt", "b\nb\n")
	// Een merge van de basis in de branch telt niet mee als eigen werk.
	git(t, dir, "switch", "--quiet", "main")
	commit(t, dir, "c.txt", "c\n")
	git(t, dir, "switch", "--quiet", "agent/one")
	git(t, dir, "merge", "--quiet", "--no-edit", "--no-ff", "main")
	second := commit(t, dir, "a.txt", "a2\n")
	head := trim(git(t, dir, "rev-parse", "HEAD"))
	base := trim(git(t, dir, "rev-parse", "main"))
	r := NewRunner()

	// Tegen main zoals die nu is: alleen het eigen werk, de oudste eerst, zonder de merge.
	commits, err := r.RangeCommits(ctx, dir, base, head)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 || commits[0].Hash != first || commits[1].Hash != second || commits[0].Subject != "commit b.txt" {
		t.Errorf("RangeCommits = %+v", commits)
	}

	if _, err := r.RangeCommits(ctx, dir, "--all", head); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("RangeCommits met een optie als basis: %v", err)
	}
}
