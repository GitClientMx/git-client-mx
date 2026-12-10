package desktop

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

// OpenInExplorer toont path in Verkenner: een map wordt geopend, een bestand komt gemarkeerd in zijn map te staan. De app
// wacht niet op Verkenner.
func OpenInExplorer(path string, isDir bool) error {
	cmd := exec.CommandContext(context.Background(), "explorer.exe")

	// Verkenner leest één commandoregel en geen argumenten: `/select,` hoort direct tegen het aanhalingsteken. Go zou het
	// pad met spaties als losse, geciteerde waarde meegeven, en dan opent Verkenner de documentenmap. Een pad uit Windows bevat
	// zelf nooit een aanhalingsteken.
	line := `explorer.exe /select,"` + path + `"`
	if isDir {
		line = `explorer.exe "` + path + `"`
	}

	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}

	// Verkenner geeft ook bij succes exitcode 1; startDetached kijkt daar niet naar.
	return startDetached(cmd)
}

// interactiveShell is cmd.exe, of PowerShell voor een netwerkpad.
func interactiveShell(dir string) string {
	if isUNC(dir) {
		return "powershell.exe"
	}
	if shell := os.Getenv("ComSpec"); shell != "" {
		return shell
	}

	return `C:\Windows\System32\cmd.exe`
}

// OpenShellWindow opent in dir een eigen consolevenster met een gewone shell, zonder Claude Code. De shell is een
// kind van de app maar blijft leven als de app sluit; de app wacht er niet op.
func OpenShellWindow(dir string) error {
	process, err := startConsole(dir, false, interactiveShell(dir))
	if err != nil {
		return err
	}

	go func() { _, _ = process.Wait() }() //nolint:errcheck // Hoe de shell stopt, maakt niet uit.

	return nil
}
