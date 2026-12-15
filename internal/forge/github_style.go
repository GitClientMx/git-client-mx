package forge

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// githubStyle is een repository bij een forge met de API van GitHub (GitHub zelf, Forgejo en Gitea): dezelfde paden en
// antwoorden, alleen de header verschilt. Wat zo gelijk is, staat hier één keer.
type githubStyle struct {
	client *Client
	// repository is het API-adres van de repository: <api>/repos/<eigenaar>/<naam>.
	repository string
	header     http.Header
}

func (g *GitHubAdapter) style() githubStyle {
	return githubStyle{client: g.Client, repository: githubStyleRepositoryURL(g.API, g.Owner, g.Repo), header: githubHeader}
}

func (f *ForgejoAdapter) style() githubStyle {
	return githubStyle{client: f.Client, repository: githubStyleRepositoryURL(f.API, f.Owner, f.Repo)}
}

// githubStyleRepositoryURL is het API-adres van de repository.
func githubStyleRepositoryURL(api, owner, repo string) string {
	return fmt.Sprintf("%s/repos/%s/%s", api, url.PathEscape(owner), url.PathEscape(repo))
}

func (s githubStyle) issue(number int) string {
	return fmt.Sprintf("%s/issues/%d", s.repository, number)
}

func (s githubStyle) readIssue(ctx context.Context, number int) (Issue, bool, error) {
	var reply githubStyleIssue
	if err := s.client.getJSON(ctx, s.issue(number), s.header, &reply); err != nil {
		return orMissing(err, Issue{})
	}

	return reply.issue(), true, nil
}

func (s githubStyle) createIssue(ctx context.Context, req IssueRequest) (Issue, error) {
	body := map[string]any{"title": req.Title, "body": req.Body}
	if req.Assignee != "" {
		body["assignees"] = []string{req.Assignee}
	}

	var reply githubStyleIssue
	if err := s.client.postJSON(ctx, s.repository+"/issues", s.header, body, &reply); err != nil {
		return Issue{}, err
	}

	return reply.issue(), nil
}

// closeIssue sluit het issue, met eerst comment erbij als dat niet leeg is.
func (s githubStyle) closeIssue(ctx context.Context, number int, comment string) (Issue, error) {
	if comment != "" {
		var ignore json.RawMessage
		if err := s.client.postJSON(ctx, s.issue(number)+"/comments", s.header, map[string]any{"body": comment}, &ignore); err != nil {
			return Issue{}, err
		}
	}

	var reply githubStyleIssue
	if err := s.client.sendJSON(ctx, http.MethodPatch, s.issue(number), s.header, map[string]any{"state": "closed"}, &reply); err != nil {
		return Issue{}, err
	}

	return reply.issue(), nil
}

func (s githubStyle) findRelease(ctx context.Context, tag string) (ReleasePage, bool, error) {
	var reply githubStyleRelease
	err := s.client.getJSON(ctx, s.repository+"/releases/tags/"+url.PathEscape(tag), s.header, &reply)

	return orMissing(err, reply.page())
}

// commentOnRequest zet een opmerking bij een pull request; dat gaat via het issue met hetzelfde nummer.
func (s githubStyle) commentOnRequest(ctx context.Context, number int, body string) (RequestComment, error) {
	var reply githubCommentReply
	if err := s.client.sendAction(ctx, http.MethodPost, s.issue(number)+"/comments", s.header, map[string]any{"body": body}, &reply); err != nil {
		return RequestComment{}, err
	}

	return reply.comment(), nil
}

func (s githubStyle) editPullRequest(ctx context.Context, number int, fields map[string]any) error {
	return s.client.sendAction(ctx, http.MethodPatch, fmt.Sprintf("%s/pulls/%d", s.repository, number), s.header, fields, nil)
}
