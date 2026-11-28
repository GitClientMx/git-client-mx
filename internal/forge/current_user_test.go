package forge

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestCurrentUserPerForge(t *testing.T) {
	t.Parallel()

	github := pathServer(t, map[string]string{"/user": `{"login":"gh-me"}`})
	forgejo := pathServer(t, map[string]string{"/user": `{"login":"fj-me"}`})
	gitlab := pathServer(t, map[string]string{"/user": `{"username":"gl-me"}`})

	tests := []struct {
		name    string
		looker  UserLooker
		want    string
		wantErr error
	}{
		{"github", &GitHubAdapter{Client: &Client{HTTP: github.Client(), UserAgent: "test"}, API: github.URL}, "gh-me", nil},
		{"forgejo", &ForgejoAdapter{Client: &Client{HTTP: forgejo.Client(), UserAgent: "test"}, API: forgejo.URL}, "fj-me", nil},
		{"gitlab", &GitLabAdapter{Client: &Client{HTTP: gitlab.Client(), UserAgent: "test"}, API: gitlab.URL}, "gl-me", nil},
	}
	for _, tt := range tests {
		got, err := tt.looker.CurrentUser(context.Background())
		if !errors.Is(err, tt.wantErr) || got != tt.want {
			t.Errorf("%s: CurrentUser = %q, %v, want %q", tt.name, got, err, tt.want)
		}
	}
}

func TestCurrentUserWithoutALoginIsAnError(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{"/user": `{}`})
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL}

	if _, err := adapter.CurrentUser(context.Background()); !errors.Is(err, ErrNoUser) {
		t.Errorf("CurrentUser = %v, want ErrNoUser", err)
	}
}

func TestListingsCarryAssigneesAndRequestedReviewers(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/repos/o/r/issues": `[{"number":7,"html_url":"https://x/7","title":"Crash","user":{"login":"a"},"assignees":[{"login":"me"},{"login":"b"}]}]`,
		"/repos/o/r/pulls":  `[{"number":9,"html_url":"https://x/9","title":"Fix","user":{"login":"b"},"head":{"ref":"fix"},"base":{"ref":"main"},"requested_reviewers":[{"login":"me"}]}]`,
	})
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	issues, err := adapter.ListIssues(context.Background(), DefaultListLimit)
	if err != nil || len(issues) != 1 || !slices.Equal(issues[0].Assignees, []string{"me", "b"}) {
		t.Fatalf("ListIssues = %+v, %v", issues, err)
	}

	requests, err := adapter.ListPullRequests(context.Background(), DefaultListLimit)
	if err != nil || len(requests) != 1 || !slices.Equal(requests[0].Reviewers, []string{"me"}) {
		t.Fatalf("ListPullRequests = %+v, %v", requests, err)
	}
}

func TestGitLabListingsCarryAssigneesAndReviewers(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/projects/g/r/issues":         `[{"iid":7,"web_url":"https://x/7","title":"Crash","author":{"username":"a"},"assignees":[{"username":"me"}]}]`,
		"/projects/g/r/merge_requests": `[{"iid":9,"web_url":"https://x/9","title":"Fix","author":{"username":"b"},"reviewers":[{"username":"me"}]}]`,
	})
	adapter := &GitLabAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Project: "g/r"}

	issues, err := adapter.ListIssues(context.Background(), DefaultListLimit)
	if err != nil || len(issues) != 1 || !slices.Equal(issues[0].Assignees, []string{"me"}) {
		t.Fatalf("ListIssues = %+v, %v", issues, err)
	}

	requests, err := adapter.ListPullRequests(context.Background(), DefaultListLimit)
	if err != nil || len(requests) != 1 || !slices.Equal(requests[0].Reviewers, []string{"me"}) {
		t.Fatalf("ListPullRequests = %+v, %v", requests, err)
	}
}
