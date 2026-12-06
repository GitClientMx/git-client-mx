package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// SetSkipWorktree zet of wist het bit skip-worktree van gevolgde bestanden. Met het bit doet git
// alsof het bestand in de werkmap gelijk is aan de index: wijzigingen zijn dan niet te zien en
// komen niet in een commit.
func (r *Runner) SetSkipWorktree(ctx context.Context, root string, paths []string, skip bool) error {
	if len(paths) == 0 {
		return nil
	}
	flag := "--no-skip-worktree"
	if skip {
		flag = "--skip-worktree"
	}

	_, err := r.RunInput(ctx, root, []byte(strings.Join(paths, "\x00")+"\x00"), "update-index", flag, "-z", "--stdin")

	return err
}

// SkippedFiles geeft de bestanden met het bit skip-worktree. In een sparse checkout draagt ook elk
// weggelaten bestand dat bit; daar tellen alleen de bestanden die wel in de werkmap staan.
func (r *Runner) SkippedFiles(ctx context.Context, root string) ([]string, error) {
	out, err := r.Read(ctx, root, "ls-files", "-z", "-t")
	if err != nil {
		return nil, err
	}
	sparse, err := r.Read(ctx, root, "config", "--type=bool", "--default=false", "--get", "core.sparseCheckout")
	if err != nil {
		return nil, err
	}
	onlyPresent := strings.TrimSpace(string(sparse)) == "true"

	var paths []string
	for _, entry := range strings.Split(string(out), "\x00") {
		path, skipped := strings.CutPrefix(entry, "S ")
		if !skipped {
			continue
		}
		if onlyPresent {
			if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(path))); err != nil {
				continue
			}
		}
		paths = append(paths, path)
	}

	return paths, nil
}
