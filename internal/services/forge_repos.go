package services

import (
	"context"
	"slices"
	"time"

	"git-client-mx/internal/forge"
	"git-client-mx/internal/textutil"
)

const (
	// maxForgeRepositories is het grootste aantal repositories dat Repositories geeft: wie er meer heeft,
	// zoekt ze op de forge zelf.
	maxForgeRepositories = 300
	// repositoriesTimeout is hoe lang het ophalen van de lijst samen mag duren.
	repositoriesTimeout = 30 * time.Second
)

// ForgeRepository is een repository bij een forge, om te kiezen bij Clone.
type ForgeRepository struct {
	// Name is eigenaar/naam, bij GitLab met de groepen erin.
	Name        string `json:"name"`
	Description string `json:"description"`
	Private     bool   `json:"private"`
	Fork        bool   `json:"fork"`
	Archived    bool   `json:"archived"`
	// CloneURL is het https-adres, SSHURL het ssh-adres.
	CloneURL string `json:"cloneUrl"`
	SSHURL   string `json:"sshUrl"`
	// Updated is de laatste activiteit; nul als de forge het niet zegt.
	Updated time.Time `json:"updated"`
}

// Repositories geeft de repositories van de gebruiker bij de forge op host (zoals "github.com"), de
// laatst gebruikte eerst, hoogstens maxForgeRepositories. Het is niet gebonden aan de geopende
// repository: Clone werkt zonder. Een token is nodig, uit Forge tokens of van de credential helper van
// git (CodeForgeNoToken zonder), en de forge moet er een zijn die de app kent (CodeForgeUnsupported).
func (s *ForgeService) Repositories(ctx context.Context, host string) ([]ForgeRepository, error) {
	host, err := forgeHost(host)
	if err != nil {
		return nil, err
	}

	if host == "dev.azure.com" {
		return nil, invalidArgument("name the organization too: dev.azure.com/your-organization")
	}
	target := s.hostTarget(ctx, host)
	if target.adapter == nil {
		return nil, &Error{Code: CodeForgeUnsupported}
	}
	lister, ok := target.adapter.(forge.RepositoryLister)
	if !ok {
		return nil, &Error{Code: CodeForgeUnsupported}
	}
	if !target.hasToken {
		return nil, &Error{Code: CodeForgeNoToken}
	}

	ctx, cancel := context.WithTimeout(ctx, repositoriesTimeout)
	defer cancel()

	listed, err := lister.ListRepositories(ctx, maxForgeRepositories)
	if err != nil && len(listed) == 0 {
		return nil, forgeRequestError(err)
	}

	repositories := make([]ForgeRepository, 0, len(listed))
	for _, repository := range listed {
		repositories = append(repositories, ForgeRepository{
			Name: repository.FullName, Description: textutil.Clip(repository.Description, 300), Private: repository.Private, Fork: repository.Fork,
			Archived: repository.Archived, CloneURL: repository.CloneURL, SSHURL: repository.SSHURL, Updated: repository.Updated,
		})
	}
	// Wat in gebruik is eerst, gearchiveerd achteraan.
	slices.SortStableFunc(repositories, func(a, b ForgeRepository) int {
		switch {
		case a.Archived != b.Archived:
			if a.Archived {
				return 1
			}

			return -1
		default:
			return b.Updated.Compare(a.Updated)
		}
	})

	return repositories, nil
}

// RepositoryFinder zoekt de repositories van de gebruiker bij een forge voor de MCP-tool list_repositories. Het is een eigen type en geen methode
// van ForgeService, zodat Wails er geen binding voor maakt: de frontend gebruikt Repositories.
type RepositoryFinder struct {
	forges *ForgeService
}

// NewRepositoryFinder maakt de RepositoryFinder van forges.
func NewRepositoryFinder(forges *ForgeService) *RepositoryFinder {
	return &RepositoryFinder{forges: forges}
}

// RepositoriesFor geeft de repositories van de gebruiker bij een forge, zoals Repositories. Zonder host is het de forge achter de remote van root
// (zo kent een agent de host niet en hoeft hij hem niet te raden), bij Azure DevOps met de organisatie uit de remote; met host een forge die de
// gebruiker noemt, ook zonder open repository. Het tweede antwoord is de host zoals de app hem gebruikt: in kleine letters, zonder spaties.
func (f *RepositoryFinder) RepositoriesFor(ctx context.Context, root, host string) ([]ForgeRepository, string, error) {
	if host == "" {
		if root == "" {
			return nil, "", invalidArgument("no repository is open: name the host of the forge, such as codeberg.org")
		}
		remote, ok := forge.ParseRemote(f.forges.remoteURL(ctx, root))
		if !ok {
			return nil, "", &Error{Code: CodeForgeUnsupported}
		}
		host = remote.WebHost()
		// Azure DevOps heeft een token per organisatie, en die staat in de remote.
		if key := forge.AzureTokenKey(remote); key != "" {
			host = key
		}
	}

	host, err := forgeHost(host)
	if err != nil {
		return nil, "", err
	}
	repositories, err := f.forges.Repositories(ctx, host)

	return repositories, host, err
}
