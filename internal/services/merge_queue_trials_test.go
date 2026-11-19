package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/git"
)

// Een proef-worktree die een eerder proces liet staan, gaat bij het opstarten weg; een die nog
// loopt (jonger dan staleTrialAge) blijft, ook als een ander proces hem maakte.
func TestRemoveStaleTrialsKeepsWhatCouldStillRun(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	runner := git.NewRunner()
	head := strings.TrimSpace(q.out("rev-parse", "HEAD"))
	old := time.Now().Add(-staleTrialAge - time.Minute)

	trial := func(name string) string {
		t.Helper()

		dir := filepath.Join(q.service.trials, name)
		if err := os.MkdirAll(q.service.trials, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := runner.AddDetachedWorktree(ctx, q.root, dir, head); err != nil {
			t.Fatal(err)
		}

		return dir
	}
	stale := trial("oud")
	running := trial("loopt")
	// Een map zonder .git, zoals wanneer het uitchecken halverwege stopte.
	broken := filepath.Join(q.service.trials, "half")
	if err := os.MkdirAll(filepath.Join(broken, "src"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Een los bestand hoort niet bij de wachtrij en blijft staan.
	stray := filepath.Join(q.service.trials, "notitie.txt")
	if err := os.WriteFile(stray, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{stale, broken, stray} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}

	if removed := removeStaleTrials(runner, q.service.trials); removed != 2 {
		t.Errorf("RemoveStaleTrials = %d, wil 2", removed)
	}
	for path, want := range map[string]bool{stale: false, broken: false, running: true, stray: true} {
		if _, err := os.Stat(path); (err == nil) != want {
			t.Errorf("%s bestaat: %v, wil %v", filepath.Base(path), err == nil, want)
		}
	}

	// Git kent de weggehaalde proef niet meer, de lopende wel.
	list := q.out("worktree", "list", "--porcelain")
	if strings.Contains(list, filepath.ToSlash(stale)) || !strings.Contains(list, filepath.ToSlash(running)) {
		t.Errorf("git worktree list:\n%s", list)
	}

	// Zonder map met proeven is er niets te doen.
	if removed := removeStaleTrials(runner, filepath.Join(t.TempDir(), "bestaat-niet")); removed != 0 {
		t.Errorf("zonder map: RemoveStaleTrials = %d", removed)
	}
}

func TestTrialRepository(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	trial := filepath.Join(dir, "trials", "abc")
	if err := os.MkdirAll(trial, 0o700); err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(trial, filepath.Join(repo, ".git", "worktrees", "abc"))
	if err != nil {
		t.Fatal(err)
	}

	tests := map[string]struct {
		gitFile string
		want    string
	}{
		"absoluut":           {"gitdir: " + filepath.ToSlash(filepath.Join(repo, ".git", "worktrees", "abc")) + "\n", repo},
		"relatief":           {"gitdir: " + filepath.ToSlash(relative) + "\n", repo},
		"geen .git-map":      {"gitdir: " + filepath.ToSlash(filepath.Join(repo, "git", "worktrees", "abc")), ""},
		"geen worktrees-map": {"gitdir: " + filepath.ToSlash(filepath.Join(repo, ".git", "modules", "abc")), ""},
		"geen gitdir":        {"iets anders", ""},
		"leeg":               {"gitdir: ", ""},
	}
	for name, tt := range tests {
		if err := os.WriteFile(filepath.Join(trial, ".git"), []byte(tt.gitFile), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := trialRepository(trial); got != tt.want {
			t.Errorf("%s: trialRepository = %q, wil %q", name, got, tt.want)
		}
	}

	if got := trialRepository(filepath.Join(dir, "bestaat-niet")); got != "" {
		t.Errorf("zonder .git: trialRepository = %q", got)
	}
}
