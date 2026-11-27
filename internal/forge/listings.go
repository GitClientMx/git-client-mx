package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// De lijsten van open issues en pull requests voor de tab Repository. GitHub en Forgejo (en Gitea) geven ze in dezelfde
// vorm; GitLab heeft eigen veldnamen.

// githubStyleListed is een issue of pull request in een lijst van GitHub, Forgejo of Gitea.
type githubStyleListed struct {
	Number    int       `json:"number"`
	URL       string    `json:"html_url"`
	Title     string    `json:"title"`
	Comments  int       `json:"comments"`
	Draft     bool      `json:"draft"`
	UpdatedAt time.Time `json:"updated_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
	Head struct {
		Ref string `json:"ref"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	Assignees []struct {
		Login string `json:"login"`
	} `json:"assignees"`
	RequestedReviewers []struct {
		Login string `json:"login"`
	} `json:"requested_reviewers"`
	// PullRequest staat alleen bij een pull request in een lijst van issues: GitHub en Gitea tellen die er ook bij.
	PullRequest *struct{} `json:"pull_request"`
}

func (l githubStyleListed) issue() IssueSummary {
	summary := IssueSummary{Number: l.Number, URL: l.URL, Title: l.Title, Author: l.User.Login, Comments: l.Comments, Updated: l.UpdatedAt}
	for _, user := range l.Assignees {
		summary.Assignees = append(summary.Assignees, user.Login)
	}

	return summary
}

func (l githubStyleListed) request() RequestSummary {
	summary := RequestSummary{Number: l.Number, URL: l.URL, Title: l.Title, Author: l.User.Login, Draft: l.Draft, Head: l.Head.Ref, Base: l.Base.Ref, Updated: l.UpdatedAt}
	for _, user := range l.RequestedReviewers {
		summary.Reviewers = append(summary.Reviewers, user.Login)
	}

	return summary
}

// listLimit maakt van limit een bruikbaar aantal.
func listLimit(limit int) int {
	if limit <= 0 {
		return DefaultRunLimit
	}

	return limit
}

// issuesFrom maakt van de lijst de issues, zonder de pull requests, hoogstens limit.
func issuesFrom(items []githubStyleListed, limit int) []IssueSummary {
	issues := make([]IssueSummary, 0, len(items))
	for _, item := range items {
		if item.PullRequest != nil {
			continue
		}

		issues = append(issues, item.issue())
	}

	return issues[:min(len(issues), limit)]
}

func requestsFrom(items []githubStyleListed, limit int) []RequestSummary {
	requests := make([]RequestSummary, 0, len(items))
	for _, item := range items {
		requests = append(requests, item.request())
	}

	return requests[:min(len(requests), limit)]
}

// fetchList haalt een lijst op; een repository die de forge niet kent (404), heeft een lege lijst. Een weigering (ErrNoAccess)
// en een rate limit blijven fouten, zodat de tab kan zeggen waarom hij leeg is.
func fetchList[T any](ctx context.Context, client *Client, target string, header http.Header) ([]T, error) {
	var items []T
	if err := client.getJSON(ctx, target, header, &items); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, nil
		}

		return nil, err
	}

	return items, nil
}

// ListIssues geeft de open issues van GitHub. De lijst bevat ook pull requests, dus er worden er meer gevraagd dan nodig.
func (g *GitHubAdapter) ListIssues(ctx context.Context, limit int) ([]IssueSummary, error) {
	limit = listLimit(limit)
	target := fmt.Sprintf("%s/repos/%s/%s/issues?state=open&sort=updated&direction=desc&per_page=%d", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), min(limit*2, 100))

	items, err := fetchList[githubStyleListed](ctx, g.Client, target, githubHeader)
	if err != nil {
		return nil, err
	}

	return issuesFrom(items, limit), nil
}

// ListPullRequests geeft de open pull requests van GitHub.
func (g *GitHubAdapter) ListPullRequests(ctx context.Context, limit int) ([]RequestSummary, error) {
	limit = listLimit(limit)
	target := fmt.Sprintf("%s/repos/%s/%s/pulls?state=open&sort=updated&direction=desc&per_page=%d", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), limit)

	items, err := fetchList[githubStyleListed](ctx, g.Client, target, githubHeader)
	if err != nil {
		return nil, err
	}

	return requestsFrom(items, limit), nil
}

// ListIssues geeft de open issues van Forgejo, Gitea of Codeberg.
func (f *ForgejoAdapter) ListIssues(ctx context.Context, limit int) ([]IssueSummary, error) {
	limit = listLimit(limit)
	target := fmt.Sprintf("%s/repos/%s/%s/issues?type=issues&state=open&limit=%d", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), limit)

	items, err := fetchList[githubStyleListed](ctx, f.Client, target, nil)
	if err != nil {
		return nil, err
	}

	return issuesFrom(items, limit), nil
}

// ListPullRequests geeft de open pull requests van Forgejo, Gitea of Codeberg.
func (f *ForgejoAdapter) ListPullRequests(ctx context.Context, limit int) ([]RequestSummary, error) {
	limit = listLimit(limit)
	target := fmt.Sprintf("%s/repos/%s/%s/pulls?state=open&sort=recentupdate&limit=%d", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), limit)

	items, err := fetchList[githubStyleListed](ctx, f.Client, target, nil)
	if err != nil {
		return nil, err
	}

	return requestsFrom(items, limit), nil
}

// gitlabListed is een issue of merge request in een lijst van GitLab.
type gitlabListed struct {
	IID       int       `json:"iid"`
	URL       string    `json:"web_url"`
	Title     string    `json:"title"`
	Notes     int       `json:"user_notes_count"`
	Draft     bool      `json:"draft"`
	Source    string    `json:"source_branch"`
	Target    string    `json:"target_branch"`
	UpdatedAt time.Time `json:"updated_at"`
	Author    struct {
		Username string `json:"username"`
	} `json:"author"`
	Assignees []struct {
		Username string `json:"username"`
	} `json:"assignees"`
	Reviewers []struct {
		Username string `json:"username"`
	} `json:"reviewers"`
}

// ListIssues geeft de open issues van GitLab.
func (g *GitLabAdapter) ListIssues(ctx context.Context, limit int) ([]IssueSummary, error) {
	limit = listLimit(limit)
	target := fmt.Sprintf("%s/projects/%s/issues?state=opened&order_by=updated_at&sort=desc&per_page=%d", g.API, url.PathEscape(g.Project), limit)

	items, err := fetchList[gitlabListed](ctx, g.Client, target, nil)
	if err != nil {
		return nil, err
	}

	issues := make([]IssueSummary, 0, len(items))
	for _, item := range items {
		summary := IssueSummary{Number: item.IID, URL: item.URL, Title: item.Title, Author: item.Author.Username, Comments: item.Notes, Updated: item.UpdatedAt}
		for _, user := range item.Assignees {
			summary.Assignees = append(summary.Assignees, user.Username)
		}

		issues = append(issues, summary)
	}

	return issues[:min(len(issues), limit)], nil
}

// ListPullRequests geeft de open merge requests van GitLab.
func (g *GitLabAdapter) ListPullRequests(ctx context.Context, limit int) ([]RequestSummary, error) {
	limit = listLimit(limit)
	target := fmt.Sprintf("%s/projects/%s/merge_requests?state=opened&order_by=updated_at&sort=desc&per_page=%d", g.API, url.PathEscape(g.Project), limit)

	items, err := fetchList[gitlabListed](ctx, g.Client, target, nil)
	if err != nil {
		return nil, err
	}

	requests := make([]RequestSummary, 0, len(items))
	for _, item := range items {
		summary := RequestSummary{Number: item.IID, URL: item.URL, Title: item.Title, Author: item.Author.Username, Draft: item.Draft, Head: item.Source, Base: item.Target, Updated: item.UpdatedAt}
		for _, user := range item.Reviewers {
			summary.Reviewers = append(summary.Reviewers, user.Username)
		}

		requests = append(requests, summary)
	}

	return requests[:min(len(requests), limit)], nil
}
