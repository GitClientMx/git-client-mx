package mcp

import (
	"context"
	"fmt"
	"strings"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/services"
)

// Een pull of merge request openen en erop reageren, op de forge achter de remote van de open repository. Het zijn acties (groep Forge:
// uit tenzij de gebruiker hem aanzet, bevestiging in de app, auditlog), met het token uit de kluis van de app, zoals bij create_issue: de
// agent ziet het nooit.
//
// Besluiten:
//   - Mergen, goedkeuren, labels en reviewers blijven bij de gebruiker op de forge: een request openen en erop reageren is tekst, die de
//     bevestiging volledig toont; de rest beslist over wat er in de code komt.
//   - create_pull_request pusht de branch eerst, zonder te forceren, en de bevestiging zegt dat. Dat is dezelfde push als de tool push.
//   - Wat niet kan (geen forge die de app kent, geen token), wordt gezegd vóór de vraag aan de gebruiker.

const (
	groupForge = "forge"

	maxRequestTitle = 200
	maxRequestText  = 4000
)

// RequestDesk opent requests en reageert erop; services.ForgeService doet dat.
type RequestDesk interface {
	PullRequestSupport(ctx context.Context, root string) (services.PullRequestSupport, error)
	CreatePullRequest(ctx context.Context, root string, input services.PullRequestInput) (services.PullRequestResult, error)
	CommentOnRequest(ctx context.Context, root string, number int, body string) (services.PostedComment, error)
}

// requestActionTools zijn er alleen met Services.Requests.
func (t *Tools) requestActionTools() []tool {
	return []tool{
		{
			Tool: Tool{
				Name: "create_pull_request",
				Description: "Open a pull request (or merge request) on the forge (GitHub, GitLab, Forgejo, Gitea or Codeberg) behind the remote of the open repository: " +
					"it first pushes the branch to the remote (never forced; it fails when the remote is further ahead), then opens the request into base, with a title and an " +
					"optional description in Markdown. Labels, reviewers, merging and approving are for the user on the forge. The app uses the token the user stored in it; " +
					"you do not need one. If an open request for that branch and base exists, nothing new is made and that one is returned. " +
					"Use prepare_pr to write the text first. It returns the number and the URL." + confirmNote2,
				InputSchema: schema(map[string]any{
					"base":   stringProperty("The branch the changes should come into, such as main"),
					"title":  stringProperty("The title of the request, one line"),
					"body":   stringProperty("The description, in Markdown; leave it out for a request with only a title"),
					"branch": stringProperty("The local branch with the changes; the branch that is checked out if left out"),
					"draft":  map[string]any{"type": "boolean", "description": "Open it as a draft, not ready for review yet"},
				}, "base", "title"),
				OpenWorld: true,
			},
			group: groupForge,
			run:   t.createPullRequest,
		},
		{
			Tool: Tool{
				Name: "comment_on_pull_request",
				Description: "Post a comment under a pull request (or merge request) on the forge behind the remote of the open repository, in the name of the user. " +
					"It is a general comment, not one on a line and not a reply in a conversation. The app uses the token the user stored in it; you do not need one. " +
					"The user can delete the comment on the forge." + confirmNote2,
				InputSchema: schema(map[string]any{
					"number": map[string]any{"type": "integer", "minimum": 1, "description": "The number of the request on the forge, as shown in its URL"},
					"body":   stringProperty("The comment, in Markdown"),
				}, "number", "body"),
				OpenWorld: true,
			},
			group: groupForge,
			run:   t.commentOnPullRequest,
		},
	}
}

// requestSupport zegt of de forge requests aanneemt en of de app een token heeft; zo niet, dan weet het model dat vóór de vraag.
func (t *Tools) requestSupport(ctx context.Context, root string) (services.PullRequestSupport, error) {
	support, err := t.services.Requests.PullRequestSupport(ctx, root)
	if err != nil {
		return support, err
	}
	if !support.Supported {
		return support, &services.Error{Code: services.CodeForgeUnsupported}
	}
	if !support.HasToken {
		return support, &services.Error{Code: services.CodeForgeNoToken}
	}

	return support, nil
}

func (t *Tools) createPullRequest(ctx context.Context, c call) (any, error) {
	var in struct {
		Base   string `json:"base"`
		Title  string `json:"title"`
		Body   string `json:"body"`
		Branch string `json:"branch"`
		Draft  bool   `json:"draft"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	base, title := strings.TrimSpace(in.Base), strings.TrimSpace(in.Title)
	body := redact.Secrets(strings.TrimSpace(in.Body))
	switch {
	case base == "":
		return nil, toolError("Give base: the branch the changes should come into.")
	case title == "":
		return nil, toolError("title must not be empty.")
	}
	if err := errTooLong("title", title, maxRequestTitle); err != nil {
		return nil, err
	}
	if err := errTooLong("body", body, maxRequestText); err != nil {
		return nil, err
	}

	branch := strings.TrimSpace(in.Branch)
	if branch == "" {
		status, err := t.services.Changes.Status(ctx, c.root)
		if err != nil {
			return nil, err
		}
		if branch = status.Head.Branch; branch == "" {
			return nil, &services.Error{Code: services.CodeDetached}
		}
	}

	support, err := t.requestSupport(ctx, c.root)
	if err != nil {
		return nil, err
	}

	details := []string{
		fmt.Sprintf("First pushes %s to the remote, never forced. Then opens it into %s on %s.", safeText(branch), safeText(base), support.Host),
	}
	if in.Draft {
		details = append(details, "As a draft.")
	}
	if body != "" {
		details = append(details, "", "Description: "+body)
	}
	request := ConfirmRequest{Title: fmt.Sprintf("Open a %s: %s", support.Name, safeText(title)), Details: details}

	return t.act(ctx, c, groupForge, "create_pull_request", request, func() (any, error) {
		created, err := t.services.Requests.CreatePullRequest(ctx, c.root, services.PullRequestInput{
			Branch: branch, Base: base, Title: title, Body: body, Draft: in.Draft,
		})
		if err != nil {
			return nil, err
		}

		text := fmt.Sprintf("Opened %s #%d: %s", created.Name, created.Number, created.URL)
		if created.Existing {
			text = fmt.Sprintf("There was already an open %s for this branch, so nothing new was made: #%d, %s", created.Name, created.Number, created.URL)
		}
		if len(created.Warnings) > 0 {
			text += "\nNote: " + strings.Join(created.Warnings, "; ")
		}

		return text, nil
	})
}

func (t *Tools) commentOnPullRequest(ctx context.Context, c call) (any, error) {
	var in struct {
		Number int    `json:"number"`
		Body   string `json:"body"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}
	if in.Number < 1 {
		return nil, toolError("number must be the number of the request, 1 or higher.")
	}

	body := redact.Secrets(strings.TrimSpace(in.Body))
	if body == "" {
		return nil, toolError("body must not be empty.")
	}
	if err := errTooLong("body", body, maxRequestText); err != nil {
		return nil, err
	}

	support, err := t.requestSupport(ctx, c.root)
	if err != nil {
		return nil, err
	}

	request := ConfirmRequest{
		Title: fmt.Sprintf("Comment on %s #%d", support.Name, in.Number),
		Details: []string{
			"On " + support.Host + ", in your name. You can delete it there.",
			"",
			"Comment: " + body,
		},
	}

	return t.act(ctx, c, groupForge, "comment_on_pull_request", request, func() (any, error) {
		posted, err := t.services.Requests.CommentOnRequest(ctx, c.root, in.Number, body)
		if err != nil {
			return nil, err
		}

		if posted.URL == "" {
			return fmt.Sprintf("Posted a comment on %s #%d.", support.Name, in.Number), nil
		}

		return fmt.Sprintf("Posted a comment on %s #%d: %s", support.Name, in.Number, posted.URL), nil
	})
}
