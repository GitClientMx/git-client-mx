package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ExportCommit zet de bestanden van commit in de nieuwe map dir, zoals een checkout ze zou neerzetten
// (met filters als LFS en regeleinden, uitvoerbare bestanden en symlinks), maar zonder iets aan de
// repository te veranderen: geen werkmap, geen index, geen HEAD. Het gebruikt een eigen tijdelijke
// index (`GIT_INDEX_FILE`) en `git checkout-index --prefix`. Submodules zijn lege mappen, zoals bij een
// verse checkout. Voor een bisect met `--no-checkout`, waar de werkmap niet op de te testen commit staat.
//
// dir moet er niet zijn of leeg zijn, en een absoluut pad. Er komt geen .git in.
func (r *Runner) ExportCommit(ctx context.Context, root, commit, dir string) error {
	if !ValidHash(commit) {
		return ErrInvalidRevision
	}
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("git export: path must be absolute: %s", dir)
	}
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		return fmt.Errorf("git export: %s is not empty", dir)
	}

	// De index komt naast de map, niet erin: hij hoort niet bij wat getest wordt.
	index, err := os.CreateTemp("", "git-client-mx-index-")
	if err != nil {
		return err
	}
	indexPath := index.Name()
	_ = index.Close() //nolint:errcheck // Alleen de naam is nodig; git schrijft de index zelf.
	// Een leeg bestand is geen index: git maakt hem zelf aan.
	if err := os.Remove(indexPath); err != nil {
		return err
	}
	defer os.Remove(indexPath) //nolint:errcheck // Tijdelijk bestand; opruimen is een gunst.

	env := []string{"GIT_INDEX_FILE=" + indexPath}
	if _, err := r.runEnv(ctx, root, false, nil, indexArgs("read-tree", "--end-of-options", commit), env); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	prefix := strings.TrimRight(filepath.ToSlash(dir), "/") + "/"
	_, err = r.runEnv(ctx, root, false, nil, indexArgs("checkout-index", "--all", "--prefix="+prefix), env)

	return err
}
