package forge

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

var (
	_ IssueCommenter = (*GitHubAdapter)(nil)
	_ IssueCommenter = (*ForgejoAdapter)(nil)
	_ IssueCommenter = (*GitLabAdapter)(nil)
	_ IssueCommenter = (*AzureAdapter)(nil)
)

func TestGitHubCommentsOnAnIssue(t *testing.T) {
	t.Parallel()

	server, calls := closeServer(t, `{}`, false)
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), Token: "tok", UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	if _, err := adapter.CommentOnIssue(context.Background(), 4, "Voortgang: **half klaar**."); err != nil {
		t.Fatal(err)
	}

	got := calls()
	if len(got) != 1 {
		t.Fatalf("verzoeken = %+v, want alleen de reactie", got)
	}
	if got[0].method != http.MethodPost || got[0].path != "/repos/o/r/issues/4/comments" || got[0].body["body"] != "Voortgang: **half klaar**." || got[0].auth != "Bearer tok" {
		t.Errorf("reactie = %+v", got[0])
	}
}

func TestForgejoCommentsOnAnIssue(t *testing.T) {
	t.Parallel()

	server, calls := closeServer(t, `{}`, false)
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Owner: "o", Repo: "r"}

	if _, err := adapter.CommentOnIssue(context.Background(), 4, "Klaar."); err != nil {
		t.Fatal(err)
	}

	got := calls()
	if len(got) != 1 || got[0].method != http.MethodPost || got[0].path != "/repos/o/r/issues/4/comments" || got[0].body["body"] != "Klaar." {
		t.Errorf("verzoeken = %+v", got)
	}
}

func TestGitLabCommentsOnAnIssueWithANote(t *testing.T) {
	t.Parallel()

	server, calls := closeServer(t, `{}`, false)
	adapter := &GitLabAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Project: "g/p"}

	if _, err := adapter.CommentOnIssue(context.Background(), 5, "Klaar."); err != nil {
		t.Fatal(err)
	}

	got := calls()
	if len(got) != 1 || got[0].method != http.MethodPost || !strings.HasSuffix(got[0].path, "/issues/5/notes") || got[0].body["body"] != "Klaar." {
		t.Fatalf("verzoeken = %+v", got)
	}
	if !strings.Contains(got[0].path, "g%2Fp") {
		t.Errorf("pad = %q, want het project als één deel (g%%2Fp)", got[0].path)
	}
}

func TestAzureCommentsOnAWorkItemInItsHistory(t *testing.T) {
	t.Parallel()

	item := `{"id":5,"fields":{"System.Title":"T","System.WorkItemType":"Task","System.State":"To Do","System.TeamProject":"My Project"}}`
	var sent string
	adapter := azureServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /_apis/wit/workitems/5":
		case "PATCH /_apis/wit/workitems/5":
			body, _ := io.ReadAll(r.Body)
			sent = r.Header.Get("Content-Type") + " " + string(body)
		default:
			t.Errorf("onverwacht %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, item)
	})

	if _, err := adapter.CommentOnIssue(context.Background(), 5, "klaar"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(sent, "application/json-patch+json ") || !strings.Contains(sent, "/fields/System.History") || !strings.Contains(sent, "klaar") {
		t.Errorf("reactie = %s", sent)
	}
	if strings.Contains(sent, "System.State") {
		t.Errorf("reageren zet de status niet: %s", sent)
	}
}

func TestCommentingOnAnIssueShowsTheRefusalOfTheForge(t *testing.T) {
	t.Parallel()

	server, _ := closeServer(t, `{}`, true)
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Owner: "o", Repo: "r"}

	_, err := adapter.CommentOnIssue(context.Background(), 4, "x")

	var rejected *RejectedError
	if !errors.As(err, &rejected) || rejected.Message != "comments are locked" {
		t.Fatalf("CommentOnIssue = %v, want de weigering van de forge", err)
	}
}

func TestCommentingOnAnIssueNeedsAToken(t *testing.T) {
	t.Parallel()

	server, calls := closeServer(t, `{}`, false)
	adapters := map[string]IssueCommenter{
		"github":  &GitHubAdapter{Client: &Client{HTTP: server.Client()}, API: server.URL, Owner: "o", Repo: "r"},
		"forgejo": &ForgejoAdapter{Client: &Client{HTTP: server.Client()}, API: server.URL, Owner: "o", Repo: "r"},
		"gitlab":  &GitLabAdapter{Client: &Client{HTTP: server.Client()}, API: server.URL, Project: "g/p"},
	}

	for name, adapter := range adapters {
		if _, err := adapter.CommentOnIssue(context.Background(), 4, "x"); !errors.Is(err, ErrNoAccess) {
			t.Errorf("%s zonder token = %v, want ErrNoAccess", name, err)
		}
	}
	if got := calls(); len(got) != 0 {
		t.Errorf("zonder token kreeg de forge %d verzoeken, want 0", len(got))
	}
}
