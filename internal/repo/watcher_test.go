package repo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"git-client-mx/internal/git"
)

func TestWatcherReportsStagingAndBranches(t *testing.T) {
	dir := newRepo(t)
	changes := make(chan string, 16)
	watcher := NewWatcher(func(root string) { changes <- root }, 50*time.Millisecond)
	defer watcher.StopAll()

	if err := watcher.Watch(dir, filepath.Join(dir, ".git"), filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "add", "a.txt")
	expectChange(t, changes, dir)

	run(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "eerste")
	expectChange(t, changes, dir)

	// Een branch in een submap van refs/heads die er nog niet was.
	run(t, dir, "branch", "feature/x")
	expectChange(t, changes, dir)

	run(t, dir, "commit", "--quiet", "--no-gpg-sign", "--allow-empty", "-m", "tweede")
	expectChange(t, changes, dir)

	// Alleen refs/heads/feature/x verandert nu; dat ziet de watcher alleen als hij die nieuwe
	// submap ook volgt.
	run(t, dir, "update-ref", "refs/heads/feature/x", "HEAD")
	expectChange(t, changes, dir)
}

func TestWatcherStops(t *testing.T) {
	dir := newRepo(t)
	changes := make(chan string, 16)
	watcher := NewWatcher(func(root string) { changes <- root }, 20*time.Millisecond)

	if err := watcher.Watch(dir, filepath.Join(dir, ".git"), filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	watcher.Stop(dir)

	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "add", "a.txt")

	select {
	case root := <-changes:
		t.Fatalf("melding na Stop: %q", root)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestWatcherFollowsTwoRepositories(t *testing.T) {
	first, second := newRepo(t), newRepo(t)
	changes := make(chan string, 16)
	watcher := NewWatcher(func(root string) { changes <- root }, 20*time.Millisecond)
	defer watcher.StopAll()

	for _, dir := range []string{first, second} {
		if err := watcher.Watch(dir, filepath.Join(dir, ".git"), filepath.Join(dir, ".git")); err != nil {
			t.Fatal(err)
		}
	}

	// Beide blijven gevolgd: de tweede Watch liet de eerste niet los.
	for _, dir := range []string{first, second} {
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		run(t, dir, "add", "a.txt")
		expectChange(t, changes, dir)
	}

	// Eén loslaten laat de andere staan.
	watcher.Stop(first)
	run(t, second, "commit", "--quiet", "--no-gpg-sign", "-m", "eerste")
	expectChange(t, changes, second)
}

func expectChange(t *testing.T, changes <-chan string, root string) {
	t.Helper()

	select {
	case got := <-changes:
		if got != root {
			t.Fatalf("melding voor %q, want %q", got, root)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("geen melding binnen 5 seconden")
	}
	// Meldingen die nog achteraan kwamen, horen bij dezelfde actie.
	time.Sleep(150 * time.Millisecond)
	drain(changes)
}

func drain(changes <-chan string) {
	for {
		select {
		case <-changes:
		default:
			return
		}
	}
}

func newRepo(t *testing.T) string {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is niet geïnstalleerd")
	}

	dir := t.TempDir()
	global := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(global, []byte("[user]\n\tname = Test\n\temail = test@example.invalid\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	run(t, dir, "init", "--quiet", "--initial-branch=main")

	return dir
}

func run(t *testing.T, dir string, args ...string) {
	t.Helper()

	if _, err := git.NewRunner().Run(context.Background(), dir, args...); err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
}
