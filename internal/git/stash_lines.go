package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

// ErrStashNeedsStaged betekent dat de gekozen regels voortbouwen op gestagede wijzigingen: los van
// die wijzigingen zijn ze niet op HEAD te zetten.
var ErrStashNeedsStaged = errors.New("git: the selected lines build on staged changes")

// PushStashLines bergt alleen de gekozen ongestagede regels van een gevolgd bestand op: de stash is
// HEAD met die regels erbij. De index en de andere wijzigingen blijven zoals ze zijn. Geeft de hash.
func (r *Runner) PushStashLines(ctx context.Context, root, message, path string, choices []LineSelection) (string, error) {
	head, err := r.Head(ctx, root)
	if err != nil {
		return "", err
	}
	if head.Commit == "" {
		return "", ErrNothingToStash
	}

	diff, err := r.DiffWorktree(ctx, root, path)
	if err != nil {
		return "", err
	}
	// Een verwijderd of hernoemd bestand gaat alleen als geheel.
	if diff.NewPath == "" || isRename(diff) {
		return "", ErrPartialNotSupported
	}
	forward, err := BuildPatch(diff, path, choices, Forward)
	if err != nil {
		return "", err
	}
	reverse, err := BuildPatch(diff, path, choices, Reverse)
	if err != nil {
		return "", err
	}
	// Vooraf: de regels moeten straks ook uit de werkmap te halen zijn.
	if err := r.applyPatch(ctx, root, reverse, "--check", "--reverse"); err != nil {
		return "", err
	}

	tree, err := r.TreeAfter(ctx, root, head.Commit, head.Commit, [][]byte{forward}, nil)
	if isExit(err, 1) {
		return "", ErrStashNeedsStaged
	}
	if err != nil {
		return "", err
	}

	hash, subject, err := r.commitStash(ctx, root, head, message, tree)
	if err != nil {
		return "", err
	}
	// Eerst bewaren, dan pas weghalen, zoals bij PushStashPaths.
	if _, err := r.Run(ctx, root, "stash", "store", "--message", subject, hash); err != nil {
		return "", err
	}

	return hash, r.applyPatch(ctx, root, reverse, "--reverse")
}

// commitStash maakt een stash waarvan de index gelijk is aan HEAD en de werkmap aan tree.
func (r *Runner) commitStash(ctx context.Context, root string, head Head, message, tree string) (hash, subject string, err error) {
	dir, err := os.MkdirTemp("", "git-client-mx-stash-")
	if err != nil {
		return "", "", err
	}
	defer func() { _ = os.RemoveAll(dir) }() // Een tijdelijke map.

	indexTree, err := r.stashIndexTree(ctx, root, head.Commit, []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}, nil)
	if err != nil {
		return "", "", err
	}
	base, subject, err := r.stashNames(ctx, root, head, message)
	if err != nil {
		return "", "", err
	}
	indexCommit, err := r.commitStashTree(ctx, root, indexTree, "index on "+base, head.Commit)
	if err != nil {
		return "", "", err
	}

	hash, err = r.commitStashTree(ctx, root, tree, subject, head.Commit, indexCommit)

	return hash, subject, err
}
