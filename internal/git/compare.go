package git

import (
	"context"
	"strconv"
)

// Twee refs vergelijken (ROADMAP 28): de commits van een bereik in pagina's, en de bestanden en
// diffs tussen twee willekeurige commits. Alles werkt op hashes: de service lost de namen die de
// gebruiker koos één keer op (ResolveCommit), zodat alle pagina's over dezelfde commits gaan, ook
// als een branch intussen verschuift.

// RangeLog geeft de commits die in to zitten en niet in from (`from..to`), de nieuwste eerst en in
// date-order, zoals Log: kinderen voor hun ouders, met merges en met de refs die ernaar wijzen.
// Skip en limit maken er pagina's van; limit 0 is geen grens.
func (r *Runner) RangeLog(ctx context.Context, root, from, to string, skip, limit int) ([]Commit, error) {
	if !ValidHash(from) || !ValidHash(to) {
		return nil, ErrInvalidRevision
	}

	args := []string{"log", "--date-order", "--decorate=full", "--format=" + logFormat}
	if skip > 0 {
		args = append(args, "--skip="+strconv.Itoa(skip))
	}
	if limit > 0 {
		args = append(args, "--max-count="+strconv.Itoa(limit))
	}
	args = append(args, "--end-of-options", from+".."+to, "--")

	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return nil, err
	}

	return parseCommits(out)
}

// TreeFiles geeft de bestanden die verschillen tussen de commits from en to, met hernoemingen,
// zoals `git diff from to`.
func (r *Runner) TreeFiles(ctx context.Context, root, from, to string) ([]CommitFile, error) {
	if !ValidHash(from) || !ValidHash(to) {
		return nil, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "diff-tree", "-r", "-z", "--name-status", "--find-renames", "--no-commit-id", "--end-of-options", from, to)
	if err != nil {
		return nil, err
	}

	return parseNameStatus(out)
}

// TreeStat telt wat er verschilt tussen de commits from en to: dezelfde bestanden als TreeFiles,
// met de toegevoegde en verwijderde regels. Een binair bestand telt als bestand, zonder regels.
func (r *Runner) TreeStat(ctx context.Context, root, from, to string) (DiffStat, error) {
	stat, _, err := r.TreeFileStats(ctx, root, from, to)

	return stat, err
}

// TreeFileStats is TreeStat met ook de telling per bestand, op het (nieuwe) pad: voor de staafjes
// in de bestandenlijst. Eén aanroep van git voor beide.
func (r *Runner) TreeFileStats(ctx context.Context, root, from, to string) (DiffStat, map[string]LineStat, error) {
	if !ValidHash(from) || !ValidHash(to) {
		return DiffStat{}, nil, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "diff-tree", "-r", "-z", "--numstat", "--find-renames", "--no-commit-id", "--end-of-options", from, to)
	if err != nil {
		return DiffStat{}, nil, err
	}

	return parseNumstatFiles(out)
}

// TreeFileDiff geeft de diff van één bestand tussen de commits from en to; bij een hernoeming met
// het oude pad erbij, zodat git de twee aan elkaar koppelt.
func (r *Runner) TreeFileDiff(ctx context.Context, root, from, to, path, origPath string, opts DiffOptions) (FileDiff, error) {
	if !ValidHash(from) || !ValidHash(to) {
		return FileDiff{}, ErrInvalidRevision
	}

	args := append([]string{"diff-tree", "-p", "-r", "--no-commit-id"}, opts.args()...)
	args = append(args, "--end-of-options", from, to, "--", path)
	if origPath != "" {
		args = append(args, origPath)
	}

	return r.diffOne(ctx, root, args, false)
}
