//go:build linux

package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Het script dat in WSL draait (wslScript), met sh op Linux: zonder WSL en wsl.exe, maar met
// dezelfde sh als daar. wsl.exe geeft zijn stdin door; hier is dat een pijp die de test open houdt.

// scriptRun is een lopend wslScript.
type scriptRun struct {
	cmd   *exec.Cmd
	stdin *os.File
	out   *bytes.Buffer
	done  chan struct{}
}

// startScript start wslScript in dir (met windows als Windows-pad), met home als HOME.
func startScript(t *testing.T, dir, windows, command, home string) *scriptRun {
	t.Helper()

	return startScriptWith(t, wslScript, dir, windows, command, "HOME="+home)
}

// startTrialScript start wslTrialScript in dir, met cache als XDG_CACHE_HOME: daaronder komen de
// kopieën. HOME is een eigen lege map.
func startTrialScript(t *testing.T, dir, command, cache string) *scriptRun {
	t.Helper()

	return startScriptWith(t, wslTrialScript, dir, `C:\t\1`, command, "HOME="+t.TempDir(), "XDG_CACHE_HOME="+cache)
}

// startScriptWith start script met de argumenten van wslArgsFor, en met env en PATH als omgeving.
func startScriptWith(t *testing.T, script, dir, windows, command string, env ...string) *scriptRun {
	t.Helper()

	return startScriptArgs(t, script, []string{dir, windows, command}, env...)
}

// startScriptArgs is startScriptWith met alle argumenten van het script ($1 en verder).
func startScriptArgs(t *testing.T, script string, args []string, env ...string) *scriptRun {
	t.Helper()

	if _, err := exec.LookPath("setsid"); err != nil {
		t.Skip("setsid is niet geïnstalleerd")
	}
	stdin, keep, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(context.Background(), "sh", append([]string{"-c", script, "git-client-mx"}, args...)...)
	cmd.Env = append(slices.Clone(env), "PATH="+os.Getenv("PATH"))
	out := &bytes.Buffer{}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, out, out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = stdin.Close() //nolint:errcheck // Het script heeft zijn eigen kopie.

	run := &scriptRun{cmd: cmd, stdin: keep, out: out, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait() //nolint:errcheck // De exitcode staat in ProcessState.
		close(run.done)
	}()
	t.Cleanup(func() {
		_ = keep.Close() //nolint:errcheck // Misschien al dicht.
		<-run.done
	})

	return run
}

// wait wacht hoogstens limit op het einde van het script, en geeft de exitcode en de uitvoer.
func (r *scriptRun) wait(t *testing.T, limit time.Duration) (int, string) {
	t.Helper()

	select {
	case <-r.done:
		return r.cmd.ProcessState.ExitCode(), r.out.String()
	case <-time.After(limit):
		_ = r.cmd.Process.Kill() //nolint:errcheck // Het script hangt; de test faalt toch.
		<-r.done
		t.Fatalf("het script stopte niet binnen %s:\n%s", limit, r.out.String())

		return -1, ""
	}
}

// waitForPID wacht tot het commando zijn pid in file schreef.
func waitForPID(t *testing.T, file string) int {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(file); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
				return pid
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("geen pid in %s", file)

	return 0
}

// waitGone wacht tot proces pid weg is; een zombie telt als weg (wie hem opruimt, is aan init).
func waitGone(t *testing.T, pid int) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if err != nil {
			return
		}
		// pid (naam) toestand ...: de toestand staat na het laatste haakje.
		if fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:])); len(fields) > 0 && fields[0] == "Z" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("proces %d draait nog", pid)
}

func TestWSLScriptRunsTheCommand(t *testing.T) {
	t.Parallel()

	dir, home := t.TempDir(), t.TempDir()
	// Het profiel loopt (login-shell), maar zet de git-config niet terug, en het commando draait
	// toch in dir.
	profile := "export PATH=\"$HOME/van-het-profiel:$PATH\"\nexport GIT_CONFIG_GLOBAL=\"$HOME/.gitconfig\"\ncd /\n"
	if err := os.WriteFile(filepath.Join(home, ".profile"), []byte(profile), 0o600); err != nil {
		t.Fatal(err)
	}

	command := `printf '%s|%s|%s|%s\n' "$GIT_CONFIG_GLOBAL" "$GIT_CONFIG_NOSYSTEM" "$CI" "$PWD"; ` +
		`case "$PATH" in "$HOME/van-het-profiel:"*) echo profiel;; esac; echo "a  b" 'c'; cat; exit 3`
	code, out := startScript(t, dir, `C:\t\1`, command, home).wait(t, 10*time.Second)
	if code != 3 {
		t.Errorf("exitcode = %d:\n%s", code, out)
	}
	// cat leest /dev/null en niet de stdin van wsl.exe: anders wachtte hij op de waakhond.
	for _, want := range []string{"/dev/null|1|true|" + dir + "\n", "profiel\n", "a  b c\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("uitvoer mist %q:\n%s", want, out)
		}
	}
}

// Een worktree heeft een .git-bestand met een Windows-pad dat git in WSL niet kent; git in een
// submap mag er niet door stranden.
func TestWSLScriptKeepsGitOutOfTheTrialCheckout(t *testing.T) {
	t.Parallel()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is niet geïnstalleerd")
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: C:/weg/.git/worktrees/x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "pkg"), 0o750); err != nil {
		t.Fatal(err)
	}

	command := `cd pkg && printf '%s|' "$GIT_CEILING_DIRECTORIES" && git rev-parse --show-toplevel 2>&1; true`
	code, out := startScript(t, dir, "C:\t\x01", command, t.TempDir()).wait(t, 10*time.Second)
	if code != 0 || !strings.HasPrefix(out, dir+"|") || !strings.Contains(out, "not a git repository") || strings.Contains(out, "C:/weg") {
		t.Errorf("exitcode %d:\n%s", code, out)
	}
}

func TestWSLScriptSaysWhenItCannotReachTheFolder(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	// Ook wslpath (er in WSL, en niet op een gewone Linux) vindt deze map niet. De backslashes
	// blijven staan: \t en \a zijn voor echo van dash een tab en een belletje.
	code, out := startScript(t, filepath.Join(dir, "weg"), `Z:\geen\trials\a1b2`, "echo draaide", t.TempDir()).wait(t, 10*time.Second)
	if code != 126 || !strings.Contains(out, `git-client-mx: WSL cannot reach the trial checkout Z:\geen\trials\a1b2`) || strings.Contains(out, "draaide") {
		t.Errorf("exitcode %d:\n%s", code, out)
	}
}

// Sluit stdin, zoals afbreken (desktop.RunWSL) of een gestopte wsl.exe doet, dan stopt alles wat
// het commando startte, ook op de achtergrond.
func TestWSLScriptStopsEverythingWhenStdinCloses(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	run := startScript(t, dir, `C:\t\1`, "sleep 60 & echo $! > pid; sleep 61", t.TempDir())
	pid := waitForPID(t, filepath.Join(dir, "pid"))

	start := time.Now()
	if err := run.stdin.Close(); err != nil {
		t.Fatal(err)
	}
	code, out := run.wait(t, 5*time.Second)
	if code == 0 {
		t.Errorf("exitcode 0 na afbreken:\n%s", out)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("het script stopte pas na %s", elapsed)
	}
	waitGone(t, pid)
}

// Wat het commando achterliet, zoals een testserver, stopt als het klaar is; het script wacht er
// niet op.
func TestWSLScriptStopsWhatTheCommandLeftRunning(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	start := time.Now()
	run := startScript(t, dir, `C:\t\1`, "sleep 60 & echo $! > pid; exit 0", t.TempDir())
	code, out := run.wait(t, 5*time.Second)
	if code != 0 || time.Since(start) > 3*time.Second {
		t.Errorf("exitcode %d na %s:\n%s", code, time.Since(start), out)
	}
	waitGone(t, waitForPID(t, filepath.Join(dir, "pid")))
}

// writeFiles schrijft files (pad naar inhoud) onder dir.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()

	for name, data := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// trialCopies is de map met de kopieën van wslTrialScript, met cache als XDG_CACHE_HOME.
func trialCopies(cache string) string {
	return filepath.Join(cache, "git-client-mx", "trials")
}

// De proef draait in een kopie onder XDG_CACHE_HOME, niet in de checkout op /mnt/c: daar is elk
// bestand een rondreis naar Windows. De checkout blijft zoals hij was, en de kopie gaat weg.
func TestWSLTrialScriptRunsInACopyOnLinux(t *testing.T) {
	t.Parallel()

	dir, cache := t.TempDir(), t.TempDir()
	writeFiles(t, dir, map[string]string{"a.sh": "echo uit-a\n", "sub/dieper/b.txt": "b\n", "met spatie/c 'd'.txt": "c\n"})
	if err := os.Chmod(filepath.Join(dir, "a.sh"), 0o700); err != nil {
		t.Fatal(err)
	}

	command := `printf '%s\n' "$PWD"; ./a.sh; cat sub/dieper/b.txt "met spatie/c 'd'.txt"; echo nieuw > geschreven.txt; exit 4`
	code, out := startTrialScript(t, dir, command, cache).wait(t, 10*time.Second)
	if code != 4 {
		t.Errorf("exitcode = %d:\n%s", code, out)
	}
	pwd, _, _ := strings.Cut(out, "\n")
	if !strings.HasPrefix(pwd, trialCopies(cache)+"/") || strings.Contains(out, "could not copy") {
		t.Fatalf("het commando draaide niet in een kopie:\n%s", out)
	}
	// Alle bestanden, ook in submappen en met spaties en quotes, en met hun rechten.
	if !strings.Contains(out, "uit-a\nb\nc\n") {
		t.Errorf("de kopie mist iets:\n%s", out)
	}
	if _, err := os.Stat(pwd); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("de kopie %s staat er nog (%v)", pwd, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "geschreven.txt")); err == nil {
		t.Error("het commando schreef in de checkout zelf")
	}
}

// Een kopie die een eerder proces liet staan, gaat weg; een die nog bij een lopende proef kan
// horen niet.
func TestWSLTrialScriptRemovesOldCopies(t *testing.T) {
	t.Parallel()

	cache := t.TempDir()
	old, young := filepath.Join(trialCopies(cache), "oud"), filepath.Join(trialCopies(cache), "jong")
	for name, age := range map[string]time.Duration{old: staleTrialAge + 2*time.Minute, young: staleTrialAge - 2*time.Minute} {
		writeFiles(t, name, map[string]string{"node_modules/x/index.js": "x\n"})
		when := time.Now().Add(-age)
		if err := os.Chtimes(name, when, when); err != nil {
			t.Fatal(err)
		}
	}

	if code, out := startTrialScript(t, t.TempDir(), "true", cache).wait(t, 10*time.Second); code != 0 {
		t.Fatalf("exitcode = %d:\n%s", code, out)
	}
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("de oude kopie staat er nog (%v)", err)
	}
	if _, err := os.Stat(filepath.Join(young, "node_modules", "x", "index.js")); err != nil {
		t.Errorf("de kopie van een proef die nog kan lopen is weg: %v", err)
	}
}

// Lukt de kopie niet, dan draaien de tests zoals vroeger in de checkout zelf, met een regel erover.
func TestWSLTrialScriptRunsInPlaceWhenItCannotCopy(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	// Een bestand waar de map voor de kopieën had moeten komen.
	cache := filepath.Join(t.TempDir(), "bestand")
	if err := os.WriteFile(cache, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	code, out := startTrialScript(t, dir, `printf '%s\n' "$PWD"; exit 5`, cache).wait(t, 10*time.Second)
	want := `git-client-mx: could not copy the trial checkout to the Linux file system; the tests run on C:\t\1 instead`
	if code != 5 || !strings.Contains(out, dir+"\n") || !strings.Contains(out, want) {
		t.Errorf("exitcode %d:\n%s", code, out)
	}
}

// Afbreken stopt het commando, en ook dan gaat de kopie weg.
func TestWSLTrialScriptRemovesTheCopyWhenStopped(t *testing.T) {
	t.Parallel()

	cache, side := t.TempDir(), t.TempDir()
	command := fmt.Sprintf(`printf '%%s' "$PWD" > '%s/pwd'; sleep 60 & echo $! > '%s/pid'; sleep 61`, side, side)
	run := startTrialScript(t, t.TempDir(), command, cache)
	pid := waitForPID(t, filepath.Join(side, "pid"))

	if err := run.stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if code, out := run.wait(t, 5*time.Second); code == 0 {
		t.Errorf("exitcode 0 na afbreken:\n%s", out)
	}
	waitGone(t, pid)
	pwd, err := os.ReadFile(filepath.Join(side, "pwd"))
	if err != nil || !strings.HasPrefix(string(pwd), trialCopies(cache)+"/") {
		t.Fatalf("pwd = %q, %v", pwd, err)
	}
	if _, err := os.Stat(string(pwd)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("na afbreken staat de kopie %s er nog (%v)", pwd, err)
	}
}
