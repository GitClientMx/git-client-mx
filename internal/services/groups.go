package services

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"

	"git-client-mx/internal/settings"
)

// Groepen van repositories: een naam en een lijst mappen, met beheer en één Fetch voor de hele groep. Het openen van een groep als
// tabs doet de frontend met RepositoryService.Open; hier staat wat de groep is en wat er van elke map te zeggen valt.

// EventGroupFetch meldt de voortgang van GroupService.Fetch; de data is een GroupFetchProgress.
const EventGroupFetch = "group:fetch"

// groupFetchConcurrency is hoeveel repositories van een groep tegelijk ophalen. Een paar tegelijk is sneller, maar elke fetch
// start git-processen en praat met een server.
const groupFetchConcurrency = 3

// De toestanden van een map in een groep (GroupFolder.Status).
const (
	// FolderOK: de map is een repository.
	FolderOK = "ok"
	// FolderMissing: de map bestaat niet meer (een schijf die weg is, een map die hernoemd is).
	FolderMissing = "missing"
	// FolderNotRepository: de map bestaat, maar is geen repository (meer).
	FolderNotRepository = "not-repository"
)

// De toestanden van een repository bij het ophalen van een groep (GroupFetchProgress.State en GroupFetchResult.State).
const (
	FetchWaiting  = "waiting"
	FetchFetching = "fetching"
	FetchDone     = "done"
	FetchFailed   = "failed"
	// FetchSkipped: er is niets opgehaald en dat is geen fout van de remote: de map ontbreekt, is geen repository, de config is niet
	// vertrouwd, of er loopt al iets in de repository.
	FetchSkipped = "skipped"
)

// GroupFolder is een map in een groep, met wat ervan te zeggen valt.
type GroupFolder struct {
	Path string `json:"path"`
	// Name is de naam van de map.
	Name string `json:"name"`
	// Status is "ok", "missing" of "not-repository".
	Status string `json:"status"`
}

// Group is een groep repositories.
type Group struct {
	Name    string        `json:"name"`
	Folders []GroupFolder `json:"folders"`
}

// GroupFetchProgress is één voortgangsmelding van het ophalen van een groep.
type GroupFetchProgress struct {
	Group string `json:"group"`
	Path  string `json:"path"`
	Name  string `json:"name"`
	State string `json:"state"`
	// Detail zegt bij "failed" en "skipped" waarom.
	Detail string `json:"detail"`
	// Done en Total zijn hoeveel repositories klaar zijn en hoeveel er zijn.
	Done  int `json:"done"`
	Total int `json:"total"`
}

// GroupFetchResult is wat het ophalen van één repository deed.
type GroupFetchResult struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	State string `json:"state"`
	// Detail is leeg bij "done"; anders de reden.
	Detail string `json:"detail"`
	// Offline zijn de remotes die niet antwoordden.
	Offline []string `json:"offline"`
}

// GroupFetch is de samenvatting van het ophalen van een groep, per repository.
type GroupFetch struct {
	Group   string             `json:"group"`
	Results []GroupFetchResult `json:"results"`
	// Fetched, Failed en Skipped tellen de repositories per uitkomst.
	Fetched int `json:"fetched"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
}

// GroupStore bewaart de groepen; zie settings.Store.
type GroupStore interface {
	RepositoryGroups() ([]settings.RepositoryGroup, error)
	CreateRepositoryGroup(name string) error
	RenameRepositoryGroup(name, to string) error
	DeleteRepositoryGroup(name string) error
	AddToRepositoryGroup(name, path string) error
	RemoveFromRepositoryGroup(name, path string) error
}

// GroupService beheert de groepen repositories en haalt een hele groep tegelijk op.
type GroupService struct {
	workspace *Workspace
	store     GroupStore
	sync      *SyncService
	notifier  Notifier
}

// NewGroupService maakt een GroupService. notifier mag nil zijn; dan is er geen voortgang.
func NewGroupService(workspace *Workspace, store GroupStore, sync *SyncService, notifier Notifier) *GroupService {
	return &GroupService{workspace: workspace, store: store, sync: sync, notifier: notifier}
}

// Groups geeft de groepen met per map of hij nog een repository is. Een map die verdwenen is, blijft in de groep staan met
// Status "missing": de gebruiker beslist of hij weg mag.
func (s *GroupService) Groups(ctx context.Context) ([]Group, error) {
	stored, err := s.store.RepositoryGroups()
	if err != nil {
		return nil, toError(err)
	}

	groups := make([]Group, 0, len(stored))
	for _, group := range stored {
		folders := make([]GroupFolder, 0, len(group.Paths))
		for _, path := range group.Paths {
			folders = append(folders, GroupFolder{Path: path, Name: filepath.Base(path), Status: s.folderStatus(ctx, path)})
		}
		groups = append(groups, Group{Name: group.Name, Folders: folders})
	}

	return groups, nil
}

// folderStatus zegt of path een bestaande repository is.
func (s *GroupService) folderStatus(ctx context.Context, path string) string {
	_, err := s.workspace.git.Toplevel(ctx, path)

	switch {
	case err == nil:
		return FolderOK
	case errors.Is(err, fs.ErrNotExist):
		return FolderMissing
	default:
		// Geen repository, of git die het niet kan lezen: in beide gevallen valt er niets mee te doen.
		return FolderNotRepository
	}
}

// CreateGroup maakt een lege groep.
func (s *GroupService) CreateGroup(name string) error {
	return groupError(s.store.CreateRepositoryGroup(name))
}

// RenameGroup geeft een groep een andere naam.
func (s *GroupService) RenameGroup(name, to string) error {
	return groupError(s.store.RenameRepositoryGroup(name, to))
}

// DeleteGroup haalt een groep weg; de repositories zelf blijven staan.
func (s *GroupService) DeleteGroup(name string) error {
	return groupError(s.store.DeleteRepositoryGroup(name))
}

// AddFolder zet de repository waar path in ligt in de groep, als hoofdmap van de werkmap.
func (s *GroupService) AddFolder(ctx context.Context, name, path string) error {
	if path == "" || !filepath.IsAbs(path) {
		return invalidArgument("path must be absolute")
	}

	root, err := s.workspace.git.Toplevel(ctx, filepath.Clean(path))
	if err != nil {
		return toError(err)
	}

	return groupError(s.store.AddToRepositoryGroup(name, root))
}

// RemoveFolder haalt een map uit de groep, ook als hij niet meer bestaat.
func (s *GroupService) RemoveFolder(name, path string) error {
	return groupError(s.store.RemoveFromRepositoryGroup(name, path))
}

// groupError maakt van een fout van de instellingen een fout die de frontend kent.
func groupError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, settings.ErrGroupName):
		return invalidArgument("a group needs a name of 1 to 60 characters")
	case errors.Is(err, settings.ErrGroupExists):
		return invalidArgument("a group with this name exists")
	case errors.Is(err, settings.ErrNoGroup):
		return &Error{Code: CodeNotFound, Detail: "no such group"}
	default:
		return toError(err)
	}
}

// folders geeft de mappen van de groep; de fout not_found als de groep er niet is.
func (s *GroupService) folders(name string) ([]string, string, error) {
	groups, err := s.store.RepositoryGroups()
	if err != nil {
		return nil, "", toError(err)
	}

	for _, group := range groups {
		if strings.EqualFold(group.Name, name) {
			return group.Paths, group.Name, nil
		}
	}

	return nil, "", &Error{Code: CodeNotFound, Detail: "no such group"}
}

// Fetch haalt alle remotes van alle repositories in de groep op, een paar tegelijk, en geeft per repository de uitkomst. Een
// repository die mislukt, stopt de rest niet. Zoals vanzelf ophalen vraagt het nooit om een wachtwoord en slaat het een
// repository met niet-vertrouwde config over. De voortgang komt via EventGroupFetch.
func (s *GroupService) Fetch(ctx context.Context, name string) (GroupFetch, error) {
	paths, group, err := s.folders(name)
	if err != nil {
		return GroupFetch{}, err
	}

	results := make([]GroupFetchResult, len(paths))

	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		done  int
		slots = make(chan struct{}, groupFetchConcurrency)
	)
	report := func(index int, state, detail string, finished bool) {
		mu.Lock()
		if finished {
			done++
		}
		progress := GroupFetchProgress{Group: group, Path: paths[index], Name: filepath.Base(paths[index]), State: state, Detail: detail, Done: done, Total: len(paths)}
		mu.Unlock()

		if s.notifier != nil {
			s.notifier.Emit(EventGroupFetch, progress)
		}
	}

	for index, path := range paths {
		results[index] = GroupFetchResult{Path: path, Name: filepath.Base(path), State: FetchWaiting, Offline: []string{}}
		report(index, FetchWaiting, "", false)
	}

	for index, path := range paths {
		wg.Go(func() {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				results[index].State, results[index].Detail = FetchSkipped, "cancelled"
				report(index, FetchSkipped, "cancelled", true)

				return
			}

			report(index, FetchFetching, "", false)
			result := s.fetchOne(ctx, path)
			results[index] = result
			report(index, result.State, result.Detail, true)
		})
	}
	wg.Wait()

	summary := GroupFetch{Group: group, Results: results}
	for _, result := range results {
		switch result.State {
		case FetchDone:
			summary.Fetched++
		case FetchFailed:
			summary.Failed++
		default:
			summary.Skipped++
		}
	}

	return summary, nil
}

// fetchOne haalt één repository van de groep op.
func (s *GroupService) fetchOne(ctx context.Context, path string) GroupFetchResult {
	result := GroupFetchResult{Path: path, Name: filepath.Base(path), Offline: []string{}}

	root, err := s.workspace.git.Toplevel(ctx, path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return groupSkipped(result, "the folder is gone")
	case err != nil:
		return groupSkipped(result, "not a repository")
	}

	// Een repository die open is, heeft misschien al een bewerking: die gaat voor.
	if s.workspace.require(root) == nil {
		release, err := s.workspace.acquire(root)
		if err != nil {
			return groupSkipped(result, "something else is running in it")
		}
		defer release()
	}

	risks, err := s.workspace.untrustedConfig(ctx, root)
	switch {
	case err != nil:
		return groupFailed(result, err)
	case len(risks) > 0:
		return groupSkipped(result, "its config is not trusted yet; open it once to decide")
	}

	fetch, err := s.sync.fetchQuietly(ctx, root)
	result.Offline = fetch.Offline

	switch {
	case errorCode(toError(err)) == CodeCancelled:
		return groupSkipped(result, "cancelled")
	case err != nil:
		return groupFailed(result, err)
	case len(fetch.Offline) > 0 && !fetch.Fetched:
		return groupFailed(result, errors.New("the server did not answer: "+strings.Join(fetch.Offline, ", ")))
	case !fetch.Fetched && len(fetch.Offline) == 0:
		return groupSkipped(result, "no remotes")
	}

	result.State = FetchDone
	if len(fetch.Offline) > 0 {
		result.Detail = "no answer from " + strings.Join(fetch.Offline, ", ")
	}

	return result
}

func groupSkipped(result GroupFetchResult, detail string) GroupFetchResult {
	result.State, result.Detail = FetchSkipped, detail

	return result
}

func groupFailed(result GroupFetchResult, err error) GroupFetchResult {
	result.State, result.Detail = FetchFailed, groupErrorText(err)

	return result
}

// groupErrorText is de tekst van een fout voor in een samenvatting, zonder wachtwoorden.
func groupErrorText(err error) string {
	var serviceErr *Error
	if errors.As(toError(err), &serviceErr) {
		if serviceErr.Detail != "" {
			return serviceErr.Detail
		}

		return strings.ReplaceAll(serviceErr.Code, "_", " ")
	}

	return err.Error()
}
