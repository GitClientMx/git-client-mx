package git

import (
	"context"
	"strconv"
)

// Een merge-commit cherry-picken of reverten kan alleen met -m: de ouder waartegen git de wijzigingen
// van de merge berekent. 1 is de branch waarin gemerged werd.

// CherryPickMerge past toe wat merge-commit hash bracht tegenover ouder mainline, als nieuwe commit.
// Bij conflicten stopt git halverwege, zoals bij CherryPick.
func (r *Runner) CherryPickMerge(ctx context.Context, root, hash string, mainline int) error {
	return r.mainlineCommand(ctx, root, hash, mainline, "cherry-pick")
}

// RevertMerge maakt een commit die terugdraait wat merge-commit hash bracht tegenover ouder mainline.
func (r *Runner) RevertMerge(ctx context.Context, root, hash string, mainline int) error {
	return r.mainlineCommand(ctx, root, hash, mainline, "revert", "--no-edit")
}

func (r *Runner) mainlineCommand(ctx context.Context, root, hash string, mainline int, args ...string) error {
	if !ValidHash(hash) || mainline < 1 {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, append(args, "--mainline", strconv.Itoa(mainline), "--end-of-options", hash)...)

	return err
}
