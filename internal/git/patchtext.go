package git

import (
	"context"
	"errors"
)

// ErrPatchTooLarge betekent dat de patch groter is dan de aanroeper wil verwerken.
var ErrPatchTooLarge = errors.New("git: the patch is too large")

// CommitPatch geeft commit hash als patch in de vorm die `git am` leest (git format-patch): met auteur, datum,
// bericht en de wijzigingen, ook binaire. Een merge-commit heeft zo geen patch; dan is het een gewone diff met
// zijn eerste ouder, zonder auteur en bericht. Meer dan limit bytes is ErrPatchTooLarge.
func (r *Runner) CommitPatch(ctx context.Context, root, hash string, limit int) ([]byte, error) {
	if !ValidHash(hash) {
		return nil, ErrInvalidRevision
	}

	parents, err := r.Parents(ctx, root, hash)
	if err != nil {
		return nil, err
	}
	if len(parents) > 1 {
		return r.capped(ctx, root, limit, "diff", "--no-ext-diff", "--no-textconv", "--binary", "--end-of-options", parents[0], hash)
	}

	return r.capped(ctx, root, limit, "format-patch", "--stdout", "--no-signature", "-1", "--end-of-options", hash)
}

// DiffPatch geeft de verschillen tussen de commits from en to als één diff (git diff), ook binaire.
func (r *Runner) DiffPatch(ctx context.Context, root, from, to string, limit int) ([]byte, error) {
	if !ValidHash(from) || !ValidHash(to) {
		return nil, ErrInvalidRevision
	}

	return r.capped(ctx, root, limit, "diff", "--no-ext-diff", "--no-textconv", "--binary", "--end-of-options", from, to)
}

// StagedPatch geeft de gestagede wijzigingen als diff tegenover HEAD (git diff --cached), ook binaire.
func (r *Runner) StagedPatch(ctx context.Context, root string, limit int) ([]byte, error) {
	return r.capped(ctx, root, limit, "diff", "--cached", "--no-ext-diff", "--no-textconv", "--binary")
}

// capped voert git uit en weigert een uitvoer groter dan limit bytes.
func (r *Runner) capped(ctx context.Context, root string, limit int, args ...string) ([]byte, error) {
	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return nil, err
	}
	if len(out) > limit {
		return nil, ErrPatchTooLarge
	}

	return out, nil
}
