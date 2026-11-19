package git

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestBinaryReportsMissingGit(t *testing.T) {
	t.Parallel()

	r := &Runner{lookPath: func(string) (string, error) { return "", errors.New("not found") }}

	if _, err := r.Binary(); !errors.Is(err, ErrGitNotFound) {
		t.Fatalf("Binary() error = %v, want ErrGitNotFound", err)
	}
	if _, err := r.Run(context.Background(), "", "version"); !errors.Is(err, ErrGitNotFound) {
		t.Fatalf("Run() error = %v, want ErrGitNotFound", err)
	}
}

func TestBinaryRemembersOnlyAFoundPath(t *testing.T) {
	t.Parallel()

	calls := 0
	r := &Runner{lookPath: func(string) (string, error) {
		calls++
		if calls == 1 {
			return "", errors.New("not found")
		}

		return "/usr/bin/git", nil
	}}

	if _, err := r.Binary(); err == nil {
		t.Fatal("eerste aanroep: verwachtte een fout")
	}
	for range 2 {
		if path, err := r.Binary(); err != nil || path != "/usr/bin/git" {
			t.Fatalf("Binary() = %q, %v", path, err)
		}
	}
	if calls != 2 {
		t.Fatalf("lookPath %d keer aangeroepen, want 2", calls)
	}
}

func TestRunReturnsGitError(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)

	_, err := NewRunner().Read(context.Background(), dir, "rev-parse", "--verify", "--quiet", "bestaat-niet")

	var gitErr *Error
	if !errors.As(err, &gitErr) {
		t.Fatalf("error = %v (%T), want *Error", err, err)
	}
	if gitErr.ExitCode != 1 {
		t.Errorf("ExitCode = %d, want 1", gitErr.ExitCode)
	}
	if !slices.Equal(gitErr.Args, []string{"rev-parse", "--verify", "--quiet", "bestaat-niet"}) {
		t.Errorf("Args = %v: de vaste opties horen er niet in te staan", gitErr.Args)
	}
}

func TestRunHonoursCancellation(t *testing.T) {
	t.Parallel()

	requireGit(t)

	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)

	if _, err := NewRunner().Run(ctx, "", "version"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
}

func TestBaseArgs(t *testing.T) {
	t.Parallel()

	if got := baseArgs(false); !slices.Contains(got, "core.fsmonitor=false") {
		t.Errorf("baseArgs(false) = %v: mist core.fsmonitor=false", got)
	}
	if got := baseArgs(false); slices.Contains(got, "--no-optional-locks") {
		t.Errorf("baseArgs(false) = %v: hoort geen --no-optional-locks te bevatten", got)
	}
	if got := baseArgs(true); !slices.Contains(got, "--no-optional-locks") {
		t.Errorf("baseArgs(true) = %v: mist --no-optional-locks", got)
	}
}

// Exec draait de commando's van de assistent. Git leest "--del --forc" anders als --delete
// --force, terwijl de controle van de assistent alleen de volledige namen kent; daarom weigert git
// hier elke afkorting en blijft de branch staan.
func TestExecRefusesAbbreviatedOptions(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\n")
	git(t, dir, "branch", "feature")

	result, err := NewRunner().Exec(context.Background(), dir, true, "branch", "--sort=refname", "--del", "--forc", "feature")
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode == 0 {
		t.Fatalf("branch --del --forc slaagde: %s", result.Stdout)
	}
	if _, err := NewRunner().Read(context.Background(), dir, "rev-parse", "--verify", "--quiet", "refs/heads/feature"); err != nil {
		t.Fatalf("branch feature is weg: %v", err)
	}

	// Voluit geschreven opties werken gewoon.
	if result, err := NewRunner().Exec(context.Background(), dir, true, "log", "--oneline", "--max-count=1"); err != nil || result.ExitCode != 0 {
		t.Fatalf("log --oneline: %v, exit %d: %s", err, result.ExitCode, result.Stderr)
	}
}
