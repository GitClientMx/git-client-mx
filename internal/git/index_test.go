package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStageAndUnstage(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "a\n")
	commit(t, dir, "weg.txt", "weg\n")
	write(t, dir, "a.txt", "a2\n")
	write(t, dir, "nieuw.txt", "n\n")
	if err := os.Remove(filepath.Join(dir, "weg.txt")); err != nil {
		t.Fatal(err)
	}
	r := NewRunner()
	ctx := context.Background()

	if err := r.Stage(ctx, dir, []string{"a.txt", "nieuw.txt", "weg.txt"}); err != nil {
		t.Fatal(err)
	}
	assertFiles(t, r, dir, []FileStatus{
		{Path: "a.txt", Staged: ChangeModified},
		{Path: "nieuw.txt", Staged: ChangeAdded},
		{Path: "weg.txt", Staged: ChangeDeleted},
	})

	if err := r.Unstage(ctx, dir, []string{"a.txt", "nieuw.txt", "weg.txt"}); err != nil {
		t.Fatal(err)
	}
	// git zet niet-gevolgde bestanden achteraan.
	assertFiles(t, r, dir, []FileStatus{
		{Path: "a.txt", Unstaged: ChangeModified},
		{Path: "weg.txt", Unstaged: ChangeDeleted},
		{Path: "nieuw.txt", Unstaged: ChangeUntracked},
	})
}

// Regressie: "Stage all" met een lijst van even daarvoor, waarin een nieuw bestand stond dat
// inmiddels weer weg is. git weigerde de hele add met "pathspec did not match any files".
func TestStageSkipsFilesThatVanished(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "weg.txt", "weg\n")
	write(t, dir, "nieuw.txt", "n\n")
	if err := os.Remove(filepath.Join(dir, "weg.txt")); err != nil {
		t.Fatal(err)
	}
	r := NewRunner()

	// tijdelijk.txt was er even, maar is nooit gevolgd en staat niet meer in de werkmap.
	if err := r.Stage(context.Background(), dir, []string{"nieuw.txt", ".tijdelijk/tijdelijk.txt", "weg.txt"}); err != nil {
		t.Fatal(err)
	}

	// De rest is gewoon gestaged, ook de verwijdering van het gevolgde weg.txt.
	assertFiles(t, r, dir, []FileStatus{
		{Path: "nieuw.txt", Staged: ChangeAdded},
		{Path: "weg.txt", Staged: ChangeDeleted},
	})

	// Alleen verdwenen paden: niets te doen, en geen fout.
	if err := r.Stage(context.Background(), dir, []string{"ook-weg.txt"}); err != nil {
		t.Fatal(err)
	}
}

func TestStageExecutable(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	// Zoals op Windows: het bestandssysteem zegt niets over de uitvoerbit.
	if _, err := NewRunner().Run(context.Background(), dir, "config", "core.fileMode", "false"); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "gradlew", "#!/bin/sh\n")
	r := NewRunner()

	if err := r.StageExecutable(context.Background(), dir, []string{"gradlew"}); err != nil {
		t.Fatal(err)
	}
	out, err := r.Run(context.Background(), dir, "ls-files", "--stage", "gradlew")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), "100755 ") {
		t.Errorf("ls-files = %q", out)
	}
}

func TestPathsAreLiteral(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	// Als pathspec is "[ab].txt" een patroon dat ook a.txt en b.txt treft.
	write(t, dir, "[ab].txt", "letterlijk\n")
	write(t, dir, "a.txt", "a\n")
	write(t, dir, "b.txt", "b\n")
	r := NewRunner()

	if err := r.Stage(context.Background(), dir, []string{"[ab].txt"}); err != nil {
		t.Fatal(err)
	}

	assertFiles(t, r, dir, []FileStatus{
		{Path: "[ab].txt", Staged: ChangeAdded},
		{Path: "a.txt", Unstaged: ChangeUntracked},
		{Path: "b.txt", Unstaged: ChangeUntracked},
	})
}

func TestUnstageOnUnbornBranch(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	write(t, dir, "a.txt", "a\n")
	r := NewRunner()
	ctx := context.Background()

	if err := r.Stage(ctx, dir, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Unstage(ctx, dir, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}

	assertFiles(t, r, dir, []FileStatus{{Path: "a.txt", Unstaged: ChangeUntracked}})
}

func TestRestoreWorktree(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "a\n")
	write(t, dir, "a.txt", "gewijzigd\n")
	r := NewRunner()

	if err := r.RestoreWorktree(context.Background(), dir, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "a\n" {
		t.Errorf("a.txt = %q, want %q", content, "a\n")
	}
}

func TestCommitAndAmend(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	write(t, dir, "a.txt", "a\n")
	r := NewRunner()
	ctx := context.Background()

	if err := r.Stage(ctx, dir, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit(ctx, dir, "Eerste commit\n\nMet een body.", false); err != nil {
		t.Fatal(err)
	}

	message, err := r.LastCommitMessage(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if message != "Eerste commit\n\nMet een body." {
		t.Errorf("LastCommitMessage() = %q", message)
	}

	if err := r.Commit(ctx, dir, "Aangepast", true); err != nil {
		t.Fatal(err)
	}
	if count := trim(git(t, dir, "rev-list", "--count", "HEAD")); count != "1" {
		t.Errorf("aantal commits = %s, want 1", count)
	}
	if message, _ := r.LastCommitMessage(ctx, dir); message != "Aangepast" {
		t.Errorf("LastCommitMessage() na amend = %q", message)
	}
}

func TestCommitWithNothingStaged(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "a\n")
	write(t, dir, "a.txt", "ongestaged\n")

	err := NewRunner().Commit(context.Background(), dir, "Niets", false)
	if !errors.Is(err, ErrNothingToCommit) {
		t.Fatalf("error = %v, want ErrNothingToCommit", err)
	}
}

func TestLastCommitMessageOnUnbornBranch(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)

	message, err := NewRunner().LastCommitMessage(context.Background(), dir)
	if err != nil || message != "" {
		t.Fatalf("LastCommitMessage() = %q, %v", message, err)
	}
}

func TestGitDirs(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)

	gitDir, commonDir, err := NewRunner().GitDirs(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if !samePath(t, gitDir, filepath.Join(dir, ".git")) || !samePath(t, commonDir, filepath.Join(dir, ".git")) {
		t.Errorf("GitDirs() = %q, %q", gitDir, commonDir)
	}
}

func assertFiles(t *testing.T, r *Runner, dir string, want []FileStatus) {
	t.Helper()

	status, err := r.Status(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Files) != len(want) {
		t.Fatalf("Files =\n%+v\nwant\n%+v", status.Files, want)
	}
	for i := range want {
		if status.Files[i] != want[i] {
			t.Errorf("Files[%d] = %+v, want %+v", i, status.Files[i], want[i])
		}
	}
}
