package services

import (
	"os"
	"path/filepath"
)

// joinInRoot geeft het volledige pad van path (relatief, met /) in root, op voorwaarde dat de mappen
// erboven na het volgen van symlinks binnen root blijven. filepath.Join(root, pad) volgt een symlink
// in een map van het pad stilzwijgend: staat "data" als symlink naar een map buiten de repository,
// dan raakt "data/x" een bestand daarbuiten. Git zelf noemt geen pad door een symlink, maar een
// bewaard pad (undo, snapshot) kan oud zijn: de werkmap verandert sindsdien.
//
// Het laatste deel van het pad wordt niet gevolgd: een symlink als bestand blijft een symlink, en
// Remove verwijdert alleen de link. Wie schrijft, controleert zelf dat het bestand geen symlink is.
func joinInRoot(root, path string) (string, error) {
	if err := validPath(path); err != nil {
		return "", err
	}

	full := filepath.Join(root, filepath.FromSlash(path))

	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}

	// De diepste map boven het pad die er is; wat ontbreekt, kan nog geen symlink zijn.
	dir := filepath.Dir(full)
	for {
		if _, err := os.Lstat(dir); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(realRoot, realDir)
	// IsLocal(".") is waar: de map is de root zelf.
	if err != nil || !filepath.IsLocal(rel) {
		return "", invalidArgument("path leaves the repository through a symlink: " + path)
	}

	return full, nil
}
