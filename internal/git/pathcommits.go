package git

import (
	"context"
	"strconv"
)

// CommitsTouching geeft de commits die in rev zitten maar niet in exclude (leeg: geen grens) en
// het bestand path raken, de nieuwste eerst, hoogstens limit (0: alle). Voor de intentie boven een
// conflict: wat elke kant van een merge sinds het afsplitspunt aan dit bestand deed.
func (r *Runner) CommitsTouching(ctx context.Context, root, rev, exclude, path string, limit int) ([]Commit, error) {
	if !ValidHash(rev) || (exclude != "" && !ValidHash(exclude)) {
		return nil, ErrInvalidRevision
	}

	args := []string{"log", "--date-order", "--decorate=full", "--format=" + logFormat}
	if limit > 0 {
		args = append(args, "--max-count="+strconv.Itoa(limit))
	}
	args = append(args, "--end-of-options", rev)
	if exclude != "" {
		args = append(args, "^"+exclude)
	}
	args = append(args, "--", path)

	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return nil, err
	}

	return parseCommits(out)
}
