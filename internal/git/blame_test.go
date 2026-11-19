package git

import (
	"context"
	"testing"
)

func TestBlame(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "a.txt", "een\ntwee\n")
	second := commit(t, dir, "a.txt", "een\nTWEE\ndrie\n")
	runner := NewRunner()
	ctx := context.Background()

	lines, commits, err := runner.Blame(ctx, dir, "a.txt", second)
	if err != nil {
		t.Fatal(err)
	}
	want := []BlameLine{{Commit: first, Line: 1, Text: "een"}, {Commit: second, Line: 2, Text: "TWEE"}, {Commit: second, Line: 3, Text: "drie"}}
	if len(lines) != 3 || lines[0] != want[0] || lines[1] != want[1] || lines[2] != want[2] {
		t.Fatalf("lines = %+v", lines)
	}
	if len(commits) != 2 || commits[0].AuthorName != "Test" || commits[0].Summary != "commit a.txt" || commits[0].AuthorTime.IsZero() {
		t.Errorf("commits = %+v", commits)
	}

	// In de werkmap: een regel die nog niet gecommit is.
	write(t, dir, "a.txt", "een\nTWEE\ndrie\nvier\n")
	lines, _, err = runner.Blame(ctx, dir, "a.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	if lines[3].Commit != UncommittedHash || lines[3].Text != "vier" {
		t.Errorf("uncommitted line = %+v", lines[3])
	}
}

func TestLogFollowsARenamedFile(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "oud.txt", "inhoud die blijft\nnog een regel\nen nog een\n")
	git(t, dir, "mv", "oud.txt", "nieuw.txt")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "hernoemd")

	commits, err := NewRunner().Log(context.Background(), dir, LogOptions{Path: "nieuw.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 {
		t.Errorf("log of nieuw.txt = %d commits, want 2 (with the commit before the rename)", len(commits))
	}
}
