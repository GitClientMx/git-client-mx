package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// Op een issue reageren, vanuit de issue-weergave en via de MCP-tool comment_on_issue. Alleen een tekst in Markdown: geen
// labels, toewijzing of mijlpaal. GitHub, Forgejo en Gitea hebben één eindpunt voor reacties op een issue en op een pull
// request; GitLab heet het een note; Azure zet de reactie in het veld System.History van het work item.

// IssueCommenter is een Adapter die ook op een issue kan reageren. Een forge die dat niet kan (Bitbucket), levert hem
// niet.
type IssueCommenter interface {
	Adapter
	// CommentOnIssue zet body als reactie onder issue number en geeft de reactie terug, met het adres als de forge dat
	// kent. ErrNoAccess zonder token of bij een weigering, en RejectedError met de melding van de forge als die niet wil.
	CommentOnIssue(ctx context.Context, number int, body string) (RequestComment, error)
}

// CommentOnIssue zet een reactie onder een issue op GitHub of GitHub Enterprise Server.
func (g *GitHubAdapter) CommentOnIssue(ctx context.Context, number int, body string) (RequestComment, error) {
	return g.style().commentOnRequest(ctx, number, body)
}

// CommentOnIssue zet een reactie onder een issue op Forgejo, Gitea of Codeberg.
func (f *ForgejoAdapter) CommentOnIssue(ctx context.Context, number int, body string) (RequestComment, error) {
	return f.style().commentOnRequest(ctx, number, body)
}

// CommentOnIssue zet een note onder een issue op GitLab; number is het nummer binnen het project (de iid).
func (g *GitLabAdapter) CommentOnIssue(ctx context.Context, number int, body string) (RequestComment, error) {
	var reply struct {
		ID int64 `json:"id"`
	}
	target := fmt.Sprintf("%s/projects/%s/issues/%d/notes", g.API, url.PathEscape(g.Project), number)
	if err := g.Client.postJSON(ctx, target, nil, map[string]any{"body": body}, &reply); err != nil {
		return RequestComment{}, err
	}

	return RequestComment{ID: strconv.FormatInt(reply.ID, 10), Body: body}, nil
}

// CommentOnIssue zet een reactie in de geschiedenis van een work item. Alleen een work item van dit project.
func (a *AzureAdapter) CommentOnIssue(ctx context.Context, number int, body string) (RequestComment, error) {
	ctx = optionalScope(ctx)
	item, err := a.readWorkItem(ctx, number)
	if err != nil {
		if errors.Is(err, errNotFound) {
			return RequestComment{}, &RejectedError{Status: http.StatusNotFound, Message: "Azure DevOps does not know this work item."}
		}

		return RequestComment{}, err
	}
	if !a.own(item) {
		return RequestComment{}, &RejectedError{
			Status:  http.StatusNotFound,
			Message: "This work item belongs to the project " + item.Fields.Project + ", not to " + a.Project + ".",
		}
	}

	fields := []azurePatch{azureField("System.History", azureHTML(body))}
	var reply azureWorkItem
	if err := a.Client.sendJSON(ctx, http.MethodPatch, a.workItemURL(number), azurePatchHeader, fields, &reply); err != nil {
		return RequestComment{}, err
	}

	return RequestComment{Body: body, URL: a.issue(reply).URL}, nil
}
