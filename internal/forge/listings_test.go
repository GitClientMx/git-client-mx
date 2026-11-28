package forge

import (
	"context"
	"testing"
)

const githubStyleIssues = `[` +
	`{"number":9,"html_url":"https://x/o/r/pulls/9","title":"A pull request in the issue list","user":{"login":"b"},"pull_request":{}},` +
	`{"number":7,"html_url":"https://x/o/r/issues/7","title":"Crash on start","user":{"login":"a"},"comments":3,"updated_at":"2026-11-23T10:00:00Z"},` +
	`{"number":5,"html_url":"https://x/o/r/issues/5","title":"Typo","user":{"login":"c"}}]`

const githubStylePulls = `[` +
	`{"number":9,"html_url":"https://x/o/r/pulls/9","title":"Fix crash","draft":true,"user":{"login":"b"},"head":{"ref":"fix"},"base":{"ref":"main"},"updated_at":"2026-11-23T10:00:00Z"}]`

func checkIssues(t *testing.T, issues []IssueSummary, err error) {
	t.Helper()

	if err != nil || len(issues) != 2 {
		t.Fatalf("ListIssues = %+v, %v, want the 2 issues without the pull request", issues, err)
	}
	if got := issues[0]; got.Number != 7 || got.Author != "a" || got.Comments != 3 || got.Updated.IsZero() {
		t.Errorf("first issue = %+v", got)
	}
}

func checkRequests(t *testing.T, requests []RequestSummary, err error) {
	t.Helper()

	if err != nil || len(requests) != 1 {
		t.Fatalf("ListPullRequests = %+v, %v", requests, err)
	}
	if got := requests[0]; got.Number != 9 || !got.Draft || got.Head != "fix" || got.Base != "main" || got.Author != "b" {
		t.Errorf("request = %+v", got)
	}
}

func TestGitHubListsOpenIssuesWithoutPullRequestsAndOpenPullRequests(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{"/repos/o/r/issues": githubStyleIssues, "/repos/o/r/pulls": githubStylePulls})
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	issues, err := adapter.ListIssues(context.Background(), DefaultListLimit)
	checkIssues(t, issues, err)

	requests, err := adapter.ListPullRequests(context.Background(), DefaultListLimit)
	checkRequests(t, requests, err)
}

func TestForgejoListsOpenIssuesAndPullRequests(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{"/repos/o/r/issues": githubStyleIssues, "/repos/o/r/pulls": githubStylePulls})
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	issues, err := adapter.ListIssues(context.Background(), DefaultListLimit)
	checkIssues(t, issues, err)

	requests, err := adapter.ListPullRequests(context.Background(), DefaultListLimit)
	checkRequests(t, requests, err)
}

func TestGitLabListsOpenIssuesAndMergeRequests(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/projects/g/r/issues": `[{"iid":7,"web_url":"https://x/g/r/-/issues/7","title":"Crash on start","author":{"username":"a"},"user_notes_count":3,"updated_at":"2026-11-23T10:00:00Z"},` +
			`{"iid":5,"web_url":"https://x/g/r/-/issues/5","title":"Typo","author":{"username":"c"}}]`,
		"/projects/g/r/merge_requests": `[{"iid":9,"web_url":"https://x/g/r/-/merge_requests/9","title":"Fix crash","draft":true,"author":{"username":"b"},"source_branch":"fix","target_branch":"main","updated_at":"2026-11-23T10:00:00Z"}]`,
	})
	adapter := &GitLabAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Project: "g/r"}

	issues, err := adapter.ListIssues(context.Background(), DefaultListLimit)
	checkIssues(t, issues, err)

	requests, err := adapter.ListPullRequests(context.Background(), DefaultListLimit)
	checkRequests(t, requests, err)
}

func TestListingsStopAtTheLimitAndAreEmptyWithoutAccess(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{"/repos/o/r/issues": githubStyleIssues})
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	if issues, err := adapter.ListIssues(context.Background(), 1); err != nil || len(issues) != 1 {
		t.Errorf("ListIssues(1) = %d issues, %v", len(issues), err)
	}

	// Geen route: 404, dus een lege lijst en geen fout.
	if requests, err := adapter.ListPullRequests(context.Background(), 5); err != nil || len(requests) != 0 {
		t.Errorf("ListPullRequests = %v, %v", requests, err)
	}
}
