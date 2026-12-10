package git

import "context"

// RebaseOnto speelt de commits na oldBase tot en met branch opnieuw af op newBase:
// `git rebase --onto <newBase> <oldBase> <branch>`. Zo neemt een agent-branch alleen zijn eigen commits mee naar de
// basis, ook als de branch waarop hij voortbouwde (oldBase) op een andere manier in die basis kwam (een squash-merge).
//
// Alleen branch verschuift en merges worden niet opnieuw opgebouwd (het plan weigert ze al), wat de
// gebruiker ook in rebase.updateRefs en rebase.rebaseMerges heeft staan.
//
// root is de werkmap waarin branch uitgecheckt staat. newBase en oldBase zijn hashes, branch een branchnaam; niets
// daarvan kan als optie gelezen worden. Een rebase die voor conflicten stopt, blijft in root staan.
func (r *Runner) RebaseOnto(ctx context.Context, root, newBase, oldBase, branch string) error {
	if !ValidHash(newBase) || !ValidHash(oldBase) {
		return ErrInvalidRevision
	}
	if _, err := r.CheckBranchName(ctx, root, branch); err != nil {
		return err
	}

	_, err := r.Run(ctx, root, "rebase", "--no-update-refs", "--no-rebase-merges", "--onto="+newBase, "--end-of-options", oldBase, branch)

	return err
}
