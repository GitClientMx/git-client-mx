package services

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"unicode/utf8"
)

// Kept out (Your work-dossier, B2): bestanden die de gebruiker bewust buiten zijn commits houdt, zoals een lokaal
// configuratiebestand of een proefscript. Het dossier toont ze apart en rekent ze niet mee als "vergeten". Ze worden
// per repository onthouden in <gemeenschappelijke .git>/git-client-mx/kept-out.json, dus nooit in een commit of een push,
// net als de vinkjes van de leesvolgorde (read_order.go). Het bestand wordt nooit gestaged of verborgen: het is alleen
// een aantekening van de gebruiker.

// maxKeptOut is hoeveel bestanden een repository hoogstens buiten de commits houdt.
const maxKeptOut = 1000

// keptOutFile is wat er in het bestand staat.
type keptOutFile struct {
	Paths []string `json:"paths"`
}

// KeptOutService bewaart de bestanden die buiten de commit blijven.
type KeptOutService struct {
	workspace *Workspace
	mu        sync.Mutex
}

// NewKeptOutService maakt de service.
func NewKeptOutService(workspace *Workspace) *KeptOutService {
	return &KeptOutService{workspace: workspace}
}

// List geeft de bestanden die in deze repository bewust buiten de commit blijven, op pad gesorteerd.
func (s *KeptOutService) List(ctx context.Context, root string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	file, _, err := s.readLocked(ctx, root)
	if err != nil {
		return nil, err
	}

	return file.Paths, nil
}

// Set zet een bestand op de lijst of haalt het eraf. Een pad dat er al staat (of niet staat) is geen fout.
func (s *KeptOutService) Set(ctx context.Context, root, filePath string, kept bool) error {
	if filePath == "" || utf8.RuneCountInString(filePath) > maxLocalPath {
		return invalidArgument("the file is missing")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	file, place, err := s.readLocked(ctx, root)
	if err != nil {
		return err
	}

	index, found := slices.BinarySearch(file.Paths, filePath)

	switch {
	case kept && found, !kept && !found:
		return nil
	case kept:
		if len(file.Paths) >= maxKeptOut {
			return invalidArgument("a repository keeps at most 1000 files out of its commits")
		}
		file.Paths = slices.Insert(file.Paths, index, filePath)
	default:
		file.Paths = slices.Delete(file.Paths, index, index+1)
	}

	return writeJSONFile(place, file)
}

// readLocked leest de lijst; zonder bestand is hij leeg. s.mu is al genomen.
func (s *KeptOutService) readLocked(ctx context.Context, root string) (keptOutFile, reviewPlace, error) {
	if err := s.workspace.require(root); err != nil {
		return keptOutFile{}, reviewPlace{}, err
	}

	_, common, err := s.workspace.git.GitDirs(ctx, root)
	if err != nil {
		return keptOutFile{}, reviewPlace{}, toError(err)
	}

	place := reviewPlace{path: filepath.Join(common, "git-client-mx", "kept-out.json")}
	file := keptOutFile{Paths: []string{}}

	data, err := os.ReadFile(place.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return file, place, nil
	case err != nil:
		return file, place, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	// Een stuk bestand is geen reden het dossier te weigeren; de gebruiker begint opnieuw.
	if err := json.Unmarshal(data, &file); err != nil || file.Paths == nil {
		file = keptOutFile{Paths: []string{}}
	}
	slices.Sort(file.Paths)

	return file, place, nil
}
