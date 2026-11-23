package git

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"time"
)

// PathCommit is een commit in de geschiedenis van een bestand of map.
type PathCommit struct {
	Hash    string
	Subject string
	When    time.Time
}

// PathLog geeft de nieuwste limit commits tot en met hash die path raakten (path "" is de hele boom), de nieuwste eerst.
func (r *Runner) PathLog(ctx context.Context, root, hash, path string, limit int) ([]PathCommit, error) {
	if !ValidHash(hash) {
		return nil, ErrInvalidRevision
	}

	args := []string{"log", "-n", strconv.Itoa(limit), "--no-show-signature", "--format=%H%x00%s%x00%ct%x1e", "--end-of-options", hash, "--"}
	if path != "" {
		args = append(args, path)
	}

	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return nil, err
	}

	var commits []PathCommit
	for _, record := range bytes.Split(out, []byte{0x1e}) {
		fields := strings.Split(strings.TrimSpace(string(record)), "\x00")
		if len(fields) != 3 {
			continue
		}
		seconds, _ := strconv.ParseInt(fields[2], 10, 64)
		commits = append(commits, PathCommit{Hash: fields[0], Subject: fields[1], When: time.Unix(seconds, 0).UTC()})
	}

	return commits, nil
}

// CountPath telt de commits in revisions die path raakten (path "" is de hele boom). revisions is bijvoorbeeld een hash,
// of "a..b".
func (r *Runner) CountPath(ctx context.Context, root, revisions, path string) (int, error) {
	if strings.HasPrefix(revisions, "-") || revisions == "" {
		return 0, ErrInvalidRevision
	}

	args := []string{"rev-list", "--count", "--end-of-options", revisions, "--"}
	if path != "" {
		args = append(args, path)
	}

	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return 0, err
	}

	return strconv.Atoi(strings.TrimSpace(string(out)))
}

// LinesChanged telt de regels erbij en eraf in path tussen commit from en commit to (path "" is de hele boom). Binaire
// bestanden tellen niet mee.
func (r *Runner) LinesChanged(ctx context.Context, root, from, to, path string) (added, deleted int, err error) {
	if !ValidHash(from) || !ValidRevision(to) {
		return 0, 0, ErrInvalidRevision
	}

	args := []string{"diff", "--numstat", "--no-ext-diff", "--no-renames", "--end-of-options", from, to, "--"}
	if path != "" {
		args = append(args, path)
	}

	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return 0, 0, err
	}

	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		plus, errPlus := strconv.Atoi(fields[0])
		minus, errMinus := strconv.Atoi(fields[1])
		if errPlus != nil || errMinus != nil {
			continue
		}
		added += plus
		deleted += minus
	}

	return added, deleted, nil
}

// RestoreFrom zet paths in de werkmap terug zoals ze in commit hash stonden. De index blijft zoals hij was.
func (r *Runner) RestoreFrom(ctx context.Context, root, hash string, paths []string) error {
	if !ValidHash(hash) {
		return ErrInvalidRevision
	}

	return r.withPaths(ctx, root, paths, "restore", "--worktree", "--source="+hash)
}
