package desktop

import (
	"os"
	"os/exec"
	"testing"
	"time"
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
