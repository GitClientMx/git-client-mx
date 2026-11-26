//go:build linux

package services

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// startPersistentScript start wslPersistentScript in dir met caches ("1" of "0") als $4, en cache als
// XDG_CACHE_HOME.
func startPersistentScript(t *testing.T, dir, command, cache, caches string) *scriptRun {
	t.Helper()

	return startScriptArgs(t, wslPersistentScript, []string{dir, `C:\t\persist-abc-wsl`, command, caches}, "HOME="+t.TempDir(), "XDG_CACHE_HOME="+cache)
}

// requireRsync slaat een test over zonder rsync: dan maakt wslSync de kopie elke ronde opnieuw, en
// blijven de caches niet staan.
func requireRsync(t *testing.T) {
	t.Helper()

	if _, err := exec.LookPath("rsync"); err != nil {
		t.Skip("rsync is niet geïnstalleerd")
	}
}

// persistentCopy is de blijvende kopie van de map dir (de naam van de map is de sleutel).
func persistentCopy(cache, dir string) string {
	return filepath.Join(trialCopies(cache), filepath.Base(dir))
}

// De tweede ronde werkt dezelfde kopie bij: een gewijzigd bestand komt terug, wat een test erbij
// schreef of wat op Windows weg is, verdwijnt, en alleen de caches (trialKeep) blijven.
func TestWSLPersistentScriptReusesTheCopyWithoutLeftovers(t *testing.T) {
	t.Parallel()
	requireRsync(t)

	root, cache := t.TempDir(), t.TempDir()
	dir := filepath.Join(root, "persist-abc-wsl")
	writeFiles(t, dir, map[string]string{"a.txt": "een\n", "weg.txt": "gaat weg\n", "oud/b.txt": "b\n", "sub/c.txt": "c\n"})

	// Ronde 1: het commando laat van alles achter, ook in de kopie van een tracked bestand.
	command := `printf '%s\n' "$PWD"; echo kapot > a.txt; echo rest > nieuw.txt; mkdir -p dist node_modules/x && echo b > dist/bundle.js && echo c > node_modules/x/i.js`
	code, out := startPersistentScript(t, dir, command, cache, "0").wait(t, 20*time.Second)
	pwd, _, _ := strings.Cut(out, "\n")
	if code != 0 || pwd != persistentCopy(cache, dir) {
		t.Fatalf("ronde 1: exitcode %d, pwd %q:\n%s", code, pwd, out)
	}
	if _, err := os.Stat(pwd); err != nil {
		t.Fatalf("de kopie hoort na afloop te blijven: %v", err)
	}

	// Op Windows: weg.txt en oud/ zijn weg, a.txt is opnieuw geschreven (nieuwe inhoud en tijd).
	if err := os.Remove(filepath.Join(dir, "weg.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "oud")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("twee\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Ronde 2, caches mogen blijven: dezelfde kopie.
	command = `printf '%s\n' "$PWD"; cat a.txt; cat sub/c.txt; ls -A | tr '\n' ' '; echo; ls oud 2>&1; cat node_modules/x/i.js`
	code, out = startPersistentScript(t, dir, command, cache, "1").wait(t, 20*time.Second)
	if code != 0 || !strings.HasPrefix(out, pwd+"\ntwee\nc\n") {
		t.Fatalf("ronde 2: exitcode %d:\n%s", code, out)
	}
	for _, left := range []string{"weg.txt", "nieuw.txt", "dist", "kapot"} {
		if strings.Contains(out, left) {
			t.Errorf("%s overleefde de ronde:\n%s", left, out)
		}
	}
	if !strings.Contains(out, "node_modules") || !strings.HasSuffix(out, "c\n") {
		t.Errorf("de cache node_modules is weg:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(pwd, "oud")); err == nil {
		t.Error("de map oud/ bestaat nog in de kopie")
	}

	// Ronde 3, caches "0" (een lockfile veranderde): node_modules weg.
	code, out = startPersistentScript(t, dir, `ls -A | tr '\n' ' '`, cache, "0").wait(t, 20*time.Second)
	if code != 0 || strings.Contains(out, "node_modules") {
		t.Errorf("ronde 3: node_modules hoort weg, exitcode %d:\n%s", code, out)
	}
}

// Een blijvende kopie gaat niet weg als oude kopie, zolang hij gebruikt wordt; een wegwerpkopie die
// even oud is wel.
func TestWSLPersistentScriptKeepsItsCopyWhenCleaningOldOnes(t *testing.T) {
	t.Parallel()
	requireRsync(t)

	root, cache := t.TempDir(), t.TempDir()
	dir := filepath.Join(root, "persist-abc-wsl")
	writeFiles(t, dir, map[string]string{"a.txt": "a\n"})
	if code, out := startPersistentScript(t, dir, "true", cache, "0").wait(t, 20*time.Second); code != 0 {
		t.Fatalf("exitcode %d:\n%s", code, out)
	}

	old := time.Now().Add(-staleTrialAge - 5*time.Minute)
	copyDir := persistentCopy(cache, dir)
	disposable := filepath.Join(trialCopies(cache), "wegwerp")
	writeFiles(t, disposable, map[string]string{"x": "x\n"})
	for _, path := range []string{copyDir, disposable} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}

	if code, out := startPersistentScript(t, dir, "cat a.txt", cache, "1").wait(t, 20*time.Second); code != 0 || !strings.Contains(out, "a\n") {
		t.Fatalf("exitcode %d:\n%s", code, out)
	}
	if _, err := os.Stat(disposable); err == nil {
		t.Error("de oude wegwerpkopie staat er nog")
	}
	if _, err := os.Stat(filepath.Join(copyDir, "a.txt")); err != nil {
		t.Errorf("de blijvende kopie is opgeruimd: %v", err)
	}
}
