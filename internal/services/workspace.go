package services

import (
	"path/filepath"
	"strings"
	"sync"

	"git-client-mx/internal/git"
)

// Workspace weet welke repositories open zijn. Services die in een repository werken, accepteren
// alleen een root die via RepositoryService.Open geopend is: zo kan de frontend nooit git laten
// draaien in een willekeurige map.
type Workspace struct {
	git *git.Runner

	mu   sync.Mutex
	open map[string]struct{}
}

// NewWorkspace maakt een Workspace zonder open repositories.
func NewWorkspace(runner *git.Runner) *Workspace {
	return &Workspace{git: runner, open: map[string]struct{}{}}
}

func (w *Workspace) add(root string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.open[root] = struct{}{}
}

func (w *Workspace) remove(root string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	delete(w.open, root)
}

// require controleert dat root geopend is.
func (w *Workspace) require(root string) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if _, ok := w.open[root]; !ok {
		return &Error{Code: CodeNotOpen, Detail: root}
	}

	return nil
}

// validPaths controleert paden uit de frontend: relatief aan de root, met / als scheidingsteken,
// en zonder dat ze erbuiten kunnen wijzen.
func validPaths(paths []string) error {
	if len(paths) == 0 {
		return invalidArgument("no paths")
	}
	for _, path := range paths {
		if err := validPath(path); err != nil {
			return err
		}
	}

	return nil
}

func validPath(path string) error {
	if path == "" || strings.ContainsRune(path, 0) || !filepath.IsLocal(filepath.FromSlash(path)) {
		return invalidArgument("invalid path: " + path)
	}

	return nil
}
