package desktop

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestRunning(t *testing.T) {
	started, err := processStart(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if !Running(os.Getpid(), started) {
		t.Error("het eigen proces hoort te lopen")
	}
	// Hetzelfde pid met een andere starttijd: een ander proces dat het pid later kreeg.
	if Running(os.Getpid(), started.Add(time.Millisecond)) {
		t.Error("een andere starttijd hoort niet te tellen")
	}
	if Running(0, started) || Running(-1, started) {
		t.Error("een ongeldig pid hoort niet te lopen")
	}

	// Een proces dat stopte (geen terminal: git --version).
	cmd := exec.CommandContext(t.Context(), "git", "--version")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	childStart, err := processStart(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if Running(pid, childStart) {
		t.Error("een gestopt proces hoort niet te lopen")
	}
}

// consoleChild staat in de omgeving van het kind dat TestStartConsole start.
const consoleChild = "GIT_CLIENT_MX_CONSOLE_CHILD"

// TestStartConsole start de testbinary opnieuw, als TestConsoleChild, zoals OpenTerminal Claude
// Code start. Het kind hoort zijn eigen console te lezen en te schrijven: krijgt het het
// nulapparaat, dan ziet Claude Code geen terminal en stopt hij meteen.
func TestStartConsole(t *testing.T) {
	test, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv(consoleChild, "1")
	process, err := startConsole(t.TempDir(), true, test, "-test.run=^TestConsoleChild$")
	if err != nil {
		t.Fatal(err)
	}
	state, err := process.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if !state.Success() {
		t.Errorf("het kind heeft geen console als stdin, stdout en stderr (exitcode %d)", state.ExitCode())
	}
}

// TestConsoleChild is het kind van TestStartConsole. Het slaagt alleen als stdin, stdout en
// stderr de console zijn, zoals Claude Code die nodig heeft.
func TestConsoleChild(t *testing.T) {
	if os.Getenv(consoleChild) == "" {
		t.Skip("alleen als kind van TestStartConsole")
	}

	handles := map[string]windows.Handle{"stdin": windows.Stdin, "stdout": windows.Stdout, "stderr": windows.Stderr}
	for name, handle := range handles {
		var mode uint32
		if err := windows.GetConsoleMode(handle, &mode); err != nil {
			t.Errorf("%s is geen console: %v", name, err)
		}
	}
}
