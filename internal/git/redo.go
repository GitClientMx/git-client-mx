package git

import (
	"context"
	"strings"
)

// De bouwstenen om een ongedaan gemaakte actie opnieuw te doen (zie services.UndoService.Redo).

// IndexTree geeft de boom van de index zoals hij nu is. Met onopgeloste conflicten is dat een fout.
func (r *Runner) IndexTree(ctx context.Context, root string) (string, error) {
	out, err := r.Run(ctx, root, "write-tree")
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// AddedAndDeleted geeft de paden die er van from naar to bij komen en die verdwijnen, zonder
// hernoemingen te herkennen.
func (r *Runner) AddedAndDeleted(ctx context.Context, root, from, to string) (added, deleted []string, err error) {
	if !ValidHash(from) || !ValidHash(to) {
		return nil, nil, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "diff", "--name-status", "-z", "--no-renames", "--diff-filter=AD", "--end-of-options", from, to, "--")
	if err != nil {
		return nil, nil, err
	}

	// Per bestand "<status>\0<pad>\0".
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		if fields[i] == "A" {
			added = append(added, fields[i+1])
		} else {
			deleted = append(deleted, fields[i+1])
		}
	}

	return added, deleted, nil
}
