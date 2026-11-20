package services

import (
	"context"
	"slices"
	"testing"
)

// findEntry geeft de eerste regel van ref met deze hash en actie.
func findEntry(t *testing.T, reflog Reflog, ref, hash, action string) ReflogEntry {
	t.Helper()

	i := slices.IndexFunc(reflog.Entries, func(e ReflogEntry) bool { return e.Ref == ref && e.Hash == hash && e.Action == action })
	if i < 0 {
		t.Fatalf("no %s entry for %s at %s in %+v", action, ref, hash, reflog.Entries)
	}

	return reflog.Entries[i]
}

func TestReflogRefName(t *testing.T) {
	t.Parallel()

	for ref, want := range map[string]string{
		"HEAD":                      "HEAD",
		"refs/heads/main":           "main",
		"refs/heads/agent/x":        "agent/x",
		"worktrees/agent-1/HEAD":    "worktree agent-1",
		"refs/heads/worktrees/HEAD": "worktrees/HEAD",
	} {
		if got := reflogRefName(ref); got != want {
			t.Errorf("reflogRefName(%q) = %q, want %q", ref, got, want)
		}
	}
}

func TestReflogMarksLostCommitsAndRestoresThemAsABranch(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	history := NewHistoryService(e.workspace)
	e.commit("a.txt", "een\n")
	base := e.rev("HEAD")
	e.commit("a.txt", "twee\n")
	lost := e.rev("HEAD")
	// In de terminal, buiten de app om: daarna staat de commit op geen branch meer.
	e.git("reset", "--quiet", "--hard", base, "--")

	reflog, err := history.Reflog(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if reflog.Limited {
		t.Error("Limited with only a few entries")
	}
	if !slices.IsSortedFunc(reflog.Entries, func(a, b ReflogEntry) int { return b.Time.Compare(a.Time) }) {
		t.Errorf("entries are not newest first: %+v", reflog.Entries)
	}

	// Lokale branches heten kort, zoals in de rest van de app.
	for _, ref := range []string{"HEAD", "main"} {
		if entry := findEntry(t, reflog, ref, lost, "commit"); !entry.Lost || entry.Subject != "commit a.txt" {
			t.Errorf("%s: %+v, want the lost commit", ref, entry)
		}
		if entry := findEntry(t, reflog, ref, base, "reset"); entry.Lost || entry.Message != "moving to "+base {
			t.Errorf("%s: %+v, want the reset to the base, not lost", ref, entry)
		}
	}

	// Restore as branch: een branch op de verloren commit, zonder te wisselen.
	if err := e.branches.Create(ctx, e.root, "restored", lost, false); err != nil {
		t.Fatal(err)
	}
	if got := e.rev("restored"); got != lost {
		t.Errorf("restored = %s, want %s", got, lost)
	}
	if got := e.rev("HEAD"); got != base {
		t.Errorf("HEAD = %s, want it unchanged at %s", got, base)
	}

	reflog, err = history.Reflog(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(reflog.Entries, func(e ReflogEntry) bool { return e.Lost }); i >= 0 {
		t.Errorf("still lost after restoring: %+v", reflog.Entries[i])
	}
	findEntry(t, reflog, "restored", lost, "branch")

	// Een hash die geen hash is, komt niet als optie bij git.
	if err := e.branches.Create(ctx, e.root, "kapot", "--force", false); err == nil {
		t.Error("Create with an option as start point: want an error")
	}
}

// Reset to here: de reset uit Historie, ook naar een verloren commit, en die kan terug.
func TestResetToALostCommitCanBeUndone(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	base := e.rev("HEAD")
	e.commit("a.txt", "twee\n")
	lost := e.rev("HEAD")
	e.git("reset", "--quiet", "--hard", base, "--")

	if err := e.branches.Reset(ctx, e.root, lost, ResetHard); err != nil {
		t.Fatal(err)
	}
	if got := e.rev("HEAD"); got != lost {
		t.Errorf("HEAD = %s, want the lost commit %s", got, lost)
	}
	e.assertContent("a.txt", "twee\n")

	e.undoFirst(UndoReset)
	if got := e.rev("HEAD"); got != base {
		t.Errorf("HEAD after undo = %s, want %s", got, base)
	}
	e.assertContent("a.txt", "een\n")
}

func TestReflogOfAnEmptyRepository(t *testing.T) {
	t.Parallel()

	e := openRepo(t)

	reflog, err := NewHistoryService(e.workspace).Reflog(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	// Een lege lijst, geen null: de frontend rekent op een array.
	if reflog.Entries == nil || len(reflog.Entries) != 0 || reflog.Limited {
		t.Errorf("Reflog = %+v, want an empty list", reflog)
	}

	_, err = NewHistoryService(e.workspace).Reflog(context.Background(), e.dir+"-elders")
	if err == nil {
		t.Error("Reflog of a repository that is not open: want an error")
	}
}
