package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// Een request goedkeuren of om wijzigingen vragen (H1, deel 3). Dat is een oordeel van de gebruiker als reviewer; het staat bij
// de reviewers van de request (RequestReader leest het terug).

// ReviewVerdictAction is wat de gebruiker als reviewer besluit.
type ReviewVerdictAction string

// De oordelen die de app kan geven.
const (
	// ReviewApprove keurt de request goed.
	ReviewApprove ReviewVerdictAction = "approve"
	// ReviewRequestChanges vraagt om wijzigingen; de forge wil er een toelichting bij.
	ReviewRequestChanges ReviewVerdictAction = "changes"
)

// ErrReviewUnsupported betekent: de forge kan dit oordeel niet via zijn API geven (GitLab heeft geen "request changes").
var ErrReviewUnsupported = errors.New("forge: this review verdict is not available through the API")

// RequestApprover is een Adapter die ook een oordeel over een request kan geven. Een forge die dat niet kan, levert hem niet.
type RequestApprover interface {
	Adapter
	// ReviewVerdicts zijn de oordelen die deze forge via de app toelaat.
	ReviewVerdicts() []ReviewVerdictAction
	// SubmitReview geeft het oordeel over request number. body is de toelichting (verplicht bij ReviewRequestChanges), headSHA
	// de tip die de gebruiker zag: de forge bindt het oordeel eraan (leeg: de tip van nu). ErrReviewUnsupported als de forge het
	// oordeel niet kent; RejectedError met de melding van de forge als die weigert (zoals "Can not approve your own pull
	// request"); status 403 betekent dat het token het niet mag.
	SubmitReview(ctx context.Context, number int, verdict ReviewVerdictAction, body, headSHA string) error
}

// ReviewVerdicts zijn de oordelen op GitHub.
func (g *GitHubAdapter) ReviewVerdicts() []ReviewVerdictAction {
	return []ReviewVerdictAction{ReviewApprove, ReviewRequestChanges}
}

// SubmitReview geeft een oordeel op GitHub.
func (g *GitHubAdapter) SubmitReview(ctx context.Context, number int, verdict ReviewVerdictAction, body, headSHA string) error {
	event := "APPROVE"
	if verdict == ReviewRequestChanges {
		event = "REQUEST_CHANGES"
	}

	return submitReview(ctx, g.Client, githubHeader, fmt.Sprintf("%s/repos/%s/%s/pulls/%d/reviews", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), number), event, body, headSHA)
}

// ReviewVerdicts zijn de oordelen op Forgejo, Gitea en Codeberg.
func (f *ForgejoAdapter) ReviewVerdicts() []ReviewVerdictAction {
	return []ReviewVerdictAction{ReviewApprove, ReviewRequestChanges}
}

// SubmitReview geeft een oordeel op Forgejo, Gitea of Codeberg. Daar heet goedkeuren "APPROVED".
func (f *ForgejoAdapter) SubmitReview(ctx context.Context, number int, verdict ReviewVerdictAction, body, headSHA string) error {
	event := "APPROVED"
	if verdict == ReviewRequestChanges {
		event = "REQUEST_CHANGES"
	}

	return submitReview(ctx, f.Client, nil, fmt.Sprintf("%s/repos/%s/%s/pulls/%d/reviews", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), number), event, body, headSHA)
}

// submitReview is het verzoek dat GitHub en Forgejo delen: een review met een oordeel.
func submitReview(ctx context.Context, client *Client, header http.Header, target, event, body, headSHA string) error {
	payload := map[string]any{"event": event}
	if body != "" {
		payload["body"] = body
	}
	if headSHA != "" {
		payload["commit_id"] = headSHA
	}

	var ignore map[string]any

	return client.sendAction(ctx, http.MethodPost, target, header, payload, &ignore)
}

// ReviewVerdicts zijn de oordelen op GitLab: alleen goedkeuren. GitLab kent "request changes" wel in zijn website, maar niet in
// zijn REST-API.
func (g *GitLabAdapter) ReviewVerdicts() []ReviewVerdictAction {
	return []ReviewVerdictAction{ReviewApprove}
}

// SubmitReview keurt een merge request goed op GitLab. Een toelichting kan daar niet bij: die plaatst de aanroeper als
// opmerking. Een ander oordeel geeft ErrReviewUnsupported.
func (g *GitLabAdapter) SubmitReview(ctx context.Context, number int, verdict ReviewVerdictAction, _, headSHA string) error {
	if verdict != ReviewApprove {
		return ErrReviewUnsupported
	}

	payload := map[string]any{}
	if headSHA != "" {
		payload["sha"] = headSHA
	}

	var ignore map[string]any

	return g.Client.sendAction(ctx, http.MethodPost, fmt.Sprintf("%s/projects/%s/merge_requests/%d/approve", g.API, url.PathEscape(g.Project), number), nil, payload, &ignore)
}
