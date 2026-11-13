package services

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"git-client-mx/internal/git"
)

func TestToError(t *testing.T) {
	tests := []struct {
		in   error
		code string
	}{
		{git.ErrGitNotFound, CodeGitNotFound},
		{git.ErrNotRepository, CodeNotRepository},
		{fmt.Errorf("stat: %w", fs.ErrNotExist), CodeNotFound},
		{context.Canceled, CodeCancelled},
		{context.DeadlineExceeded, CodeCancelled},
		{&git.Error{ExitCode: 128, Stderr: "fatal: kapot"}, CodeGitFailed},
		{invalidArgument("x"), CodeInvalidArgument},
		{errors.New("iets anders"), CodeInternal},
	}

	for _, tt := range tests {
		var got *Error
		if !errors.As(toError(tt.in), &got) {
			t.Fatalf("toError(%v) is geen *Error", tt.in)
		}
		if got.Code != tt.code {
			t.Errorf("toError(%v).Code = %q, want %q", tt.in, got.Code, tt.code)
		}
	}

	if toError(nil) != nil {
		t.Error("toError(nil) hoort nil te zijn")
	}
}

func TestOpenRejectsRelativePath(t *testing.T) {
	svc := NewRepositoryService(git.NewRunner())

	for _, path := range []string{"", ".", filepath.Join("a", "b")} {
		_, err := svc.Open(context.Background(), path)
		assertCode(t, err, CodeInvalidArgument)
	}
}

func TestOpenOutsideRepository(t *testing.T) {
	dir := isolatedDir(t)

	_, err := NewRepositoryService(git.NewRunner()).Open(context.Background(), dir)
	assertCode(t, err, CodeNotRepository)
}

func TestOpenFromSubdirectory(t *testing.T) {
	dir := isolatedDir(t)
	run(t, dir, "init", "--quiet", "--initial-branch=main")
	sub := filepath.Join(dir, "src")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}

	repo, err := NewRepositoryService(git.NewRunner()).Open(context.Background(), sub)
	if err != nil {
		t.Fatal(err)
	}

	if repo.Name != filepath.Base(dir) {
		t.Errorf("Name = %q, want %q", repo.Name, filepath.Base(dir))
	}
	if want := (Head{Branch: "main", Unborn: true}); repo.Head != want {
		t.Errorf("Head = %+v, want %+v", repo.Head, want)
	}
}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()

	var serviceErr *Error
	if !errors.As(err, &serviceErr) {
		t.Fatalf("error = %v (%T), want *Error met code %q", err, err, code)
	}
	if serviceErr.Code != code {
		t.Fatalf("Code = %q, want %q", serviceErr.Code, code)
	}
}

// isolatedDir geeft een lege map waarin git niets van de ontwikkelaar of daarboven ziet.
func isolatedDir(t *testing.T) string {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is niet geïnstalleerd")
	}

	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))

	return dir
}

func run(t *testing.T, dir string, args ...string) {
	t.Helper()

	if _, err := git.NewRunner().Run(context.Background(), dir, args...); err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
}
