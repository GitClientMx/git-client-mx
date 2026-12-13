package git

import (
	"context"
	"errors"
	"strings"
)

// InitialCommitMessage is het bericht van de lege commit die CreateInitialCommit maakt.
const InitialCommitMessage = "Initial commit"

// CreateInitialCommit maakt op de ongeboren branch van root een lege commit (de lege tree, zonder ouder)
// en geeft zijn hash. Een agent-branch begint op een commit; zo kan dat ook in een nieuwe repository.
//
// De index en de werkmap blijven onaangeroerd: bestanden die de gebruiker nog niet committe, staan er
// daarna nog precies zo, gestaged of niet. Daarom commit-tree en update-ref in plaats van
// `commit --allow-empty`, dat gestagede bestanden zou meenemen. Hooks draaien dus niet. Heeft de
// gebruiker geen user.name of user.email, dan is de auteur Git Client MX.
func (r *Runner) CreateInitialCommit(ctx context.Context, root string) (string, error) {
	tree, err := r.RunInput(ctx, root, []byte{}, "mktree")
	if err != nil {
		return "", err
	}

	args := []string{"commit-tree", strings.TrimSpace(string(tree)), "-m", InitialCommitMessage}
	out, err := r.Run(ctx, root, args...)

	var gitErr *Error
	if errors.As(err, &gitErr) && MissingIdentity(gitErr.Stderr) {
		out, err = r.runEnv(ctx, root, false, nil, args, snapshotIdentity)
	}
	if err != nil {
		return "", err
	}

	commit := strings.TrimSpace(string(out))
	if !ValidHash(commit) {
		return "", ErrInvalidRevision
	}

	// De lege oude waarde: update-ref weigert als de branch intussen toch een commit kreeg.
	if _, err := r.Run(ctx, root, "update-ref", "-m", InitialCommitMessage, "HEAD", commit, strings.Repeat("0", len(commit))); err != nil {
		return "", err
	}

	return commit, nil
}
