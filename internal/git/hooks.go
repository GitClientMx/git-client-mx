package git

import (
	"context"
	"errors"
	"io/fs"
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
		if hookRuns(filepath.Join(dir, name)) {
			active = append(active, name)
		}
	}

	return active, nil
}

// ActiveHooks geeft alle hooks die in deze repository bestaan en die git zou starten, op naam. Voorbeelden (".sample") en
// bestanden die niet uitvoerbaar zijn tellen niet mee, zoals bij ActiveCommitHooks.
func (r *Runner) ActiveHooks(ctx context.Context, root string) ([]string, error) {
	dir, err := r.HooksDir(ctx, root)
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		// Geen hooks-map: geen hooks.
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var active []string
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".sample") && hookRuns(filepath.Join(dir, entry.Name())) {
			active = append(active, entry.Name())
		}
	}

	return active, nil
}

// hookRuns zegt of het bestand een hook is die git start: een bestand, en buiten Windows uitvoerbaar.
func hookRuns(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}

	return runtime.GOOS == "windows" || info.Mode()&0o111 != 0
}
