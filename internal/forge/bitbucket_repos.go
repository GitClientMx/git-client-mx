package forge

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// De repositories bij Bitbucket Cloud. Er is geen lijst over alle workspaces heen: eerst de workspaces van de
// gebruiker, dan per workspace de repositories. Een repository staat altijd in een workspace, ook die van de
// gebruiker zelf, dus elke eigenaar is hier een groep.

const (
	// bitbucketPageSize is de grootste pagina die Bitbucket bij repositories geeft.
	bitbucketPageSize = 100
	bitbucketRight    = "The API token needs the 'admin:repository:bitbucket' scope, and your role in the workspace must allow creating repositories."
)

type bitbucketRepository struct {
	FullName    string    `json:"full_name"`
	Description string    `json:"description"`
	Private     bool      `json:"is_private"`
	Parent      *struct{} `json:"parent"`
	Updated     time.Time `json:"updated_on"`
	Links       struct {
		HTML struct {
			Href string `json:"href"`
		} `json:"html"`
		Clone []struct {
			Name string `json:"name"`
			Href string `json:"href"`
		} `json:"clone"`
	} `json:"links"`
}

func (r bitbucketRepository) repository() Repository {
	repository := Repository{
		FullName: r.FullName, Description: r.Description, Private: r.Private, Fork: r.Parent != nil,
		WebURL: r.Links.HTML.Href, Updated: r.Updated,
	}
	for _, link := range r.Links.Clone {
		switch link.Name {
		case "https":
			repository.CloneURL = withoutUser(link.Href)
		case "ssh":
			repository.SSHURL = link.Href
		}
	}

	return repository
}

// withoutUser haalt de gebruikersnaam uit een https-adres: Bitbucket zet die in het kloonadres, en dan zou hij in
// .git/config komen en bepalen met welke naam git inlogt.
func withoutUser(address string) string {
	parsed, err := url.Parse(address)
	if err != nil || parsed.User == nil {
		return address
	}
	parsed.User = nil

	return parsed.String()
}

// workspaces geeft de namen (slugs) van de workspaces van de gebruiker, hoogstens één pagina.
func (b *BitbucketAdapter) workspaces(ctx context.Context) ([]string, error) {
	var page bitbucketPage[struct {
		Workspace struct {
			Slug string `json:"slug"`
		} `json:"workspace"`
	}]
	if err := b.Client.getJSON(ctx, fmt.Sprintf("%s/user/workspaces?pagelen=%d", b.API, maxOwners), nil, &page); err != nil {
		return nil, err
	}

	slugs := make([]string, 0, len(page.Values))
	for _, item := range page.Values {
		if item.Workspace.Slug != "" {
			slugs = append(slugs, item.Workspace.Slug)
		}
	}

	return slugs, nil
}

// ListRepositories geeft de repositories uit alle workspaces van de gebruiker, per workspace de laatst gewijzigde
// eerst. Bij meer dan limit blijven de laatst gewijzigde over.
func (b *BitbucketAdapter) ListRepositories(ctx context.Context, limit int) ([]Repository, error) {
	workspaces, err := b.workspaces(ctx)
	if err != nil {
		return nil, err
	}

	var all []Repository
	for _, workspace := range workspaces {
		found := 0
		for page := 1; found < limit; page++ {
			query := url.Values{
				"role":    {"member"},
				"sort":    {"-updated_on"},
				"pagelen": {fmt.Sprint(bitbucketPageSize)},
				"page":    {fmt.Sprint(page)},
			}
			var reply bitbucketPage[bitbucketRepository]
			target := b.API + "/repositories/" + url.PathEscape(workspace) + "?" + query.Encode()
			if err := b.Client.getJSON(ctx, target, nil, &reply); err != nil {
				return all, err
			}
			for _, item := range reply.Values {
				all = append(all, item.repository())
			}
			found += len(reply.Values)
			if reply.Next == "" || len(reply.Values) == 0 {
				break
			}
		}
	}
	slices.SortStableFunc(all, func(x, y Repository) int { return y.Updated.Compare(x.Updated) })

	return all[:min(len(all), limit)], nil
}

// CurrentUser geeft de gebruiker van het token, in dezelfde vorm als de schrijver en reviewers van een pull request.
func (b *BitbucketAdapter) CurrentUser(ctx context.Context) (string, error) {
	var user bitbucketUser
	if err := b.Client.getJSON(ctx, b.API+"/user", nil, &user); err != nil {
		return "", err
	}
	if user.name() == "" {
		return "", ErrNoUser
	}

	return user.name(), nil
}

// RepositoryOwners geeft de workspaces van de gebruiker. Of er een repository in mag, blijkt pas bij het aanmaken.
func (b *BitbucketAdapter) RepositoryOwners(ctx context.Context) ([]RepositoryOwner, error) {
	workspaces, err := b.workspaces(ctx)
	if err != nil {
		return nil, err
	}

	owners := make([]RepositoryOwner, 0, len(workspaces))
	for _, workspace := range workspaces {
		owners = append(owners, RepositoryOwner{Path: workspace, Group: true})
	}

	return owners, nil
}

// CreateRepository maakt een lege repository in een workspace. Het adres krijgt de naam in kleine letters; Bitbucket
// staat in een adres geen hoofdletters toe.
func (b *BitbucketAdapter) CreateRepository(ctx context.Context, req RepositoryRequest) (Repository, error) {
	target := b.API + "/repositories/" + url.PathEscape(req.Owner.Path) + "/" + url.PathEscape(strings.ToLower(req.Name))
	body := map[string]any{"scm": "git", "name": req.Name, "description": req.Description, "is_private": req.Private}

	var reply bitbucketRepository
	if err := b.Client.sendAction(ctx, http.MethodPost, target, nil, body, &reply); err != nil {
		return Repository{}, refused(err, bitbucketRight)
	}

	return reply.repository(), nil
}
