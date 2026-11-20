package forge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Pull en merge requests (roadmap 26, fase 2): een branch die op de remote staat, aanbieden aan de
// forge voor review. Wat GitHub en Forgejo een pull request noemen, heet bij GitLab een merge
// request; RequestName volgt de forge.

// PullRequestRequest is wat de forge nodig heeft voor een pull of merge request.
type PullRequestRequest struct {
	Title string
	Body  string
	// Head is de branch met de wijzigingen, Base de branch waarin ze moeten komen.
	Head string
	Base string
}

// PullRequest is een pull of merge request die de forge maakte.
type PullRequest struct {
	// URL is de pagina op de forge.
	URL    string
	Number int
}

// PullRequester is een Adapter die ook een pull of merge request kan maken. Een forge die dat niet
// kan (Bitbucket, Azure DevOps), levert hem niet.
type PullRequester interface {
	Adapter
	// CreatePullRequest maakt de request. ErrNoAccess zonder token of bij een weigering, en
	// ErrRequestExists als er voor Head en Base al een open request is.
	CreatePullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error)
	// FindPullRequest zoekt de open request voor Head en Base; false als er geen is.
	FindPullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, bool, error)
}

// ErrRequestExists betekent: er is voor deze branch en basis al een open pull of merge request.
var ErrRequestExists = errors.New("forge: a request for this branch already exists")

// RejectedError is een weigering van de forge met zijn eigen melding, zoals "Base does not exist".
type RejectedError struct {
	Status  int
	Message string
}

func (e *RejectedError) Error() string {
	return fmt.Sprintf("forge: HTTP %d: %s", e.Status, e.Message)
}

// RequestName is hoe de forge een pull of merge request noemt.
func RequestName(kind Kind) string {
	if kind == GitLab {
		return "merge request"
	}

	return "pull request"
}

// postJSON stuurt body als JSON naar target en leest het antwoord in into. Zonder token (of over
// http, waar het niet meegaat) heeft het geen zin: ErrNoAccess. Een weigering met een melding komt
// terug als RejectedError, zodat de gebruiker leest wat de forge zegt.
func (c *Client) postJSON(ctx context.Context, target string, header http.Header, body, into any) error {
	if c.Token == "" || c.rejected.Load() || !strings.HasPrefix(target, "https://") {
		return ErrNoAccess
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	for key, values := range header {
		req.Header[key] = values
	}
	req.Header.Set("Content-Type", "application/json")
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)

	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // Alleen gelezen.

	if limit := c.rateLimit(resp); limit != nil {
		return limit
	}

	data, _ := io.ReadAll(io.LimitReader(resp.Body, maxBody)) //nolint:errcheck // Een half antwoord geeft hieronder een lege melding.
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated:
		return json.Unmarshal(data, into)
	case http.StatusUnauthorized:
		c.rejected.Store(true)

		return ErrNoAccess
	case http.StatusForbidden:
		return ErrNoAccess
	}

	message := forgeMessage(data)
	if (resp.StatusCode == http.StatusConflict || resp.StatusCode == http.StatusUnprocessableEntity) && existsMessage(message) {
		return ErrRequestExists
	}

	return &RejectedError{Status: resp.StatusCode, Message: message}
}

// forgeMessage haalt de melding uit het antwoord van een forge: GitHub geeft "message" (met
// "errors" erbij), GitLab "message" of "error", Forgejo "message".
func forgeMessage(data []byte) string {
	var reply struct {
		Message any    `json:"message"`
		Error   string `json:"error"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return strings.TrimSpace(string(bytes.TrimSpace(data[:min(len(data), 300)])))
	}

	var parts []string
	switch message := reply.Message.(type) {
	case string:
		parts = append(parts, message)
	case []any:
		for _, item := range message {
			parts = append(parts, fmt.Sprint(item))
		}
	case map[string]any:
		for key, value := range message {
			parts = append(parts, fmt.Sprintf("%s: %v", key, value))
		}
	}
	if reply.Error != "" {
		parts = append(parts, reply.Error)
	}
	for _, e := range reply.Errors {
		if e.Message != "" {
			parts = append(parts, e.Message)
		}
	}

	return strings.Join(parts, "; ")
}

func existsMessage(message string) bool {
	message = strings.ToLower(message)

	return strings.Contains(message, "already exists") || strings.Contains(message, "already been taken") ||
		strings.Contains(message, "pull request already") || strings.Contains(message, "already a pull request")
}

// CreatePullRequest maakt een pull request op GitHub of GitHub Enterprise Server.
func (g *GitHubAdapter) CreatePullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error) {
	target := fmt.Sprintf("%s/repos/%s/%s/pulls", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo))
	body := map[string]string{"title": req.Title, "body": req.Body, "head": req.Head, "base": req.Base}

	var reply struct {
		URL    string `json:"html_url"`
		Number int    `json:"number"`
	}
	if err := g.Client.postJSON(ctx, target, githubHeader, body, &reply); err != nil {
		return PullRequest{}, err
	}

	return PullRequest{URL: reply.URL, Number: reply.Number}, nil
}

// CreatePullRequest maakt een merge request op GitLab.
func (g *GitLabAdapter) CreatePullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error) {
	target := fmt.Sprintf("%s/projects/%s/merge_requests", g.API, url.PathEscape(g.Project))
	body := map[string]string{"title": req.Title, "description": req.Body, "source_branch": req.Head, "target_branch": req.Base}

	var reply struct {
		URL    string `json:"web_url"`
		Number int    `json:"iid"`
	}
	if err := g.Client.postJSON(ctx, target, nil, body, &reply); err != nil {
		return PullRequest{}, err
	}

	return PullRequest{URL: reply.URL, Number: reply.Number}, nil
}

// CreatePullRequest maakt een pull request op Forgejo of Gitea.
func (f *ForgejoAdapter) CreatePullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error) {
	target := fmt.Sprintf("%s/repos/%s/%s/pulls", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo))
	body := map[string]string{"title": req.Title, "body": req.Body, "head": req.Head, "base": req.Base}

	var reply struct {
		URL    string `json:"html_url"`
		Number int    `json:"number"`
	}
	if err := f.Client.postJSON(ctx, target, nil, body, &reply); err != nil {
		return PullRequest{}, err
	}

	return PullRequest{URL: reply.URL, Number: reply.Number}, nil
}

// FindPullRequest zoekt de open pull request van head naar base op GitHub.
func (g *GitHubAdapter) FindPullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, bool, error) {
	query := url.Values{"state": {"open"}, "head": {g.Owner + ":" + req.Head}, "base": {req.Base}, "per_page": {"1"}}
	target := fmt.Sprintf("%s/repos/%s/%s/pulls?%s", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), query.Encode())

	var reply []struct {
		URL    string `json:"html_url"`
		Number int    `json:"number"`
	}
	if err := g.Client.getJSON(ctx, target, githubHeader, &reply); err != nil {
		return PullRequest{}, false, err
	}
	if len(reply) == 0 {
		return PullRequest{}, false, nil
	}

	return PullRequest{URL: reply[0].URL, Number: reply[0].Number}, true, nil
}

// FindPullRequest zoekt de open merge request van head naar base op GitLab.
func (g *GitLabAdapter) FindPullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, bool, error) {
	query := url.Values{"state": {"opened"}, "source_branch": {req.Head}, "target_branch": {req.Base}, "per_page": {"1"}}
	target := fmt.Sprintf("%s/projects/%s/merge_requests?%s", g.API, url.PathEscape(g.Project), query.Encode())

	var reply []struct {
		URL    string `json:"web_url"`
		Number int    `json:"iid"`
	}
	if err := g.Client.getJSON(ctx, target, nil, &reply); err != nil {
		return PullRequest{}, false, err
	}
	if len(reply) == 0 {
		return PullRequest{}, false, nil
	}

	return PullRequest{URL: reply[0].URL, Number: reply[0].Number}, true, nil
}

// FindPullRequest zoekt de open pull request van head naar base op Forgejo of Gitea. Die API kent
// geen filter op branch: de app leest de open requests en kiest er één.
func (f *ForgejoAdapter) FindPullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, bool, error) {
	target := fmt.Sprintf("%s/repos/%s/%s/pulls?state=open&limit=50", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo))

	var reply []struct {
		URL    string `json:"html_url"`
		Number int    `json:"number"`
		Head   struct {
			Ref string `json:"ref"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	}
	if err := f.Client.getJSON(ctx, target, nil, &reply); err != nil {
		return PullRequest{}, false, err
	}
	for _, pull := range reply {
		if pull.Head.Ref == req.Head && pull.Base.Ref == req.Base {
			return PullRequest{URL: pull.URL, Number: pull.Number}, true, nil
		}
	}

	return PullRequest{}, false, nil
}
