//go:build unix

// scripts/sync-remotes.sh met echte git tegen kale repositories in een tijdelijke map.

package queuetest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// syncRepo is een repository met een branch main, en de kale remotes codeberg en github.
type syncRepo struct {
	t      *testing.T
	dir    string
	script string
}

func newSyncRepo(t *testing.T) *syncRepo {
	t.Helper()

	script, err := filepath.Abs(filepath.Join("..", "..", "scripts", "sync-remotes.sh"))
	if err != nil {
		t.Fatal(err)
	}
	r := &syncRepo{t: t, dir: t.TempDir(), script: script}
	r.git("init", "--quiet", "--initial-branch=main", "work")
	for _, remote := range []string{"codeberg", "github"} {
		r.git("init", "--quiet", "--bare", "--initial-branch=main", remote+".git")
		r.work("remote", "add", remote, filepath.Join(r.dir, remote+".git"))
	}
	r.commit("een")

	return r
}

// env houdt de git van de test los van die van de machine: geen eigen config, en dus ook geen credential helper.
func (r *syncRepo) env() []string {
	return append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
	)
}

func (r *syncRepo) run(dir, program string, args ...string) (string, error) {
	cmd := exec.CommandContext(r.t.Context(), program, args...)
	cmd.Dir, cmd.Env = dir, r.env()
	out, err := cmd.CombinedOutput()

	return strings.TrimSpace(string(out)), err
}

func (r *syncRepo) must(dir string, args ...string) string {
	r.t.Helper()

	out, err := r.run(dir, "git", args...)
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}

	return out
}

func (r *syncRepo) git(args ...string) { r.must(r.dir, args...) }

func (r *syncRepo) work(args ...string) string { return r.must(filepath.Join(r.dir, "work"), args...) }

func (r *syncRepo) remote(name string, args ...string) string {
	return r.must(filepath.Join(r.dir, name+".git"), args...)
}

func (r *syncRepo) commit(message string) string {
	r.work("commit", "--quiet", "--allow-empty", "-m", message)

	return r.work("rev-parse", "HEAD")
}

func (r *syncRepo) sync(remotes ...string) (string, error) {
	return r.run(filepath.Join(r.dir, "work"), "bash", append([]string{r.script}, remotes...)...)
}

// Na een release staat op Codeberg en GitHub een kale tag op dezelfde commit als de tag met een bericht hier. Dat is geen fout,
// en mag de tweede remote niet overslaan.
func TestSyncAcceptsATagThatIsAlreadyThereOnTheSameCommit(t *testing.T) {
	t.Parallel()

	r := newSyncRepo(t)
	released := r.work("rev-parse", "HEAD")
	r.work("tag", "-a", "v1.0.0", "-m", "Versie 1.0.0")
	for _, remote := range []string{"codeberg", "github"} {
		r.work("push", "--quiet", remote, "main")
		r.remote(remote, "tag", "v1.0.0", released)
	}
	head := r.commit("twee")
	r.work("tag", "-a", "v1.1.0", "-m", "Versie 1.1.0")

	output, err := r.sync()
	if err != nil {
		t.Fatalf("sync faalde: %v\n%s", err, output)
	}
	for _, remote := range []string{"codeberg", "github"} {
		if got := r.remote(remote, "rev-parse", "main"); got != head {
			t.Errorf("%s: main = %s, hoort %s", remote, got, head)
		}
		if got := r.remote(remote, "rev-parse", "v1.1.0^{commit}"); got != head {
			t.Errorf("%s: de nieuwe tag = %s, hoort %s", remote, got, head)
		}
		if got := r.remote(remote, "cat-file", "-t", "v1.0.0"); got != "commit" {
			t.Errorf("%s: de tag die er al was is vervangen (%s)", remote, got)
		}
	}
}

// Een tag die daar op een andere commit staat, is wel een fout. Hij blijft staan, en de rest gaat gewoon door.
func TestSyncReportsATagOnAnotherCommitAndGoesOn(t *testing.T) {
	t.Parallel()

	r := newSyncRepo(t)
	first := r.work("rev-parse", "HEAD")
	r.work("push", "--quiet", "codeberg", "main")
	r.remote("codeberg", "tag", "v1.0.0", first)
	head := r.commit("twee")
	r.work("tag", "-a", "v1.0.0", "-m", "Versie 1.0.0")

	output, err := r.sync()
	if err == nil {
		t.Fatalf("sync slaagde met een tag op een andere commit:\n%s", output)
	}
	if !strings.Contains(output, "v1.0.0") || !strings.Contains(output, "codeberg") {
		t.Errorf("de uitvoer noemt de tag en de remote niet:\n%s", output)
	}
	if got := r.remote("codeberg", "rev-parse", "v1.0.0"); got != first {
		t.Errorf("de tag op codeberg is verplaatst naar %s", got)
	}
	if got := r.remote("github", "rev-parse", "main"); got != head {
		t.Errorf("github is overgeslagen: main = %s", got)
	}
}

// Weigert een remote main (hij staat op iets dat niet in main zit), dan wordt er niet geforceerd, en komt de andere wel aan de beurt.
func TestSyncGoesOnWhenOneRemoteRefusesMain(t *testing.T) {
	t.Parallel()

	r := newSyncRepo(t)
	first := r.work("rev-parse", "HEAD")
	r.work("switch", "--quiet", "-c", "elders")
	other := r.commit("alleen daar")
	r.work("push", "--quiet", "codeberg", "elders:main")
	r.work("switch", "--quiet", "main")
	head := r.commit("twee")

	output, err := r.sync()
	if err == nil {
		t.Fatalf("sync slaagde terwijl codeberg main weigert:\n%s", output)
	}
	if got := r.remote("codeberg", "rev-parse", "main"); got != other {
		t.Errorf("codeberg is geforceerd: main = %s (begon na %s)", got, first)
	}
	if got := r.remote("github", "rev-parse", "main"); got != head {
		t.Errorf("github is overgeslagen: main = %s", got)
	}
}
