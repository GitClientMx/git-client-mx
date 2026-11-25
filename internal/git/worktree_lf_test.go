package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Met core.autocrlf=true, zoals Git for Windows standaard, krijgt een gewone werkmap CRLF. Een
// werkmap voor Linux krijgt LF, behalve waar .gitattributes eol=crlf vraagt, en een absoluut pad
// naar de repository, ook met worktree.useRelativePaths.
func TestAddDetachedWorktreeLFChecksOutLikeLinux(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, ".gitattributes", "*.bat text eol=crlf\n")
	commit(t, dir, "script.sh", "echo a\necho b\n")
	head := commit(t, dir, "run.bat", "echo a\necho b\n")
	git(t, dir, "config", "core.autocrlf", "true")
	git(t, dir, "config", "worktree.useRelativePaths", "true")

	r := NewRunner()
	ctx := context.Background()
	windows := filepath.Join(t.TempDir(), "windows")
	if err := r.AddDetachedWorktree(ctx, dir, windows, head); err != nil {
		t.Fatal(err)
	}
	linux := filepath.Join(t.TempDir(), "linux")
	if err := r.AddDetachedWorktreeLF(ctx, dir, linux, head); err != nil {
		t.Fatal(err)
	}

	read := func(path string) string {
		t.Helper()

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		return string(data)
	}

	if got := read(filepath.Join(windows, "script.sh")); got != "echo a\r\necho b\r\n" {
		t.Fatalf("de gewone werkmap volgt core.autocrlf niet, de test zegt dan niets: %q", got)
	}
	if got := read(filepath.Join(linux, "script.sh")); got != "echo a\necho b\n" {
		t.Errorf("script.sh voor Linux = %q, wil LF", got)
	}
	if got := read(filepath.Join(linux, "run.bat")); got != "echo a\r\necho b\r\n" {
		t.Errorf("run.bat voor Linux = %q, wil CRLF uit .gitattributes", got)
	}

	gitdir, ok := strings.CutPrefix(strings.TrimSpace(read(filepath.Join(linux, ".git"))), "gitdir: ")
	if !ok || !filepath.IsAbs(gitdir) {
		t.Errorf(".git van de werkmap voor Linux = %q, wil een absoluut pad", gitdir)
	}

	// En git kent de werkmap gewoon, zodat de wachtrij hem kan opruimen.
	if err := r.ForceRemoveWorktree(ctx, dir, linux); err != nil {
		t.Errorf("ForceRemoveWorktree: %v", err)
	}
}

func TestAddDetachedWorktreeLFRefusesBadInput(t *testing.T) {
	t.Parallel()

	r := NewRunner()
	if err := r.AddDetachedWorktreeLF(context.Background(), t.TempDir(), filepath.Join(t.TempDir(), "x"), "HEAD"); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("een ref in plaats van een hash: %v", err)
	}
	if err := r.AddDetachedWorktreeLF(context.Background(), t.TempDir(), "relatief", strings.Repeat("a", 40)); err == nil {
		t.Error("een relatief pad werd niet geweigerd")
	}
}
