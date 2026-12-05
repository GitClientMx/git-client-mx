package git

import "context"

// OrphanBranch maakt een branch zonder geschiedenis en gaat erheen; de eerste commit daarop heeft geen
// ouder. Met keep blijven de bestanden staan, gestaged (checkout --orphan); anders gaan de gevolgde
// bestanden weg (switch --orphan). Tot die eerste commit bestaat de branch nog niet.
func (r *Runner) OrphanBranch(ctx context.Context, root, name string, keep bool) error {
	if _, err := r.CheckBranchName(ctx, root, name); err != nil {
		return err
	}

	command := "switch"
	if keep {
		command = "checkout"
	}
	_, err := r.Run(ctx, root, command, "--orphan", name)

	return err
}

// StashBranch maakt branch op de commit waarop stash@{index} gemaakt is, gaat erheen, zet de stash
// terug en gooit hem weg. hash is de stash die de aanroeper bedoelt (zie ApplyStash).
func (r *Runner) StashBranch(ctx context.Context, root, branch string, index int, hash string) error {
	if _, err := r.CheckBranchName(ctx, root, branch); err != nil {
		return err
	}
	ref, err := r.verifyStash(ctx, root, index, hash)
	if err != nil {
		return err
	}

	return r.runStash(ctx, root, "branch", branch, ref)
}
