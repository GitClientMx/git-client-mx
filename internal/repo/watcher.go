// Package repo houdt de geopende repositories in de gaten.
package repo

import (
	"errors"
	"io/fs"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// DefaultDebounce is hoe lang de watcher na de laatste wijziging wacht voordat hij meldt. git
// schrijft bij één actie vaak meerdere bestanden kort na elkaar.
const DefaultDebounce = 250 * time.Millisecond

// Watcher meldt wanneer git-metadata van een repository verandert: de index, HEAD en de refs.
// Dat dekt stagen, committen, wisselen van branch en fetchen, ook vanuit de terminal.
//
// Wijzigingen in de werkmap zelf ziet de watcher niet: daarvoor zou hij de hele werkmap
// recursief moeten volgen, en dat kan fsnotify nog niet. De frontend ververst daarom ook als
// het venster de focus krijgt.
type Watcher struct {
	onChange func(root string)
	debounce time.Duration

	mu sync.Mutex
	// sessions zijn de gevolgde repositories, op hun hoofdmap.
	sessions map[string]*session
}

type session struct {
	fsw  *fsnotify.Watcher
	done chan struct{}
	wg   sync.WaitGroup
}

// NewWatcher maakt een Watcher die onChange aanroept met de hoofdmap van de repository.
func NewWatcher(onChange func(root string), debounce time.Duration) *Watcher {
	return &Watcher{onChange: onChange, debounce: debounce, sessions: map[string]*session{}}
}

// Watch volgt de repository in root, naast de andere die al gevolgd worden. Werd root al gevolgd,
// dan begint dat opnieuw. gitDir en commonDir komen van git.Runner.GitDirs.
func (w *Watcher) Watch(root, gitDir, commonDir string) error {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}

	gitDir, commonDir = filepath.FromSlash(gitDir), filepath.FromSlash(commonDir)

	// De .git-map zelf (HEAD, index, packed-refs, MERGE_HEAD), en de gedeelde map als dat een
	// andere is.
	dirs := []string{gitDir}
	if commonDir != gitDir {
		dirs = append(dirs, commonDir)
	}
	// De refs, inclusief submappen: een branch als feature/x is het bestand refs/heads/feature/x.
	for _, refs := range []string{"heads", "remotes", "tags"} {
		dirs = append(dirs, subdirectories(filepath.Join(commonDir, "refs", refs))...)
	}

	for _, dir := range dirs {
		if err := fsw.Add(dir); err != nil {
			fsw.Close() //nolint:errcheck,gosec // De fout van Add is de fout die telt.
			return err
		}
	}

	s := &session{fsw: fsw, done: make(chan struct{})}
	s.wg.Add(1)
	go w.loop(root, s)

	w.mu.Lock()
	previous := w.sessions[root]
	w.sessions[root] = s
	w.mu.Unlock()

	previous.stop()

	return nil
}

// Stop laat de repository in root los.
func (w *Watcher) Stop(root string) {
	w.mu.Lock()
	previous := w.sessions[root]
	delete(w.sessions, root)
	w.mu.Unlock()

	previous.stop()
}

// StopAll laat alle repositories los, bij het afsluiten van de app.
func (w *Watcher) StopAll() {
	w.mu.Lock()
	sessions := w.sessions
	w.sessions = map[string]*session{}
	w.mu.Unlock()

	for _, s := range sessions {
		s.stop()
	}
}

func (s *session) stop() {
	if s == nil {
		return
	}

	close(s.done)
	s.wg.Wait()
	s.fsw.Close() //nolint:errcheck,gosec // Bij opruimen valt er niets meer te doen.
}

func (w *Watcher) loop(root string, s *session) {
	defer s.wg.Done()

	timer := time.NewTimer(w.debounce)
	timer.Stop()
	defer timer.Stop()

	for {
		select {
		case <-s.done:
			return
		case event, ok := <-s.fsw.Events:
			if !ok {
				return
			}
			if ignored(event.Name) {
				continue
			}
			// Een nieuwe map onder refs (een branch als feature/x) moet ook gevolgd worden.
			if event.Has(fsnotify.Create) && isRefsDir(event.Name) {
				for _, dir := range subdirectories(event.Name) {
					s.fsw.Add(dir) //nolint:errcheck,gosec // Een gemiste submap kost hooguit een verversing.
				}
			}
			timer.Reset(w.debounce)
		case err, ok := <-s.fsw.Errors:
			if !ok {
				return
			}
			slog.Warn("repository watcher", "root", root, "error", err)
		case <-timer.C:
			w.onChange(root)
		}
	}
}

// ignored zegt of een wijziging niets betekent voor wat de app toont. Een .lock-bestand bestaat
// alleen zolang git schrijft; het eigenlijke bestand verandert daarna ook.
func ignored(name string) bool {
	return strings.HasSuffix(name, ".lock")
}

func isRefsDir(name string) bool {
	return strings.Contains(filepath.ToSlash(name), "/refs/")
}

// subdirectories geeft dir en alle mappen eronder; niets als dir niet bestaat.
func subdirectories(dir string) []string {
	var dirs []string

	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			dirs = append(dirs, path)
		}

		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("repository watcher", "dir", dir, "error", err)
	}

	return dirs
}
