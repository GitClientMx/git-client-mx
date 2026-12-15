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

func TestJoinReadableRefusesASymlinkToAFileOutside(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "geheim.txt")
	if err := os.WriteFile(secret, []byte("niet van de repository\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "echt.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Symlinks in een tijdelijke map, nooit in de repository (Vite loopt er anders over).
	if err := os.Symlink(secret, filepath.Join(root, "naar-buiten.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "echt.txt"), filepath.Join(root, "naar-binnen.txt")); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"echt.txt", "naar-binnen.txt", "bestaat-niet.txt"} {
		if _, err := joinReadable(root, path); err != nil {
			t.Errorf("joinReadable(%q) = %v, want nil", path, err)
		}
	}
	if _, err := joinReadable(root, "naar-buiten.txt"); err == nil {
		t.Error("joinReadable(symlink to a file outside) = nil, want an error")
	}
	// joinInRoot volgt het laatste deel niet: een symlink verwijderen mag, wat erachter staat blijft ongemoeid.
	if _, err := joinInRoot(root, "naar-buiten.txt"); err != nil {
		t.Errorf("joinInRoot(symlink) = %v, want nil", err)
	}
}

func TestReadRepoFileRefusesASymlinkToAFileOutside(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	secret := filepath.Join(t.TempDir(), "geheim.txt")
	if err := os.WriteFile(secret, []byte("niet van de repository\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "echt.txt"), []byte("van de repository\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Symlinks in een tijdelijke map, nooit in de repository (Vite loopt er anders over).
	if err := os.Symlink(secret, filepath.Join(root, "naar-buiten.txt")); err != nil {
		t.Fatal(err)
	}

	if data, err := ReadRepoFile(root, "echt.txt"); err != nil || string(data) != "van de repository\n" {
		t.Errorf("ReadRepoFile(real file) = %q, %v", data, err)
	}
	if data, err := ReadRepoFile(root, "naar-buiten.txt"); err == nil {
		t.Errorf("ReadRepoFile(symlink to a file outside) = %q, nil; want an error", data)
	}
}
