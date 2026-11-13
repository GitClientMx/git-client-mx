package git

import (
	"context"
)

// StageLines zet de gekozen regels van path in de index; de rest van de wijzigingen blijft
// ongestaged. Een niet-gevolgd bestand wordt eerst met --intent-to-add aangemeld, zodat er een
// leeg bestand in de index staat om de regels op toe te passen.
func (r *Runner) StageLines(ctx context.Context, root, path string, untracked bool, choices []LineSelection) error {
	if untracked {
		// Eerst controleren tegen de diff die de gebruiker zag; pas daarna iets veranderen.
		shown, err := r.DiffUntracked(ctx, root, path)
		if err != nil {
			return err
		}
		if CoversAll(shown, choices) {
			return r.Stage(ctx, root, []string{path})
		}
		if _, err := validate(shown, choices); err != nil {
			return err
		}
		if _, err := r.Run(ctx, root, "add", "--intent-to-add", "--", path); err != nil {
			return err
		}
	}

	diff, err := r.DiffWorktree(ctx, root, path)
	if err != nil {
		return err
	}
	if CoversAll(diff, choices) {
		return r.Stage(ctx, root, []string{path})
	}

	patch, err := BuildPatch(diff, path, choices, Forward)
	if err != nil {
		return err
	}

	return r.applyPatch(ctx, root, patch, "--cached")
}

// UnstageLines haalt de gekozen regels van path uit de index terug naar HEAD.
func (r *Runner) UnstageLines(ctx context.Context, root, path string, choices []LineSelection) error {
	diff, err := r.DiffIndex(ctx, root, path, "")
	if err != nil {
		return err
	}
	if CoversAll(diff, choices) {
		return r.Unstage(ctx, root, []string{path})
	}
	if isRename(diff) {
		return ErrPartialNotSupported
	}

	patch, err := BuildPatch(diff, path, choices, Reverse)
	if err != nil {
		return err
	}

	return r.applyPatch(ctx, root, patch, "--cached", "--reverse")
}

// DiscardLines zet de gekozen regels van path in de werkmap terug naar de index. De rest van de
// wijzigingen blijft staan. Wie dit aanroept, bewaart de huidige inhoud eerst zelf; zie
// services.ChangesService.DiscardLines.
func (r *Runner) DiscardLines(ctx context.Context, root, path string, untracked bool, choices []LineSelection) error {
	var (
		diff FileDiff
		err  error
	)
	if untracked {
		diff, err = r.DiffUntracked(ctx, root, path)
	} else {
		diff, err = r.DiffWorktree(ctx, root, path)
	}
	if err != nil {
		return err
	}

	// Een in de werkmap verwijderd bestand bestaat niet om regels in terug te zetten.
	if diff.NewPath == "" {
		return ErrPartialNotSupported
	}

	patch, err := BuildPatch(diff, path, choices, Reverse)
	if err != nil {
		return err
	}

	return r.applyPatch(ctx, root, patch, "--reverse")
}

func (r *Runner) applyPatch(ctx context.Context, root string, patch []byte, options ...string) error {
	args := append([]string{"apply", "--whitespace=nowarn"}, options...)
	args = append(args, "-")
	_, err := r.RunInput(ctx, root, patch, args...)

	return err
}

func isRename(diff FileDiff) bool {
	return diff.OldPath != "" && diff.NewPath != "" && diff.OldPath != diff.NewPath
}
