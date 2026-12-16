package services

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

// Head beschrijft waar HEAD naar wijst.
type Head struct {
	// Branch is leeg als HEAD detached is.
	Branch string `json:"branch"`
	// Commit is leeg zolang de branch nog geen commits heeft.
	Commit   string `json:"commit"`
	Detached bool   `json:"detached"`
	Unborn   bool   `json:"unborn"`
}

// Repository is een geopende werkmap.
type Repository struct {
	// Root is het absolute pad naar de hoofdmap van de werkmap.
	Root string `json:"root"`
	// Name is de naam van die map, voor in de titel en de zijbalk.
	Name string `json:"name"`
	Head Head   `json:"head"`
	// UntrustedConfig zijn de instellingen in de eigen config van de repository waarmee git een programma start en
	// die de gebruiker nog niet vertrouwt (zie RepositoryService.TrustConfig). Zolang er iets staat, haalt de app
	// niet vanzelf op.
	UntrustedConfig []RiskyConfig `json:"untrustedConfig"`
}

// RecentRepository is een eerder geopende repository.
type RecentRepository struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	OpenedAt time.Time `json:"openedAt"`
	// Exists is onwaar als de map er niet meer is, bijvoorbeeld na verplaatsen.
	Exists bool `json:"exists"`
}

// RecentStore bewaart de recente repositories; zie settings.Store.
type RecentStore interface {
	Recent() ([]settings.Recent, error)
	AddRecent(path, name string, openedAt time.Time) error
	RemoveRecent(path string) error
}

// Watcher meldt wijzigingen in een geopende repository; zie repo.Watcher.
type Watcher interface {
	Watch(root, gitDir, commonDir string) error
	Stop(root string)
}

// RepositoryService opent en sluit repositories en onthoudt de recente.
type RepositoryService struct {
	workspace *Workspace
	recent    RecentStore
	watcher   Watcher
}

// NewRepositoryService maakt een RepositoryService. watcher mag nil zijn.
func NewRepositoryService(workspace *Workspace, recent RecentStore, watcher Watcher) *RepositoryService {
	return &RepositoryService{workspace: workspace, recent: recent, watcher: watcher}
}

// Open opent de werkmap waar path in ligt. path mag ook een submap zijn.
func (s *RepositoryService) Open(ctx context.Context, path string) (Repository, error) {
	// De frontend is geen vertrouwde partij: een relatief pad zou afhangen van de map waarin
	// de app toevallig gestart is.
	if path == "" || !filepath.IsAbs(path) {
		return Repository{}, invalidArgument("path must be absolute")
	}

	runner := s.workspace.git

	root, err := runner.Toplevel(ctx, filepath.Clean(path))
	if err != nil {
		if removed(filepath.Clean(path)) {
			return Repository{}, &Error{Code: CodeFolderRemoved, Detail: err.Error()}
		}
		return Repository{}, toError(err)
	}

	head, err := runner.Head(ctx, root)
	if err != nil {
		return Repository{}, toError(err)
	}

	s.workspace.add(root)
	name := filepath.Base(root)

	// Geen recente lijst of watcher is geen reden om het openen te laten mislukken: de app
	// werkt zonder, alleen minder gemakkelijk.
	if err := s.recent.AddRecent(root, name, time.Now()); err != nil {
		slog.Warn("recent repositories", "error", err)
	}
	s.watch(ctx, root)

	// Een fout bij het lezen van de config blokkeert het openen niet; dan is er geen waarschuwing.
	risks, err := s.workspace.untrustedConfig(ctx, root)
	if err != nil {
		slog.Warn("repository config", "root", root, "error", err)
	}
	if risks == nil {
		risks = []RiskyConfig{}
	}

	return Repository{Root: root, Name: name, Head: Head(head), UntrustedConfig: risks}, nil
}

// OpenQuietly maakt de werkmap waar path in ligt bekend bij de backend en geeft zijn root, zonder wat bij openen door de
// gebruiker hoort: de recente lijst blijft zoals hij is en er start geen watcher. Voor de scheduler, die elke minuut langs
// alle recente repositories gaat. Een functie en geen methode: een methode van de service zou ook een binding zijn.
func OpenQuietly(ctx context.Context, repositories *RepositoryService, path string) (string, error) {
	if path == "" || !filepath.IsAbs(path) {
		return "", invalidArgument("path must be absolute")
	}

	root, err := repositories.workspace.git.Toplevel(ctx, filepath.Clean(path))
	if err != nil {
		return "", toError(err)
	}
	repositories.workspace.add(root)

	return root, nil
}

// removed meldt of path echt verwijderd is: de map is weg, maar die erboven staat er nog. Ontbreekt
// die ook, dan kan het een schijf of share zijn die er alleen even niet is.
func removed(path string) bool {
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	parent, err := os.Stat(filepath.Dir(path))

	return err == nil && parent.IsDir()
}

func (s *RepositoryService) watch(ctx context.Context, root string) {
	if s.watcher == nil {
		return
	}

	gitDir, commonDir, err := s.workspace.git.GitDirs(ctx, root)
	if err == nil {
		err = s.watcher.Watch(root, gitDir, commonDir)
	}
	if err != nil {
		slog.Warn("repository watcher", "root", root, "error", err)
	}
}

// Close sluit de repository in root; andere open repositories blijven open.
func (s *RepositoryService) Close(root string) {
	s.workspace.remove(root)
	if s.watcher != nil {
		s.watcher.Stop(root)
	}
}

// RemoteURL geeft het adres van de remote van de repository in root, zonder wachtwoord of token,
// voor in de statusbalk; leeg zonder remote.
func (s *RepositoryService) RemoteURL(ctx context.Context, root string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}

	url, err := s.workspace.git.RemoteURL(ctx, root)

	return url, toError(err)
}

// Recent geeft de recente repositories, de laatst geopende eerst.
func (s *RepositoryService) Recent() ([]RecentRepository, error) {
	list, err := s.recent.Recent()
	if err != nil {
		return nil, toError(err)
	}

	result := make([]RecentRepository, 0, len(list))
	for _, r := range list {
		info, err := os.Stat(r.Path)
		result = append(result, RecentRepository{Path: r.Path, Name: r.Name, OpenedAt: r.OpenedAt, Exists: err == nil && info.IsDir()})
	}

	return result, nil
}

// ForgetRecent haalt path uit de recente repositories.
func (s *RepositoryService) ForgetRecent(path string) error {
	return toError(s.recent.RemoveRecent(path))
}

func toHead(head git.Head) Head {
	return Head(head)
}
