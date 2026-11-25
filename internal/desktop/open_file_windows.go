package desktop

import (
	"context"
	"fmt"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// OpenFile opent file in de editor die de gebruiker koos (een commandoregel; het bestand komt als laatste argument), of in
// het programma dat Windows voor dit bestandstype kent als editor leeg is. De app wacht niet op de editor.
func OpenFile(editor, file string) error {
	if editor == "" {
		if !SafeToOpenWithSystem(file) {
			return ErrUnsafeFile
		}

		// rundll32 doet wat dubbelklikken in Verkenner doet, zonder shell die het pad kan lezen als commando.
		cmd := exec.CommandContext(context.Background(), "rundll32.exe", "url.dll,FileProtocolHandler", file)
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}

		return startDetached(cmd)
	}

	parts, err := SplitCommand(editor)
	if err != nil {
		return err
	}

	cmd := exec.CommandContext(context.Background(), parts[0], append(parts[1:], file)...) //nolint:gosec // De editor is de keuze van de gebruiker, zonder shell.

	return startDetached(cmd)
}

func startDetached(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting %s: %w", cmd.Path, err)
	}

	go func() { _ = cmd.Wait() }()

	return nil
}
