package desktop

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// hideWindow houdt een console weg achter een tool die er een nodig heeft (een .cmd-script); het eigen venster van de
// tool blijft.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}
