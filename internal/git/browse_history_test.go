package git

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPathLogCountAndLinesChangedFollowOnePath(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "a.txt", "een\n")
	commit(t, dir, "b.txt", "bee\n")
	second := commit(t, dir, "a.txt", "een\ntwee\n")
	commit(t, dir, "a.txt", "drie\n")

	ctx := context.Background()
	runner := NewRunner()

	commits, err := runner.PathLog(ctx, dir, second, "a.txt", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 || commits[0].Hash != second || commits[1].Hash != first || commits[0].Subject != "commit a.txt" || commits[0].When.IsZero() {
		t.Errorf("PathLog = %+v, want second then first", commits)
	}

	all, err := runner.PathLog(ctx, dir, second, "", 1)
	if err != nil || len(all) != 1 || all[0].Hash != second {
		t.Errorf("PathLog of the whole tree = %+v, %v", all, err)
	}

	if n, err := runner.CountPath(ctx, dir, second, "a.txt"); err != nil || n != 2 {
		t.Errorf("CountPath(second, a.txt) = %d, %v, want 2", n, err)
	}
	if n, err := runner.CountPath(ctx, dir, first+"..HEAD", "a.txt"); err != nil || n != 2 {
		t.Errorf("CountPath(first..HEAD, a.txt) = %d, %v, want 2", n, err)
	}
	if n, err := runner.CountPath(ctx, dir, second, ""); err != nil || n != 3 {
		t.Errorf("CountPath(second) = %d, %v, want 3", n, err)
	}

	added, deleted, err := runner.LinesChanged(ctx, dir, first, "HEAD", "a.txt")
	if err != nil || added != 1 || deleted != 1 {
		t.Errorf("LinesChanged = +%d -%d, %v, want +1 -1", added, deleted, err)
	}

	if _, err := runner.PathLog(ctx, dir, "HEAD", "a.txt", 3); err == nil {
		t.Error("PathLog takes only a full hash")
	}
	if _, err := runner.CountPath(ctx, dir, "--all", ""); err == nil {
		t.Error("CountPath refuses an option as revision")
	}
}

func TestRestoreFromPutsAFileBackAsItWasAndLeavesTheIndex(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "a.txt", "een\n")
	commit(t, dir, "a.txt", "twee\n")

	if err := NewRunner().RestoreFrom(context.Background(), dir, first, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	if err != nil || string(data) != "een\n" {
		t.Errorf("a.txt = %q, %v, want the first version", data, err)
	}
	if staged := trim(git(t, dir, "diff", "--cached", "--name-only")); staged != "" {
		t.Errorf("staged = %q, want nothing: only the working tree changes", staged)
	}
}
