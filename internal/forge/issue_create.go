package forge

import (
	"context"
	"fmt"
	"net/url"
)

// Een issue aanmaken vanuit de tab Repository. GitHub, Forgejo en Gitea nemen "title" en "body"; GitLab neemt "title" en
// "description". Labels, toewijzing en mijlpalen laat de app aan de forge zelf.

// IssueRequest is wat de gebruiker invult bij een nieuwe issue.
type IssueRequest struct {
	Title string
	Body  string
}

// IssueCreator is een Adapter die ook een issue kan maken. Een forge die dat niet kan (Bitbucket, Azure DevOps), levert
// hem niet.
type IssueCreator interface {
	Adapter
	// CreateIssue maakt de issue. ErrNoAccess zonder token of bij een weigering, en RejectedError met de melding van de
	// forge als die de issue niet wil, bijvoorbeeld omdat issues bij deze repository uitstaan.
	CreateIssue(ctx context.Context, req IssueRequest) (Issue, error)
}

// CreateIssue maakt een issue op GitHub of GitHub Enterprise Server.
func (g *GitHubAdapter) CreateIssue(ctx context.Context, req IssueRequest) (Issue, error) {
	var reply githubStyleIssue

	target := fmt.Sprintf("%s/repos/%s/%s/issues", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo))
	if err := g.Client.postJSON(ctx, target, githubHeader, map[string]any{"title": req.Title, "body": req.Body}, &reply); err != nil {
		return Issue{}, err
	}

	return reply.issue(), nil
}

// CreateIssue maakt een issue op Forgejo, Gitea of Codeberg.
func (f *ForgejoAdapter) CreateIssue(ctx context.Context, req IssueRequest) (Issue, error) {
	var reply githubStyleIssue

	target := fmt.Sprintf("%s/repos/%s/%s/issues", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo))
	if err := f.Client.postJSON(ctx, target, nil, map[string]any{"title": req.Title, "body": req.Body}, &reply); err != nil {
		return Issue{}, err
	}

	return reply.issue(), nil
}

// CreateIssue maakt een issue op GitLab.
func (g *GitLabAdapter) CreateIssue(ctx context.Context, req IssueRequest) (Issue, error) {
	var reply struct {
		IID   int    `json:"iid"`
		URL   string `json:"web_url"`
		Title string `json:"title"`
		State string `json:"state"`
	}

	target := fmt.Sprintf("%s/projects/%s/issues", g.API, url.PathEscape(g.Project))
	if err := g.Client.postJSON(ctx, target, nil, map[string]any{"title": req.Title, "description": req.Body}, &reply); err != nil {
		return Issue{}, err
	}

	return Issue{Number: reply.IID, URL: reply.URL, Title: reply.Title, Body: req.Body, State: issueState(reply.State)}, nil
}
