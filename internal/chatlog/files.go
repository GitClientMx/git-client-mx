package chatlog

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// storedFile is een bewaard bestand, voor het opruimen.
type storedFile struct {
	name     string
	size     int64
	modified time.Time
}

// list geeft de bewaarde .json-bestanden in dir, de nieuwste eerst; een map die er niet is, is leeg.
func list(dir string) ([]storedFile, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var files []storedFile
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, storedFile{name: entry.Name(), size: info.Size(), modified: info.ModTime()})
	}

	slices.SortStableFunc(files, func(a, b storedFile) int { return cmp.Compare(b.modified.UnixNano(), a.modified.UnixNano()) })

	return files, nil
}

// prune houdt in dir hoogstens count bestanden en bytes over, en wist de oudste eerst. Mislukken is niet erg: de
// volgende keer gaat het opnieuw.
func prune(dir string, count int, bytes int64) {
	files, err := list(dir)
	if err != nil {
		return
	}

	var total int64
	for i, file := range files {
		total += file.size
		if i < count && total <= bytes {
			continue
		}
		if err := os.Remove(filepath.Join(dir, file.name)); err != nil {
			return
		}
	}
}

// removeAll wist de bewaarde bestanden in dir.
func removeAll(dir string) error {
	files, err := list(dir)
	if err != nil {
		return err
	}

	for _, file := range files {
		if err := os.Remove(filepath.Join(dir, file.name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}

	return nil
}

// writeFile schrijft via een tijdelijk bestand, alleen leesbaar voor de gebruiker.
func writeFile(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), "write-*.tmp")
	if err != nil {
		return err
	}

	_, writeErr := tmp.Write(content)
	closeErr := tmp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}

	if err := os.Rename(tmp.Name(), path); err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}

	return nil
}

func readJSON(path string, into any) error {
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	return json.Unmarshal(content, into)
}
