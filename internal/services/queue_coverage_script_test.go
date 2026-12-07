//go:build linux

package services

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// De proef in WSL draait in een kopie: het rapport moet terug in de checkout, maar een symlink uit de
// branch mag niets van buiten meenemen of buiten de checkout schrijven.
func TestTrialScriptBringsCoverageReportsBack(t *testing.T) {
	for name, script := range map[string]string{"trial": wslTrialScript, "persistent": wslPersistentScript} {
		t.Run(name, func(t *testing.T) {
			dir, outside := t.TempDir(), t.TempDir()
			if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("secret"), 0o600); err != nil {
				t.Fatal(err)
			}
			command := "mkdir out && echo data > out/c.out && ln -s " + filepath.Join(outside, "secret") + " leak.out"
			run := startScriptArgs(t, script, []string{dir, `C:\t\1`, command, "0", "out/c.out", "leak.out", "none.out"},
				"HOME="+t.TempDir(), "XDG_CACHE_HOME="+t.TempDir())
			if code, output := run.wait(t, time.Minute); code != 0 {
				t.Fatalf("exitcode %d:\n%s", code, output)
			}

			if content, err := os.ReadFile(filepath.Join(dir, "out", "c.out")); err != nil || string(content) != "data\n" {
				t.Errorf("rapport = %q, %v\n%s", content, err, run.out)
			}
			for _, absent := range []string{"leak.out", "none.out"} {
				if _, err := os.Lstat(filepath.Join(dir, absent)); !os.IsNotExist(err) {
					t.Errorf("%s hoort er niet te zijn: %v", absent, err)
				}
			}
		})
	}
}
