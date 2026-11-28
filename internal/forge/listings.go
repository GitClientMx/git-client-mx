package forge

import (
	"context"
	"errors"
	"net/http"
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
		return DefaultListLimit
	}

	return limit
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
