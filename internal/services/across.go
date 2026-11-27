package services

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"git-client-mx/internal/git"
)

// De pagina Across repositories: per repository van een groep (of van de open tabs) de lokale stand en wat de forge zegt over
// jou. Er gaat niets naar buiten voordat de gebruiker de pagina opent of op Refresh klikt, en nooit meer dan acrossConcurrency
// repositories tegelijk: de forges hebben snelheidslimieten.

// acrossConcurrency is hoeveel repositories tegelijk gevraagd worden.
const acrossConcurrency = 3

// De problemen met een map (AcrossRepository.Problem).
const (
	// ProblemMissing: de map bestaat niet (meer).
	ProblemMissing = "missing"
	// ProblemNotRepository: de map is geen repository (meer).
	ProblemNotRepository = "not-repository"
)

// AcrossLocal is de lokale stand van een repository.
type AcrossLocal struct {
	// Branch is de huidige branch; leeg bij een losse HEAD.
	Branch   string `json:"branch"`
	Detached bool   `json:"detached"`
	// Changes is het aantal bestanden met wijzigingen of conflicten, of ongevolgd.
	Changes int `json:"changes"`
	// Upstream is de branch die de huidige volgt; leeg als er geen is.
	Upstream string `json:"upstream"`
	Ahead    int    `json:"ahead"`
	Behind   int    `json:"behind"`
}

// AcrossRepository is één repository op de pagina.
type AcrossRepository struct {
	Path string `json:"path"`
	Name string `json:"name"`
	// Problem is leeg, "missing" of "not-repository". Dan is er geen lokale stand en geen forge-deel.
	Problem string `json:"problem"`
	// Local is de lokale stand; null bij een Problem.
	Local *AcrossLocal `json:"local"`
	Forge AcrossForge  `json:"forge"`
}

// AcrossService geeft de pagina Across repositories zijn gegevens.
type AcrossService struct {
	workspace *Workspace
	forges    *ForgeService
	groups    GroupStore
	slots     chan struct{}
}

// NewAcrossService maakt een AcrossService.
func NewAcrossService(workspace *Workspace, forges *ForgeService, groups GroupStore) *AcrossService {
	return &AcrossService{workspace: workspace, forges: forges, groups: groups, slots: make(chan struct{}, acrossConcurrency)}
}

// Members geeft de mappen van de groep, of met een lege naam de open tabs, in de volgorde van de groep. Een map die niet meer bestaat,
// staat er nog in: Repository zegt dan wat er mis is.
func (s *AcrossService) Members(name string) ([]string, error) {
	if name == "" {
		return s.workspace.roots(), nil
	}

	groups, err := s.groups.RepositoryGroups()
	if err != nil {
		return nil, toError(err)
	}
	for _, group := range groups {
		if strings.EqualFold(group.Name, name) {
			return append([]string{}, group.Paths...), nil
		}
	}

	return nil, &Error{Code: CodeNotFound, Detail: "no such group"}
}

// Repository geeft de lokale stand en het forge-deel van één map van de groep (of van de open tabs, bij een lege naam). De
// frontend vraagt ze allemaal tegelijk; de service laat er een paar tegelijk lopen. Met refresh vraagt hij de forge opnieuw in
// plaats van de cache te gebruiken.
func (s *AcrossService) Repository(ctx context.Context, group, path string, refresh bool) (AcrossRepository, error) {
	release, err := s.slot(ctx)
	if err != nil {
		return AcrossRepository{}, err
	}
	defer release()

	result, root, err := s.local(ctx, group, path)
	if err != nil || root == "" {
		return result, err
	}

	result.Forge = s.forges.acrossForge(ctx, root, mainBranch(ctx, s.workspace.git, root), refresh)

	return result, nil
}

// Local geeft alleen de lokale stand van één map van de groep: de branch, de wijzigingen en hoe hij tot zijn upstream staat, of
// wat er mis is met de map. Er gaat niets naar de forge; de pagina Repository groups laat er per groep mee zien hoe zijn
// repositories erbij staan.
func (s *AcrossService) Local(ctx context.Context, group, path string) (AcrossRepository, error) {
	release, err := s.slot(ctx)
	if err != nil {
		return AcrossRepository{}, err
	}
	defer release()

	result, _, err := s.local(ctx, group, path)

	return result, err
}

// slot wacht op een plek: er lopen er maar een paar tegelijk.
func (s *AcrossService) slot(ctx context.Context) (func(), error) {
	select {
	case s.slots <- struct{}{}:
		return func() { <-s.slots }, nil
	case <-ctx.Done():
		return nil, toError(ctx.Err())
	}
}

// local leest de lokale stand van path, als dat een map van de groep is (de frontend kan hier geen willekeurige map laten
// lezen). Met een lege root is de map er niet of is het geen repository: Problem zegt dan wat.
func (s *AcrossService) local(ctx context.Context, group, path string) (AcrossRepository, string, error) {
	members, err := s.Members(group)
	if err != nil {
		return AcrossRepository{}, "", err
	}
	if !containsPath(members, path) {
		return AcrossRepository{}, "", &Error{Code: CodeNotFound, Detail: "not in this group"}
	}

	result := AcrossRepository{Path: path, Name: filepath.Base(path), Forge: AcrossForge{Review: []RequestItem{}, Mine: []RequestItem{}, Issues: []IssueItem{}}}

	runner := s.workspace.git
	root, err := runner.Toplevel(ctx, path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		result.Problem = ProblemMissing

		return result, "", nil
	case errors.Is(err, git.ErrNotRepository):
		result.Problem = ProblemNotRepository

		return result, "", nil
	case err != nil:
		return result, "", toError(err)
	}

	status, err := runner.Status(ctx, root)
	if err != nil {
		return result, "", toError(err)
	}
	result.Local = &AcrossLocal{
		Branch:   status.Head.Branch,
		Detached: status.Head.Detached,
		Changes:  len(status.Files),
		Upstream: status.Upstream,
		Ahead:    status.Ahead,
		Behind:   status.Behind,
	}

	return result, root, nil
}

// mainBranch is de hoofdbranch: waar origin/HEAD naar wijst, anders main of master als die lokaal bestaat; leeg als geen van die.
func mainBranch(ctx context.Context, runner *git.Runner, root string) string {
	if out, err := runner.Read(ctx, root, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil {
		if name := strings.TrimPrefix(strings.TrimSpace(string(out)), "origin/"); name != "" {
			return name
		}
	}

	for _, name := range []string{"main", "master"} {
		if _, err := runner.Read(ctx, root, "rev-parse", "--verify", "--quiet", "refs/heads/"+name); err == nil {
			return name
		}
	}

	return ""
}

// containsPath: of path in paths staat, zoals het bestandssysteem het vergelijkt.
func containsPath(paths []string, path string) bool {
	for _, candidate := range paths {
		if samePath(candidate, path) {
			return true
		}
	}

	return false
}
