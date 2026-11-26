package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// patchFrom maakt van de wijziging in de werkmap een diff en zet de werkmap daarna terug op HEAD, zodat de test de
// patch kan toepassen op een schone repository.
func (e *env) patchFrom(change func()) string {
	e.t.Helper()

	change()
	e.git("add", "-A")
	raw, err := e.workspace.git.StagedPatch(context.Background(), e.root, MaxPatchBytes)
	if err != nil {
		e.t.Fatal(err)
	}
	e.git("reset", "--hard", "--quiet")
	e.git("clean", "-fdq")

	return string(raw)
}

func TestApplyPatchCleanPreviewApplyAndUndo(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\ntwee\ndrie\n")
	text := e.patchFrom(func() { e.write("a.txt", "een\nTWEE\ndrie\n"); e.write("new.txt", "nieuw\n") })
	service := NewPatchService(e.workspace)
	ctx := context.Background()
	// Werk dat nog niet in een commit staat: alleen dan maakt de app een snapshot.
	e.write("wip.txt", "onderhanden\n")

	preview, err := service.Preview(ctx, e.root, PatchInput{Text: text}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.Applies || preview.Problem != "" || len(preview.Files) != 2 || preview.Added != 2 || preview.Deleted != 1 || preview.Mailbox {
		t.Fatalf("preview = %+v", preview)
	}
	// Een voorbeeld verandert niets.
	e.assertMissing("new.txt")
	e.assertContent("a.txt", "een\ntwee\ndrie\n")

	result, err := service.Apply(ctx, e.root, PatchInput{Text: text}, ApplyOptions{})
	if err != nil || result.Committed || len(result.Conflicts) != 0 {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	e.assertContent("a.txt", "een\nTWEE\ndrie\n")
	e.assertContent("new.txt", "nieuw\n")

	// Er is een snapshot genomen en een regel in Ongedaan maken, die de bestanden terugzet.
	if snaps := e.snapshots(); len(snaps) == 0 || snaps[0].Reason != SnapshotApply {
		t.Errorf("snapshots = %+v", snaps)
	}
	items, err := e.undo.List(ctx, e.root)
	if err != nil || len(items) == 0 || items[0].Kind != UndoRestoreSnapshot || !strings.Contains(items[0].Title, "2 files") {
		t.Fatalf("undo list = %+v, %v", items, err)
	}
	if err := e.undo.Undo(ctx, e.root, items[0].ID); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", "een\ntwee\ndrie\n")
	e.assertMissing("new.txt")
}

func TestApplyPatchFromFile(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	text := e.patchFrom(func() { e.write("a.txt", "een\ntwee\n") })
	file := filepath.Join(t.TempDir(), "x.patch")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	service := NewPatchService(e.workspace)

	if _, err := service.Apply(context.Background(), e.root, PatchInput{File: file}, ApplyOptions{}); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", "een\ntwee\n")

	for _, input := range []PatchInput{{File: "relatief.patch"}, {File: file, Text: text}, {}, {Text: "  \n"}} {
		if _, err := service.Preview(context.Background(), e.root, input, false); err == nil {
			t.Errorf("input %+v must be refused", input)
		}
	}
}

func TestApplyPatchConflictingIsRefusedOrMergedThreeWay(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\ntwee\ndrie\n")
	text := e.patchFrom(func() { e.write("a.txt", "een\nPATCH\ndrie\n") })
	// De werkmap is intussen op dezelfde regel anders veranderd.
	e.commit("a.txt", "een\nLOKAAL\ndrie\n")
	service := NewPatchService(e.workspace)
	ctx := context.Background()

	preview, err := service.Preview(ctx, e.root, PatchInput{Text: text}, false)
	if err != nil || preview.Applies || preview.Problem == "" {
		t.Fatalf("preview = %+v, %v", preview, err)
	}

	_, err = service.Apply(ctx, e.root, PatchInput{Text: text}, ApplyOptions{})
	var serviceErr *Error
	if !errors.As(err, &serviceErr) || serviceErr.Code != CodePatchDoesNotApply || serviceErr.Detail == "" {
		t.Fatalf("apply error = %v", err)
	}
	// Er is niets veranderd.
	e.assertContent("a.txt", "een\nLOKAAL\ndrie\n")

	// Met een driewegsamenvoeging komen de conflicten in het bestand, zodat ze op te lossen zijn.
	result, err := service.Apply(ctx, e.root, PatchInput{Text: text}, ApplyOptions{ThreeWay: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Conflicts) != 1 || result.Conflicts[0] != "a.txt" {
		t.Fatalf("result = %+v", result)
	}
	if data, _ := os.ReadFile(filepath.Join(e.root, "a.txt")); !strings.Contains(string(data), "<<<<<<<") {
		t.Errorf("a.txt has no conflict markers: %q", data)
	}
}

func TestApplyPatchThreeWayFixesDriftedContext(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "1\n2\n3\n4\n5\n6\n7\n8\n")
	text := e.patchFrom(func() { e.write("a.txt", "1\n2\n3\nVIER\n5\n6\n7\n8\n") })
	// De context rond regel 4 is veranderd, de regel zelf niet: gewoon toepassen faalt, driewegs lukt.
	e.commit("a.txt", "EEN\n2\n3\n4\n5\n6\nZEVEN\n8\n")
	service := NewPatchService(e.workspace)
	ctx := context.Background()

	preview, err := service.Preview(ctx, e.root, PatchInput{Text: text}, false)
	if err != nil || preview.Applies || !preview.CanThreeWay {
		t.Fatalf("preview = %+v, %v", preview, err)
	}

	result, err := service.Apply(ctx, e.root, PatchInput{Text: text}, ApplyOptions{ThreeWay: true})
	if err != nil || len(result.Conflicts) != 0 {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	e.assertContent("a.txt", "EEN\n2\n3\nVIER\n5\n6\nZEVEN\n8\n")
	// De wijziging staat niet in de index: Ongedaan maken zet alleen de werkmap terug.
	if staged := e.staged(); len(staged) != 0 {
		t.Errorf("staged = %v", staged)
	}
}

func TestApplyPatchBrokenIsAnOutcomeNotAnError(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	service := NewPatchService(e.workspace)
	ctx := context.Background()

	for _, text := range []string{"dit is geen patch\n", "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-een\n"} {
		preview, err := service.Preview(ctx, e.root, PatchInput{Text: text}, false)
		if err != nil || preview.Applies || preview.Problem == "" {
			t.Errorf("preview(%q) = %+v, %v", text, preview, err)
		}
		if _, err := service.Apply(ctx, e.root, PatchInput{Text: text}, ApplyOptions{}); err == nil {
			t.Errorf("apply(%q) must fail", text)
		}
	}
	e.assertContent("a.txt", "een\n")
}

func TestApplyPatchRefusesPathsOutsideTheRepositoryAndInGit(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	service := NewPatchService(e.workspace)
	ctx := context.Background()

	for _, path := range []string{"../buiten.txt", ".git/hooks/pre-commit", "sub/../../buiten.txt"} {
		text := "diff --git a/" + path + " b/" + path + "\nnew file mode 100755\n--- /dev/null\n+++ b/" + path + "\n@@ -0,0 +1 @@\n+echo hallo\n"

		preview, err := service.Preview(ctx, e.root, PatchInput{Text: text}, false)
		if err != nil || preview.Applies {
			t.Errorf("preview(%s) = %+v, %v", path, preview, err)
		}
		if _, err := service.Apply(ctx, e.root, PatchInput{Text: text}, ApplyOptions{}); err == nil {
			t.Errorf("apply(%s) must be refused", path)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(e.root), "buiten.txt")); err == nil {
		t.Error("a file was written outside the repository")
	}
	if _, err := os.Stat(filepath.Join(e.root, ".git", "hooks", "pre-commit")); err == nil {
		t.Error("a hook was written in .git")
	}
}

func TestApplyPatchAsCommitKeepsAuthorAndMessage(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.write("a.txt", "een\ntwee\n")
	e.git("-c", "user.name=Anna Auteur", "-c", "user.email=anna@example.com", "commit", "-q", "-am", "Voeg twee toe")
	mail, err := e.workspace.git.CommitPatch(context.Background(), e.root, e.rev("HEAD"), MaxPatchBytes)
	if err != nil {
		t.Fatal(err)
	}
	e.git("reset", "--hard", "--quiet", "HEAD~1")
	before := e.rev("HEAD")
	service := NewPatchService(e.workspace)
	ctx := context.Background()

	preview, err := service.Preview(ctx, e.root, PatchInput{Text: string(mail)}, false)
	if err != nil || !preview.Applies || !preview.Mailbox || preview.Subject != "Voeg twee toe" || !strings.Contains(preview.Author, "Anna Auteur") {
		t.Fatalf("preview = %+v, %v", preview, err)
	}

	// Zonder Commit komt alleen de wijziging in de werkmap.
	if _, err := service.Apply(ctx, e.root, PatchInput{Text: string(mail)}, ApplyOptions{Commit: false}); err != nil {
		t.Fatal(err)
	}
	if e.rev("HEAD") != before {
		t.Error("HEAD moved without Commit")
	}
	e.git("checkout", "--quiet", "--", "a.txt")

	result, err := service.Apply(ctx, e.root, PatchInput{Text: string(mail)}, ApplyOptions{Commit: true})
	if err != nil || !result.Committed {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	if e.rev("HEAD") == before {
		t.Fatal("no commit was made")
	}
	if got := e.show("--format=%an|%s"); !strings.HasPrefix(got, "Anna Auteur|Voeg twee toe") {
		t.Errorf("commit = %q", got)
	}

	items, err := e.undo.List(ctx, e.root)
	if err != nil || len(items) == 0 || !strings.Contains(items[0].Title, "Voeg twee toe") {
		t.Fatalf("undo list = %+v, %v", items, err)
	}
	if err := e.undo.Undo(ctx, e.root, items[0].ID); err != nil {
		t.Fatal(err)
	}
	if e.rev("HEAD") != before {
		t.Error("undo did not move HEAD back")
	}

	// Een patch zonder mailkop kan niet als commit.
	plain := e.patchFrom(func() { e.write("a.txt", "een\nanders\n") })
	if _, err := service.Apply(ctx, e.root, PatchInput{Text: plain}, ApplyOptions{Commit: true}); err == nil {
		t.Error("a patch without a mail header must not be applied as a commit")
	}
}

func TestApplyPatchRefusesATooLargeFile(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "big.patch")
	handle, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := handle.Truncate(MaxPatchBytes + 1); err != nil {
		t.Fatal(err)
	}
	_ = handle.Close()

	_, err = readPatchInput(PatchInput{File: file})
	var serviceErr *Error
	if !errors.As(err, &serviceErr) || serviceErr.Code != CodePatchTooLarge {
		t.Errorf("err = %v", err)
	}
}
