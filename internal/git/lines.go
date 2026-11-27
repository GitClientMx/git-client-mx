package git

import (
	"context"
)

// DiffVerifier controleert de diff waarmee StageLinesVerified of UnstageLinesVerified een patch bouwt, vlak voor er iets
// verandert. Een fout stopt de handeling en komt ongewijzigd terug. Zo kan wie de selectie liet goedkeuren, aantonen dat
// de regels die hij goedkeurde nog precies zo in die diff staan, zonder dat er tussen zijn controle en het bouwen van de
// patch nog een tweede keer gelezen wordt.
type DiffVerifier func(FileDiff) error

// StageLines zet de gekozen regels van path in de index; de rest van de wijzigingen blijft
// ongestaged. Een niet-gevolgd bestand wordt eerst met --intent-to-add aangemeld, zodat er een
// leeg bestand in de index staat om de regels op toe te passen.
func (r *Runner) StageLines(ctx context.Context, root, path string, untracked bool, choices []LineSelection) error {
	return r.StageLinesVerified(ctx, root, path, untracked, choices, nil)
}

// StageLinesVerified is StageLines met een controle van de diff vóór er iets verandert (verify mag nil zijn). verify krijgt
// precies de diff waarmee de patch gebouwd wordt. Bij een niet-gevolgd bestand krijgt hij eerst de diff van het nieuwe
// bestand, vóór --intent-to-add, en daarna de diff waarmee de patch gebouwd wordt.
//
// Een selectie die alle wijzigingen omvat, stagen we met `git add` van het hele bestand. Dat leest het bestand zelf nog eens:
// ook na een geslaagde controle blijft dan de tijd tussen het lezen van de diff en dat commando over, zoals bij elke
// `Stage`. Bij een deel van de wijzigingen komt er niets meer tussen: de patch is gebouwd uit de gecontroleerde diff.
func (r *Runner) StageLinesVerified(ctx context.Context, root, path string, untracked bool, choices []LineSelection, verify DiffVerifier) error {
	if untracked {
		// Eerst controleren tegen de diff die de gebruiker zag; pas daarna iets veranderen.
		shown, err := r.DiffUntracked(ctx, root, path)
		if err != nil {
			return err
		}
		if err := verifyDiff(verify, shown); err != nil {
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
	if err := verifyDiff(verify, diff); err != nil {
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

// verifyDiff roept verify aan, als die er is.
func verifyDiff(verify DiffVerifier, diff FileDiff) error {
	if verify == nil {
		return nil
	}

	return verify(diff)
}

// UnstageLines haalt de gekozen regels van path uit de index terug naar HEAD.
func (r *Runner) UnstageLines(ctx context.Context, root, path string, choices []LineSelection) error {
	return r.UnstageLinesVerified(ctx, root, path, choices, nil)
}

// UnstageLinesVerified is UnstageLines met een controle van de diff vóór er iets verandert (verify mag nil zijn); zie
// StageLinesVerified. verify krijgt de diff van de index tegen HEAD waarmee de omgekeerde patch gebouwd wordt.
func (r *Runner) UnstageLinesVerified(ctx context.Context, root, path string, choices []LineSelection, verify DiffVerifier) error {
	diff, err := r.DiffIndex(ctx, root, path, "")
	if err != nil {
		return err
	}
	if err := verifyDiff(verify, diff); err != nil {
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
