package mcp

import (
	"context"
	"fmt"

	"git-client-mx/internal/services"
)

// Antwoorden op gesprekken van de gebruiker (nice 65): de opdracht van Send to agent noemt de kenmerken van de gesprekken, en de
// agent antwoordt met reply_to_comment. Geen groep en geen bevestiging, zoals record_intent: een antwoord is een regel tekst die
// lokaal in de .git-map blijft, naast het gesprek, en verandert geen branch, commit of bestand.

// reviewTools zijn er alleen met Services.Reviews.
func (t *Tools) reviewTools() []tool {
	return []tool{
		{
			Tool: Tool{
				Name: "reply_to_comment",
				Description: "Answer a comment the user left on a line of your branch (the review prompt of Git Client MX lists the comment ids). " +
					"Use it when you disagree, when you need to know something, or to say how you dealt with it. The user reads it next to the " +
					"comment in the app. It does not close the comment and changes no branch, commit or file; the reply stays on this machine. " +
					"Secrets in the text are removed. Pass the absolute path of your worktree.",
				InputSchema: schema(map[string]any{
					"worktree": stringProperty("Absolute path of the worktree you work in: your working directory"),
					"comment":  stringProperty("The id of the comment, from the review prompt"),
					"reply": map[string]any{
						"type":        "string",
						"maxLength":   services.MaxLocalReply,
						"description": fmt.Sprintf("Your reply, at most %d characters", services.MaxLocalReply),
					},
				}, "worktree", "comment", "reply"),
			},
			noRepository: true,
			run:          t.replyToComment,
		},
	}
}

func (t *Tools) replyToComment(ctx context.Context, c call) (any, error) {
	var in struct {
		Worktree string `json:"worktree"`
		Comment  string `json:"comment"`
		Reply    string `json:"reply"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	thread, err := t.services.Reviews.Reply(ctx, in.Worktree, c.client, in.Comment, in.Reply)
	if err != nil {
		return nil, err
	}

	return fmt.Sprintf("Saved your reply to the comment on %s (%d so far); the user sees it in the app.", thread.Path, len(thread.Replies)), nil
}
