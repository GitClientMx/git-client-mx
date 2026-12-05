package git

import (
	"context"
	"strings"
)

// `git stash apply --index` mag niet als de stash iets gestaged heeft én er nu ook iets gestaged is: git
// zet dan eerst de index terug naar HEAD en weigert daarna, zodat het gestagede werk van de gebruiker
// ongestaged achterblijft. In dat geval gaat de stash er zonder --index op, en zet restoreStaged daarna
// zelf in de index wat in de stash gestaged was.

// stagedToRestore zijn de gestagede wijzigingen van stash target die na een apply zonder --index in de
// index moeten; leeg als `apply --index` veilig is. Een pad dat nu in de index al anders is dan waar de
// stash van uitging, blijft zoals het is.
func (r *Runner) stagedToRestore(ctx context.Context, root, target string) ([]TreeChange, error) {
	_, err := r.Read(ctx, root, "diff-index", "--cached", "--quiet", "HEAD", "--")
	switch {
	case err == nil:
		// Niets gestaged: dan kan --index geen werk kwijtraken.
		return nil, nil
	case !isExit(err, 1):
		return nil, err
	}

	out, err := r.Read(ctx, root, "rev-parse", target+"^1", target+"^2")
	if err != nil {
		return nil, err
	}
	parents := strings.Fields(string(out))
	if len(parents) != 2 {
		return nil, ErrInvalidRevision
	}
	changes, err := r.TreeChanges(ctx, root, parents[0], parents[1])
	if err != nil {
		return nil, err
	}

	entries, err := r.indexEntries(ctx, root)
	if err != nil {
		return nil, err
	}
	var restore []TreeChange
	for _, change := range changes {
		if entries[change.Path] == change.Old {
			restore = append(restore, change)
		}
	}

	return restore, nil
}

// indexEntries zijn de bestanden in de index met hun modus en object.
func (r *Runner) indexEntries(ctx context.Context, root string) (map[string]TreeEntry, error) {
	out, err := r.Read(ctx, root, "ls-files", "--stage", "-z")
	if err != nil {
		return nil, err
	}

	entries := map[string]TreeEntry{}
	for _, line := range strings.Split(string(out), "\x00") {
		info, path, found := strings.Cut(line, "\t")
		if fields := strings.Fields(info); found && len(fields) == 3 {
			entries[path] = TreeEntry{Mode: fields[0], Hash: fields[1]}
		}
	}

	return entries, nil
}

// restoreStaged zet de nieuwe kant van changes in de index, zonder de werkmap te raken.
func (r *Runner) restoreStaged(ctx context.Context, root string, changes []TreeChange) error {
	// Eerst de verwijderingen, zodat een map die een bestand wordt (of andersom) niet botst.
	var removed, present []string
	for _, change := range changes {
		if change.New.Hash == "" {
			removed = append(removed, "0 "+strings.Repeat("0", len(change.Old.Hash))+"\t"+change.Path)
		} else {
			present = append(present, change.New.Mode+" "+change.New.Hash+"\t"+change.Path)
		}
	}
	input := []byte(strings.Join(append(removed, present...), "\x00") + "\x00")
	_, err := r.RunInput(ctx, root, input, "update-index", "-z", "--index-info")

	return err
}
