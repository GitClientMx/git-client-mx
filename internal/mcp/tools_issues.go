package mcp

import (
	"context"
	"fmt"
	"strings"

	"git-client-mx/internal/services"
)

// Een issue sluiten op de forge achter de remote van de open repository. Het is een actie (groep Issues: uit tenzij de gebruiker hem
// aanzet, bevestiging in de app, auditlog). Het token komt uit de kluis van de app, zoals bij de knop in de tab Repository: de agent
// ziet het nooit, en hoeft er dus ook geen te hebben.

const groupIssues = "issues"

// IssueCloser sluit een issue op de forge; services.ForgeService doet dat.
type IssueCloser interface {
	CloseIssue(ctx context.Context, root string, number int, comment string) (services.IssueResult, error)
}

// issueTools zijn er alleen met Services.Issues.
func (t *Tools) issueTools() []tool {
	return []tool{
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
	}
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

	comment := strings.TrimSpace(in.Comment)
	details := []string{"On the forge behind the remote of this repository. It can be reopened there."}
	if comment != "" {
		details = append(details, "Comment: "+cut(comment, 500))
	}
	request := ConfirmRequest{Title: fmt.Sprintf("Close issue #%d", in.Number), Details: details}

	return t.act(ctx, c, groupIssues, "close_issue", request, func() (any, error) {
		closed, err := t.services.Issues.CloseIssue(ctx, c.root, in.Number, comment)
		if err != nil {
			return nil, err
		}

		return fmt.Sprintf("Closed issue #%d: %s", closed.Number, closed.URL), nil
	})
}
