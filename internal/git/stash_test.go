package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestStashRefGone(t *testing.T) {
	t.Parallel()

	gone := &Error{ExitCode: 128, Stderr: "fatal: bad revision 'refs/stash'\n"}
	if !stashRefGone(gone) || !stashRefGone(fmt.Errorf("lijst: %w", gone)) {
		t.Error("een verdwenen refs/stash hoort geen fout te zijn")
	}

	for _, err := range []error{nil, errors.New("iets anders"), &Error{ExitCode: 128, Stderr: "fatal: bad revision 'HEAD'"}} {
		if stashRefGone(err) {
			t.Errorf("stashRefGone(%v) = true", err)
		}
	}
}

func TestParseStashSubject(t *testing.T) {
	t.Parallel()

	tests := []struct {
		subject, branch, message string
		auto                     bool
	}{
		{"WIP on main: 1a2b3c4 Eerste commit", "main", "1a2b3c4 Eerste commit", true},
		{"On feature/x: Voor de merge", "feature/x", "Voor de merge", false},
		{"WIP on (no branch): 1a2b3c4 los", "", "1a2b3c4 los", true},
		{"iets anders", "", "iets anders", false},
	}

	for _, tt := range tests {
		branch, message, auto := parseStashSubject(tt.subject)
		if branch != tt.branch || message != tt.message || auto != tt.auto {
			t.Errorf("parseStashSubject(%q) = %q, %q, %v", tt.subject, branch, message, auto)
		}
	}
}

func TestBlockedByLocalChanges(t *testing.T) {
	t.Parallel()

	blocked := []string{
		"error: Your local changes to the following files would be overwritten by checkout:\n\ta.txt\nPlease commit your changes or stash them before you switch branches.\nAborting",
		"error: The following untracked working tree files would be overwritten by merge:\n\tb.txt",
		"error: cannot rebase: You have unstaged changes.\nerror: Please commit or stash them.",
	}
	for _, stderr := range blocked {
		if !BlockedByLocalChanges(stderr) {
			t.Errorf("BlockedByLocalChanges(%q) = false", stderr)
		}
	}

	if BlockedByLocalChanges("fatal: refusing to merge unrelated histories") {
		t.Error("an unrelated error counts as local changes")
	}
}

func TestStashPushListApplyDrop(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\n")
	runner := NewRunner()
	ctx := context.Background()

	if _, err := runner.PushStash(ctx, dir, "", false); !errors.Is(err, ErrNothingToStash) {
		t.Fatalf("PushStash(clean) = %v", err)
	}

	// Iets gestaged, iets niet, en een niet-gevolgd bestand.
	write(t, dir, "a.txt", "twee\n")
	git(t, dir, "add", "a.txt")
	write(t, dir, "a.txt", "drie\n")
	write(t, dir, "nieuw.txt", "nieuw\n")

	hash, err := runner.PushStash(ctx, dir, "Voor de merge", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "nieuw.txt")); !os.IsNotExist(err) {
		t.Error("untracked file still there after stash push -u")
	}

	stashes, err := runner.Stashes(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(stashes) != 1 || stashes[0].Hash != hash || stashes[0].Message != "Voor de merge" || stashes[0].Branch != "main" || stashes[0].Auto || !stashes[0].Untracked {
		t.Fatalf("Stashes = %+v", stashes)
	}

	head, untracked, err := runner.StashParents(ctx, dir, hash)
	if err != nil || head == "" || untracked == "" {
		t.Errorf("StashParents = %q, %q, %v", head, untracked, err)
	}

	// Een verkeerde hash op plek 0: niets doen.
	if err := runner.ApplyStash(ctx, dir, 0, head, true); !errors.Is(err, ErrStaleStash) {
		t.Errorf("ApplyStash(stale) = %v", err)
	}

	if err := runner.ApplyStash(ctx, dir, 0, hash, true); err != nil {
		t.Fatal(err)
	}
	if got := trim(git(t, dir, "show", ":a.txt")); got != "twee" {
		t.Errorf("index after pop = %q, want the staged version back", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(got) != "drie\n" {
		t.Errorf("working tree after pop = %q", got)
	}
	if stashes, _ := runner.Stashes(ctx, dir); len(stashes) != 0 {
		t.Errorf("stash still there after pop: %+v", stashes)
	}

	// Opbergen zonder bericht, dan weggooien.
	hash, err = runner.PushStash(ctx, dir, "", false)
	if err != nil {
		t.Fatal(err)
	}
	stashes, _ = runner.Stashes(ctx, dir)
	if len(stashes) != 1 || !stashes[0].Auto || stashes[0].Untracked {
		t.Errorf("Stashes = %+v", stashes)
	}
	if err := runner.DropStash(ctx, dir, 0, hash); err != nil {
		t.Fatal(err)
	}
	if stashes, _ := runner.Stashes(ctx, dir); len(stashes) != 0 {
		t.Errorf("stash still there after drop: %+v", stashes)
	}
}

func TestApplyStashWithConflictKeepsTheStash(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\n")
	runner := NewRunner()
	ctx := context.Background()

	write(t, dir, "a.txt", "van de stash\n")
	hash, err := runner.PushStash(ctx, dir, "", false)
	if err != nil {
		t.Fatal(err)
	}
	commit(t, dir, "a.txt", "van een commit\n")

	if err := runner.ApplyStash(ctx, dir, 0, hash, true); err == nil {
		t.Fatal("ApplyStash = nil, want a conflict")
	}
	if stashes, _ := runner.Stashes(ctx, dir); len(stashes) != 1 {
		t.Errorf("stash gone after a conflicting pop: %+v", stashes)
	}
}
