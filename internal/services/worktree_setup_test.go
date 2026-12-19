package services

import (
	"os"
	"path/filepath"
	"testing"

	"git-client-mx/internal/agentcli"
	"git-client-mx/internal/settings"
)

func TestValidSetupRefusesPathsOutsideTheRepository(t *testing.T) {
	for _, file := range []string{"../geheim", "/etc/passwd", ".git/config", ".GIT/config", "a/../../b"} {
		if _, err := validSetup(settings.WorktreeSetup{Files: []string{file}}); err == nil {
			t.Errorf("validSetup(%q) = nil, want an error", file)
		}
	}
	if _, err := validSetup(settings.WorktreeSetup{URL: "file:///c:/x"}); err == nil {
		t.Error("validSetup(file URL) = nil, want an error")
	}

	got, err := validSetup(settings.WorktreeSetup{Files: []string{" .env ", "", "config/local.json"}, Run: " npm start "})
	if err != nil || got.Run != "npm start" || len(got.Files) != 2 || got.Files[0] != ".env" {
		t.Errorf("validSetup = %+v, %v", got, err)
	}
}

func TestCopySetupFilesKeepsWhatIsThere(t *testing.T) {
	main, target := t.TempDir(), t.TempDir()
	put := func(dir, name, content string) {
		t.Helper()

		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(main, ".env", "A=1\n")
	put(main, "config/local.json", "{}")
	put(main, "eigen.txt", "van main")
	put(target, "eigen.txt", "van de agent")

	err := copySetupFiles(main, target, []string{"ontbreekt", ".env", "config/local.json", "eigen.txt"})
	if err == nil {
		t.Error("copySetupFiles = nil, want an error for the missing file")
	}
	for name, want := range map[string]string{".env": "A=1\n", "config/local.json": "{}", "eigen.txt": "van de agent"} {
		got, err := os.ReadFile(filepath.Join(target, filepath.FromSlash(name)))
		if err != nil || string(got) != want {
			t.Errorf("%s = %q, %v, want %q", name, got, err, want)
		}
	}
}

// Een gewone shell uit de werkbalk is geen Claude Code: hij krijgt geen feedback van de wachtrij
// geplakt en telt niet als een agent die in de map werkt.
func TestShellTerminalIsNotClaude(t *testing.T) {
	consoles := &fakeConsoles{launcher: &fakeLauncher{running: map[int]chan struct{}{}}}
	terminals := NewTerminalService(consoles.start, &fakeNotifier{})
	gotCommand := "niet aangeroepen"
	EnableCommandTerminals(terminals, func(dir, command string, _ []string, cols, rows int) (PTY, error) {
		gotCommand = command

		return consoles.start(dir, agentcli.Start{Task: command}, cols, rows)
	})
	dir := t.TempDir()

	started, err := terminals.startShell(dir, "Terminal")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = terminals.Close(started.ID) }()

	if gotCommand != "" || !started.Shell || !started.Running || started.Path != dir {
		t.Errorf("startShell: command %q, terminal %+v", gotCommand, started)
	}
	if terminals.runsIn(dir) {
		t.Error("runsIn = true for a shell")
	}
	if info, sent := terminals.submit(dir, "tekst", "tekst"); sent || info.ID != "" {
		t.Errorf("submit = %+v, %v", info, sent)
	}
}

// Een dev-server in de worktree is geen Claude Code: hij houdt Remove niet tegen en krijgt geen
// feedback van de wachtrij geplakt.
func TestCommandTerminalIsNotClaude(t *testing.T) {
	consoles := &fakeConsoles{launcher: &fakeLauncher{running: map[int]chan struct{}{}}}
	terminals := NewTerminalService(consoles.start, &fakeNotifier{})
	EnableCommandTerminals(terminals, func(dir, command string, _ []string, cols, rows int) (PTY, error) {
		return consoles.start(dir, agentcli.Start{Task: command}, cols, rows)
	})
	dir := t.TempDir()

	started, err := terminals.startCommand(dir, "x · try", "npm start", "http://localhost:4300", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer terminals.Close(started.ID) //nolint:errcheck // Opruimen.

	if terminals.runsIn(dir) {
		t.Error("runsIn = true for a command")
	}
	if info, sent := terminals.submit(dir, "tekst", "tekst"); sent || info.ID != "" {
		t.Errorf("submit = %+v, %v", info, sent)
	}
	if again, ok := terminals.runningCommand(dir, "x · try"); !ok || again.ID != started.ID {
		t.Errorf("runningCommand = %+v, %v", again, ok)
	}
}
