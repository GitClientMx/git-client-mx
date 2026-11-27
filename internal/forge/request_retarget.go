package forge

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// Een pull of merge request aanpassen na het aanmaken (H6, gestapelde pull requests): het doel (de basisbranch) omzetten
// als de request eronder geland is, en de beschrijving bijwerken zodra alle requests van de stapel een adres hebben. Zoals
// bij RequestMerger levert een forge die het niet kan de interface niet; de aanroeper zegt dat dan in de UI.

// RequestRetargeter is een Adapter die ook het doel van een request kan omzetten.
type RequestRetargeter interface {
	Adapter
	// RetargetPullRequest zet de basisbranch van request number om naar base. ErrNoAccess zonder token, en RejectedError met
	// de melding van de forge als die weigert (de basis bestaat niet, geen recht, de request is al gemerged).
	RetargetPullRequest(ctx context.Context, number int, base string) error
}

// RequestDescriber is een Adapter die ook de beschrijving van een request kan vervangen.
type RequestDescriber interface {
	Adapter
	// SetPullRequestBody vervangt de beschrijving van request number.
	SetPullRequestBody(ctx context.Context, number int, body string) error
}

// RetargetPullRequest zet de basis van een pull request op GitHub om (PATCH op de pull request).
func (g *GitHubAdapter) RetargetPullRequest(ctx context.Context, number int, base string) error {
	return g.editPullRequest(ctx, number, map[string]any{"base": base})
}

// SetPullRequestBody vervangt de beschrijving van een pull request op GitHub.
func (g *GitHubAdapter) SetPullRequestBody(ctx context.Context, number int, body string) error {
	return g.editPullRequest(ctx, number, map[string]any{"body": body})
}

func (g *GitHubAdapter) editPullRequest(ctx context.Context, number int, fields map[string]any) error {
	target := fmt.Sprintf("%s/repos/%s/%s/pulls/%d", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), number)

	return g.Client.sendAction(ctx, http.MethodPatch, target, githubHeader, fields, nil)
}

// RetargetPullRequest zet de basis van een pull request op Forgejo of Gitea om (PATCH op de pull request).
func (f *ForgejoAdapter) RetargetPullRequest(ctx context.Context, number int, base string) error {
	return f.editPullRequest(ctx, number, map[string]any{"base": base})
}

// SetPullRequestBody vervangt de beschrijving van een pull request op Forgejo of Gitea.
func (f *ForgejoAdapter) SetPullRequestBody(ctx context.Context, number int, body string) error {
	return f.editPullRequest(ctx, number, map[string]any{"body": body})
}

func (f *ForgejoAdapter) editPullRequest(ctx context.Context, number int, fields map[string]any) error {
	target := fmt.Sprintf("%s/repos/%s/%s/pulls/%d", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), number)

	return f.Client.sendAction(ctx, http.MethodPatch, target, nil, fields, nil)
}

// RetargetPullRequest zet het doel van een merge request op GitLab om (PUT met target_branch).
func (g *GitLabAdapter) RetargetPullRequest(ctx context.Context, number int, base string) error {
	return g.editMergeRequest(ctx, number, map[string]any{"target_branch": base})
}

// SetPullRequestBody vervangt de beschrijving van een merge request op GitLab.
func (g *GitLabAdapter) SetPullRequestBody(ctx context.Context, number int, body string) error {
	return g.editMergeRequest(ctx, number, map[string]any{"description": body})
}

func (g *GitLabAdapter) editMergeRequest(ctx context.Context, number int, fields map[string]any) error {
	target := fmt.Sprintf("%s/projects/%s/merge_requests/%d", g.API, url.PathEscape(g.Project), number)

	return g.Client.sendAction(ctx, http.MethodPut, target, nil, fields, nil)
}
