package git

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Git schrijft soms over een bestand heen zonder iets te zeggen: een genegeerd bestand bij een reset, of een bestand dat de
// plaats van een map innam bij een restore. FileInWay kijkt dat vooraf na.

// FileInWay zegt of op de plek van een van written, of op de weg ernaartoe, een bestand staat dat niet vooraf verdwijnt.
// Alleen wat in goes staat verdwijnt of is al elders bewaard. Paden zijn relatief aan root, met /.
func FileInWay(root string, written, goes []string) bool {
	var leaving []fs.FileInfo
	for _, path := range goes {
		if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(path))); err == nil {
			leaving = append(leaving, info)
		}
	}
	// SameFile en niet de naam: op een bestandssysteem zonder hoofdlettergevoel is een hernoeming van
	// alleen hoofdletters hetzelfde bestand.
	leaves := func(info fs.FileInfo) bool {
		return slices.ContainsFunc(leaving, func(other fs.FileInfo) bool { return os.SameFile(info, other) })
	}

	return slices.ContainsFunc(written, func(path string) bool { return occupied(root, path, leaves) })
}

// occupied zegt of er op de weg naar path, of op path zelf, een bestand staat dat niet verdwijnt.
func occupied(root, path string, leaves func(fs.FileInfo) bool) bool {
	parts := strings.Split(path, "/")
	full := root
	for _, part := range parts {
		full = filepath.Join(full, part)
		info, err := os.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) {
			return false
		}
		if err != nil {
			return true
		}
		if !info.IsDir() {
			return !leaves(info)
		}
	}

	// Op de plek van het bestand staat een map: alles erin moet verdwijnen.
	return holdsOther(full, leaves)
}

// holdsOther zegt of in dir een bestand staat dat niet verdwijnt.
func holdsOther(dir string, leaves func(fs.FileInfo) bool) bool {
	err := filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !leaves(info) {
			return fs.ErrExist
		}

		return nil
	})

	return err != nil
}
