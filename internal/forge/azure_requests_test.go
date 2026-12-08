package forge

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func azureServer(t *testing.T, handler http.HandlerFunc) *AzureAdapter {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)

	client := &Client{HTTP: server.Client(), Token: "geheim", PasswordOnly: true}

	return &AzureAdapter{Client: client, API: server.URL, Project: "My Project", Repo: "app"}
}

func TestAzureCreatePullRequest(t *testing.T) {
	var sent map[string]any
	adapter := azureServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/_apis/projects/My Project/teams":
			_, _ = io.WriteString(w, `{"value":[{"id":"t"}]}`)
			return
		case "/_apis/projects/My Project/teams/t/members":
			_, _ = io.WriteString(w, `{"value":[{"identity":{"id":"u1","displayName":"Bekend"}}]}`)
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/My Project/_apis/git/repositories/app/pullrequests" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"pullRequestId":7}`)
	})

	created, err := adapter.CreatePullRequest(context.Background(), PullRequestRequest{
		Title: "t", Body: strings.Repeat("é", 4001), Head: "feature/x", Base: "main", Draft: true,
		Reviewers: []string{"bekend", "iemand"},
	})
	if err != nil || created.Number != 7 || !strings.HasSuffix(created.URL, "/My%20Project/_git/app/pullrequest/7") {
		t.Fatalf("%+v, %v", created, err)
	}
	if len(created.Warnings) != 2 {
		t.Errorf("waarschuwingen: %q", created.Warnings)
	}
	if reviewers, _ := json.Marshal(sent["reviewers"]); string(reviewers) != `[{"id":"u1"}]` {
		t.Errorf("reviewers: %s", reviewers)
	}
	description, _ := sent["description"].(string)
	if sent["sourceRefName"] != "refs/heads/feature/x" || sent["isDraft"] != true || len([]rune(description)) != 4000 {
		t.Errorf("verstuurd: %v", sent)
	}
}

func TestAzureCreatePullRequestThatExists(t *testing.T) {
	adapter := azureServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"message":"TF401179: An active pull request for the source and target branch already exists."}`)
	})

	_, err := adapter.CreatePullRequest(context.Background(), PullRequestRequest{Title: "t", Head: "x", Base: "main"})
	if !errors.Is(err, ErrRequestExists) {
		t.Errorf("fout = %v", err)
	}
}

func TestAzureSignInPageOnWriteIsNoAccess(t *testing.T) {
	adapter := azureServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNonAuthoritativeInfo)
	})

	_, err := adapter.CreatePullRequest(context.Background(), PullRequestRequest{Title: "t", Head: "x", Base: "main"})
	if !errors.Is(err, ErrNoAccess) {
		t.Errorf("fout = %v", err)
	}
}

func TestAzureReadAndListPullRequests(t *testing.T) {
	const pulls = `{"value":[
		{"pullRequestId":3,"status":"abandoned","sourceRefName":"refs/heads/x","targetRefName":"refs/heads/main"},
		{"pullRequestId":2,"title":"open","status":"active","mergeStatus":"succeeded",
		 "sourceRefName":"refs/heads/x","targetRefName":"refs/heads/main","createdBy":{"displayName":"Auteur"},
		 "lastMergeSourceCommit":{"commitId":"aaa"},
		 "reviewers":[{"displayName":"A","vote":10},{"displayName":"B","vote":-5},{"displayName":"C","vote":0}]}]}`
	adapter := azureServer(t, func(w http.ResponseWriter, r *http.Request) {
		body := `{"value":[]}`
		switch {
		case strings.HasSuffix(r.URL.Path, "/pullrequests"):
			body = pulls
		case strings.HasSuffix(r.URL.Path, "/pullRequests/2/threads"):
			body = `{"value":[{"comments":[{"commentType":"text"},{"commentType":"system"}]}]}`
		case strings.HasSuffix(r.URL.Path, "/repositories/app"):
			body = `{"id":"abc"}`
		case strings.HasSuffix(r.URL.Path, "/commits/aaa/statuses"):
			body = `{"value":[{"state":"succeeded"}]}`
		}
		_, _ = io.WriteString(w, body)
	})

	status, found, err := adapter.ReadPullRequest(context.Background(), "x")
	if err != nil || !found {
		t.Fatal(found, err)
	}
	if status.Number != 2 || status.State != RequestOpen || status.Mergeable != MergeBlocked || status.Head != "x" ||
		status.Comments != 1 || status.CI != CIPassed || status.Author != "Auteur" {
		t.Errorf("%+v", status)
	}
	want := []Reviewer{{"A", VerdictApproved}, {"B", VerdictChanges}, {"C", VerdictPending}}
	if len(status.Reviewers) != 3 || status.Reviewers[0] != want[0] || status.Reviewers[1] != want[1] || status.Reviewers[2] != want[2] {
		t.Errorf("reviewers: %v", status.Reviewers)
	}

	list, err := adapter.ListPullRequests(context.Background(), 10)
	if err != nil || len(list) != 2 || list[1].Base != "main" || len(list[1].Reviewers) != 3 {
		t.Errorf("%+v, %v", list, err)
	}
}
