package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestIgnorePatternPerScope(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		file  string
		scope IgnoreScope
		want  string
	}{
		{"build/out/app.log", IgnoreFile, "/build/out/app.log"},
		{"build/out/app.log", IgnoreExtension, "*.log"},
		{"build/out/app.log", IgnoreName, "app.log"},
		{"build/out/app.log", IgnoreFolder, "/build/out/"},
		{"[draft] notes!.txt", IgnoreFile, `/\[draft\] notes!.txt`},
		{"#todo.txt", IgnoreName, `\#todo.txt`},
		{"!keep.txt", IgnoreName, `\!keep.txt`},
		{"a b.txt ", IgnoreName, `a b.txt\ `},
	} {
		got, err := ignorePattern(tt.file, tt.scope)
		if err != nil || got != tt.want {
			t.Errorf("ignorePattern(%q, %s) = %q, %v; want %q", tt.file, tt.scope, got, err, tt.want)
		}
	}

	for _, tt := range []struct {
		file  string
		scope IgnoreScope
	}{
		{"Makefile", IgnoreExtension},
		{"top.txt", IgnoreFolder},
		{"a.txt", "bogus"},
		{"../etc/passwd", IgnoreFile},
		{"line\nbreak.txt", IgnoreFile},
		{"", IgnoreFile},
	} {
		if _, err := ignorePattern(tt.file, tt.scope); err == nil {
			t.Errorf("ignorePattern(%q, %s) must be refused", tt.file, tt.scope)
		}
	}
}

func TestIgnoreAddsOneLineAndCanBeUndone(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.write("debug.log", "ruis\n")
	e.write(".gitignore", "node_modules/")
	ctx := context.Background()

	result, err := e.changes.Ignore(ctx, e.root, "logs/debug.log", IgnoreExtension)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Added || result.Pattern != "*.log" || len(result.Tracked) != 0 {
		t.Errorf("result = %+v", result)
	}
	e.assertContent(".gitignore", "node_modules/\n*.log\n")

	// Nog een keer: de regel staat er al, er verandert niets.
	again, err := e.changes.Ignore(ctx, e.root, "other/trace.log", IgnoreExtension)
	if err != nil || again.Added {
		t.Errorf("again = %+v, %v", again, err)
	}
	e.assertContent(".gitignore", "node_modules/\n*.log\n")

	// Het bestand staat niet meer in Changes.
	status, err := e.changes.Status(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range status.Files {
		if file.Path == "debug.log" {
			t.Errorf("debug.log is still listed: %+v", file)
		}
	}

	// Ongedaan maken zet .gitignore terug zoals hij was.
	items, err := e.undo.List(ctx, e.root)
	if err != nil || len(items) == 0 || items[0].Kind != UndoRestoreSnapshot || !strings.Contains(items[0].Title, "*.log") {
		t.Fatalf("undo list = %+v, %v", items, err)
	}
	if err := e.undo.Undo(ctx, e.root, items[0].ID); err != nil {
		t.Fatal(err)
	}
	e.assertContent(".gitignore", "node_modules/")
}

func TestIgnoreCreatesGitignoreAndKeepsCRLF(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	ctx := context.Background()

	if _, err := e.changes.Ignore(ctx, e.root, "x.tmp", IgnoreExtension); err != nil {
		t.Fatal(err)
	}
	e.assertContent(".gitignore", "*.tmp\n")

	e.write(".gitignore", "a\r\nb\r\n")
	if _, err := e.changes.Ignore(ctx, e.root, "cache/x", IgnoreFolder); err != nil {
		t.Fatal(err)
	}
	e.assertContent(".gitignore", "a\r\nb\r\n/cache/\r\n")
}

func TestIgnoreRefusesGitignoreThatIsASymlink(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")

	outside := filepath.Join(t.TempDir(), "profile")
	if err := os.WriteFile(outside, []byte("export A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(e.root, ".gitignore")); err != nil {
		t.Skipf("symlinks are not available here: %v", err)
	}

	if _, err := e.changes.Ignore(context.Background(), e.root, "$(touch x).tmp", IgnoreName); err == nil {
		t.Fatal("Ignore must refuse a .gitignore that is a symlink")
	}

	got, err := os.ReadFile(outside)
	if err != nil || string(got) != "export A=1\n" {
		t.Errorf("the file behind the link changed: %q, %v", got, err)
	}
	if info, err := os.Lstat(filepath.Join(e.root, ".gitignore")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf(".gitignore must stay as it was: %v, %v", info, err)
	}
}

func TestWriteIgnoreFileReplacesALinkInsteadOfFollowingIt(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "profile")
	if err := os.WriteFile(outside, []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(dir, ".gitignore")
	if err := os.Symlink(outside, full); err != nil {
		t.Skipf("symlinks are not available here: %v", err)
	}

	if err := writeIgnoreFile(full, []byte("*.log\n")); err != nil {
		t.Fatal(err)
	}

	if got, _ := os.ReadFile(outside); string(got) != "keep\n" {
		t.Errorf("the target of the link changed: %q", got)
	}
	if got, _ := os.ReadFile(full); string(got) != "*.log\n" {
		t.Errorf(".gitignore = %q", got)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("a temp file was left behind: %v", entries)
	}
}

func TestIgnoreReportsFilesThatStayTrackedAndStopTrackingRemovesThem(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("keep.txt", "blijft\n")
	e.commit("secret.env", "TOKEN=1\n")
	if err := os.MkdirAll(filepath.Join(e.dir, "cfg"), 0o755); err != nil {
		t.Fatal(err)
	}
	e.commit("cfg/local.env", "A=1\n")
	ctx := context.Background()

	result, err := e.changes.Ignore(ctx, e.root, "secret.env", IgnoreExtension)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"cfg/local.env", "secret.env"}; !slices.Equal(result.Tracked, want) {
		t.Fatalf("tracked = %v, want %v", result.Tracked, want)
	}

	if err := e.changes.StopTracking(ctx, e.root, result.Tracked); err != nil {
		t.Fatal(err)
	}

	// De bestanden staan nog in de werkmap, maar zitten niet meer in de index.
	e.assertContent("secret.env", "TOKEN=1\n")
	status, err := e.changes.Status(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	removed := 0
	for _, file := range status.Files {
		if file.Staged == "deleted" {
			removed++
		}
	}
	if removed != 2 {
		t.Errorf("%d files staged as deleted, want 2: %+v", removed, status.Files)
	}
	assertCode(t, e.changes.StopTracking(ctx, e.root, []string{"../buiten"}), CodeInvalidArgument)
}

func TestWhyIgnoredNamesTheRuleAndTheFile(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.commit("tracked.log", "al gevolgd\n")
	e.write(".gitignore", "# logs\n*.log\n/dist/\n")
	ctx := context.Background()

	reason, err := e.changes.WhyIgnored(ctx, e.root, "build/app.log")
	if err != nil {
		t.Fatal(err)
	}
	if !reason.Ignored || reason.Source != ".gitignore" || reason.Line != 2 || reason.Pattern != "*.log" || reason.Tracked {
		t.Errorf("reason = %+v", reason)
	}

	// Een gevolgd bestand: de regel past, maar git negeert het niet.
	tracked, err := e.changes.WhyIgnored(ctx, e.root, "tracked.log")
	if err != nil || !tracked.Ignored || !tracked.Tracked {
		t.Errorf("tracked = %+v, %v", tracked, err)
	}

	plain, err := e.changes.WhyIgnored(ctx, e.root, "src/main.go")
	if err != nil || plain.Ignored || plain.Source != "" || plain.Line != 0 {
		t.Errorf("plain = %+v, %v", plain, err)
	}
	assertCode(t, func() error { _, err := e.changes.WhyIgnored(ctx, e.root, "../x"); return err }(), CodeInvalidArgument)
}

// hook schrijft een hook in .git/hooks die met exitcode code eindigt na een regel uitvoer.
func hook(t *testing.T, e *env, name, output string, code int) {
	t.Helper()

	dir := filepath.Join(e.dir, ".git", "hooks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho '" + output + "' >&2\nexit " + string(rune('0'+code)) + "\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil { //nolint:gosec // Een hook moet uitvoerbaar zijn.
		t.Fatal(err)
	}
}

func TestACommitStoppedByAHookSaysSoAndCanSkipTheHooks(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	hook(t, e, "pre-commit", "lint: unused import in b.txt", 1)
	e.write("b.txt", "twee\n")
	e.git("add", "b.txt")
	ctx := context.Background()

	_, err := e.commits.Commit(ctx, e.root, "Voeg b toe", false)
	assertCode(t, err, CodeCommitHookFailed)
	var failed *Error
	if !errors.As(err, &failed) || !strings.Contains(failed.Detail, "lint: unused import in b.txt") || failed.Remote != "pre-commit" {
		t.Errorf("error = %+v, want the hook output and the hook name", failed)
	}

	head, err := e.commits.CommitSkippingHooks(ctx, e.root, "Voeg b toe", false)
	if err != nil || head.Commit == "" {
		t.Fatalf("CommitSkippingHooks = %+v, %v", head, err)
	}
	if got := e.messages(); got[len(got)-1] != "Voeg b toe" {
		t.Errorf("messages = %v", got)
	}
}

func TestAFailedCommitWithoutHooksStaysAnOrdinaryGitError(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	ctx := context.Background()

	// Niets gestaged: dat is geen hook.
	_, err := e.commits.Commit(ctx, e.root, "Leeg", false)
	assertCode(t, err, CodeNothingToCommit)

	hooks, err := e.workspace.git.ActiveCommitHooks(ctx, e.root)
	if err != nil || len(hooks) != 0 {
		t.Errorf("hooks = %v, %v, want none: a fresh repository only has samples", hooks, err)
	}
}
