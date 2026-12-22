package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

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
					"output, the files that conflict, places where your branch skips tests or silences checks, the findings of the " +
					"review, or the lines that no test executes. Pass the absolute path of your worktree. Changes nothing.",
				InputSchema: schema(map[string]any{
					"worktree": stringProperty("Absolute path of the worktree you work in: your working directory"),
				}, "worktree"),
				ReadOnly: true,
			},
			// Zoals report_status: de agent zegt zelf in welke worktree hij zit.
			noRepository: true,
			run:          t.getQueueFeedback,
		},
		{
			Tool: Tool{
				Name: "wait_for_queue_event",
				Description: "After you reported done with report_status, call this to wait for what happens to your branch in the merge queue, " +
					"instead of asking the user to paste anything into your terminal. It returns when there is something for you to act on: " +
					"the trial merge or the tests failed or conflict (with what to fix), lines that no test executes when the user lets the queue " +
					"send them, the user merged your branch into the base branch " +
					"(your work is finished), or merging it failed (with the reason). While your branch is still waiting, being tested or " +
					"ready for the user to merge, it keeps waiting, up to timeout_seconds (default 300, at most 600); then call it again. " +
					"When it reports a failure to fix: fix the cause, commit, call report_status with state done and call this again. Each " +
					"failure is reported once, and the user limits how many repair rounds you get. Pass the absolute path of your " +
					"worktree. Changes nothing in the repository.",
				InputSchema: schema(map[string]any{
					"worktree":        stringProperty("Absolute path of the worktree you work in: your working directory"),
					"timeout_seconds": map[string]any{"type": "integer", "description": "How long to wait at most, in seconds; default 300, at most 600", "minimum": 0},
				}, "worktree"),
				ReadOnly: true,
				Waits:    true,
			},
			noRepository: true,
			run:          t.waitForQueueEvent,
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
	case (feedback.Feedback != "" || feedback.Coverage != "") && feedback.State == services.QueueReady:
		found := strings.TrimSpace(feedback.Feedback + "\n\n" + feedback.Coverage)

		return fmt.Sprintf("Your branch %s passed the merge queue: the user can merge it into %s as it is. The queue did find "+
			"something, below; fix it if you agree, otherwise leave it.\n\n%s", feedback.Branch, base, found), nil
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

// waitForQueueEvent wacht tot er iets met de branch van de agent gebeurt waar hij op moet handelen, en zegt dat in gewone
// zinnen met wat hij daarna moet doen.
func (t *Tools) waitForQueueEvent(ctx context.Context, c call) (any, error) {
	var in struct {
		Worktree       string `json:"worktree"`
		TimeoutSeconds int    `json:"timeout_seconds"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}
	if in.TimeoutSeconds < 0 {
		return nil, fmt.Errorf("timeout_seconds cannot be negative")
	}

	event, err := t.services.Queue.Wait(ctx, in.Worktree, time.Duration(in.TimeoutSeconds)*time.Second)
	if err != nil {
		return nil, err
	}

	base := event.Base
	if base == "" {
		base = "the base branch"
	}

	switch event.Kind {
	case services.EventKindMerged:
		return fmt.Sprintf("The user merged your branch %s into %s. Your work is finished: there is nothing more to do for this task.", event.Branch, base), nil
	case services.EventKindLandFailed:
		return fmt.Sprintf("The user tried to merge your branch %s into the base branch, and it failed: %s\n\nIf the cause is in your branch, fix it, "+
			"commit, call report_status with state done and call wait_for_queue_event again. If not, tell the user.", event.Branch, textutil.Cut(event.Detail, 500)), nil
	case services.EventKindNeedsWork:
		return fmt.Sprintf("%s\n\n(Repair round %d of at most %d. After you reported done, call wait_for_queue_event again.)", event.Feedback, event.Attempt, event.Attempts), nil
	case services.EventKindExhausted:
		return fmt.Sprintf("The merge queue found something in your branch %s again, but you already had %d repair rounds, the most the user allows. "+
			"Do not start another round yourself: tell the user what is still wrong and wait for their answer.\n\n%s", event.Branch, event.Attempt, event.Feedback), nil
	case services.EventKindSeen:
		// Met de tekst erbij: de wachtrij kan de uitslag al naar de terminal gestuurd hebben terwijl de agent nog in zijn beurt zat, en
		// dan heeft hij haar nog niet gelezen.
		text := fmt.Sprintf("The merge queue still has a failure for %s that it already passed on to you. Fix it in your worktree, commit, and call "+
			"report_status with state done; then call wait_for_queue_event again. The same failure may also arrive as a prompt in your "+
			"terminal: that is this one, so fix it once.", event.Branch)
		if event.Feedback != "" {
			text += "\n\n" + event.Feedback
		}

		return text, nil
	case services.EventKindQueueError:
		return fmt.Sprintf("The merge queue could not test your branch %s: %s. That is not something in your branch: tell the user, who can retry "+
			"it in the app.", event.Branch, textutil.Cut(event.Detail, 500)), nil
	case services.EventKindNotQueued:
		return fmt.Sprintf("Your branch is not in the merge queue of Git Client MX. When your work is committed, call report_status with state done: "+
			"the queue then tests a trial merge of your branch into %s. Then call wait_for_queue_event.", base), nil
	default:
		return fmt.Sprintf("Nothing to act on yet: your branch %s is %s in the merge queue (position %d). Call wait_for_queue_event again to keep "+
			"waiting.", event.Branch, event.State, event.Position), nil
	}
}
