package forge

import (
	"context"
	"fmt"
	"net/url"
)

// Een issue aanmaken vanuit de tab Repository. GitHub, Forgejo en Gitea nemen "title" en "body"; GitLab neemt "title" en
// "description". De issue gaat naar wie hem maakt: de gebruiker van het token. Labels en mijlpalen laat de app aan de
// forge zelf.

// IssueRequest is wat de gebruiker invult bij een nieuwe issue.
type IssueRequest struct {
	Title string
	Body  string
	// Assignee is de gebruiker van het token, zoals UserLooker.CurrentUser hem geeft: aan hem wijst de forge de issue toe.
	// Leeg is niemand. GitLab en Azure DevOps kennen een gebruiker onder een andere naam dan die en vragen die zelf op.
	Assignee string
}

// IssueCreator is een Adapter die ook een issue kan maken. Een forge die dat niet kan (Bitbucket), levert
// hem niet.
type IssueCreator interface {
	Adapter
	// CreateIssue maakt de issue. ErrNoAccess zonder token of bij een weigering, en RejectedError met de melding van de
	// forge als die de issue niet wil, bijvoorbeeld omdat issues bij deze repository uitstaan. Issue.Assignees zegt of de
	// forge de toewijzing aannam: GitHub laat hem stil weg bij een token zonder schrijfrecht.
	CreateIssue(ctx context.Context, req IssueRequest) (Issue, error)
}

// CreateIssue maakt een issue op GitHub of GitHub Enterprise Server.
func (g *GitHubAdapter) CreateIssue(ctx context.Context, req IssueRequest) (Issue, error) {
	return g.style().createIssue(ctx, req)
}

// CreateIssue maakt een issue op Forgejo, Gitea of Codeberg.
func (f *ForgejoAdapter) CreateIssue(ctx context.Context, req IssueRequest) (Issue, error) {
	return f.style().createIssue(ctx, req)
}

// CreateIssue maakt een issue op GitLab.
func (g *GitLabAdapter) CreateIssue(ctx context.Context, req IssueRequest) (Issue, error) {
	var reply struct {
		IID       int    `json:"iid"`
		URL       string `json:"web_url"`
		Title     string `json:"title"`
		State     string `json:"state"`
		Assignees []struct {
			Username string `json:"username"`
		} `json:"assignees"`
	}

	body := map[string]any{"title": req.Title, "description": req.Body}
	if req.Assignee != "" {
		// GitLab wijst toe op het nummer van de gebruiker, niet op zijn naam. Zonder nummer komt de issue er zonder
		// toewijzing: de issue gaat voor.
		if user, err := g.user(ctx); err == nil && user.ID > 0 {
			body["assignee_ids"] = []int{user.ID}
		}
	}

	target := fmt.Sprintf("%s/projects/%s/issues", g.API, url.PathEscape(g.Project))
	if err := g.Client.postJSON(ctx, target, nil, body, &reply); err != nil {
		return Issue{}, err
	}

	issue := Issue{Number: reply.IID, URL: reply.URL, Title: reply.Title, Body: req.Body, State: issueState(reply.State)}
	for _, user := range reply.Assignees {
		issue.Assignees = append(issue.Assignees, user.Username)
	}

	return issue, nil
}
