package git

import (
	"context"
	"testing"
)

func TestOutgoingLogCountsEachCommitAndItsMerges(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	base := commit(t, dir, "a.txt", "een\n")
	commit(t, dir, "a.txt", "een\ntwee\n")
	git(t, dir, "checkout", "--quiet", "-b", "zij")
	commit(t, dir, "b.txt", "bee\nbee\n")
	git(t, dir, "checkout", "--quiet", "main")
	commit(t, dir, "c.txt", "cee\n")
	git(t, dir, "merge", "--quiet", "--no-ff", "--no-edit", "zij")
	head := trim(git(t, dir, "rev-parse", "HEAD"))

	entries, err := NewRunner().OutgoingLog(context.Background(), dir, base, head, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 {
		t.Fatalf("entries = %+v, want 4 (two on main, one on zij, the merge)", entries)
	}

	merge := entries[0]
	if len(merge.Parents) != 2 || merge.Files != 1 || merge.Added != 2 || merge.Signed {
		t.Errorf("merge = %+v, want 2 parents and b.txt (+2) against its first parent, unsigned", merge)
	}

	var second OutgoingEntry
	for _, entry := range entries {
		if entry.Subject == "commit a.txt" {
			second = entry
		}
	}
	if second.Files != 1 || second.Added != 1 || second.Deleted != 0 || second.AuthorName == "" || second.When.IsZero() {
		t.Errorf("second commit of a.txt = %+v, want +1 in 1 file", second)
	}

	if _, err := NewRunner().OutgoingLog(context.Background(), dir, "HEAD", head, 10); err == nil {
		t.Error("OutgoingLog takes only full hashes")
	}
}

func TestPushRevisionPushesPartOfTheCommits(t *testing.T) {
	t.Parallel()

	remote := t.TempDir()
	git(t, remote, "init", "--quiet", "--bare", "--initial-branch=main")
	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\n")
	git(t, dir, "remote", "add", "origin", remote)
	git(t, dir, "push", "--quiet", "--set-upstream", "origin", "main")
	middle := commit(t, dir, "a.txt", "twee\n")
	commit(t, dir, "a.txt", "drie\n")

	runner := NewRunner()
	ctx := context.Background()

	ref, err := runner.UpstreamRef(ctx, dir)
	if err != nil || ref != "refs/heads/main" {
		t.Fatalf("UpstreamRef = %q, %v", ref, err)
	}
	if err := runner.PushRevision(ctx, dir, "origin", middle, ref, nil); err != nil {
		t.Fatal(err)
	}
	if got := trim(git(t, remote, "rev-parse", "main")); got != middle {
		t.Errorf("remote main = %s, want the middle commit %s", got, middle)
	}
	if err := runner.PushRevision(ctx, dir, "origin", middle, "main", nil); err == nil {
		t.Error("PushRevision takes only a full ref under refs/heads/")
	}
}
