package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestBrowseDeleteRemovesAFileFromTheWorkingTreeSoGitSeesTheChange(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	if err := os.MkdirAll(filepath.Join(e.root, "map"), 0o755); err != nil {
		t.Fatal(err)
	}
	e.commit("map/b.txt", "twee\n")

	var trashed []string
	service := NewBrowseService(e.workspace, nil, WithPlaces(Places{Trash: func(paths []string) error {
		trashed = append(trashed, paths...)

		return os.RemoveAll(paths[0])
	}}))
	ctx := context.Background()

	if err := service.Delete(ctx, e.root, "a.txt"); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, e.root, "map"); err != nil {
		t.Fatal(err)
	}

	want := []string{filepath.Join(e.root, "a.txt"), filepath.Join(e.root, "map")}
	if len(trashed) != 2 || trashed[0] != want[0] || trashed[1] != want[1] {
		t.Errorf("moved to the trash = %v, want %v", trashed, want)
	}

	status, err := NewChangesService(e.workspace, nil).Status(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Files) != 2 {
		t.Errorf("status after deleting = %+v, want the 2 deleted files as changes", status.Files)
	}
}

func TestBrowseDeleteRefusesWhatIsNotTheWorkingTree(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")

	service := NewBrowseService(e.workspace, nil)
	ctx := context.Background()

	assertCode(t, service.Delete(ctx, e.root, ".git"), CodeInvalidArgument)
	assertCode(t, service.Delete(ctx, e.root, ".git/HEAD"), CodeInvalidArgument)
	assertCode(t, service.Delete(ctx, e.root, ""), CodeInvalidArgument)
	assertCode(t, service.Delete(ctx, e.root, "../buiten"), CodeInvalidArgument)
	assertCode(t, service.Delete(ctx, e.root, "weg.txt"), CodeNotFound)

	if _, err := os.Stat(filepath.Join(e.root, "a.txt")); err != nil {
		t.Errorf("a.txt must still be there: %v", err)
	}
}

func TestBrowsePlacesOpenTheFolderOfAFile(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	if err := os.MkdirAll(filepath.Join(e.root, "map"), 0o755); err != nil {
		t.Fatal(err)
	}
	e.commit("map/b.txt", "twee\n")

	var explored, shelled string
	var exploredDir bool
	service := NewBrowseService(e.workspace, nil, WithPlaces(Places{
		Explorer: func(path string, isDir bool) error { explored, exploredDir = path, isDir; return nil },
		Shell:    func(dir string) error { shelled = dir; return nil },
	}))
	ctx := context.Background()

	if err := service.ShowInExplorer(ctx, e.root, "map/b.txt"); err != nil {
		t.Fatal(err)
	}
	if explored != filepath.Join(e.root, "map", "b.txt") || exploredDir {
		t.Errorf("explorer got %q (dir %v), want the file itself", explored, exploredDir)
	}

	if err := service.OpenTerminalWindow(ctx, e.root, "map/b.txt"); err != nil {
		t.Fatal(err)
	}
	if shelled != filepath.Join(e.root, "map") {
		t.Errorf("terminal opened in %q, want the folder of the file", shelled)
	}

	if err := service.OpenTerminalWindow(ctx, e.root, ""); err != nil {
		t.Fatal(err)
	}
	if shelled != filepath.Clean(e.root) {
		t.Errorf("terminal opened in %q, want the root", shelled)
	}
}

func TestBrowsePlacesAreUnsupportedWithoutTheDesktop(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")

	service := NewBrowseService(e.workspace, nil)
	ctx := context.Background()

	assertCode(t, service.ShowInExplorer(ctx, e.root, "a.txt"), CodeUnsupported)
	assertCode(t, service.OpenTerminalWindow(ctx, e.root, "a.txt"), CodeUnsupported)

	_, err := service.OpenTerminalInApp(ctx, e.root, "a.txt")
	assertCode(t, err, CodeUnsupported)

	var failure *Error
	if !errors.As(err, &failure) {
		t.Errorf("error = %v, want an *Error", err)
	}
}

// Een omweg naar .git is geen weg erlangs: ook niet via "./", ".." of een repository in een map.
func TestBrowseDeleteRefusesDetoursIntoTheGitFolder(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	if err := os.MkdirAll(filepath.Join(e.root, "map", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	service := NewBrowseService(e.workspace, nil)

	for _, path := range []string{"./.git", "map/../.git", ".git/", "map/.git", ".GIT", "."} {
		assertCode(t, service.Delete(context.Background(), e.root, path), CodeInvalidArgument)
	}

	for _, kept := range []string{filepath.Join(".git", "HEAD"), filepath.Join("map", ".git")} {
		if _, err := os.Stat(filepath.Join(e.root, kept)); err != nil {
			t.Errorf("%s must still be there: %v", kept, err)
		}
	}
}

// Windows laat punten en spaties achteraan een naam weg: "notes." is daar "notes".
func TestWindowsAliasOfAName(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"notes.", "notes" + " ", ".git."} {
		if !trimmedByWindows(name) {
			t.Errorf("trimmedByWindows(%q) = false", name)
		}
	}
	for _, name := range []string{"notes", ".env"} {
		if trimmedByWindows(name) {
			t.Errorf("trimmedByWindows(%q) = true", name)
		}
	}
}

func TestBrowseCreateFileMakesAnEmptyFileInTheWorkingTree(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	if err := os.MkdirAll(filepath.Join(e.root, "map"), 0o755); err != nil {
		t.Fatal(err)
	}

	service := NewBrowseService(e.workspace, nil)
	ctx := context.Background()

	if err := service.CreateFile(ctx, e.root, "", "nieuw.txt"); err != nil {
		t.Fatal(err)
	}
	if err := service.CreateFile(ctx, e.root, "map", "b.txt"); err != nil {
		t.Fatal(err)
	}

	for _, file := range []string{"nieuw.txt", filepath.Join("map", "b.txt")} {
		content, err := os.ReadFile(filepath.Join(e.root, file))
		if err != nil {
			t.Errorf("%s was not created: %v", file, err)
		} else if len(content) != 0 {
			t.Errorf("%s = %q, want an empty file", file, content)
		}
	}

	status, err := NewChangesService(e.workspace, nil).Status(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Files) != 2 {
		t.Errorf("status after creating = %+v, want the 2 new files as changes", status.Files)
	}
}

func TestBrowseCreateFileRefusesWhatIsOutsideTheProject(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	if err := os.MkdirAll(filepath.Join(e.root, "map"), 0o755); err != nil {
		t.Fatal(err)
	}

	service := NewBrowseService(e.workspace, nil)
	ctx := context.Background()

	assertCode(t, service.CreateFile(ctx, e.root, "", ""), CodeInvalidArgument)
	assertCode(t, service.CreateFile(ctx, e.root, "", ".git/x"), CodeInvalidArgument)
	assertCode(t, service.CreateFile(ctx, e.root, ".git", "x"), CodeInvalidArgument)
	assertCode(t, service.CreateFile(ctx, e.root, "", "../buiten"), CodeInvalidArgument)
	assertCode(t, service.CreateFile(ctx, e.root, "..", "buiten"), CodeInvalidArgument)
	assertCode(t, service.CreateFile(ctx, e.root, "", "map/../buiten"), CodeInvalidArgument)
	// Een pad dat al bestaat wordt niet overschreven.
	assertCode(t, service.CreateFile(ctx, e.root, "", "a.txt"), CodeInvalidArgument)
	assertCode(t, service.CreateFile(ctx, e.root, "map", "../a.txt"), CodeInvalidArgument)
	// De map erboven moet bestaan en een map zijn.
	assertCode(t, service.CreateFile(ctx, e.root, "weg", "x.txt"), CodeNotFound)
	assertCode(t, service.CreateFile(ctx, e.root, "a.txt", "x.txt"), CodeNotFound)

	// Een symlink in de werkmap die buiten het project wijst, is geen omweg.
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(e.root, "link")); err != nil {
		t.Skip("symlinks are not available:", err)
	}
	assertCode(t, service.CreateFile(ctx, e.root, "link", "x.txt"), CodeInvalidArgument)
	if _, err := os.Stat(filepath.Join(outside, "x.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("x.txt must not be created outside the project: %v", err)
	}

	if _, err := os.Stat(filepath.Join(e.root, "a.txt")); err != nil {
		t.Errorf("a.txt must still be there: %v", err)
	}
}
