package git

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// reflogLines geeft per regel van ref "actie|bericht|korte hash|onderwerp", in de volgorde van git.
func reflogLines(entries []ReflogEntry, ref string) []string {
	var lines []string
	for _, e := range entries {
		if e.Ref == ref {
			lines = append(lines, e.Action+"|"+e.Message+"|"+e.Hash[:7]+"|"+e.Subject)
		}
	}

	return lines
}

func TestReflogReadsHeadAndLocalBranches(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "a.txt", "een\n")
	git(t, dir, "commit", "--quiet", "--allow-empty", "-m", "fix: met een dubbele punt")
	second := trim(git(t, dir, "rev-parse", "HEAD"))
	git(t, dir, "switch", "--quiet", "-c", "feature")
	git(t, dir, "switch", "--quiet", "main")
	git(t, dir, "reset", "--quiet", "--hard", first, "--")

	entries, err := NewRunner().Reflog(context.Background(), dir, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}

	f, s := first[:7], second[:7]
	wantHead := []string{
		"reset|moving to " + first + "|" + f + "|commit a.txt",
		"checkout|moving from feature to main|" + s + "|fix: met een dubbele punt",
		"checkout|moving from main to feature|" + s + "|fix: met een dubbele punt",
		// Alleen de eerste ": " scheidt de actie van de rest.
		"commit|fix: met een dubbele punt|" + s + "|fix: met een dubbele punt",
		"commit (initial)|commit a.txt|" + f + "|commit a.txt",
	}
	if got := reflogLines(entries, "HEAD"); !slices.Equal(got, wantHead) {
		t.Errorf("HEAD:\n got %q\nwant %q", got, wantHead)
	}

	wantMain := []string{
		"reset|moving to " + first + "|" + f + "|commit a.txt",
		"commit|fix: met een dubbele punt|" + s + "|fix: met een dubbele punt",
		"commit (initial)|commit a.txt|" + f + "|commit a.txt",
	}
	if got := reflogLines(entries, "refs/heads/main"); !slices.Equal(got, wantMain) {
		t.Errorf("main:\n got %q\nwant %q", got, wantMain)
	}

	wantFeature := []string{"branch|Created from HEAD|" + s + "|fix: met een dubbele punt"}
	if got := reflogLines(entries, "refs/heads/feature"); !slices.Equal(got, wantFeature) {
		t.Errorf("feature:\n got %q\nwant %q", got, wantFeature)
	}

	for _, e := range entries {
		if since := time.Since(e.Time); since < 0 || since > time.Hour {
			t.Errorf("%s %s: Time = %v, want the time of the step", e.Ref, e.Action, e.Time)
		}
	}
}

// --since kijkt naar de tijd van de stap, en slaat oudere regels over in plaats van te stoppen.
// De tijd van een stap is die van de committer, dus GIT_COMMITTER_DATE zet hem.
func TestReflogSkipsStepsBeforeSince(t *testing.T) {
	dir := newRepo(t)
	t.Setenv("GIT_COMMITTER_DATE", "2020-03-01T12:00:00Z")
	commit(t, dir, "a.txt", "maart\n")
	t.Setenv("GIT_COMMITTER_DATE", "2020-01-01T12:00:00Z")
	commit(t, dir, "a.txt", "januari\n")
	t.Setenv("GIT_COMMITTER_DATE", "2020-06-01T12:00:00Z")
	commit(t, dir, "a.txt", "juni\n")

	entries, err := NewRunner().Reflog(context.Background(), dir, time.Date(2020, 2, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}

	var times []string
	for _, e := range entries {
		if e.Ref == "HEAD" {
			times = append(times, e.Time.Format(time.DateOnly))
		}
	}
	if want := []string{"2020-06-01", "2020-03-01"}; !slices.Equal(times, want) {
		t.Errorf("HEAD times = %v, want %v", times, want)
	}
}

// De commits van een agent die op een losse HEAD in zijn worktree werkte, staan alleen in de
// reflog van die HEAD. Vanuit de hoofdwerkmap is dat "worktrees/<naam>/HEAD"; vanuit de worktree
// zelf is het gewoon "HEAD", en de hoofdwerkmap staat daar niet als worktree tussen.
func TestReflogIncludesTheHeadOfOtherWorktrees(t *testing.T) {
	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\n")

	agent := filepath.Join(t.TempDir(), "agent-1")
	git(t, dir, "worktree", "add", "--quiet", "--detach", agent)
	lost := commit(t, agent, "b.txt", "alleen hier\n")

	since := time.Now().Add(-time.Hour)

	entries, err := NewRunner().Reflog(context.Background(), dir, since)
	if err != nil {
		t.Fatal(err)
	}

	ref := "worktrees/agent-1/HEAD"
	var hashes []string
	for _, e := range entries {
		if e.Ref == ref {
			hashes = append(hashes, e.Hash)
		}
	}
	if !slices.Contains(hashes, lost) {
		t.Errorf("%s has %v, want the commit %s of the agent", ref, hashes, lost)
	}

	// De commit staat op geen branch: Lost & found markeert hem dus als verloren.
	if got, err := NewRunner().Unreachable(context.Background(), dir, []string{lost}); err != nil || !got[lost] {
		t.Errorf("Unreachable = %v, %v; want the agent's commit lost", got, err)
	}

	// Vanuit de worktree zelf: de eigen HEAD is "HEAD", en er is geen "worktrees/agent-1/HEAD".
	own, err := NewRunner().Reflog(context.Background(), agent, since)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range own {
		if e.Ref == ref {
			t.Errorf("own worktree lists itself as %s: %+v", ref, e)
		}
	}
	if got := reflogLines(own, "HEAD"); len(got) == 0 {
		t.Error("the worktree has no HEAD entries of its own")
	}
}

func TestReflogOfAnEmptyRepositoryIsEmpty(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)

	entries, err := NewRunner().Reflog(context.Background(), dir, time.Now().Add(-time.Hour))
	if err != nil || len(entries) != 0 {
		t.Errorf("Reflog = %v, %v; want nothing", entries, err)
	}
}

func TestUnreachableFindsCommitsOnNoBranchOrTag(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	base := commit(t, dir, "a.txt", "een\n")
	tagged := commit(t, dir, "a.txt", "getagd\n")
	git(t, dir, "tag", "v1")
	remote := commit(t, dir, "a.txt", "alleen op de remote\n")
	git(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	lost := commit(t, dir, "a.txt", "verloren\n")
	git(t, dir, "reset", "--quiet", "--hard", base, "--")

	got, err := NewRunner().Unreachable(context.Background(), dir, []string{base, tagged, remote, lost, "--all", "HEAD"})
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]bool{lost: true}; !maps.Equal(got, want) {
		t.Errorf("Unreachable = %v, want only %s", got, lost)
	}

	if got, err := NewRunner().Unreachable(context.Background(), dir, nil); err != nil || len(got) != 0 {
		t.Errorf("Unreachable(nil) = %v, %v", got, err)
	}
}

func TestParseReflog(t *testing.T) {
	t.Parallel()

	hash := "0123456789abcdef0123456789abcdef01234567"
	out := []byte(hash + "\x00refs/heads/a@b@{1700000000}\x00\x00onderwerp\x1e\n" +
		hash + "\x00HEAD@{1700000001}\x00rebase (finish): returning to refs/heads/a@b\x00x\x1e\n")

	entries, err := parseReflog(out)
	if err != nil {
		t.Fatal(err)
	}

	want := []ReflogEntry{
		{Ref: "refs/heads/a@b", Hash: hash, Time: time.Unix(1700000000, 0).UTC(), Subject: "onderwerp"},
		{Ref: "HEAD", Hash: hash, Time: time.Unix(1700000001, 0).UTC(), Action: "rebase (finish)", Message: "returning to refs/heads/a@b", Subject: "x"},
	}
	if !slices.Equal(entries, want) {
		t.Errorf("parseReflog:\n got %+v\nwant %+v", entries, want)
	}

	for _, bad := range []string{
		hash + "\x00HEAD@{1}\x00x\x1e",
		hash + "\x00HEAD@{nu}\x00x\x00y\x1e",
		hash + "\x00HEAD\x00x\x00y\x1e",
		"--all\x00HEAD@{1}\x00x\x00y\x1e",
	} {
		if _, err := parseReflog([]byte(bad)); err == nil {
			t.Errorf("parseReflog(%q): want an error", bad)
		}
	}
}
