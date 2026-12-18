package mcp

import (
	"context"
	"fmt"
	"strings"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/services"
)

// Een issue aanmaken of sluiten op de forge achter de remote van de open repository. Het zijn acties (groep Issues: uit tenzij de
// gebruiker hem aanzet, bevestiging in de app, auditlog). Het token komt uit de kluis van de app, zoals bij de knop in de tab Repository: de agent
// ziet het nooit, en hoeft er dus ook geen te hebben.

const groupIssues = "issues"

// Wat de bevestiging toont, is wat er wordt gepost: een langere tekst wordt geweigerd in plaats van afgekapt.
const (
	maxIssueTitle = 120
	maxIssueText  = 2000
)

// IssueDesk maakt en sluit issues op de forge; services.ForgeService doet dat.
type IssueDesk interface {
	CreateIssue(ctx context.Context, root string, input services.IssueInput) (services.IssueResult, error)
	CloseIssue(ctx context.Context, root string, number int, comment string) (services.IssueResult, error)
	CommentOnIssue(ctx context.Context, root string, number int, body string) (services.PostedComment, error)
}

// issueTools zijn er alleen met Services.Issues.
func (t *Tools) issueTools() []tool {
	return []tool{
		{
			Tool: Tool{
				Name: "create_issue",
				Description: "Create an issue on the forge (GitHub, GitLab, Forgejo, Gitea or Codeberg) behind the remote of the open repository, " +
					"with a title and an optional description. The issue is assigned to the user, whose token creates it, when the forge allows that. " +
					"Labels and milestones are not set; the user does that on the forge. " +
					"The app uses the token the user stored in it; you do not need one. Without a token for that forge, it says so and nothing " +
					"is done. It returns the number and the URL of the new issue. The user can close it on the forge." + confirmNote2,
				InputSchema: schema(map[string]any{
					"title": stringProperty("The title of the issue, one line"),
					"body":  stringProperty("The description of the issue, in Markdown; leave it out for an issue with only a title"),
				}, "title"),
				Destructive: false,
				OpenWorld:   true,
			},
			group: groupIssues,
			run:   t.createIssue,
		},
		{
			Tool: Tool{
				Name: "close_issue",
				Description: "Close an issue on the forge (GitHub, GitLab, Forgejo, Gitea or Codeberg) behind the remote of the open repository, " +
					"optionally with a comment that is posted first, such as the commit that fixes it. The app uses the token the user stored " +
					"in it; you do not need one. Without a token for that forge, it says so and nothing is done. The user can reopen the issue " +
					"on the forge." + confirmNote2,
				InputSchema: schema(map[string]any{
					"number":  map[string]any{"type": "integer", "minimum": 1, "description": "The number of the issue on the forge, as shown in its URL"},
					"comment": stringProperty("A comment to post before closing, for instance \"Fixed in 1a2b3c4.\"; leave it out to close without one"),
				}, "number"),
				Destructive: false,
				OpenWorld:   true,
			},
			group: groupIssues,
			run:   t.closeIssue,
		},
		{
			Tool: Tool{
				Name: "comment_on_issue",
				Description: "Post a comment on an issue on the forge (GitHub, GitLab, Forgejo, Gitea, Codeberg or Azure DevOps) behind the remote of the open " +
					"repository, for instance a progress report. Markdown text only: labels, assignees and milestones are not set. The app uses " +
					"the token the user stored in it; you do not need one. Without a token for that forge, it says so and nothing is done. " +
					"Bitbucket is not supported. The comment is posted in the name of the user, who can delete it on the forge." + confirmNote2,
				InputSchema: schema(map[string]any{
					"number": map[string]any{"type": "integer", "minimum": 1, "description": "The number of the issue on the forge, as shown in its URL"},
					"body":   stringProperty("The comment, in Markdown"),
				}, "number", "body"),
				Destructive: false,
				OpenWorld:   true,
			},
			group: groupIssues,
			run:   t.commentOnIssue,
		},
	}
}

func (t *Tools) createIssue(ctx context.Context, c call) (any, error) {
	var in struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	title := strings.TrimSpace(in.Title)
	body := redact.Secrets(strings.TrimSpace(in.Body))
	if title == "" {
		return nil, toolError("title must not be empty.")
	}
	if err := errTooLong("title", title, maxIssueTitle); err != nil {
		return nil, err
	}
	if err := errTooLong("body", body, maxIssueText); err != nil {
		return nil, err
	}

	request := ConfirmRequest{
		Title:   "Create issue: " + title,
		Details: []string{"On the forge behind the remote of this repository, assigned to you. It can be closed there."},
	}
	if body != "" {
		request.QuoteLabel, request.Quote = "Description", body
	}

	return t.act(ctx, c, groupIssues, "create_issue", request, func() (any, error) {
		created, err := t.services.Issues.CreateIssue(ctx, c.root, services.IssueInput{Title: title, Body: body})
		if err != nil {
			return nil, err
		}

		assigned := "not assigned to anyone: the forge did not accept that"
		if created.Assignee != "" {
			assigned = "assigned to " + created.Assignee
		}

		return fmt.Sprintf("Created issue #%d (%s): %s", created.Number, assigned, created.URL), nil
	})
}

func (t *Tools) closeIssue(ctx context.Context, c call) (any, error) {
	var in struct {
		Number  int    `json:"number"`
		Comment string `json:"comment"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}
	if in.Number < 1 {
		return nil, toolError("number must be the number of the issue, 1 or higher.")
	}

	comment := redact.Secrets(strings.TrimSpace(in.Comment))
	if err := errTooLong("comment", comment, maxIssueText); err != nil {
		return nil, err
	}
	request := ConfirmRequest{
		Title:   fmt.Sprintf("Close issue #%d", in.Number),
		Details: []string{"On the forge behind the remote of this repository. It can be reopened there."},
	}
	if comment != "" {
		request.QuoteLabel, request.Quote = "Comment", comment
	}

	return t.act(ctx, c, groupIssues, "close_issue", request, func() (any, error) {
		closed, err := t.services.Issues.CloseIssue(ctx, c.root, in.Number, comment)
		if err != nil {
			return nil, err
		}

		return fmt.Sprintf("Closed issue #%d: %s", closed.Number, closed.URL), nil
	})
}

func (t *Tools) commentOnIssue(ctx context.Context, c call) (any, error) {
	var in struct {
		Number int    `json:"number"`
		Body   string `json:"body"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}
	if in.Number < 1 {
		return nil, toolError("number must be the number of the issue, 1 or higher.")
	}

	body := redact.Secrets(strings.TrimSpace(in.Body))
	if body == "" {
		return nil, toolError("body must not be empty.")
	}
	if err := errTooLong("body", body, maxIssueText); err != nil {
		return nil, err
	}

	request := ConfirmRequest{
		Title:      fmt.Sprintf("Comment on issue #%d", in.Number),
		Details:    []string{"On the forge behind the remote of this repository, in your name. You can delete it there."},
		QuoteLabel: "Comment",
		Quote:      body,
	}

	return t.act(ctx, c, groupIssues, "comment_on_issue", request, func() (any, error) {
		posted, err := t.services.Issues.CommentOnIssue(ctx, c.root, in.Number, body)
		if err != nil {
			return nil, err
		}

		if posted.URL == "" {
			return fmt.Sprintf("Posted a comment on issue #%d.", in.Number), nil
		}

		return fmt.Sprintf("Posted a comment on issue #%d: %s", in.Number, posted.URL), nil
	})
}
