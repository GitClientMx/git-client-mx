package forge

import (
	"context"
	"fmt"
	"net/url"
	"time"
)

// De repositories van de gebruiker bij een forge (roadmap 26 en 27): om er een te klonen zonder het
// adres te typen. Het zijn de repositories waar de ingelogde gebruiker bij kan, ook die van
// organisaties en groepen; dat is wat `/user/repos` en `/projects?membership=true` geven. Alleen
// met een token: zonder weet de forge niet van wie.

// Repository is een repository bij een forge, met wat de app nodig heeft om hem te kiezen en te
// klonen.
type Repository struct {
	// FullName is eigenaar/naam, bij GitLab met de groepen erin.
	FullName    string
	Description string
	// Private: niet voor iedereen te lezen (bij GitLab ook "internal").
	Private  bool
	Fork     bool
	Archived bool
	// CloneURL is het https-adres, SSHURL het ssh-adres.
	CloneURL string
	SSHURL   string
	// WebURL is de pagina in de browser; leeg als de forge hem niet gaf.
	WebURL string
	// Updated is de laatste activiteit; nul als de forge het niet zegt.
	Updated time.Time
}

// RepositoryLister is een Adapter die de repositories van de gebruiker kan opsommen. ErrNoAccess
// zonder token of bij een weigering.
type RepositoryLister interface {
	Adapter
	// ListRepositories geeft hoogstens limit repositories, de laatst gebruikte eerst.
	ListRepositories(ctx context.Context, limit int) ([]Repository, error)
}

// pageSize is hoeveel repositories de app per pagina vraagt. Forgejo en Gitea geven er standaard
// hoogstens 50.
const pageSize = 50

// ListRepositories geeft de repositories van de gebruiker bij GitHub: eigen, van samenwerkingen en
// van organisaties.
func (g *GitHubAdapter) ListRepositories(ctx context.Context, limit int) ([]Repository, error) {
	var all []Repository

	for page := 1; len(all) < limit; page++ {
		query := url.Values{
			"per_page":    {fmt.Sprint(pageSize)},
			"page":        {fmt.Sprint(page)},
			"sort":        {"pushed"},
			"affiliation": {"owner,collaborator,organization_member"},
		}
		var reply []struct {
			FullName    string    `json:"full_name"`
			Description string    `json:"description"`
			Private     bool      `json:"private"`
			Fork        bool      `json:"fork"`
			Archived    bool      `json:"archived"`
			CloneURL    string    `json:"clone_url"`
			SSHURL      string    `json:"ssh_url"`
			PushedAt    time.Time `json:"pushed_at"`
		}
		if err := g.Client.getJSON(ctx, g.API+"/user/repos?"+query.Encode(), githubHeader, &reply); err != nil {
			return all, err
		}
		for _, item := range reply {
			all = append(all, Repository{
				FullName: item.FullName, Description: item.Description, Private: item.Private, Fork: item.Fork, Archived: item.Archived,
				CloneURL: item.CloneURL, SSHURL: item.SSHURL, Updated: item.PushedAt,
			})
		}
		if len(reply) < pageSize {
			break
		}
	}

	return cut(all, limit), nil
}

// ListRepositories geeft de projecten van de gebruiker bij GitLab: waar hij lid van is, ook via
// groepen.
func (g *GitLabAdapter) ListRepositories(ctx context.Context, limit int) ([]Repository, error) {
	var all []Repository

	for page := 1; len(all) < limit; page++ {
		query := url.Values{
			"membership": {"true"},
			"order_by":   {"last_activity_at"},
			"per_page":   {fmt.Sprint(pageSize)},
			"page":       {fmt.Sprint(page)},
		}
		var reply []struct {
			FullName       string    `json:"path_with_namespace"`
			Description    string    `json:"description"`
			Visibility     string    `json:"visibility"`
			Archived       bool      `json:"archived"`
			ForkedFrom     *struct{} `json:"forked_from_project"`
			HTTPURL        string    `json:"http_url_to_repo"`
			SSHURL         string    `json:"ssh_url_to_repo"`
			LastActivityAt time.Time `json:"last_activity_at"`
		}
		if err := g.Client.getJSON(ctx, g.API+"/projects?"+query.Encode(), nil, &reply); err != nil {
			return all, err
		}
		for _, item := range reply {
			all = append(all, Repository{
				FullName: item.FullName, Description: item.Description, Private: item.Visibility != "public", Fork: item.ForkedFrom != nil,
				Archived: item.Archived, CloneURL: item.HTTPURL, SSHURL: item.SSHURL, Updated: item.LastActivityAt,
			})
		}
		if len(reply) < pageSize {
			break
		}
	}

	return cut(all, limit), nil
}

// ListRepositories geeft de repositories van de gebruiker bij Forgejo of Gitea.
func (f *ForgejoAdapter) ListRepositories(ctx context.Context, limit int) ([]Repository, error) {
	var all []Repository

	for page := 1; len(all) < limit; page++ {
		query := url.Values{"limit": {fmt.Sprint(pageSize)}, "page": {fmt.Sprint(page)}}
		var reply []struct {
			FullName    string    `json:"full_name"`
			Description string    `json:"description"`
			Private     bool      `json:"private"`
			Fork        bool      `json:"fork"`
			Archived    bool      `json:"archived"`
			CloneURL    string    `json:"clone_url"`
			SSHURL      string    `json:"ssh_url"`
			UpdatedAt   time.Time `json:"updated_at"`
		}
		if err := f.Client.getJSON(ctx, f.API+"/user/repos?"+query.Encode(), nil, &reply); err != nil {
			return all, err
		}
		for _, item := range reply {
			all = append(all, Repository{
				FullName: item.FullName, Description: item.Description, Private: item.Private, Fork: item.Fork, Archived: item.Archived,
				CloneURL: item.CloneURL, SSHURL: item.SSHURL, Updated: item.UpdatedAt,
			})
		}
		if len(reply) < pageSize {
			break
		}
	}

	return cut(all, limit), nil
}

func cut(repositories []Repository, limit int) []Repository {
	if len(repositories) > limit {
		return repositories[:limit]
	}

	return repositories
}
