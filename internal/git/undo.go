package git

import (
	"context"
	"strings"
)

// De bouwstenen om een actie ongedaan te maken. Ze controleren zelf niet of dat nog veilig kan;
// dat doet de aanroeper (zie services.UndoService).

// ResetSoft zet de huidige branch terug op commit; index en werkmap blijven zoals ze zijn. Met een
// lege commit verdwijnt de branch weer, zoals vóór de eerste commit: de bestanden blijven gestaged.
func (r *Runner) ResetSoft(ctx context.Context, root, commit string) error {
	if commit == "" {
		_, err := r.Run(ctx, root, "update-ref", "-d", "HEAD")

		return err
	}
	if !ValidHash(commit) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "reset", "--soft", "--end-of-options", commit)

	return err
}

// ResetMerge zet de huidige branch, index en werkmap terug op commit, en laat lokale wijzigingen
// staan die de reset niet raakt. Zou de reset ze overschrijven, dan weigert git en verandert er
// niets.
func (r *Runner) ResetMerge(ctx context.Context, root, commit string) error {
	if !ValidHash(commit) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "reset", "--merge", "--end-of-options", commit)

	return err
}

// StoreStash zet een weggegooide stash terug in de lijst, bovenaan, met zijn oude onderwerp.
func (r *Runner) StoreStash(ctx context.Context, root, hash, subject string) error {
	if !ValidHash(hash) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "stash", "store", "--message", subject, hash)

	return err
}

// SetUpstream laat lokale branch name remote branch upstream (zoals "origin/main") volgen.
func (r *Runner) SetUpstream(ctx context.Context, root, name, upstream string) error {
	if upstream == "" || strings.HasPrefix(upstream, "-") {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "branch", "--set-upstream-to="+upstream, "--end-of-options", name)

	return err
}

// HashBlob geeft de hash die content als object zou krijgen, zonder het op te slaan.
func (r *Runner) HashBlob(ctx context.Context, root string, content []byte) (string, error) {
	out, err := r.run(ctx, root, true, content, []string{"hash-object", "--no-filters", "--stdin"})
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}
