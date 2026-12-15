package update

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPrepareDirCreatesPrivateDir(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "a", "update")
	if err := PrepareDir(dir); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		return
	}

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("mode = %v, want 0700", info.Mode().Perm())
	}
}

func TestPrepareDirFixesLooseExistingDir(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "update")
	if err := os.Mkdir(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := PrepareDir(dir); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		return // geen unix-bits: daar beschermt de ACL van het gebruikersprofiel
	}

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("mode = %v, want 0700", info.Mode().Perm())
	}
}

func TestPrepareDirRefusesFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "update")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := PrepareDir(path); err == nil {
		t.Fatal("PrepareDir accepted a regular file")
	}
}

func TestPrepareDirRefusesSymlink(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "elsewhere")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "update")
	// Het symlink wordt in een tijdelijke map gemaakt, nooit in de repository (Vite loopt er anders over).
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	if err := PrepareDir(link); !errors.Is(err, ErrDir) {
		t.Fatalf("PrepareDir(symlink) = %v, want ErrDir", err)
	}
}
