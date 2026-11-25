//go:build windows

package trash

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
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

// Een bestand dat een ander programma open heeft, of een map die een proces als werkmap heeft,
// geeft ErrInUse; andere codes niet.
func TestOperationErrorInUse(t *testing.T) {
	for _, code := range []uintptr{0x20, 0x21} {
		if err := operationError(code); !errors.Is(err, ErrInUse) {
			t.Errorf("operationError(0x%x) = %v, wil ErrInUse", code, err)
		}
	}
	for _, code := range []uintptr{0x2, 0x5, 0x78} {
		if err := operationError(code); errors.Is(err, ErrInUse) {
			t.Errorf("operationError(0x%x) = %v, wil geen ErrInUse", code, err)
		}
	}
}

// Een map die een ander proces als werkmap heeft, kan niet naar de prullenbak; zo liep het
// weghalen van een worktree vast waar nog een Claude-sessie in stond. De map gaat hier niet weg,
// dus deze test kan zonder GIT_CLIENT_MX_TRASH_TEST draaien.
func TestMoveDirectoryInUse(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "in-gebruik")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Een open map zonder FILE_SHARE_DELETE, zoals de werkmap van een proces.
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(name, windows.FILE_LIST_DIRECTORY, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(handle) //nolint:errcheck,gosec // Opruimen in een test.

	if err := Move([]string{dir}); !errors.Is(err, ErrInUse) {
		t.Fatalf("Move = %v, wil ErrInUse", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("de map is weg: %v", err)
	}
}

func TestMoveNothing(t *testing.T) {
	if err := Move(nil); err != nil {
		t.Fatal(err)
	}
}
