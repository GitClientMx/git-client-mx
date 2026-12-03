package mcp

import (
	"context"
	"fmt"

	"git-client-mx/internal/services"
	"git-client-mx/internal/textutil"
)

// De merge-wachtrij voor agents (roadmap 22): meldt een agent done met report_status, dan test de
// app zijn branch op een proef-merge. Met get_queue_feedback hoort een agent die niet in de app
// draait wat daaruit kwam, en wat hij moet herstellen; in de app zet Send to agent hetzelfde in
// zijn terminal. Lezen alleen, dus geen groep en geen bevestiging.

// queueTools zijn er alleen met Services.Queue.
func (t *Tools) queueTools() []tool {
	return []tool{
		{
			Tool: Tool{
				Name: "get_queue_feedback",
				Description: "After you reported done with report_status, the merge queue of Git Client MX tests your branch: a trial merge " +
					"into the branch the app has open, the test command of the repository on it, and a review by Claude. Call this to see " +
					"how your branch is doing there and, when something failed, what to fix: the failed test command with the end of its " +
					"output, the files that conflict, places where your branch skips tests or silences checks, or the findings of the " +
					"review. Pass the absolute path of your worktree. Changes nothing.",
				InputSchema: schema(map[string]any{
					"worktree": stringProperty("Absolute path of the worktree you work in: your working directory"),
				}, "worktree"),
				ReadOnly: true,
			},
			// Zoals report_status: de agent zegt zelf in welke worktree hij zit.
			noRepository: true,
			run:          t.getQueueFeedback,
		},
	}
}

// getQueueFeedback zegt in gewone zinnen hoe de branch van de agent ervoor staat: de agent moet
// er meteen op kunnen handelen.
func (t *Tools) getQueueFeedback(ctx context.Context, c call) (any, error) {
	var in struct {
		Worktree string `json:"worktree"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	feedback, err := t.services.Queue.Feedback(ctx, in.Worktree)
	if err != nil {
		return nil, err
	}

	base := feedback.Base
	if base == "" {
		base = "the base branch"
	}

	switch {
	case !feedback.Queued:
		return fmt.Sprintf("Your branch is not in the merge queue of Git Client MX. When your work is committed, call report_status "+
			"with state done: the queue then tests a trial merge of your branch into %s.", base), nil
	case feedback.Feedback != "" && feedback.State == services.QueueReady:
		return fmt.Sprintf("Your branch %s passed the merge queue: the user can merge it into %s as it is. The queue did find "+
			"something, below; fix it if you agree, otherwise leave it.\n\n%s", feedback.Branch, base, feedback.Feedback), nil
	case feedback.Feedback != "":
		return feedback.Feedback, nil
	case feedback.State == services.QueueWaiting:
		return fmt.Sprintf("Your branch %s waits in the merge queue (position %d) and is not tested yet. Call get_queue_feedback "+
			"again later.", feedback.Branch, feedback.Position), nil
	case feedback.State == services.QueueTesting:
		return fmt.Sprintf("The merge queue is testing a trial merge of %s into %s right now. Call get_queue_feedback again in a "+
			"few minutes.", feedback.Branch, base), nil
	case feedback.State == services.QueueReady:
		return fmt.Sprintf("Your branch %s passed the merge queue: the trial merge into %s is clean and its tests passed. The user "+
			"merges it; there is nothing for you to fix.", feedback.Branch, base), nil
	case feedback.Error != "":
		return fmt.Sprintf("The merge queue could not test your branch %s: %s. That is not something in your branch: tell the "+
			"user, who can retry it in the app.", feedback.Branch, textutil.Cut(feedback.Error, 500)), nil
	default:
		return fmt.Sprintf("The merge queue could not test your branch %s; the test command did not start. That is not "+
			"something in your branch: tell the user, who can retry it in the app.", feedback.Branch), nil
	}
}
