package git

import (
	"context"
	"fmt"
	"strings"
)

// CommitFile is een bestand dat een commit wijzigt.
type CommitFile struct {
	Path string
	// OrigPath is het oude pad bij een hernoeming of kopie.
	OrigPath string
	Change   ChangeKind
}

// CommitFiles geeft de bestanden die commit hash wijzigt ten opzichte van zijn eerste ouder;
// zonder ouders (de eerste commit) is alles nieuw. Bij een merge is dat wat de merge in de
// branch bracht, net als bij `git log --first-parent`.
func (r *Runner) CommitFiles(ctx context.Context, root, hash string, parents []string) ([]CommitFile, error) {
	options, revisions, err := commitRange(hash, parents)
	if err != nil {
		return nil, err
	}

	args := append([]string{"diff-tree", "-r", "-z", "--name-status", "--find-renames", "--no-commit-id"}, options...)
	args = append(args, "--end-of-options")
	args = append(args, revisions...)
	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return nil, err
	}

	return parseNameStatus(out)
}

// CommitDiff geeft de diff van één bestand in commit hash, ten opzichte van de eerste ouder.
func (r *Runner) CommitDiff(ctx context.Context, root, hash string, parents []string, path, origPath string) (FileDiff, error) {
	return r.CommitDiffWith(ctx, root, hash, parents, path, origPath, DiffOptions{})
}

// CommitDiffWith is CommitDiff met opties.
func (r *Runner) CommitDiffWith(ctx context.Context, root, hash string, parents []string, path, origPath string, opts DiffOptions) (FileDiff, error) {
	options, revisions, err := commitRange(hash, parents)
	if err != nil {
		return FileDiff{}, err
	}

	args := append([]string{"diff-tree", "-p", "-r", "--no-commit-id"}, opts.args()...)
	args = append(args, options...)
	args = append(args, "--end-of-options")
	args = append(args, revisions...)
	args = append(args, "--", path)
	if origPath != "" {
		args = append(args, origPath)
	}

	return r.diffOne(ctx, root, args, false)
}

// Parents geeft de ouders van commit hash.
func (r *Runner) Parents(ctx context.Context, root, hash string) ([]string, error) {
	if !ValidHash(hash) {
		return nil, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "rev-list", "--parents", "--max-count=1", "--end-of-options", hash)
	if err != nil {
		return nil, err
	}

	// "<hash> <ouder> <ouder>..."
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return nil, fmt.Errorf("git rev-list: no output for %s", hash)
	}

	return fields[1:], nil
}

// commitRange geeft de opties en revisies voor diff-tree: eerste ouder en commit, of --root met
// alleen de commit als die geen ouders heeft. De opties horen vóór --end-of-options, de revisies
// erna.
func commitRange(hash string, parents []string) (options, revisions []string, err error) {
	if !ValidHash(hash) {
		return nil, nil, ErrInvalidRevision
	}
	if len(parents) == 0 {
		return []string{"--root"}, []string{hash}, nil
	}
	if !ValidHash(parents[0]) {
		return nil, nil, ErrInvalidRevision
	}

	return nil, []string{parents[0], hash}, nil
}

// parseNameStatus leest `--name-status -z`: "M\0pad\0", of "R100\0oud\0nieuw\0".
func parseNameStatus(out []byte) ([]CommitFile, error) {
	var files []CommitFile

	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	for i := 0; i < len(fields); i++ {
		status := fields[i]
		if status == "" {
			continue
		}

		switch status[0] {
		case 'R', 'C':
			if i+2 >= len(fields) {
				return nil, fmt.Errorf("git diff-tree: unexpected output near %q", status)
			}
			files = append(files, CommitFile{OrigPath: fields[i+1], Path: fields[i+2], Change: changeKind(status[0])})
			i += 2
		default:
			if i+1 >= len(fields) {
				return nil, fmt.Errorf("git diff-tree: unexpected output near %q", status)
			}
			files = append(files, CommitFile{Path: fields[i+1], Change: changeKind(status[0])})
			i++
		}
	}

	return files, nil
}
