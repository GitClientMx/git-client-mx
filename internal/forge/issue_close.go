package forge

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// Een issue sluiten vanuit de tab Repository, met een reactie erbij als de gebruiker er een schreef. GitHub, Forgejo en
// Gitea zetten "state" op "closed" met PATCH; GitLab neemt "state_event": "close" met PUT. Een reactie heet bij GitLab een
// note. Eerst de reactie en dan het sluiten: lukt de reactie niet, dan blijft de issue open en kan de gebruiker het
// opnieuw proberen, in plaats van een gesloten issue zonder uitleg.

// IssueCloser is een Adapter die ook een issue kan sluiten. Een forge die dat niet kan (Bitbucket, Azure DevOps), levert
// hem niet.
type IssueCloser interface {
	Adapter
	// CloseIssue sluit issue number. Met een comment zet de forge die eerst als reactie bij de issue. ErrNoAccess zonder
	// token of bij een weigering, en RejectedError met de melding van de forge als die niet wil.
	CloseIssue(ctx context.Context, number int, comment string) (Issue, error)
}

// CloseIssue sluit een issue op GitHub of GitHub Enterprise Server.
func (g *GitHubAdapter) CloseIssue(ctx context.Context, number int, comment string) (Issue, error) {
	issue := fmt.Sprintf("%s/repos/%s/%s/issues/%d", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), number)
	if comment != "" {
		var ignore json.RawMessage
		if err := g.Client.postJSON(ctx, issue+"/comments", githubHeader, map[string]any{"body": comment}, &ignore); err != nil {
			return Issue{}, err
		}
	}

	var reply githubStyleIssue
	if err := g.Client.sendJSON(ctx, http.MethodPatch, issue, githubHeader, map[string]any{"state": "closed"}, &reply); err != nil {
		return Issue{}, err
	}

	return reply.issue(), nil
}

// CloseIssue sluit een issue op Forgejo, Gitea of Codeberg.
func (f *ForgejoAdapter) CloseIssue(ctx context.Context, number int, comment string) (Issue, error) {
	issue := fmt.Sprintf("%s/repos/%s/%s/issues/%d", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), number)
	if comment != "" {
		var ignore json.RawMessage
		if err := f.Client.postJSON(ctx, issue+"/comments", nil, map[string]any{"body": comment}, &ignore); err != nil {
			return Issue{}, err
		}
	}

	var reply githubStyleIssue
	if err := f.Client.sendJSON(ctx, http.MethodPatch, issue, nil, map[string]any{"state": "closed"}, &reply); err != nil {
		return Issue{}, err
	}

	return reply.issue(), nil
}

// CloseIssue sluit een issue op GitLab; number is het nummer binnen het project (de iid).
func (g *GitLabAdapter) CloseIssue(ctx context.Context, number int, comment string) (Issue, error) {
	issue := fmt.Sprintf("%s/projects/%s/issues/%d", g.API, url.PathEscape(g.Project), number)
	if comment != "" {
		var ignore json.RawMessage
		if err := g.Client.postJSON(ctx, issue+"/notes", nil, map[string]any{"body": comment}, &ignore); err != nil {
			return Issue{}, err
		}
	}

	var reply struct {
		IID         int    `json:"iid"`
		URL         string `json:"web_url"`
		Title       string `json:"title"`
		Description string `json:"description"`
		State       string `json:"state"`
		Author      struct {
			Username string `json:"username"`
		} `json:"author"`
	}
	if err := g.Client.sendJSON(ctx, http.MethodPut, issue, nil, map[string]any{"state_event": "close"}, &reply); err != nil {
		return Issue{}, err
	}

	return Issue{Number: reply.IID, URL: reply.URL, Title: reply.Title, Body: reply.Description, State: issueState(reply.State), Author: reply.Author.Username}, nil
}
