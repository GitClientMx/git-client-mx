package desktop

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRunShell(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.WriteFile(dir+`\a.txt`, []byte("inhoud van a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "GIT_CLIENT_MX_TEST=ja")

	var out strings.Builder
	code, err := RunShell(ctx, dir, `type a.txt && echo %GIT_CLIENT_MX_TEST% && echo "met aanhalingstekens"`, env, &out)
	if err != nil || code != 0 {
		t.Fatalf("RunShell = %d, %v", code, err)
	}
	for _, want := range []string{"inhoud van a", "ja", `"met aanhalingstekens"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("uitvoer mist %q:\n%s", want, out.String())
		}
	}

	if code, err := RunShell(ctx, dir, "exit 7", env, &out); err != nil || code != 7 {
		t.Errorf("exit 7 = %d, %v", code, err)
	}
}

// Afbreken stopt ook wat cmd.exe startte. Stopte alleen cmd.exe, dan hield ping de uitvoer open
// en wachtte Wait de volle WaitDelay van 10 seconden.
func TestRunShellCancelStopsTheWholeTree(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	var out strings.Builder
	start := time.Now()
	code, err := RunShell(ctx, t.TempDir(), "ping -n 30 127.0.0.1", os.Environ(), &out)
	if err == nil || code != -1 {
		t.Errorf("afgebroken = %d, %v", code, err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("RunShell keerde pas na %s terug; ping liep door", elapsed)
	}
}
