package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestToplevelFromSubdirectory(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	sub := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}

	got, err := NewRunner().Toplevel(context.Background(), sub)
	if err != nil {
		t.Fatal(err)
	}

	// t.TempDir() kan een korte 8.3-naam of een symlink bevatten; vergelijk de echte paden.
	if !samePath(t, got, dir) {
		t.Errorf("Toplevel() = %q, want %q", got, dir)
	}
}

func TestToplevelOutsideRepository(t *testing.T) {
	t.Parallel()

	requireGit(t)
	dir := t.TempDir()

	if _, err := NewRunner().Toplevel(context.Background(), dir); !errors.Is(err, ErrNotRepository) {
		t.Fatalf("error = %v, want ErrNotRepository", err)
	}
}

func TestToplevelOfBareRepository(t *testing.T) {
	t.Parallel()

	requireGit(t)
	dir := t.TempDir()
	git(t, dir, "init", "--quiet", "--bare")

	if _, err := NewRunner().Toplevel(context.Background(), dir); !errors.Is(err, ErrNotRepository) {
		t.Fatalf("error = %v, want ErrNotRepository", err)
	}
}

func TestToplevelOfMissingDirectory(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "bestaat-niet")

	if _, err := NewRunner().Toplevel(context.Background(), missing); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("error = %v, want fs.ErrNotExist", err)
	}
}

func TestToplevelOfFile(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "bestand.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := NewRunner().Toplevel(context.Background(), file); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("error = %v, want fs.ErrNotExist", err)
	}
}

func TestHeadOfUnbornBranch(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)

	head, err := NewRunner().Head(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}

	want := Head{Branch: "main", Unborn: true}
	if head != want {
		t.Errorf("Head() = %+v, want %+v", head, want)
	}
}

func TestHeadOnBranch(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	hash := commit(t, dir, "a.txt", "a")
	git(t, dir, "switch", "--quiet", "--create", "feature/één")

	head, err := NewRunner().Head(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}

	want := Head{Branch: "feature/één", Commit: hash}
	if head != want {
		t.Errorf("Head() = %+v, want %+v", head, want)
	}
}

func TestHeadDetached(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "a.txt", "a")
	commit(t, dir, "b.txt", "b")
	git(t, dir, "switch", "--quiet", "--detach", first)

	head, err := NewRunner().Head(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}

	want := Head{Commit: first, Detached: true}
	if head != want {
		t.Errorf("Head() = %+v, want %+v", head, want)
	}
}

func samePath(t *testing.T, a, b string) bool {
	t.Helper()

	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	if errA != nil || errB != nil {
		t.Fatalf("stat: %v, %v", errA, errB)
	}

	return os.SameFile(infoA, infoB)
}
