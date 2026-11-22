package git

import (
	"context"
	"strings"
)

// CherryPickSequence past de commits in volgorde toe op de huidige branch, met `-x`, als één reeks van
// git zelf: bij een conflict stopt git halverwege, en `cherry-pick --continue` doet daarna de rest van de
// reeks (roadmap 86, het conflictgeval van een backport).
func (r *Runner) CherryPickSequence(ctx context.Context, root string, hashes []string) error {
	if len(hashes) == 0 {
		return ErrInvalidRevision
	}

	args := []string{"cherry-pick", "-x", "--end-of-options"}
	for _, hash := range hashes {
		if !ValidHash(hash) {
			return ErrInvalidRevision
		}
		args = append(args, hash)
	}

	_, err := r.Run(ctx, root, args...)

	return err
}

// CherryPickedFrom geeft de hashes uit de regels "(cherry picked from commit <hash>)" van de commits in
// base..HEAD, de oudste eerst: de bron van wat een backport al toepaste.
func (r *Runner) CherryPickedFrom(ctx context.Context, root, base string) ([]string, error) {
	if !ValidHash(base) {
		return nil, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "log", "--reverse", "--format=%B", base+"..HEAD")
	if err != nil {
		return nil, err
	}

	const marker = "(cherry picked from commit "

	var hashes []string
	for _, line := range strings.Split(string(out), "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), marker)
		if !ok {
			continue
		}
		if hash, _, found := strings.Cut(rest, ")"); found && ValidHash(hash) {
			hashes = append(hashes, hash)
		}
	}

	return hashes, nil
}
