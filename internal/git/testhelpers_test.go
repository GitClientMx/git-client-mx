package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// requireGit slaat de test over als er geen git geïnstalleerd is.
func requireGit(t *testing.T) {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is niet geïnstalleerd")
	}
}

// isolate zorgt dat de configuratie van de ontwikkelaar (commit-signing, hooks, aliassen) de
// tests niet beïnvloedt, en dat git niet boven de tijdelijke map naar een repository zoekt.
func isolate(t *testing.T, dir string) {
	t.Helper()

	global := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(global, []byte("[user]\n\tname = Test\n\temail = test@example.invalid\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
}

// newRepo maakt een lege repository met branch main in een tijdelijke map.
func newRepo(t *testing.T) string {
	t.Helper()
	requireGit(t)

	dir := t.TempDir()
	isolate(t, dir)
	git(t, dir, "init", "--quiet", "--initial-branch=main")

	return dir
}

// commit maakt een commit met één gewijzigd bestand en geeft de hash.
func commit(t *testing.T, dir, file, content string) string {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "--", file)
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "commit "+file)

	return trim(git(t, dir, "rev-parse", "HEAD"))
}

// git voert een git-commando uit voor de opbouw van een test en faalt de test als dat misgaat.
func git(t *testing.T, dir string, args ...string) []byte {
	t.Helper()

	out, err := NewRunner().Run(context.Background(), dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}

	return out
}

func trim(b []byte) string {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}

	return string(b)
}
