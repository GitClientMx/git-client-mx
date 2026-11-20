package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const resolvedText = "een\nopgelost door een mens\ndrie\n"

// resolvedOnce maakt het conflict van conflicting(), lost het op en rondt de merge af, zodat rerere de oplossing
// kent; daarna zet het main terug op de commit van voor de merge.
func resolvedOnce(t *testing.T, e *env) {
	t.Helper()

	ctx := context.Background()
	before := e.rev("HEAD")

	assertCode(t, e.operations.Merge(ctx, e.root, "feature", false), CodeConflict)
	if err := e.conflicts.Save(ctx, e.root, "a.txt", resolvedText); err != nil {
		t.Fatal(err)
	}
	if _, err := e.commits.Commit(ctx, e.root, "Merge feature", false); err != nil {
		t.Fatal(err)
	}
	e.git("reset", "--quiet", "--hard", before)
}

func TestRememberResolutionsIsATogglePerRepository(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()

	if on, err := e.conflicts.RememberResolutions(ctx, e.root); err != nil || on {
		t.Fatalf("a fresh repository: %v, %v", on, err)
	}
	if err := e.conflicts.SetRememberResolutions(ctx, e.root, true); err != nil {
		t.Fatal(err)
	}
	if on, err := e.conflicts.RememberResolutions(ctx, e.root); err != nil || !on {
		t.Errorf("after turning on: %v, %v", on, err)
	}
	if err := e.conflicts.SetRememberResolutions(ctx, e.root, false); err != nil {
		t.Fatal(err)
	}
	if on, _ := e.conflicts.RememberResolutions(ctx, e.root); on {
		t.Error("turning it off must stick, even if a global setting is on")
	}
}

func TestAConflictThatWasResolvedBeforeIsRecognised(t *testing.T) {
	t.Parallel()

	e := conflicting(t)
	ctx := context.Background()
	if err := e.conflicts.SetRememberResolutions(ctx, e.root, true); err != nil {
		t.Fatal(err)
	}

	resolvedOnce(t, e)

	// Dezelfde merge nog eens: het conflict komt terug, en rerere past de oplossing van toen toe.
	assertCode(t, e.operations.Merge(ctx, e.root, "feature", false), CodeConflict)
	file, err := e.conflicts.File(ctx, e.root, "a.txt")
	if err != nil {
		t.Fatal(err)
	}

	if !file.Remembered || file.RememberedText != resolvedText {
		t.Fatalf("remembered = %v, text %q; want the earlier resolution", file.Remembered, file.RememberedText)
	}
	// De editor begint nog steeds bij het echte conflict: de gebruiker kiest of de oplossing van toen blijft.
	if file.Conflicts != 1 || !strings.Contains(file.Merged, "<<<<<<<") {
		t.Errorf("merged = %q, conflicts %d", file.Merged, file.Conflicts)
	}
}

func TestAFirstConflictIsNotRemembered(t *testing.T) {
	t.Parallel()

	e := conflicting(t)
	ctx := context.Background()
	if err := e.conflicts.SetRememberResolutions(ctx, e.root, true); err != nil {
		t.Fatal(err)
	}

	assertCode(t, e.operations.Merge(ctx, e.root, "feature", false), CodeConflict)
	file, err := e.conflicts.File(ctx, e.root, "a.txt")
	if err != nil || file.Remembered || file.RememberedText != "" {
		t.Errorf("remembered = %v (%q), %v; a first conflict has nothing to remember", file.Remembered, file.RememberedText, err)
	}
}

func TestWithoutRerereNothingIsRemembered(t *testing.T) {
	t.Parallel()

	e := conflicting(t)
	ctx := context.Background()

	assertCode(t, e.operations.Merge(ctx, e.root, "feature", false), CodeConflict)
	file, err := e.conflicts.File(ctx, e.root, "a.txt")
	if err != nil || file.Remembered {
		t.Errorf("remembered = %v, %v", file.Remembered, err)
	}
}

func TestForgetRemovesTheRememberedResolutionAndRestoresTheMarkers(t *testing.T) {
	t.Parallel()

	e := conflicting(t)
	ctx := context.Background()
	if err := e.conflicts.SetRememberResolutions(ctx, e.root, true); err != nil {
		t.Fatal(err)
	}
	resolvedOnce(t, e)
	assertCode(t, e.operations.Merge(ctx, e.root, "feature", false), CodeConflict)

	if err := e.conflicts.Forget(ctx, e.root, "a.txt"); err != nil {
		t.Fatal(err)
	}

	// Het bestand heeft weer markeringen, en rerere kent de oplossing niet meer.
	raw, err := os.ReadFile(filepath.Join(e.dir, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(raw)
	if !strings.Contains(content, "<<<<<<<") {
		t.Errorf("a.txt = %q, want the conflict markers back", content)
	}
	file, err := e.conflicts.File(ctx, e.root, "a.txt")
	if err != nil || file.Remembered {
		t.Errorf("after forgetting: remembered %v, %v", file.Remembered, err)
	}
	// Wat er stond, ligt in de prullenbak.
	if len(e.trash.moved) == 0 {
		t.Error("the remembered resolution must be copied to the trash first")
	}
}
