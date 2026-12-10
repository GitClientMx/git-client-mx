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
	"slices"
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
	// Draft maakt er een concept van: nog niet klaar voor review.
	Draft bool
	// Labels zijn namen van labels die al bij de repository bestaan; Reviewers zijn
	// gebruikersnamen. Wat de forge niet kent of niet aanneemt, komt als waarschuwing terug en
	// laat de request zelf staan.
	Labels    []string
	Reviewers []string
}

// PullRequest is een pull of merge request die de forge maakte.
type PullRequest struct {
	// URL is de pagina op de forge.
	URL    string
	Number int
	// Warnings zijn de extra's (labels, reviewers) die niet gelukt zijn. De request bestaat dan wel.
	Warnings []string
}

// PullRequester is een Adapter die ook een pull of merge request kan maken. Een forge die dat niet
// kan, levert hem niet.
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
	return c.sendJSON(ctx, http.MethodPost, target, header, body, into)
}

// sendJSON is postJSON met een andere methode: PATCH (GitHub, Forgejo) of PUT (GitLab) om iets te veranderen, zoals een
// issue sluiten.
func (c *Client) sendJSON(ctx context.Context, method, target string, header http.Header, body, into any) error {
	return c.send(ctx, method, target, header, body, into, false)
}

// sendAction is sendJSON voor handelingen die iets op de forge veranderen (mergen, reageren, goedkeuren). Het verschilt
// in drie dingen: een 403 komt terug als RejectedError met de melding van de forge, zodat de gebruiker leest welk recht
// er mist (ErrNoAccess zegt dat niet); 204 en een leeg antwoord tellen als gelukt, want Forgejo geeft dat bij een merge;
// en into mag nil zijn.
func (c *Client) sendAction(ctx context.Context, method, target string, header http.Header, body, into any) error {
	return c.send(ctx, method, target, header, body, into, true)
}

func (c *Client) send(ctx context.Context, method, target string, header http.Header, body, into any, action bool) error {
	if c.Token == "" || c.rejected.Load() || !strings.HasPrefix(target, "https://") {
		return ErrNoAccess
	}

	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return err
	}
	for key, values := range header {
		req.Header[key] = values
	}
	// Alleen met inhoud: Bitbucket weigert een leeg verzoek dat zegt JSON te zijn (goedkeuren gaf 400).
	// Een eigen soort in header gaat voor, zoals JSON Patch bij de work items van Azure.
	if body != nil && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	req.Header.Set("Authorization", c.authorization())

	client := safeClient(c.HTTP)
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
	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		if into == nil || (action && len(bytes.TrimSpace(data)) == 0) {
			return nil
		}

		return json.Unmarshal(data, into)
	// 203: de inlogpagina van Azure DevOps in plaats van een 401.
	case http.StatusUnauthorized, http.StatusNonAuthoritativeInfo:
		if ctx.Value(optionalKey{}) == nil {
			c.rejected.Store(true)
		}

		return ErrNoAccess
	case http.StatusForbidden:
		if action {
			return &RejectedError{Status: resp.StatusCode, Message: scopeMessage(resp, forgeMessage(data))}
		}

		return ErrNoAccess
	}

	message := forgeMessage(data)
	if resp.StatusCode == http.StatusNotFound {
		message = scopeMessage(resp, message)
	}
	if (resp.StatusCode == http.StatusConflict || resp.StatusCode == http.StatusUnprocessableEntity) && existsMessage(message) {
		return ErrRequestExists
	}

	return &RejectedError{Status: resp.StatusCode, Message: message}
}

// scopeMessage maakt van een melding als "Not Found" een die zegt welk recht het token mist. GitHub antwoordt zo op een
// klassiek token zonder de scope voor dit eindpunt (bijvoorbeeld admin:ssh_signing_key), en noemt in X-Accepted-OAuth-Scopes
// welke scopes volstaan en in X-OAuth-Scopes welke het token heeft. Een token zonder X-OAuth-Scopes (fine-grained) of een
// eindpunt zonder vereiste scopes laat de melding zoals ze was.
func scopeMessage(resp *http.Response, message string) string {
	needed := splitScopes(resp.Header.Get("X-Accepted-OAuth-Scopes"))
	if len(needed) == 0 || resp.Header.Get("X-OAuth-Scopes") == "" {
		return message
	}

	have := splitScopes(resp.Header.Get("X-OAuth-Scopes"))
	for _, scope := range needed {
		if slices.Contains(have, scope) {
			return message
		}
	}

	return fmt.Sprintf("%s (the token lacks the scope %s; it has %s)", message, strings.Join(needed, " or "), strings.Join(have, ", "))
}

func splitScopes(header string) []string {
	var scopes []string
	for _, scope := range strings.Split(header, ",") {
		if scope = strings.TrimSpace(scope); scope != "" {
			scopes = append(scopes, scope)
		}
	}

	return scopes
}

// forgeMessage haalt de melding uit het antwoord van een forge: GitHub geeft "message" (met
// "errors" erbij), GitLab "message" of "error", Forgejo "message", Bitbucket een object "error" met
// daarin "message".
func forgeMessage(data []byte) string {
	var reply struct {
		Message any `json:"message"`
		Error   any `json:"error"`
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
	switch failure := reply.Error.(type) {
	case string:
		if failure != "" {
			parts = append(parts, failure)
		}
	case map[string]any:
		if message, ok := failure["message"].(string); ok && message != "" {
			parts = append(parts, message)
		}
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
	body := map[string]any{"title": req.Title, "body": req.Body, "head": req.Head, "base": req.Base}
	if req.Draft {
		body["draft"] = true
	}

	var reply struct {
		URL    string `json:"html_url"`
		Number int    `json:"number"`
	}
	if err := g.Client.postJSON(ctx, target, githubHeader, body, &reply); err != nil {
		return PullRequest{}, err
	}

	created := PullRequest{URL: reply.URL, Number: reply.Number}
	var ignore json.RawMessage
	if len(req.Labels) > 0 {
		labels := fmt.Sprintf("%s/repos/%s/%s/issues/%d/labels", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), reply.Number)
		if err := g.Client.postJSON(ctx, labels, githubHeader, map[string][]string{"labels": req.Labels}, &ignore); err != nil {
			created.Warnings = append(created.Warnings, extraWarning("add the labels", err))
		}
	}
	if len(req.Reviewers) > 0 {
		reviewers := fmt.Sprintf("%s/repos/%s/%s/pulls/%d/requested_reviewers", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), reply.Number)
		if err := g.Client.postJSON(ctx, reviewers, githubHeader, map[string][]string{"reviewers": req.Reviewers}, &ignore); err != nil {
			created.Warnings = append(created.Warnings, extraWarning("ask the reviewers", err))
		}
	}

	return created, nil
}

// CreatePullRequest maakt een merge request op GitLab.
func (g *GitLabAdapter) CreatePullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error) {
	target := fmt.Sprintf("%s/projects/%s/merge_requests", g.API, url.PathEscape(g.Project))
	title := req.Title
	if req.Draft {
		// GitLab maakt er een concept van aan het voorvoegsel "Draft:".
		title = "Draft: " + title
	}
	body := map[string]any{"title": title, "description": req.Body, "source_branch": req.Head, "target_branch": req.Base}
	if len(req.Labels) > 0 {
		body["labels"] = strings.Join(req.Labels, ",")
	}

	// Reviewers zijn bij GitLab gebruikers-ID's, geen namen: eerst opzoeken.
	var warnings []string
	var ids []int
	for _, name := range req.Reviewers {
		var users []struct {
			ID int `json:"id"`
		}
		if err := g.Client.getJSON(ctx, g.API+"/users?username="+url.QueryEscape(name), nil, &users); err != nil || len(users) == 0 {
			warnings = append(warnings, "Could not find the reviewer "+name+".")

			continue
		}
		ids = append(ids, users[0].ID)
	}
	if len(ids) > 0 {
		body["reviewer_ids"] = ids
	}

	var reply struct {
		URL    string `json:"web_url"`
		Number int    `json:"iid"`
	}
	if err := g.Client.postJSON(ctx, target, nil, body, &reply); err != nil {
		return PullRequest{}, err
	}

	return PullRequest{URL: reply.URL, Number: reply.Number, Warnings: warnings}, nil
}

// CreatePullRequest maakt een pull request op Forgejo of Gitea.
func (f *ForgejoAdapter) CreatePullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error) {
	target := fmt.Sprintf("%s/repos/%s/%s/pulls", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo))
	title := req.Title
	if req.Draft {
		// Forgejo en Gitea maken er een concept van aan het voorvoegsel "WIP:".
		title = "WIP: " + title
	}
	body := map[string]any{"title": title, "body": req.Body, "head": req.Head, "base": req.Base}

	// Labels zijn bij Forgejo ID's, geen namen: eerst de labels van de repository ophalen.
	var warnings []string
	if len(req.Labels) > 0 {
		var existing []forgejoLabel
		list := fmt.Sprintf("%s/repos/%s/%s/labels?limit=50", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo))
		err := f.Client.getJSON(ctx, list, nil, &existing)

		var ids []int64
		for _, name := range req.Labels {
			index := slices.IndexFunc(existing, func(label forgejoLabel) bool { return strings.EqualFold(label.Name, name) })
			if err != nil || index < 0 {
				warnings = append(warnings, "Could not find the label "+name+".")

				continue
			}
			ids = append(ids, existing[index].ID)
		}
		if len(ids) > 0 {
			body["labels"] = ids
		}
	}

	var reply struct {
		URL    string `json:"html_url"`
		Number int    `json:"number"`
	}
	if err := f.Client.postJSON(ctx, target, nil, body, &reply); err != nil {
		return PullRequest{}, err
	}

	created := PullRequest{URL: reply.URL, Number: reply.Number, Warnings: warnings}
	if len(req.Reviewers) > 0 {
		reviewers := fmt.Sprintf("%s/repos/%s/%s/pulls/%d/requested_reviewers", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), reply.Number)

		var ignore json.RawMessage
		if err := f.Client.postJSON(ctx, reviewers, nil, map[string][]string{"reviewers": req.Reviewers}, &ignore); err != nil {
			created.Warnings = append(created.Warnings, extraWarning("ask the reviewers", err))
		}
	}

	return created, nil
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

// forgejoLabel is een label van een repository bij Forgejo of Gitea.
type forgejoLabel struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// extraWarning maakt van een mislukt extra (labels, reviewers) een zin voor de gebruiker, met de
// melding van de forge als die er is. Het token komt er nooit in.
func extraWarning(what string, err error) string {
	var rejected *RejectedError

	switch {
	case errors.Is(err, ErrNoAccess):
		return "Could not " + what + ": the token is not allowed to do that."
	case errors.As(err, &rejected) && rejected.Message != "":
		return "Could not " + what + ": " + strings.TrimRight(rejected.Message, ". ") + "."
	default:
		return "Could not " + what + "."
	}
}
