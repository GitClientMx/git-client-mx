package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Een repository aanmaken op de forge (H9, Publish to…): voor een lokale repository zonder remote. Het is een handeling
// die iets op de forge verandert, dus een 403 komt terug als RejectedError met de melding van de forge. De adapters
// kennen de repository nog niet; ze gebruiken alleen hun Client en API, niet Owner en Repo.

// RepositoryOwner is een plek waar de gebruiker een repository mag aanmaken: hijzelf, of een organisatie of groep.
type RepositoryOwner struct {
	// Path is de naam in het adres: de gebruikersnaam, de organisatie of het pad van de groep ("team/sub").
	Path string
	// Group: een organisatie of groep, niet de gebruiker zelf.
	Group bool
	// ID is het nummer van de plek, voor GitLab dat een groep bij nummer wil; 0 bij de gebruiker zelf en bij andere forges.
	ID int64
}

// RepositoryRequest is wat de gebruiker invult bij Publish to…
type RepositoryRequest struct {
	// Owner is de plek waar de repository komt; Group false voor de gebruiker zelf.
	Owner RepositoryOwner
	Name  string
	// Description mag leeg zijn.
	Description string
	// Private: niet voor iedereen te lezen. Publiek is alleen wat de gebruiker uitdrukkelijk kiest.
	Private bool
}

// RepositoryCreator is een Adapter die ook een repository kan aanmaken. Een forge die dat niet kan (Bitbucket, Azure
// DevOps), levert hem niet.
type RepositoryCreator interface {
	Adapter
	// RepositoryOwners geeft de plekken waar de gebruiker een repository mag aanmaken, hijzelf eerst. ErrNoAccess zonder
	// token of bij een weigering.
	RepositoryOwners(ctx context.Context) ([]RepositoryOwner, error)
	// CreateRepository maakt de lege repository. RejectedError met de melding van de forge bij een weigering: de naam
	// bestaat al, de naam is ongeldig, of het token mag het niet (met het recht dat ontbreekt erbij, per forge).
	CreateRepository(ctx context.Context, req RepositoryRequest) (Repository, error)
}

// maxOwners is hoeveel organisaties of groepen de app opvraagt: één pagina.
const maxOwners = 100

// refused vult een weigering van de forge aan met het recht dat het token nodig heeft, per forge. Een 401 (ErrNoAccess)
// wordt een RejectedError en een bestaande naam krijgt een eigen melding; een ongeldige naam blijft zoals de forge hem
// meldde.
func refused(err error, hint string) error {
	var rejected *RejectedError
	switch {
	case errors.Is(err, ErrNoAccess):
		return &RejectedError{Status: http.StatusUnauthorized, Message: "the forge did not accept the token. " + hint}
	case errors.Is(err, ErrRequestExists):
		return &RejectedError{Status: http.StatusConflict, Message: "a repository with this name already exists under this owner"}
	case errors.As(err, &rejected) && existsMessage(rejected.Message):
		// GitLab antwoordt hier met een 400.
		return &RejectedError{Status: rejected.Status, Message: "a repository with this name already exists under this owner"}
	case errors.As(err, &rejected) && (rejected.Status == http.StatusForbidden || rejected.Status == http.StatusUnauthorized || rejected.Status == http.StatusNotFound):
		return &RejectedError{Status: rejected.Status, Message: strings.TrimSpace(rejected.Message) + ". " + hint}
	default:
		return err
	}
}

const (
	githubRight  = "A classic token needs the 'repo' scope; a fine-grained token needs 'Administration: read and write' for the account, and under an organization the right to create repositories there."
	gitlabRight  = "The token needs the 'api' scope, and under a group your role there must allow creating projects."
	forgejoRight = "The token needs the 'write:repository' scope, and 'write:organization' to create under an organization."
)

type githubStyleRepository struct {
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
	CloneURL string `json:"clone_url"`
	SSHURL   string `json:"ssh_url"`
	HTMLURL  string `json:"html_url"`
}

func (r githubStyleRepository) repository(description string) Repository {
	return Repository{FullName: r.FullName, Description: description, Private: r.Private, CloneURL: r.CloneURL, SSHURL: r.SSHURL, WebURL: r.HTMLURL}
}

// githubStyleOwners is de gebruiker en zijn organisaties; GitHub en Forgejo geven ze op dezelfde manier.
func githubStyleOwners(ctx context.Context, client *Client, api string, header http.Header) ([]RepositoryOwner, error) {
	var user struct {
		Login string `json:"login"`
	}
	if err := client.getJSON(ctx, api+"/user", header, &user); err != nil {
		return nil, err
	}

	var orgs []struct {
		Login string `json:"login"`
	}
	if err := client.getJSON(ctx, fmt.Sprintf("%s/user/orgs?per_page=%d", api, maxOwners), header, &orgs); err != nil {
		return nil, err
	}

	owners := []RepositoryOwner{{Path: user.Login}}
	for _, org := range orgs {
		owners = append(owners, RepositoryOwner{Path: org.Login, Group: true})
	}

	return owners, nil
}

// githubStyleCreate maakt de repository bij GitHub of Forgejo: onder de gebruiker, of onder een organisatie.
func githubStyleCreate(ctx context.Context, client *Client, api string, header http.Header, req RepositoryRequest) (githubStyleRepository, error) {
	target := api + "/user/repos"
	if req.Owner.Group {
		target = fmt.Sprintf("%s/orgs/%s/repos", api, url.PathEscape(req.Owner.Path))
	}

	var reply githubStyleRepository
	body := map[string]any{"name": req.Name, "description": req.Description, "private": req.Private}
	err := client.sendAction(ctx, http.MethodPost, target, header, body, &reply)

	return reply, err
}

// RepositoryOwners geeft de gebruiker en zijn organisaties bij GitHub.
func (g *GitHubAdapter) RepositoryOwners(ctx context.Context) ([]RepositoryOwner, error) {
	return githubStyleOwners(ctx, g.Client, g.API, githubHeader)
}

// CreateRepository maakt een lege repository op GitHub of GitHub Enterprise Server.
func (g *GitHubAdapter) CreateRepository(ctx context.Context, req RepositoryRequest) (Repository, error) {
	reply, err := githubStyleCreate(ctx, g.Client, g.API, githubHeader, req)
	if err != nil {
		return Repository{}, refused(err, githubRight)
	}

	return reply.repository(req.Description), nil
}

// RepositoryOwners geeft de gebruiker en zijn organisaties bij Forgejo, Gitea of Codeberg.
func (f *ForgejoAdapter) RepositoryOwners(ctx context.Context) ([]RepositoryOwner, error) {
	return githubStyleOwners(ctx, f.Client, f.API, nil)
}

// CreateRepository maakt een lege repository op Forgejo, Gitea of Codeberg.
func (f *ForgejoAdapter) CreateRepository(ctx context.Context, req RepositoryRequest) (Repository, error) {
	reply, err := githubStyleCreate(ctx, f.Client, f.API, nil, req)
	if err != nil {
		return Repository{}, refused(err, forgejoRight)
	}

	return reply.repository(req.Description), nil
}

// RepositoryOwners geeft de gebruiker en de groepen bij GitLab waarin hij projecten mag aanmaken (rol Developer of hoger).
func (g *GitLabAdapter) RepositoryOwners(ctx context.Context) ([]RepositoryOwner, error) {
	var user struct {
		Username string `json:"username"`
	}
	if err := g.Client.getJSON(ctx, g.API+"/user", nil, &user); err != nil {
		return nil, err
	}

	var groups []struct {
		ID       int64  `json:"id"`
		FullPath string `json:"full_path"`
	}
	query := url.Values{"min_access_level": {"30"}, "per_page": {fmt.Sprint(maxOwners)}, "order_by": {"path"}}
	if err := g.Client.getJSON(ctx, g.API+"/groups?"+query.Encode(), nil, &groups); err != nil {
		return nil, err
	}

	owners := []RepositoryOwner{{Path: user.Username}}
	for _, group := range groups {
		owners = append(owners, RepositoryOwner{Path: group.FullPath, Group: true, ID: group.ID})
	}

	return owners, nil
}

// CreateRepository maakt een leeg project op GitLab, onder de gebruiker of onder een groep (bij nummer).
func (g *GitLabAdapter) CreateRepository(ctx context.Context, req RepositoryRequest) (Repository, error) {
	visibility := "public"
	if req.Private {
		visibility = "private"
	}
	body := map[string]any{"name": req.Name, "path": req.Name, "description": req.Description, "visibility": visibility}
	if req.Owner.Group {
		body["namespace_id"] = req.Owner.ID
	}

	var reply struct {
		FullName   string `json:"path_with_namespace"`
		Visibility string `json:"visibility"`
		HTTPURL    string `json:"http_url_to_repo"`
		SSHURL     string `json:"ssh_url_to_repo"`
		WebURL     string `json:"web_url"`
	}
	if err := g.Client.sendAction(ctx, http.MethodPost, g.API+"/projects", nil, body, &reply); err != nil {
		return Repository{}, refused(err, gitlabRight)
	}

	return Repository{
		FullName: reply.FullName, Description: req.Description, Private: reply.Visibility != "public",
		CloneURL: reply.HTTPURL, SSHURL: reply.SSHURL, WebURL: reply.WebURL,
	}, nil
}
