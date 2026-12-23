package git

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Het ongecommitte werk van een werkmap als één geheel: werkmap tegenover HEAD, gestaged of niet, met de niet-gevolgde
// bestanden erbij. Voor wie meekijkt met een agent; Changes houdt gestaged en ongestaged juist uit elkaar.

const (
	// maxCountedUntracked is van hoeveel niet-gevolgde bestanden de regels geteld worden, en maxCountedSize hoe groot zo'n
	// bestand dan mag zijn: de lijst wordt elke paar seconden opgehaald.
	maxCountedUntracked = 200
	maxCountedSize      = 1 << 20
	// binaryProbe is hoeveel bytes van het begin git bekijkt om te zien of een bestand binair is.
	binaryProbe = 8000
)

// UncommittedFiles geeft de bestanden die in de werkmap verschillen van HEAD, op pad, met de telling per bestand. Een bestand
// waarvan de regels niet geteld zijn, staat niet in de telling.
func (r *Runner) UncommittedFiles(ctx context.Context, root string) ([]CommitFile, map[string]LineStat, error) {
	names, err := r.Read(ctx, root, "diff", "-z", "--name-status", "--find-renames", "--no-ext-diff", "HEAD", "--")
	if err != nil {
		return nil, nil, err
	}
	files, err := parseNameStatus(names)
	if err != nil {
		return nil, nil, err
	}
	counts, err := r.Read(ctx, root, "diff", "-z", "--numstat", "--find-renames", "--no-ext-diff", "--no-textconv", "HEAD", "--")
	if err != nil {
		return nil, nil, err
	}
	_, stats, err := parseNumstatFiles(counts)
	if err != nil {
		return nil, nil, err
	}

	untracked, err := r.untracked(ctx, root)
	if err != nil {
		return nil, nil, err
	}
	for i, path := range untracked {
		// Uit de index gehaald maar nog aanwezig: dat staat er al als verwijderd.
		if slices.ContainsFunc(files, func(f CommitFile) bool { return f.Path == path }) {
			continue
		}
		files = append(files, CommitFile{Path: path, Change: ChangeAdded})
		if i < maxCountedUntracked {
			if stat, ok := countLines(filepath.Join(root, filepath.FromSlash(path))); ok {
				stats[path] = stat
			}
		}
	}
	slices.SortFunc(files, func(a, b CommitFile) int { return strings.Compare(a.Path, b.Path) })

	return files, stats, nil
}

// UncommittedDiff geeft de diff van één bestand uit UncommittedFiles.
func (r *Runner) UncommittedDiff(ctx context.Context, root, path, origPath string, opts DiffOptions) (FileDiff, error) {
	untracked, err := r.untracked(ctx, root, path)
	if err != nil {
		return FileDiff{}, err
	}
	if slices.Contains(untracked, path) {
		if tracked, err := r.Read(ctx, root, "ls-tree", "--name-only", "HEAD", "--", path); err == nil && len(tracked) == 0 {
			return r.DiffUntracked(ctx, root, path)
		}
	}

	args := append([]string{"diff"}, opts.args()...)
	args = append(args, "HEAD", "--", path)
	if origPath != "" {
		args = append(args, origPath)
	}

	return r.diffOne(ctx, root, args, false)
}

// untracked zijn de niet-gevolgde bestanden die git niet negeert, in heel root of alleen onder paths.
func (r *Runner) untracked(ctx context.Context, root string, paths ...string) ([]string, error) {
	out, err := r.Read(ctx, root, append([]string{"ls-files", "--others", "--exclude-standard", "-z", "--"}, paths...)...)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(strings.Split(string(out), "\x00"), func(path string) bool { return path == "" }), nil
}

// countLines telt de regels van een gewoon bestand als toegevoegd; false als het te groot is, geen gewoon bestand, of niet te lezen.
func countLines(file string) (LineStat, bool) {
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxCountedSize {
		return LineStat{}, false
	}
	f, err := os.Open(file)
	if err != nil {
		return LineStat{}, false
	}
	defer func() { _ = f.Close() }()
	// Een agent kan intussen doorschrijven: nooit meer lezen dan de grens.
	data, err := io.ReadAll(io.LimitReader(f, maxCountedSize))
	if err != nil {
		return LineStat{}, false
	}
	if bytes.IndexByte(data[:min(len(data), binaryProbe)], 0) >= 0 {
		return LineStat{Binary: true}, true
	}
	lines := bytes.Count(data, []byte{'\n'})
	if len(data) > 0 && data[len(data)-1] != '\n' {
		lines++
	}

	return LineStat{Added: lines}, true
}
