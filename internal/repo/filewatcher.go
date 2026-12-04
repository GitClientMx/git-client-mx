package repo

import (
	"log/slog"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
)

// FileWatcher meldt wanneer één bestand verandert, ook als het vervangen of verwijderd wordt. Dat is voor het bestand dat
// open staat in de editor; de Watcher van een repository volgt de werkmap niet.
type FileWatcher struct {
	fsw  *fsnotify.Watcher
	done chan struct{}
}

// WatchFile roept onChange aan na een wijziging in bestand full, tot Close. Gevolgd wordt de map eromheen: wie een bestand
// opslaat met een rename, vervangt het bestand zelf, en een watch daarop zou dan niets meer zien.
func WatchFile(full string, debounce time.Duration, onChange func()) (*FileWatcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if err := fsw.Add(filepath.Dir(full)); err != nil {
		fsw.Close() //nolint:errcheck,gosec // De fout van Add is de fout die telt.
		return nil, err
	}

	w := &FileWatcher{fsw: fsw, done: make(chan struct{})}
	go w.loop(filepath.Base(full), debounce, onChange)

	return w, nil
}

// Close stopt het volgen; daarna komt er geen melding meer. Op nil doet het niets.
func (w *FileWatcher) Close() {
	if w == nil {
		return
	}

	w.fsw.Close() //nolint:errcheck,gosec // Bij opruimen valt er niets meer te doen.
	<-w.done
}

func (w *FileWatcher) loop(name string, debounce time.Duration, onChange func()) {
	defer close(w.done)

	timer := time.NewTimer(debounce)
	timer.Stop()
	defer timer.Stop()

	for {
		select {
		case event, ok := <-w.fsw.Events:
			if !ok {
				return
			}
			if filepath.Base(event.Name) == name {
				timer.Reset(debounce)
			}
		case err, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
			slog.Warn("file watcher", "file", name, "error", err)
		case <-timer.C:
			onChange()
		}
	}
}
