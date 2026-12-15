package services

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"git-client-mx/internal/git"
	"git-client-mx/internal/textutil"
)

// Workspace weet welke repositories open zijn. Services die in een repository werken, accepteren
// alleen een root die via RepositoryService.Open geopend is: zo kan de frontend nooit git laten
// draaien in een willekeurige map.
type Workspace struct {
	git *git.Runner

	mu   sync.Mutex
	open map[string]struct{}
	// busy zijn de repositories waarin een synchronisatie, merge of rebase loopt.
	busy map[string]bool
	// gitDirs onthoudt per repository de .git-map, voor het lezen van de lopende bewerking.
	gitDirs map[string]string
	// undo legt vast hoe acties terug kunnen (zie UndoService).
	undo *undoLog
	// helper is de app-binary, die git als editor van een interactieve rebase start (zie
	// package rebaseedit); leeg als die er niet is.
	helper string
	// origins onthoudt model en opdracht van de agents voor de herkomst van commits (zie provenance.go).
	origins *originRegistry
	// configTrust onthoudt welke risicovolle config de gebruiker vertrouwt (zie configtrust.go); nil als er geen is.
	configTrust ConfigTrustStore
	// guardCache onthoudt kort per map welke opties de config-bewaking gaf, zodat niet elke git-aanroep de config leest.
	guardCache map[string]guardEntry
}

// NewWorkspace maakt een Workspace zonder open repositories.
func NewWorkspace(runner *git.Runner) *Workspace {
	w := &Workspace{git: runner, open: map[string]struct{}{}, busy: map[string]bool{}, gitDirs: map[string]string{}, undo: newUndoLog(), origins: newOriginRegistry(), guardCache: map[string]guardEntry{}}
	runner.SetConfigGuard(w.configGuard)

	return w
}

// SetHelper zet de binary die git als editor van een interactieve rebase start: de app zelf, die
// dan rebaseedit.Run uitvoert. Zonder helper kan de app geen interactieve rebase doen.
func (w *Workspace) SetHelper(executable string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.helper = executable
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
	delete(w.gitDirs, root)
}

// acquire zorgt dat er per repository maar één langere bewerking tegelijk loopt: een fetch, pull
// of push, of het starten en voortzetten van een merge of rebase. Release met de teruggegeven
// functie.
func (w *Workspace) acquire(root string) (func(), error) {
	if err := w.require(root); err != nil {
		return nil, err
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	if w.busy[root] {
		return nil, &Error{Code: CodeBusy}
	}
	w.busy[root] = true

	return func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		delete(w.busy, root)
	}, nil
}

// gitDir geeft de .git-map van root; na de eerste keer zonder git aan te roepen.
func (w *Workspace) gitDir(ctx context.Context, root string) (string, error) {
	w.mu.Lock()
	dir, ok := w.gitDirs[root]
	w.mu.Unlock()
	if ok {
		return dir, nil
	}

	dir, _, err := w.git.GitDirs(ctx, root)
	if err != nil {
		return "", err
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	// Alleen onthouden zolang de repository open is; anders blijft er na sluiten iets hangen.
	if _, open := w.open[root]; open {
		w.gitDirs[root] = dir
	}

	return dir, nil
}

// operation leest de lopende bewerking in root.
func (w *Workspace) operation(ctx context.Context, root string) (git.Operation, error) {
	dir, err := w.gitDir(ctx, root)
	if err != nil {
		return git.Operation{}, err
	}

	return git.ReadOperation(dir), nil
}

// conflictOr maakt van een mislukte merge, rebase of voortzetting de fout conflict als er daarna
// conflicten zijn: de repository staat dan midden in de bewerking en de gebruiker moet ze
// oplossen. Anders is het de gewone fout.
func (w *Workspace) conflictOr(ctx context.Context, root string, err error) error {
	if err == nil {
		return nil
	}

	if conflicted, statusErr := w.hasConflicts(ctx, root); statusErr == nil && conflicted {
		return &Error{Code: CodeConflict}
	}

	return toError(err)
}

func (w *Workspace) hasConflicts(ctx context.Context, root string) (bool, error) {
	status, err := w.git.Status(ctx, root)
	if err != nil {
		return false, err
	}

	return slices.ContainsFunc(status.Files, func(f git.FileStatus) bool { return f.Conflict != git.ConflictNone }), nil
}

// roots zijn de geopende repositories, op volgorde, zodat het resultaat niet van de map afhangt.
func (w *Workspace) roots() []string {
	w.mu.Lock()
	defer w.mu.Unlock()

	roots := make([]string, 0, len(w.open))
	for root := range w.open {
		roots = append(roots, root)
	}
	slices.Sort(roots)

	return roots
}

// mainWorktree is de hoofdwerkmap van de repository in root. Daar horen de instellingen en wat de app per repository
// onthoudt bij: alle worktrees delen ze.
func (w *Workspace) mainWorktree(ctx context.Context, root string) (string, error) {
	if err := w.require(root); err != nil {
		return "", err
	}

	worktrees, err := w.git.Worktrees(ctx, root)
	if err != nil {
		return "", toError(err)
	}
	if len(worktrees) == 0 {
		return "", &Error{Code: CodeNotFound, Detail: root}
	}

	return worktrees[0].Path, nil
}

// mainOrRoot is mainWorktree voor een keuze die zonder hoofdwerkmap bij root zelf hoort.
func (w *Workspace) mainOrRoot(ctx context.Context, root string) string {
	if worktrees, err := w.git.Worktrees(ctx, root); err == nil && len(worktrees) > 0 {
		return worktrees[0].Path
	}

	return root
}

// liveWorktree zoekt path onder de worktrees die er echt zijn: niet bare en niet prunable.
func liveWorktree(worktrees []git.Worktree, path string) (git.Worktree, bool) {
	i := slices.IndexFunc(worktrees, func(wt git.Worktree) bool { return !wt.Bare && !wt.Prunable && samePath(wt.Path, path) })
	if i < 0 {
		return git.Worktree{}, false
	}

	return worktrees[i], true
}

// notAWorktree is de fout voor een pad dat geen worktree van de repository is.
func notAWorktree(path string) error {
	return invalidArgument("not a worktree of this repository: " + textutil.Clip(path, 200))
}

// worktreeOf zoekt in de open repositories de worktree waar path in ligt: de diepste, want een
// agent-worktree ligt ook binnen de hoofdwerkmap. root is een open repository met die worktree,
// het liefst de hoofdwerkmap, zodat List tegen diens branch vergelijkt. Allebei leeg als path in
// geen ervan ligt.
func (w *Workspace) worktreeOf(ctx context.Context, path string) (root, worktree string) {
	rootIsMain := false
	for _, candidate := range w.roots() {
		worktrees, err := w.git.Worktrees(ctx, candidate)
		if err != nil || len(worktrees) == 0 {
			continue
		}
		isMain := samePath(candidate, worktrees[0].Path)
		for _, wt := range worktrees {
			if wt.Bare || wt.Prunable || !insidePath(path, wt.Path) {
				continue
			}
			deeper := len(wt.Path) > len(worktree)
			// Dezelfde worktree via een andere open tab: de hoofdwerkmap gaat voor.
			betterRoot := samePath(wt.Path, worktree) && isMain && !rootIsMain
			if deeper || betterRoot {
				root, worktree, rootIsMain = candidate, wt.Path, isMain
			}
		}
	}

	return root, worktree
}

// IsOpen zegt of root geopend is; voor de assistent, die alleen in een open repository werkt.
func (w *Workspace) IsOpen(root string) bool {
	return w.require(root) == nil
}

// Runner is de git-runner van de werkmap.
func (w *Workspace) Runner() *git.Runner {
	return w.git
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
