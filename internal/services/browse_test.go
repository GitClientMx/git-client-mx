package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

func headHash(t *testing.T, e *env) string {
	t.Helper()

	out, err := git.NewRunner().Read(context.Background(), e.dir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}

	return strings.TrimSpace(string(out))
}

func TestBrowseListsADirectoryOfACommitMapsFirst(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	for name, content := range map[string]string{"b.txt": "bbb", "A.txt": "aa", "src/main.go": "package main\n", "src/inner/x.go": "x", "docs/readme.md": "# hi"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(e.dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		e.write(name, content)
	}
	e.git("add", ".")
	e.git("commit", "--quiet", "-m", "boom")
	first := headHash(t, e)
	e.commit("later.txt", "nieuw")

	service := NewBrowseService(e.workspace, nil)
	ctx := context.Background()

	rootList, err := service.List(ctx, e.root, first, "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, item := range rootList.Entries {
		names = append(names, item.Kind+":"+item.Name)
	}
	if got, want := strings.Join(names, " "), "directory:docs directory:src file:A.txt file:b.txt"; got != want {
		t.Errorf("root = %q, want %q (maps first, then by name; later.txt is not in this commit)", got, want)
	}
	if rootList.Entries[3].Size != 3 {
		t.Errorf("size of b.txt = %d, want 3", rootList.Entries[3].Size)
	}

	sub, err := service.List(ctx, e.root, first, "src/")
	if err != nil || sub.Dir != "src" || len(sub.Entries) != 2 || sub.Entries[0].Path != "src/inner" || sub.Entries[1].Path != "src/main.go" {
		t.Errorf("src = %+v, %v", sub, err)
	}

	_, err = service.List(ctx, e.root, first, "bestaat-niet")
	assertCode(t, err, CodeNotFound)
	_, err = service.List(ctx, e.root, "HEAD", "")
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.List(ctx, e.root, first, "../buiten")
	assertCode(t, err, CodeInvalidArgument)
}

func TestBrowseReadsAFileAsItWasAndSaysWhyThereIsNoText(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("tekst.txt", "versie een\n")
	old := headHash(t, e)
	e.commit("tekst.txt", "versie twee\n")
	if err := os.WriteFile(filepath.Join(e.dir, "plaatje.bin"), []byte("PNG\x00\x01"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.dir, "groot.txt"), []byte(strings.Repeat("x", MaxBrowseFileBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	e.git("add", ".")
	e.git("commit", "--quiet", "-m", "meer")
	now := headHash(t, e)

	service := NewBrowseService(e.workspace, nil)
	ctx := context.Background()

	oldFile, err := service.File(ctx, e.root, old, "tekst.txt")
	if err != nil || oldFile.Text != "versie een\n" || oldFile.Binary || oldFile.Size != 11 {
		t.Errorf("old = %+v, %v", oldFile, err)
	}
	newFile, err := service.File(ctx, e.root, now, "tekst.txt")
	if err != nil || newFile.Text != "versie twee\n" {
		t.Errorf("new = %+v, %v", newFile, err)
	}

	binary, err := service.File(ctx, e.root, now, "plaatje.bin")
	if err != nil || !binary.Binary || binary.Text != "" {
		t.Errorf("binary = %+v, %v", binary, err)
	}
	large, err := service.File(ctx, e.root, now, "groot.txt")
	if err != nil || !large.TooLarge || large.Text != "" {
		t.Errorf("large = %+v, %v", large, err)
	}

	_, err = service.File(ctx, e.root, old, "plaatje.bin")
	assertCode(t, err, CodeNotFound)
	_, err = service.File(ctx, e.root, now, "")
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.File(ctx, e.root, "--help", "tekst.txt")
	assertCode(t, err, CodeInvalidArgument)
}

func TestBrowseOpensTheFileOfACommitInTheEditorAsAReadOnlyCopy(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	if err := os.MkdirAll(filepath.Join(e.dir, "src"), 0o750); err != nil {
		t.Fatal(err)
	}
	e.commit("src/tekst.txt", "versie een\n")
	old := headHash(t, e)
	e.commit("src/tekst.txt", "versie twee\n")
	now := headHash(t, e)

	var editors, files []string
	service := NewBrowseService(e.workspace, func(editor, file string) error {
		editors = append(editors, editor)
		files = append(files, file)

		return nil
	})
	ctx := context.Background()

	if err := service.OpenInEditor(ctx, e.root, old, "src/tekst.txt", `code --reuse-window`); err != nil {
		t.Fatal(err)
	}
	if err := service.OpenInEditor(ctx, e.root, now, "src/tekst.txt", ""); err != nil {
		t.Fatal(err)
	}

	if len(files) != 2 || editors[0] != "code --reuse-window" || editors[1] != "" {
		t.Fatalf("editors = %q, files = %q", editors, files)
	}
	if files[0] == files[1] {
		t.Errorf("two commits of one file share %q: the second would overwrite the first", files[0])
	}
	for i, want := range []string{"versie een\n", "versie twee\n"} {
		data, err := os.ReadFile(files[i])
		if err != nil || string(data) != want {
			t.Errorf("copy %d = %q, %v, want %q", i, data, err, want)
		}
		if filepath.Base(files[i]) != "tekst.txt" {
			t.Errorf("copy %d is named %q: the editor picks its syntax from the extension", i, filepath.Base(files[i]))
		}
		if info, err := os.Stat(files[i]); err == nil && info.Mode().Perm()&0o200 != 0 {
			t.Errorf("copy %d is writable: a change there would look like a change in the commit", i)
		}
	}

	// Nog een keer dezelfde commit: de alleen-lezen kopie van daarvoor staat er al, en moet vervangen worden.
	if err := service.OpenInEditor(ctx, e.root, now, "src/tekst.txt", ""); err != nil {
		t.Errorf("a second time = %v", err)
	}
}

func TestBrowseOpenInEditorRefusesWhatItCannotOpen(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "a")
	hash := headHash(t, e)
	ctx := context.Background()

	opened := false
	service := NewBrowseService(e.workspace, func(string, string) error { opened = true; return nil })

	for name, call := range map[string]func() error{
		"bad revision":     func() error { return service.OpenInEditor(ctx, e.root, "HEAD", "a.txt", "") },
		"path outside":     func() error { return service.OpenInEditor(ctx, e.root, hash, "../a.txt", "") },
		"empty path":       func() error { return service.OpenInEditor(ctx, e.root, hash, "", "") },
		"file not in tree": func() error { return service.OpenInEditor(ctx, e.root, hash, "weg.txt", "") },
	} {
		if err := call(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if opened {
		t.Error("the opener ran for a request that was refused")
	}

	// De servermodus heeft geen opener.
	if err := NewBrowseService(e.workspace, nil).OpenInEditor(ctx, e.root, hash, "a.txt", ""); err == nil {
		t.Error("without an opener there is no error")
	}
}

func TestBrowseOpensAWorkingFileInTheEditorItself(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "a")
	ctx := context.Background()

	var files []string
	service := NewBrowseService(e.workspace, func(_, file string) error {
		files = append(files, file)

		return nil
	})

	// Het echte bestand in de werkmap, geen kopie: wat de gebruiker daar wijzigt, telt.
	if err := service.OpenWorkingFile(ctx, e.root, "a.txt", ""); err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != filepath.Join(e.root, "a.txt") {
		t.Errorf("files = %q", files)
	}

	for name, path := range map[string]string{"outside": "../a.txt", "empty": "", "missing": "weg.txt", "folder": "."} {
		if err := service.OpenWorkingFile(ctx, e.root, path, ""); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if len(files) != 1 {
		t.Errorf("the opener ran for a refused request: %q", files)
	}
	if err := NewBrowseService(e.workspace, nil).OpenWorkingFile(ctx, e.root, "a.txt", ""); err == nil {
		t.Error("without an opener there is no error")
	}
}
