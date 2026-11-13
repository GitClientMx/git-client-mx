//go:build windows

package trash

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// Deze test zet echt een bestand in de prullenbak van de ontwikkelaar, dus hij draait alleen
// met GIT_CLIENT_MX_TRASH_TEST=1. Het bestand heeft een herkenbare naam, zodat het daar te
// vinden en weg te gooien is.
func TestMoveToRecycleBin(t *testing.T) {
	if os.Getenv("GIT_CLIENT_MX_TRASH_TEST") != "1" {
		t.Skip("zet GIT_CLIENT_MX_TRASH_TEST=1 om de echte prullenbak te testen")
	}

	path := filepath.Join(t.TempDir(), "git-client-mx-trash-test.txt")
	if err := os.WriteFile(path, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Move([]string{path}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("bestand bestaat nog: %v", err)
	}
}

func TestMoveRejectsRelativePath(t *testing.T) {
	if err := Move([]string{"relatief.txt"}); err == nil {
		t.Fatal("verwachtte een fout")
	}
}

func TestMoveNothing(t *testing.T) {
	if err := Move(nil); err != nil {
		t.Fatal(err)
	}
}
