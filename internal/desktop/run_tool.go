package desktop

import (
	"context"
	"fmt"
	"os/exec"
)

// RunTool start het programma argv[0] met de overige argumenten (zonder shell) en wacht tot het sluit. Een diff- of
// merge-tool uit de instellingen van de gebruiker draait zo; het commando is al gesplitst, zodat een bestandsnaam met
// een spatie of een `&` één argument blijft. Een programma dat niet start geeft een fout met exec.ErrNotFound of
// os.ErrNotExist erin; eindigt het met een foutcode, dan is dat een *exec.ExitError.
func RunTool(ctx context.Context, argv []string) error {
	if len(argv) == 0 {
		return ErrEditorCommand
	}

	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // De tool is de keuze van de gebruiker, zonder shell.
	hideWindow(cmd)

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("running %s: %w", argv[0], err)
	}

	return nil
}
