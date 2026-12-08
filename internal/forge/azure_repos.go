package forge

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// De repositories van een organisatie op Azure DevOps: opsommen om te klonen, en er een aanmaken. De "eigenaar" van een
// repository is daar een project. Deze aanroepen gebruiken alleen de organisatie van de adapter, niet Project en Repo.

const azureRight = "The token needs the 'Code: Read, write & manage' scope, and your account the right to create repositories in the project."

// AzureTokenKey is de naam waaronder een token voor één organisatie in de kluis staat: "dev.azure.com/organisatie".
// Leeg voor een remote die niet op dev.azure.com staat.
func AzureTokenKey(remote Remote) string {
	if remote.Host != azureHost {
		return ""
	}

	organization, rest, _ := strings.Cut(remote.Path, "/")
	if organization == "v3" {
		organization, _, _ = strings.Cut(rest, "/")
	}

	return azureHost + "/" + strings.ToLower(organization)
}

// AzureOrganizationURL is een denkbeeldige repository in de organisatie van een sleutel van AzureTokenKey, waarmee de
// app zonder echte remote een adapter maakt. false als key geen organisatie noemt.
func AzureOrganizationURL(key string) (string, bool) {
	host, organization, ok := strings.Cut(key, "/")
	if !ok || host != azureHost || organization == "" || strings.Contains(organization, "/") {
		return "", false
	}

	return "https://" + key + "/_git/x", true
}

type azureRepository struct {
	Name     string `json:"name"`
	CloneURL string `json:"remoteUrl"`
	SSHURL   string `json:"sshUrl"`
	WebURL   string `json:"webUrl"`
	Disabled bool   `json:"isDisabled"`
	Fork     bool   `json:"isFork"`
	Project  struct {
		Name       string `json:"name"`
		Visibility string `json:"visibility"`
	} `json:"project"`
}

// repository: Azure zet de organisatie als gebruikersnaam in het https-adres, en de app weigert zo een remote.
func (r azureRepository) repository() Repository {
	return Repository{
		FullName: r.Project.Name + "/" + r.Name, Private: r.Project.Visibility != "public", Fork: r.Fork,
		Archived: r.Disabled, CloneURL: withoutUser(r.CloneURL), SSHURL: r.SSHURL, WebURL: r.WebURL,
	}
}

// ListRepositories geeft de repositories van de organisatie. Azure geeft ze in één antwoord, zonder datum.
func (a *AzureAdapter) ListRepositories(ctx context.Context, limit int) ([]Repository, error) {
	var reply struct {
		Value []azureRepository `json:"value"`
	}
	if err := a.Client.getJSON(ctx, a.API+"/_apis/git/repositories?api-version="+azureVersion, nil, &reply); err != nil {
		return nil, err
	}

	repositories := make([]Repository, 0, min(len(reply.Value), limit))
	for _, item := range reply.Value[:min(len(reply.Value), limit)] {
		repositories = append(repositories, item.repository())
	}

	return repositories, nil
}

// RepositoryOwners geeft de projecten van de organisatie.
func (a *AzureAdapter) RepositoryOwners(ctx context.Context) ([]RepositoryOwner, error) {
	var reply struct {
		Value []struct {
			Name string `json:"name"`
		} `json:"value"`
	}
	target := a.API + "/_apis/projects?$top=" + strconv.Itoa(maxOwners) + "&api-version=" + azureVersion
	if err := a.Client.getJSON(ctx, target, nil, &reply); err != nil {
		return nil, err
	}

	owners := make([]RepositoryOwner, 0, len(reply.Value))
	for _, project := range reply.Value {
		owners = append(owners, RepositoryOwner{Path: project.Name, Group: true})
	}

	return owners, nil
}

// CreateRepository maakt een lege repository in een project. Hoe zichtbaar hij is, bepaalt het project, en een
// beschrijving heeft een repository op Azure niet.
func (a *AzureAdapter) CreateRepository(ctx context.Context, req RepositoryRequest) (Repository, error) {
	if !req.Private {
		return Repository{}, &RejectedError{
			Status:  http.StatusBadRequest,
			Message: "On Azure DevOps a repository is as visible as its project: choose a private repository.",
		}
	}

	var reply azureRepository
	target := a.API + "/" + url.PathEscape(req.Owner.Path) + "/_apis/git/repositories?api-version=" + azureVersion
	if err := a.Client.sendAction(ctx, http.MethodPost, target, nil, map[string]string{"name": req.Name}, &reply); err != nil {
		return Repository{}, refused(err, azureRight)
	}

	return reply.repository(), nil
}
