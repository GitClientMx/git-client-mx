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
//
// --end-of-options doet niet in elk commando hetzelfde vanaf git 2.40, de oudste die de app
// ondersteunt. Pas git 2.44 maakte het overal een echte grens ("Fixes since v2.43" in de release
// notes). Daarvoor laat git het bij reset en checkout in de argumenten staan en leest het dan als
// revisie of pad: "fatal: option '--end-of-options' must come before non-option arguments". Bij
// cherry-pick en revert slikt git het wel, maar leest het een argument dat erna met "-" begint toch
// als optie. ValidHash is daarom de eigenlijke bescherming; zie per functie wat er nog bij komt.

// CherryPick past commit hash toe op de huidige branch. Bij conflicten stopt git halverwege;
// Operation meldt dan de cherry-pick.
func (r *Runner) CherryPick(ctx context.Context, root, hash string) error {
	if !ValidHash(hash) {
		return ErrInvalidRevision
	}

	// Werkt vanaf git 2.40; beschermt pas vanaf 2.44. Daarvoor houdt ValidHash een optie tegen.
	_, err := r.Run(ctx, root, "cherry-pick", "--end-of-options", hash)

	return err
}

// CherryPickRecorded past commit hash toe op de huidige branch, met `-x`: git zet "(cherry picked from
// commit <hash>)" onderaan het bericht, zodat de herkomst van een backport te lezen blijft (roadmap 86).
// Bij conflicten stopt git halverwege, zoals bij CherryPick.
func (r *Runner) CherryPickRecorded(ctx context.Context, root, hash string) error {
	if !ValidHash(hash) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "cherry-pick", "-x", "--end-of-options", hash)

	return err
}

// Revert maakt een commit die commit hash terugdraait, met het standaardbericht van git.
func (r *Runner) Revert(ctx context.Context, root, hash string) error {
	if !ValidHash(hash) {
		return ErrInvalidRevision
	}

	// Net als bij CherryPick: werkt vanaf 2.40, beschermt pas vanaf 2.44; ValidHash wel altijd.
	_, err := r.Run(ctx, root, "revert", "--no-edit", "--end-of-options", hash)

	return err
}

// SwitchDetach zet HEAD los op commit hash. Lokale wijzigingen gaan mee als dat kan.
func (r *Runner) SwitchDetach(ctx context.Context, root, hash string) error {
	if !ValidHash(hash) {
		return ErrInvalidRevision
	}

	// switch kent --end-of-options als grens, ook in git 2.40 (anders dan checkout).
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

	_, err := r.Run(ctx, root, resetArgs(string(mode), hash)...)

	return err
}

// resetArgs zijn de argumenten voor `git reset --<mode> <hash>`. Zonder --end-of-options: reset
// kent dat pas sinds git 2.44 en weigert het daarvoor. In de plaats daarvan staat "--" achter de
// hash, zodat git hem altijd als revisie leest en niet als pad, ook als er een bestand met die naam
// is. Dat de hash niet met "-" kan beginnen, regelt ValidHash bij de aanroeper.
func resetArgs(mode, hash string) []string {
	return []string{"reset", "--" + mode, hash, "--"}
}

// StashCreate legt index en werkmap vast als stash-commit zonder hem in de lijst te zetten, en
// geeft de hash; leeg als er niets te bewaren is.
func (r *Runner) StashCreate(ctx context.Context, root string) (string, error) {
	out, err := r.Run(ctx, root, "stash", "create", "before a reset in Git Client MX")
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

// CreateTag maakt tag name op commit hash: licht, of geannoteerd met opts.Message, of ondertekend
// met opts.Sign. Ondertekenen doet git zelf met user.signingkey (en gpg.format), zoals bij een
// commit; een tag.gpgsign in de config laten we met rust.
func (r *Runner) CreateTag(ctx context.Context, root, name, hash string, opts TagOptions) error {
	if !ValidHash(hash) {
		return ErrInvalidRevision
	}

	// Zonder --cleanup haalt git regels die met # beginnen uit het bericht, terwijl de gebruiker ze zag.
	args := []string{"tag"}
	if opts.Sign || opts.Message != "" {
		args = append(args, "--cleanup=whitespace")
	}
	switch {
	case opts.Sign:
		args = append(args, "--sign", "--message", opts.Message)
	case opts.Message != "":
		args = append(args, "--annotate", "--message", opts.Message)
	}
	args = append(args, "--end-of-options", name, hash)
	if !opts.Sign {
		_, err := r.Run(ctx, root, args...)

		return err
	}

	return r.createSignedTag(ctx, root, name, args)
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
