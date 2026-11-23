package forge

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestGitHubCreatesAnIssue(t *testing.T) {
	t.Parallel()

	server, got := requestServer(t, http.StatusCreated, `{"html_url":"https://github.com/o/r/issues/12","number":12,"title":"Crash","state":"open"}`)
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), Token: "tok", UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	created, err := adapter.CreateIssue(context.Background(), IssueRequest{Title: "Crash", Body: "On start"})
	if err != nil || created.Number != 12 || created.URL != "https://github.com/o/r/issues/12" || created.State != IssueOpen {
		t.Fatalf("CreateIssue = %+v, %v", created, err)
	}
	if got.method != http.MethodPost || got.path != "/repos/o/r/issues" || got.auth != "Bearer tok" {
		t.Errorf("verzoek = %+v", got)
	}
	if got.body["title"] != "Crash" || got.body["body"] != "On start" {
		t.Errorf("body = %v", got.body)
	}
}

func TestForgejoCreatesAnIssue(t *testing.T) {
	t.Parallel()

	server, got := requestServer(t, http.StatusCreated, `{"html_url":"https://codeberg.org/o/r/issues/3","number":3,"title":"Crash","state":"open"}`)
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), Token: "tok", UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	created, err := adapter.CreateIssue(context.Background(), IssueRequest{Title: "Crash"})
	if err != nil || created.Number != 3 {
		t.Fatalf("CreateIssue = %+v, %v", created, err)
	}
	if got.path != "/repos/o/r/issues" || got.body["title"] != "Crash" {
		t.Errorf("verzoek = %+v", got)
	}
}

func TestGitLabCreatesAnIssue(t *testing.T) {
	t.Parallel()

	server, got := requestServer(t, http.StatusCreated, `{"iid":5,"web_url":"https://gitlab.com/g/p/-/issues/5","title":"Crash","state":"opened"}`)
	adapter := &GitLabAdapter{Client: &Client{HTTP: server.Client(), Token: "tok", UserAgent: "test"}, API: server.URL, Project: "g/p"}

	created, err := adapter.CreateIssue(context.Background(), IssueRequest{Title: "Crash", Body: "On start"})
	if err != nil || created.Number != 5 || created.State != IssueOpen {
		t.Fatalf("CreateIssue = %+v, %v", created, err)
	}
	if got.path != "/projects/g/p/issues" && got.path != "/projects/g%2Fp/issues" {
		t.Errorf("pad = %q", got.path)
	}
	if got.body["title"] != "Crash" || got.body["description"] != "On start" {
		t.Errorf("body = %v", got.body)
	}
}

func TestCreatingAnIssueNeedsAToken(t *testing.T) {
	t.Parallel()

	server, _ := requestServer(t, http.StatusCreated, `{}`)
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	if _, err := adapter.CreateIssue(context.Background(), IssueRequest{Title: "Crash"}); !errors.Is(err, ErrNoAccess) {
		t.Errorf("zonder token = %v, wil ErrNoAccess", err)
	}
}
