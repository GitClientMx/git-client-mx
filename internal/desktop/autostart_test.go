package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAutostartCommand(t *testing.T) {
	if got, want := AutostartCommand(`C:\a b\app.exe`), `"C:\a b\app.exe" --minimized`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestStartMinimised(t *testing.T) {
	if !StartMinimised([]string{"--minimized"}) {
		t.Error("met de vlag hoort minimaal te starten")
	}
	if StartMinimised(nil) || StartMinimised([]string{"other"}) {
		t.Error("zonder de vlag hoort het venster gewoon te openen")
	}
}

func TestAutostartReplaceable(t *testing.T) {
	dir := t.TempDir()
	temp := filepath.Join(dir, "temp")
	installed := filepath.Join(dir, "app", "app.exe")
	build := filepath.Join(temp, "go-build", "app.exe")
	for _, path := range []string{installed, build} {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for name, test := range map[string]struct {
		path string
		want bool
	}{
		"bestaande app blijft": {installed, false},
		"tijdelijke build":     {build, true},
		"verdwenen binary":     {filepath.Join(dir, "weg", "app.exe"), true},
	} {
		if got := autostartReplaceable(AutostartCommand(test.path), temp); got != test.want {
			t.Errorf("%s: got %v, want %v", name, got, test.want)
		}
	}
}
