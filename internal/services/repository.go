package services

import (
	"context"
	"path/filepath"

	"git-client-mx/internal/git"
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
}

// RepositoryService opent repositories.
type RepositoryService struct {
	git *git.Runner
}

// NewRepositoryService maakt een RepositoryService.
func NewRepositoryService(runner *git.Runner) *RepositoryService {
	return &RepositoryService{git: runner}
}

// Open opent de werkmap waar path in ligt. path mag ook een submap zijn.
func (s *RepositoryService) Open(ctx context.Context, path string) (Repository, error) {
	// De frontend is geen vertrouwde partij: een relatief pad zou afhangen van de map waarin
	// de app toevallig gestart is.
	if path == "" || !filepath.IsAbs(path) {
		return Repository{}, invalidArgument("path must be absolute")
	}

	root, err := s.git.Toplevel(ctx, filepath.Clean(path))
	if err != nil {
		return Repository{}, toError(err)
	}

	head, err := s.git.Head(ctx, root)
	if err != nil {
		return Repository{}, toError(err)
	}

	return Repository{
		Root: root,
		Name: filepath.Base(root),
		Head: Head(head),
	}, nil
}
