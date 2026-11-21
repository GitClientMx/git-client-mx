package forge

import (
	"context"
	"testing"
)

func TestEveryForgeThatCanReadRequestsAlsoReadsIssues(t *testing.T) {
	t.Parallel()

	var _ IssueReader = (*GitHubAdapter)(nil)
	var _ IssueReader = (*GitLabAdapter)(nil)
	var _ IssueReader = (*ForgejoAdapter)(nil)
}

func TestGitHubReadsAnIssue(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/repos/o/r/issues/12": `{"number":12,"html_url":"https://github.com/o/r/issues/12","title":"Retry on 503","body":"It gives up too early.","state":"open","user":{"login":"ann"}}`,
	})
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	issue, found, err := adapter.ReadIssue(context.Background(), 12)
	if err != nil || !found {
		t.Fatalf("ReadIssue = %+v, %v, %v", issue, found, err)
	}
	if issue.Number != 12 || issue.Title != "Retry on 503" || issue.Body != "It gives up too early." || issue.State != IssueOpen || issue.Author != "ann" {
		t.Errorf("issue = %+v", issue)
	}

	if _, found, err := adapter.ReadIssue(context.Background(), 99); found || err != nil {
		t.Errorf("an unknown issue must be (not found, no error), got found=%v err=%v", found, err)
	}
}

func TestForgejoAndCodebergReadAnIssue(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/repos/me/app/issues/3": `{"number":3,"html_url":"https://codeberg.org/me/app/issues/3","title":"Crash on start","body":"Stack trace attached.","state":"closed","user":{"login":"bob"}}`,
	})
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "me", Repo: "app"}

	issue, found, err := adapter.ReadIssue(context.Background(), 3)
	if err != nil || !found {
		t.Fatalf("ReadIssue = %+v, %v, %v", issue, found, err)
	}
	if issue.Title != "Crash on start" || issue.State != IssueClosed || issue.Author != "bob" || issue.URL != "https://codeberg.org/me/app/issues/3" {
		t.Errorf("issue = %+v", issue)
	}
}

func TestGitLabReadsAnIssueInASubgroup(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/projects/group/sub/repo/issues/7": `{"iid":7,"web_url":"https://gitlab.example/group/sub/repo/-/issues/7","title":"Slow list","description":"Takes 10 s.","state":"opened","author":{"username":"carol"}}`,
	})
	adapter := &GitLabAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Project: "group/sub/repo"}

	issue, found, err := adapter.ReadIssue(context.Background(), 7)
	if err != nil || !found {
		t.Fatalf("ReadIssue = %+v, %v, %v", issue, found, err)
	}
	if issue.Number != 7 || issue.Body != "Takes 10 s." || issue.State != IssueOpen || issue.Author != "carol" {
		t.Errorf("issue = %+v", issue)
	}
}
