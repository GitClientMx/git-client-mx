package git

import (
	"context"
	"errors"
	"testing"
)

func TestRangeLogKeepsMergesAndPages(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	ctx := context.Background()
	base := commit(t, dir, "a.txt", "a\n")
	git(t, dir, "switch", "--quiet", "-c", "feature")
	first := commit(t, dir, "b.txt", "b\n")
	git(t, dir, "switch", "--quiet", "main")
	other := commit(t, dir, "c.txt", "c\n")
	git(t, dir, "merge", "--quiet", "--no-edit", "--no-ff", "feature")
	merge := trim(git(t, dir, "rev-parse", "HEAD"))
	r := NewRunner()

	// Anders dan RangeCommits: de merge hoort erbij, de nieuwste eerst, met de refs.
	commits, err := r.RangeLog(ctx, dir, base, merge, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 3 || commits[0].Hash != merge || len(commits[0].Parents) != 2 {
		t.Fatalf("RangeLog = %+v", commits)
	}
	if len(commits[0].Refs) == 0 || commits[0].Refs[0].Name != "main" {
		t.Errorf("refs van de merge = %+v", commits[0].Refs)
	}

	page, err := r.RangeLog(ctx, dir, base, merge, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 || page[0].Hash != commits[1].Hash {
		t.Errorf("pagina 2 van 1 = %+v, want %s", page, commits[1].Hash)
	}

	// Het bereik andersom is leeg: base zit helemaal in merge.
	if empty, err := r.RangeLog(ctx, dir, merge, base, 0, 0); err != nil || len(empty) != 0 {
		t.Errorf("RangeLog andersom = %+v, %v", empty, err)
	}
	if _, err := r.RangeLog(ctx, dir, "--all", merge, 0, 0); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("RangeLog met een optie: %v", err)
	}

	files, err := r.TreeFiles(ctx, dir, first, other)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Path != "b.txt" || files[0].Change != ChangeDeleted || files[1].Path != "c.txt" || files[1].Change != ChangeAdded {
		t.Errorf("TreeFiles = %+v", files)
	}

	diff, err := r.TreeFileDiff(ctx, dir, first, other, "c.txt", "", DiffOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Hunks) != 1 || len(diff.Hunks[0].Lines) != 1 {
		t.Errorf("TreeFileDiff = %+v", diff)
	}
	for _, call := range []func() error{
		func() error { _, err := r.TreeFiles(ctx, dir, first, "HEAD"); return err },
		func() error { _, err := r.TreeStat(ctx, dir, "-p", other); return err },
		func() error {
			_, err := r.TreeFileDiff(ctx, dir, first, "--cached", "c.txt", "", DiffOptions{})
			return err
		},
	} {
		if err := call(); !errors.Is(err, ErrInvalidRevision) {
			t.Errorf("zonder hash: %v", err)
		}
	}
}
