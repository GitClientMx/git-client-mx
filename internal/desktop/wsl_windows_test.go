package desktop

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Zonder WSL: cmd.exe en sort.exe spelen wsl.exe. De exitcode komt door, en stdin blijft open tot
// afbreken: sort.exe leest tot het einde van stdin en stopt pas als die dichtgaat. Dat einde is
// wat het script in WSL laat stoppen (zie RunWSL).
func TestRunWSLPassesTheExitCode(t *testing.T) {
	var out strings.Builder
	code, err := runWSL(context.Background(), os.Getenv("ComSpec"), []string{"/d", "/c", "echo uit wsl && exit 7"}, &out)
	if err != nil || code != 7 {
		t.Fatalf("runWSL = %d, %v", code, err)
	}
	if !strings.Contains(out.String(), "uit wsl") {
		t.Errorf("uitvoer = %q", out.String())
	}
}

func TestRunWSLCancelClosesStdin(t *testing.T) {
	sort := filepath.Join(os.Getenv("SystemRoot"), "System32", "sort.exe")
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	start := time.Now()
	code, err := runWSL(ctx, sort, nil, &strings.Builder{})
	elapsed := time.Since(start)
	if err == nil || code != -1 {
		t.Errorf("afgebroken = %d, %v", code, err)
	}
	// Stopte sort.exe eerder, dan was stdin niet open; pas na WaitDelay, dan sloot afbreken hem niet.
	if elapsed < 400*time.Millisecond || elapsed > 5*time.Second {
		t.Errorf("runWSL keerde terug na %s", elapsed)
	}
}

// Zonder wsl.exe een fout die services herkent ("WSL is not installed", zie listWSL).
func TestRunWSLWithoutTheProgram(t *testing.T) {
	code, err := runWSL(context.Background(), filepath.Join(t.TempDir(), "wsl.exe"), nil, &strings.Builder{})
	missing := errors.Is(err, fs.ErrNotExist) || errors.Is(err, exec.ErrNotFound)
	if code != -1 || !missing {
		t.Errorf("zonder programma = %d, %v", code, err)
	}
}
