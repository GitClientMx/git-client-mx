package git

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// testGitConfig is de globale git-config van de tests: een identiteit om mee te committen. Zonder
// maintenance.auto start git na elke commit, merge en rebase nog een proces (maintenance run
// --auto) dat in een repository van een paar commits niets doet; op Windows kost dat merkbaar tijd.
const testGitConfig = "[user]\n\tname = Test\n\temail = test@example.invalid\n[maintenance]\n\tauto = false\n"

// TestMain geeft alle tests één git-omgeving, voor het hele proces: testGitConfig als globale
// config, zodat de configuratie van de ontwikkelaar (commit-signing, hooks, aliassen, een echte
// credential helper) de tests niet raakt; geen systeemconfig; en geen repository zoeken boven de
// tijdelijke map. Per test kan dat niet: t.Setenv sluit t.Parallel uit, en na elkaar duren deze
// tests op Windows minuten, omdat elk git-proces daar veel duurder is dan op Linux. Een test die
// de globale config verandert, krijgt een eigen kopie (ownGlobalConfig) en loopt niet parallel.
func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

// runTests zet de git-omgeving van TestMain klaar en draait de tests. Daarna moet de gedeelde
// globale config nog hetzelfde zijn: schreef een test erin, dan hangen andere tests af van wat er
// tegelijk liep.
func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "git-gitconfig")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}
	defer os.RemoveAll(dir)

	global := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(global, []byte(testGitConfig), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}
	// GIT_CEILING_DIRECTORIES: elke test werkt in zijn eigen map onder os.TempDir (t.TempDir), en
	// een repository daarboven hoort er niet bij.
	for name, value := range map[string]string{
		"GIT_CONFIG_GLOBAL":       global,
		"GIT_CONFIG_NOSYSTEM":     "1",
		"GIT_CEILING_DIRECTORIES": os.TempDir(),
	} {
		if err := os.Setenv(name, value); err != nil {
			fmt.Fprintln(os.Stderr, err)

			return 1
		}
	}

	code := m.Run()

	if got, err := os.ReadFile(global); err != nil || string(got) != testGitConfig {
		fmt.Fprintf(os.Stderr, "een test veranderde de gedeelde globale git-config; gebruik ownGlobalConfig (%v):\n%s\n", err, got)
		code = 1
	}

	return code
}

// requireGit slaat de test over als er geen git geïnstalleerd is.
func requireGit(t *testing.T) {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is niet geïnstalleerd")
	}
}

// ownGlobalConfig geeft de test een eigen globale git-config om in te schrijven, met eerst
// testGitConfig erin. Dat gaat met t.Setenv, dus zo'n test loopt niet parallel (zie TestMain).
func ownGlobalConfig(t *testing.T) {
	t.Helper()

	global := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(global, []byte(testGitConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
}

// newRepo maakt een lege repository met branch main in een tijdelijke map. De git-omgeving
// (identiteit, geen systeemconfig) zette TestMain al klaar.
func newRepo(t *testing.T) string {
	t.Helper()
	requireGit(t)

	dir := t.TempDir()
	git(t, dir, "init", "--quiet", "--initial-branch=main")

	return dir
}

// commit maakt een commit met één gewijzigd bestand en geeft de hash.
func commit(t *testing.T, dir, file, content string) string {
	t.Helper()

	write(t, dir, file, content)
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

// closedAddress geeft een adres op 127.0.0.1 waar niets luistert. Een vaste poort als 1 weigert niet overal meteen
// (in WSL wordt hij stil weggegooid en duurt het tot de time-out); een poort die we net zelf hebben gesloten
// weigert direct, op elk systeem.
func closedAddress(t *testing.T) string {
	t.Helper()

	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	return address
}
