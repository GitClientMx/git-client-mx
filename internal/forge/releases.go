package forge

import (
	"context"
	"errors"
	"fmt"
	"net/url"
)

// De release op de forge (roadmap 26): na een tag die de app pusht, maakt de workflow van de
// repository (of de gebruiker) bij de forge een release met bestanden. De app volgt die pagina:
// is hij er al, en hoeveel bestanden zitten erbij. Hij maakt zelf nooit een release bij de forge.

// ReleasePage is een release zoals de forge hem toont.
type ReleasePage struct {
	// URL is de pagina op de forge.
	URL  string
	Name string
	// Assets is hoeveel bestanden er bij de release staan (zonder de broncode die de forge zelf maakt).
	Assets     int
	Draft      bool
	Prerelease bool
}

// ReleaseFinder is een Adapter die de release bij een tag kan opzoeken. Het is leesbaar zonder
// token voor een publieke repository.
type ReleaseFinder interface {
	Adapter
	// FindRelease geeft de release van tag; false als de forge er (nog) geen heeft.
	FindRelease(ctx context.Context, tag string) (ReleasePage, bool, error)
}

// githubStyleRelease is het antwoord van GitHub en Forgejo (en Gitea): ze lijken op elkaar.
type githubStyleRelease struct {
	URL        string     `json:"html_url"`
	Name       string     `json:"name"`
	Draft      bool       `json:"draft"`
	Prerelease bool       `json:"prerelease"`
	Assets     []struct{} `json:"assets"`
}

func (r githubStyleRelease) page() ReleasePage {
	return ReleasePage{URL: r.URL, Name: r.Name, Assets: len(r.Assets), Draft: r.Draft, Prerelease: r.Prerelease}
}

// FindRelease zoekt de release van tag bij GitHub.
func (g *GitHubAdapter) FindRelease(ctx context.Context, tag string) (ReleasePage, bool, error) {
	var reply githubStyleRelease
	target := fmt.Sprintf("%s/repos/%s/%s/releases/tags/%s", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), url.PathEscape(tag))

	return found(g.Client.getJSON(ctx, target, githubHeader, &reply), reply.page())
}

// FindRelease zoekt de release van tag bij GitLab.
func (g *GitLabAdapter) FindRelease(ctx context.Context, tag string) (ReleasePage, bool, error) {
	var reply struct {
		Name  string `json:"name"`
		Links struct {
			Self string `json:"self"`
		} `json:"_links"`
		Assets struct {
			Links []struct{} `json:"links"`
		} `json:"assets"`
	}
	target := fmt.Sprintf("%s/projects/%s/releases/%s", g.API, url.PathEscape(g.Project), url.PathEscape(tag))

	return found(g.Client.getJSON(ctx, target, nil, &reply), ReleasePage{URL: reply.Links.Self, Name: reply.Name, Assets: len(reply.Assets.Links)})
}

// FindRelease zoekt de release van tag bij Forgejo of Gitea.
func (f *ForgejoAdapter) FindRelease(ctx context.Context, tag string) (ReleasePage, bool, error) {
	var reply githubStyleRelease
	target := fmt.Sprintf("%s/repos/%s/%s/releases/tags/%s", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), url.PathEscape(tag))

	return found(f.Client.getJSON(ctx, target, nil, &reply), reply.page())
}

// found zet de uitslag van een opzoeking om: een 404 is "nog geen release", geen fout.
func found(err error, page ReleasePage) (ReleasePage, bool, error) {
	switch {
	case err == nil:
		return page, true, nil
	case errors.Is(err, errNotFound):
		return ReleasePage{}, false, nil
	default:
		return ReleasePage{}, false, err
	}
}
