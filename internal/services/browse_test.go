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

	service := NewBrowseService(e.workspace)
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

	service := NewBrowseService(e.workspace)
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
