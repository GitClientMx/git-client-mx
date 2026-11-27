package forge

import (
	"context"
	"errors"
	"net/http"
)

// De gebruiker achter het token, per forge. GitHub en Forgejo geven hem op /user als "login", GitLab als "username".

// ErrNoUser betekent dat de forge geen gebruikersnaam gaf: het token hoort bij niemand.
var ErrNoUser = errors.New("forge: no user behind the token")

func githubStyleUser(ctx context.Context, client *Client, api string, header http.Header) (string, error) {
	var user struct {
		Login string `json:"login"`
	}
	if err := client.getJSON(ctx, api+"/user", header, &user); err != nil {
		return "", err
	}
	if user.Login == "" {
		return "", ErrNoUser
	}

	return user.Login, nil
}

// CurrentUser geeft de gebruiker van het token bij GitHub.
func (g *GitHubAdapter) CurrentUser(ctx context.Context) (string, error) {
	return githubStyleUser(ctx, g.Client, g.API, githubHeader)
}

// CurrentUser geeft de gebruiker van het token bij Forgejo, Gitea of Codeberg.
func (f *ForgejoAdapter) CurrentUser(ctx context.Context) (string, error) {
	return githubStyleUser(ctx, f.Client, f.API, nil)
}

// CurrentUser geeft de gebruiker van het token bij GitLab.
func (g *GitLabAdapter) CurrentUser(ctx context.Context) (string, error) {
	var user struct {
		Username string `json:"username"`
	}
	if err := g.Client.getJSON(ctx, g.API+"/user", nil, &user); err != nil {
		return "", err
	}
	if user.Username == "" {
		return "", ErrNoUser
	}

	return user.Username, nil
}
