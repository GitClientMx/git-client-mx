package git

import (
	"context"
	"errors"
	"strings"
)

// ErrInvalidTagName betekent dat een tagnaam niet mag van git.
var ErrInvalidTagName = errors.New("git: invalid tag name")

// ResetMode is hoe ver een reset gaat: alleen de branch (soft), ook de index (mixed), of ook de
// werkmap (hard).
type ResetMode string

// De soorten reset.
const (
	ResetSoft  ResetMode = "soft"
	ResetMixed ResetMode = "mixed"
	ResetHard  ResetMode = "hard"
)

// Acties op één commit uit de historie: cherry-pick, revert, checkout, reset en een tag. hash is
// altijd een volledige hash; ValidHash controleert dat, zodat er nooit een optie of
// revisie-uitdrukking bij git terechtkomt.

// CherryPick past commit hash toe op de huidige branch. Bij conflicten stopt git halverwege;
// Operation meldt dan de cherry-pick.
func (r *Runner) CherryPick(ctx context.Context, root, hash string) error {
	if !ValidHash(hash) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "cherry-pick", "--end-of-options", hash)

	return err
}

// Revert maakt een commit die commit hash terugdraait, met het standaardbericht van git.
func (r *Runner) Revert(ctx context.Context, root, hash string) error {
	if !ValidHash(hash) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "revert", "--no-edit", "--end-of-options", hash)

	return err
}

// SwitchDetach zet HEAD los op commit hash. Lokale wijzigingen gaan mee als dat kan.
func (r *Runner) SwitchDetach(ctx context.Context, root, hash string) error {
	if !ValidHash(hash) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "switch", "--detach", "--end-of-options", hash)

	return err
}

// Reset zet de huidige branch (of de losse HEAD) op commit hash, en met mode ook index en werkmap.
func (r *Runner) Reset(ctx context.Context, root string, mode ResetMode, hash string) error {
	if !ValidHash(hash) {
		return ErrInvalidRevision
	}
	switch mode {
	case ResetSoft, ResetMixed, ResetHard:
	default:
		return errors.New("git: unknown reset mode " + string(mode))
	}

	_, err := r.Run(ctx, root, "reset", "--"+string(mode), "--end-of-options", hash)

	return err
}

// StashCreate legt index en werkmap vast als stash-commit zonder hem in de lijst te zetten, en
// geeft de hash; leeg als er niets te bewaren is.
func (r *Runner) StashCreate(ctx context.Context, root string) (string, error) {
	out, err := r.Run(ctx, root, "stash", "create", "voor een reset in Git Client MX")
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// CheckTagName controleert een nieuwe tagnaam zoals git dat doet.
func (r *Runner) CheckTagName(ctx context.Context, root, name string) error {
	if name == "" || strings.HasPrefix(name, "-") {
		return ErrInvalidTagName
	}

	_, err := r.Read(ctx, root, "check-ref-format", "refs/tags/"+name)
	if isExit(err, 1) || isExit(err, 128) {
		return ErrInvalidTagName
	}

	return err
}

// CreateTag maakt een lichte tag name op commit hash.
func (r *Runner) CreateTag(ctx context.Context, root, name, hash string) error {
	if !ValidHash(hash) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "tag", "--end-of-options", name, hash)

	return err
}

// DeleteTag verwijdert tag name.
func (r *Runner) DeleteTag(ctx context.Context, root, name string) error {
	_, err := r.Run(ctx, root, "tag", "--delete", "--end-of-options", name)

	return err
}

// TagPointsTo zegt of tag name bestaat en naar commit hash wijst.
func (r *Runner) TagPointsTo(ctx context.Context, root, name, hash string) bool {
	out, err := r.Read(ctx, root, "rev-parse", "--verify", "--quiet", "--end-of-options", "refs/tags/"+name+"^{commit}")

	return err == nil && strings.TrimSpace(string(out)) == hash
}

// CommitExists zegt of hash een commit in deze repository is.
func (r *Runner) CommitExists(ctx context.Context, root, hash string) bool {
	if !ValidHash(hash) {
		return false
	}

	_, err := r.Read(ctx, root, "cat-file", "-e", "--end-of-options", hash+"^{commit}")

	return err == nil
}
