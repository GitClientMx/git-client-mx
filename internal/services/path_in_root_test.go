package services

import (
	"os"
	"path/filepath"
	"testing"
)

func TestJoinInRoot(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "echt"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Symlinks in een tijdelijke map, nooit in de repository (Vite loopt er anders over).
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"a.txt", "echt/a.txt", "echt/nieuw/diep/a.txt", "link"} {
		if _, err := joinInRoot(root, path); err != nil {
			t.Errorf("joinInRoot(%q) = %v, want nil", path, err)
		}
	}
	for _, path := range []string{"link/a.txt", "link/nieuw/a.txt", "../a.txt", "", "/etc/passwd"} {
		if _, err := joinInRoot(root, path); err == nil {
			t.Errorf("joinInRoot(%q) = nil, want an error", path)
		}
	}
}
