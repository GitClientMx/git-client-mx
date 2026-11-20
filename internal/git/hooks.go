package git

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// commitHooks zijn de hooks die een commit kunnen tegenhouden, in de volgorde waarin git ze draait.
var commitHooks = []string{"pre-commit", "prepare-commit-msg", "commit-msg", "pre-merge-commit"}

// HooksDir geeft de map waar git de hooks zoekt: core.hooksPath als die is ingesteld (ook relatief aan de
// repository, zoals husky en lefthook doen), anders .git/hooks (van de gedeelde .git bij een worktree).
func (r *Runner) HooksDir(ctx context.Context, root string) (string, error) {
	out, err := r.Read(ctx, root, "rev-parse", "--git-path", "hooks")
	if err != nil {
		return "", err
	}

	dir := strings.TrimSpace(string(out))
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}

	return filepath.Clean(dir), nil
}

// ActiveCommitHooks geeft de hooks die een commit kunnen tegenhouden en die in deze repository bestaan, in
// de volgorde waarin git ze draait. Een bestand dat niet uitvoerbaar is, telt niet (git slaat het over en
// waarschuwt), behalve op Windows, waar git de bestanden zelf uitvoert; een voorbeeld (".sample") ook niet.
func (r *Runner) ActiveCommitHooks(ctx context.Context, root string) ([]string, error) {
	dir, err := r.HooksDir(ctx, root)
	if err != nil {
		return nil, err
	}

	var active []string
	for _, name := range commitHooks {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.IsDir() {
			continue
		}
		if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
			continue
		}
		active = append(active, name)
	}

	return active, nil
}
