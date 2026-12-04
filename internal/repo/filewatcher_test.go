package repo

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWatchFileReportsOnlyItsOwnFileAlsoWhenReplaced(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(file, "een")

	changed := make(chan struct{}, 8)
	watcher, err := WatchFile(file, 20*time.Millisecond, func() { changed <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()

	expect := func(what string) {
		t.Helper()
		select {
		case <-changed:
		case <-time.After(5 * time.Second):
			t.Fatal("no report after", what)
		}
	}

	write(filepath.Join(dir, "ander.txt"), "x")
	select {
	case <-changed:
		t.Fatal("another file was reported")
	case <-time.After(200 * time.Millisecond):
	}

	write(file, "twee")
	expect("a write")

	temp := filepath.Join(dir, "temp")
	write(temp, "drie")
	if err := os.Rename(temp, file); err != nil {
		t.Fatal(err)
	}
	expect("a rename over the file")
}
