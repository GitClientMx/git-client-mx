package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"git-client-mx/internal/git"
	"git-client-mx/internal/repo"
)

// Een bestand uit de werkmap bewerken in Browse files. Alleen een gewoon bestand dat git volgt: zo komt er niets in .git
// terecht, en niets via een link buiten de repository. Opslaan weigert als het bestand intussen anders is, en kan met
// Ongedaan maken terug. De editor slaat vanzelf op; WatchFile meldt wat anderen intussen aan het open bestand doen.

// EventFileChanged meldt dat het bestand dat met WatchFile gevolgd wordt, op schijf veranderde. De data is een FileChanged.
const EventFileChanged = "browse:file-changed"

// FileChanged zegt welk bestand veranderde.
type FileChanged struct {
	Root string `json:"root"`
	Path string `json:"path"`
}

// WatchFilesWith laat browse met notifier melden dat een gevolgd bestand veranderde.
func WatchFilesWith(browse *BrowseService, notifier Notifier) {
	browse.notifier = notifier
}

// WatchFile volgt bestand path in de werkmap van root; wat eerder gevolgd werd, vervalt. Er is één editor.
func (s *BrowseService) WatchFile(ctx context.Context, root, path string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	full, _, err := s.editable(ctx, root, path)
	if err != nil {
		return err
	}

	notifier := notifierOrSilent(s.notifier)
	watcher, err := repo.WatchFile(full, repo.DefaultDebounce, func() {
		notifier.Emit(EventFileChanged, FileChanged{Root: root, Path: path})
	})
	if err != nil {
		return toError(err)
	}

	s.swapWatch(root, path, watcher)

	return nil
}

// UnwatchFile stopt met het volgen van path, als dat nog het gevolgde bestand is: een late afmelding van het vorige bestand
// mag het nieuwe niet loslaten.
func (s *BrowseService) UnwatchFile(root, path string) {
	s.watchMu.Lock()
	var previous *repo.FileWatcher
	if s.watched == (FileChanged{Root: root, Path: path}) {
		previous, s.watcher, s.watched = s.watcher, nil, FileChanged{}
	}
	s.watchMu.Unlock()

	previous.Close()
}

func (s *BrowseService) swapWatch(root, path string, watcher *repo.FileWatcher) {
	s.watchMu.Lock()
	previous := s.watcher
	s.watcher, s.watched = watcher, FileChanged{Root: root, Path: path}
	s.watchMu.Unlock()

	previous.Close()
}

// utf8BOM staat voor sommige bestanden; de editor ziet hem niet, opslaan zet hem terug.
const utf8BOM = "\ufeff"

// WorkingContent is een bestand zoals het nu in de werkmap staat.
type WorkingContent struct {
	Path string `json:"path"`
	// Text is de inhoud zonder BOM; leeg als het bestand niet te bewerken is.
	Text string `json:"text"`
	// Version hoort bij deze inhoud; Save wil hem terug.
	Version string `json:"version"`
	// Binary (ook: geen geldige UTF-8) en TooLarge leggen uit waarom er niets te bewerken is.
	Binary   bool `json:"binary"`
	TooLarge bool `json:"tooLarge"`
}

// WorkingFile geeft de tekst van bestand path uit de werkmap van root, om te bewerken.
func (s *BrowseService) WorkingFile(ctx context.Context, root, path string) (WorkingContent, error) {
	if err := s.workspace.require(root); err != nil {
		return WorkingContent{}, err
	}
	full, info, err := s.editable(ctx, root, path)
	if err != nil {
		return WorkingContent{}, err
	}

	content := WorkingContent{Path: path}
	if info.Size() > MaxBrowseFileBytes {
		content.TooLarge = true

		return content, nil
	}

	data, err := os.ReadFile(full)
	if err != nil {
		return WorkingContent{}, toError(err)
	}
	// Ongeldige UTF-8 zou bij het opslaan als vervangtekens terugkomen.
	if git.IsBinaryContent(data) || !utf8.Valid(data) {
		content.Binary = true

		return content, nil
	}
	content.Text = strings.TrimPrefix(string(data), utf8BOM)
	content.Version = contentVersion(data)

	return content, nil
}

// SaveFile schrijft text naar bestand path in de werkmap. version is die van WorkingFile (of van de vorige SaveFile); staat
// er intussen iets anders, dan blijft het bestand zoals het is (stale_file). Het resultaat is de nieuwe inhoud.
func (s *BrowseService) SaveFile(ctx context.Context, root, path, text, version string) (WorkingContent, error) {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return WorkingContent{}, err
	}
	defer release()

	full, _, err := s.editable(ctx, root, path)
	if err != nil {
		return WorkingContent{}, err
	}
	current, err := os.ReadFile(full)
	if err != nil {
		return WorkingContent{}, toError(err)
	}
	if contentVersion(current) != version {
		return WorkingContent{}, &Error{Code: CodeStaleFile, Detail: path}
	}

	text = strings.TrimPrefix(text, utf8BOM)
	data := []byte(text)
	if strings.HasPrefix(string(current), utf8BOM) {
		data = []byte(utf8BOM + text)
	}
	if len(data) > MaxBrowseFileBytes {
		return WorkingContent{}, invalidArgument("the file is too large to save here")
	}

	files, undoErr := s.workspace.snapshot(ctx, root, []string{path})
	if err := replaceFile(full, data); err != nil {
		return WorkingContent{}, toError(err)
	}
	if undoErr == nil {
		s.workspace.afterSnapshot(ctx, root, files)
		s.workspace.recordEdit(ctx, root, undoRecord{Kind: UndoRestoreSnapshot, Title: "Edited \"" + path + "\"", Files: files})
	}

	return WorkingContent{Path: path, Text: text, Version: contentVersion(data)}, nil
}

// editable geeft het volle pad van path als het te bewerken is: gevolgd door git, een gewoon bestand, en zonder link in
// een van de mappen ervoor.
func (s *BrowseService) editable(ctx context.Context, root, path string) (string, os.FileInfo, error) {
	if err := validPath(path); err != nil {
		return "", nil, err
	}
	tracked, err := s.workspace.git.TrackedExactly(ctx, root, path)
	if err != nil {
		return "", nil, toError(err)
	}
	if !tracked {
		return "", nil, &Error{Code: CodeNotFound, Detail: path}
	}

	full := root
	var info os.FileInfo
	parts := strings.Split(path, "/")
	for i, part := range parts {
		full = filepath.Join(full, part)
		if info, err = os.Lstat(full); err != nil {
			return "", nil, &Error{Code: CodeNotFound, Detail: path}
		}
		last := i == len(parts)-1
		if (last && !info.Mode().IsRegular()) || (!last && !info.IsDir()) {
			return "", nil, invalidArgument("only a regular file can be edited, not a link or a file behind a link")
		}
	}

	return full, info, nil
}

func contentVersion(data []byte) string {
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}
