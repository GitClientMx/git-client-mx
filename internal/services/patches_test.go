package services

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// cloneAt maakt een kopie van de repository van e op commit rev (zonder nieuwere commits), om er een patch op toe
// te passen.
func cloneAt(t *testing.T, e *env, rev string) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "kopie")
	runIn(t, e.dir, "clone", "--quiet", e.dir, dir)
	runIn(t, dir, "reset", "--quiet", "--hard", rev)

	return dir
}

func headOfDir(t *testing.T, dir string) string {
	t.Helper()

	out, err := git.NewRunner().Read(context.Background(), dir, "rev-parse", "HEAD^{tree}")
	if err != nil {
		t.Fatal(err)
	}

	return strings.TrimSpace(string(out))
}

func TestCommitPatchHasAuthorAndMessageAndAppliesWithAm(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.commit("b.txt", "twee\n")
	service := NewPatchService(e.workspace)
	ctx := context.Background()

	patch, err := service.Get(ctx, e.root, PatchSource{Kind: PatchCommit, From: "HEAD"})
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"From: ", "Subject: [PATCH] commit b.txt", "diff --git a/b.txt b/b.txt", "+twee"} {
		if !strings.Contains(patch.Text, want) {
			t.Errorf("the patch lacks %q:\n%s", want, patch.Text)
		}
	}
	if patch.Empty || patch.Lossy || !strings.HasSuffix(patch.Name, "-commit-b-txt.patch") {
		t.Errorf("patch = empty %v, lossy %v, name %q", patch.Empty, patch.Lossy, patch.Name)
	}

	// Rondreis: in een kopie van de commit ervoor geeft git am dezelfde boom.
	copyDir := cloneAt(t, e, "HEAD~1")
	if _, err := git.NewRunner().RunInput(ctx, copyDir, []byte(patch.Text), "am", "--quiet"); err != nil {
		t.Fatalf("git am: %v", err)
	}
	if headOfDir(t, copyDir) != headOfDir(t, e.dir) {
		t.Error("applying the patch gave another tree")
	}
}

func TestStagedAndDiffPatchesAreAPlainDiff(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	first := e.rev("HEAD")
	e.commit("b.txt", "twee\n")
	service := NewPatchService(e.workspace)
	ctx := context.Background()

	none, err := service.Get(ctx, e.root, PatchSource{Kind: PatchStaged})
	if err != nil || !none.Empty || none.Name != "staged-changes.patch" {
		t.Errorf("nothing staged: %+v, %v", none, err)
	}

	e.write("a.txt", "een, aangepast\n")
	e.git("add", "a.txt")
	staged, err := service.Get(ctx, e.root, PatchSource{Kind: PatchStaged})
	if err != nil || staged.Empty || !strings.HasPrefix(staged.Text, "diff --git a/a.txt b/a.txt") || strings.Contains(staged.Text, "Subject:") {
		t.Errorf("staged = %+v, %v", staged, err)
	}

	// Tussen de eerste commit en HEAD: namen mogen, ook een branch of HEAD.
	diff, err := service.Get(ctx, e.root, PatchSource{Kind: PatchDiff, From: first, To: "HEAD"})
	if err != nil || !strings.Contains(diff.Text, "+++ b/b.txt") || !strings.HasPrefix(diff.Name, "diff-") {
		t.Errorf("diff = %+v, %v", diff, err)
	}
	same, err := service.Get(ctx, e.root, PatchSource{Kind: PatchDiff, From: "HEAD", To: "HEAD"})
	if err != nil || !same.Empty {
		t.Errorf("same = %+v, %v, want an empty patch", same, err)
	}

	_, err = service.Get(ctx, e.root, PatchSource{Kind: PatchCommit, From: "--output=/etc/x"})
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.Get(ctx, e.root, PatchSource{Kind: "bogus"})
	assertCode(t, err, CodeInvalidArgument)
}

func TestAMergeCommitGivesADiffWithItsFirstParent(t *testing.T) {
	t.Parallel()

	e := conflicting(t)
	e.git("merge", "--quiet", "--no-edit", "-X", "ours", "feature")
	service := NewPatchService(e.workspace)

	patch, err := service.Get(context.Background(), e.root, PatchSource{Kind: PatchCommit, From: "HEAD"})
	if err != nil || strings.Contains(patch.Text, "Subject:") {
		t.Errorf("merge patch = %+v, %v, want a plain diff", patch, err)
	}
}

func TestSaveWritesTheBytesOfAFileThatIsNotUTF8(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	latin1 := []byte("caf\xe9 au lait\n")
	if err := os.WriteFile(filepath.Join(e.dir, "menu.txt"), latin1, 0o600); err != nil {
		t.Fatal(err)
	}
	e.git("add", "menu.txt")
	e.git("commit", "--quiet", "-m", "Voeg het menu toe")
	service := NewPatchService(e.workspace)
	ctx := context.Background()

	patch, err := service.Get(ctx, e.root, PatchSource{Kind: PatchCommit, From: "HEAD"})
	if err != nil || !patch.Lossy {
		t.Fatalf("patch = lossy %v, %v; want it flagged as lossy", patch.Lossy, err)
	}

	file := filepath.Join(t.TempDir(), "menu.patch")
	if err := service.Save(ctx, e.root, PatchSource{Kind: PatchCommit, From: "HEAD"}, file); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(file)
	if err != nil || !bytes.Contains(saved, latin1) {
		t.Fatalf("the saved patch lost the original bytes: %v", err)
	}

	// Het opgeslagen bestand past gewoon.
	copyDir := cloneAt(t, e, "HEAD~1")
	if _, err := git.NewRunner().Run(ctx, copyDir, "am", "--quiet", file); err != nil {
		t.Fatalf("git am with the saved file: %v", err)
	}
	if headOfDir(t, copyDir) != headOfDir(t, e.dir) {
		t.Error("applying the saved patch gave another tree")
	}
}

func TestSaveRefusesOtherFilesAndEmptyPatches(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	service := NewPatchService(e.workspace)
	ctx := context.Background()
	dir := t.TempDir()
	commit := PatchSource{Kind: PatchCommit, From: "HEAD"}

	for name, file := range map[string]string{
		"relative":    "menu.patch",
		"not a patch": filepath.Join(dir, "notes.txt"),
		"no ext":      filepath.Join(dir, "patch"),
		"in .git":     filepath.Join(e.dir, ".git", "hooks", "pre-commit.patch"),
		"empty":       "",
	} {
		assertCode(t, service.Save(ctx, e.root, commit, file), CodeInvalidArgument)
		if _, err := os.Stat(file); err == nil && file != "" {
			t.Errorf("%s: the file was written", name)
		}
	}

	// Niets om op te slaan.
	assertCode(t, service.Save(ctx, e.root, PatchSource{Kind: PatchStaged}, filepath.Join(dir, "leeg.patch")), CodeInvalidArgument)
	if err := service.Save(ctx, e.root, commit, filepath.Join(dir, "oke.DIFF")); err != nil {
		t.Errorf("an upper case extension must be fine: %v", err)
	}
}

func TestPatchName(t *testing.T) {
	t.Parallel()

	for subject, want := range map[string]string{
		"Fix the login!":             "abc1234-fix-the-login.patch",
		"":                           "abc1234.patch",
		"???":                        "abc1234.patch",
		strings.Repeat("woord ", 20): "abc1234-woord-woord-woord-woord-woord-woord-woord-woord-wo.patch",
	} {
		if got := patchName("abc1234", subject); got != want {
			t.Errorf("patchName(%q) = %q, want %q", subject, got, want)
		}
	}
}
