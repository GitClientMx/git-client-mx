package git

import (
	"context"
	"slices"
)

// SubtreeCommand is wat Subtree doet.
type SubtreeCommand string

// De opdrachten van git subtree die de app kent.
const (
	SubtreeAdd  SubtreeCommand = "add"
	SubtreePull SubtreeCommand = "pull"
	SubtreePush SubtreeCommand = "push"
)

// Subtree voert `git subtree` uit voor de map prefix met ref uit repository (een remote of een
// adres). Squash geldt alleen voor add en pull: de geschiedenis van de ander komt dan als één commit
// binnen. De aanroeper controleert prefix, repository en ref.
func (r *Runner) Subtree(ctx context.Context, root string, command SubtreeCommand, prefix, repository, ref string, squash bool, onProgress func(Progress)) error {
	args := slices.Concat(noExtProtocol, []string{"subtree", string(command), "--prefix=" + prefix})
	if squash && command != SubtreePush {
		args = append(args, "--squash")
	}

	_, err := r.RunProgress(ctx, root, onProgress, append(args, repository, ref)...)

	return err
}
