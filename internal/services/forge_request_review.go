package services

import (
	"context"
	"errors"
	"slices"
	"strings"

	"git-client-mx/internal/forge"
)

// Goedkeuren of om wijzigingen vragen (H1, deel 3): het oordeel van de gebruiker als reviewer. De frontend vraagt eerst om een
// bevestiging die zegt wat er gebeurt en waar.

// ReviewOutcome zegt wat de forge nu van het oordeel weet.
type ReviewOutcome struct {
	// Verdict is "approve" of "changes"; Name is "pull request" of "merge request".
	Verdict string `json:"verdict"`
	Name    string `json:"name"`
	// Note is iets dat de gebruiker moet weten, zoals dat een toelichting bij GitLab als aparte opmerking is geplaatst.
	Note string `json:"note"`
}

// ReviewRequest geeft het oordeel verdict ("approve" of "changes") over request number op de forge achter de remote van root.
// body is de toelichting: verplicht bij "changes". expectedSHA is de tip die de gebruiker zag. Een forge die het oordeel niet
// kent (GitLab kent geen "changes" in zijn API) geeft een melding die dat zegt; een weigering van de forge komt met zijn reden
// terug, en een token zonder recht met het recht dat mist.
func (s *ForgeService) ReviewRequest(ctx context.Context, root string, number int, verdict, body, expectedSHA string) (ReviewOutcome, error) {
	if err := s.workspace.require(root); err != nil {
		return ReviewOutcome{}, err
	}
	if err := checkRequestNumber(number); err != nil {
		return ReviewOutcome{}, err
	}

	action := forge.ReviewVerdictAction(verdict)
	if action != forge.ReviewApprove && action != forge.ReviewRequestChanges {
		return ReviewOutcome{}, invalidArgument(`the verdict is "approve" or "changes"`)
	}
	text := strings.TrimSpace(body)
	if text != "" || action == forge.ReviewRequestChanges {
		var err error
		if text, err = cleanComment(body); err != nil {
			return ReviewOutcome{}, err
		}
	}
	if len(expectedSHA) > 64 || strings.ContainsAny(expectedSHA, " \t\r\n") {
		return ReviewOutcome{}, invalidArgument("not a valid commit")
	}

	target, approver, err := requestAdapter[forge.RequestApprover](ctx, s, root)
	if err != nil {
		return ReviewOutcome{}, err
	}
	name := forge.RequestName(target.kind)
	if !slices.Contains(approver.ReviewVerdicts(), action) {
		return ReviewOutcome{}, &Error{Code: CodeForgeRejected, Detail: unsupportedVerdict(target.kind)}
	}

	ctx, cancel := context.WithTimeout(ctx, activityTimeout)
	defer cancel()

	if err := approver.SubmitReview(ctx, number, action, text, expectedSHA); err != nil {
		if errors.Is(err, forge.ErrReviewUnsupported) {
			return ReviewOutcome{}, &Error{Code: CodeForgeRejected, Detail: unsupportedVerdict(target.kind)}
		}

		return ReviewOutcome{}, actionError(err, target.kind, "review this "+name, rightRequest)
	}
	s.activityChanged(root, target.url)

	outcome := ReviewOutcome{Verdict: verdict, Name: name}

	// GitLab neemt bij het goedkeuren geen tekst aan: een toelichting wordt een aparte opmerking onder de request.
	if text != "" && target.kind == forge.GitLab {
		if commenter, ok := target.adapter.(forge.RequestCommenter); ok {
			if _, err := commenter.CommentOnRequest(ctx, number, text); err != nil {
				outcome.Note = "Approved, but GitLab did not take the comment: " + actionError(err, target.kind, "comment on this merge request", rightComment).Error()
			}
		}
	}

	return outcome, nil
}

// unsupportedVerdict zegt waarom een forge een oordeel niet via de app kan geven en wat de gebruiker kan doen.
func unsupportedVerdict(kind forge.Kind) string {
	if kind == forge.GitLab {
		return "GitLab has no Request changes in its API, so the app cannot send it. Leave a comment instead, or use the website."
	}

	return "This forge cannot give that verdict through its API."
}
