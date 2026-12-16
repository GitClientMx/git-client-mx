package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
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

// issueForge is een forge die per "METHODE pad" antwoordt en de body's onthoudt; een onbekend verzoek is een 404.
type issueForge struct {
	server *httptest.Server
	mu     sync.Mutex
	bodies map[string]map[string]any
}

func newIssueForge(t *testing.T, replies map[string]string) *issueForge {
	t.Helper()

	f := &issueForge{bodies: map[string]map[string]any{}}
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		reply, ok := replies[key]
		if !ok {
			http.NotFound(w, r)

			return
		}

		var body map[string]any
		if r.Method == http.MethodPost {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("%s: %v", key, err)
			}
		}
		f.mu.Lock()
		f.bodies[key] = body
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
		}
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(f.server.Close)

	return f
}

func (f *issueForge) client() *Client {
	return &Client{HTTP: f.server.Client(), Token: "tok", UserAgent: "test"}
}

func (f *issueForge) body(key string) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.bodies[key]
}

func TestGitHubAndForgejoAssignTheIssue(t *testing.T) {
	t.Parallel()

	const create = "POST /repos/o/r/issues"
	f := newIssueForge(t, map[string]string{create: `{"number":12,"state":"open","assignees":[{"login":"Me"}]}`})
	adapters := map[string]IssueCreator{
		"github":  &GitHubAdapter{Client: f.client(), API: f.server.URL, Owner: "o", Repo: "r"},
		"forgejo": &ForgejoAdapter{Client: f.client(), API: f.server.URL, Owner: "o", Repo: "r"},
	}

	for name, adapter := range adapters {
		created, err := adapter.CreateIssue(context.Background(), IssueRequest{Title: "Crash", Assignee: "me"})
		if err != nil || !slices.Equal(created.Assignees, []string{"Me"}) {
			t.Fatalf("%s: CreateIssue = %+v, %v", name, created, err)
		}
		if got := fmt.Sprint(f.body(create)["assignees"]); got != "[me]" {
			t.Errorf("%s: assignees = %s, wil [me]", name, got)
		}
	}

	// Zonder naam vraagt de app niets: de forge laat de issue dan bij niemand.
	if _, err := adapters["forgejo"].CreateIssue(context.Background(), IssueRequest{Title: "Crash"}); err != nil {
		t.Fatal(err)
	}
	if _, sent := f.body(create)["assignees"]; sent {
		t.Errorf("zonder naam ging er toch een toewijzing mee: %v", f.body(create))
	}
}

func TestGitLabAssignsTheIssueByTheNumberOfTheUser(t *testing.T) {
	t.Parallel()

	const create = "POST /projects/g/p/issues"
	const reply = `{"iid":5,"web_url":"https://gitlab.com/g/p/-/issues/5","state":"opened","assignees":[{"username":"me"}]}`
	f := newIssueForge(t, map[string]string{"GET /user": `{"id":42,"username":"me"}`, create: reply})
	adapter := &GitLabAdapter{Client: f.client(), API: f.server.URL, Project: "g/p"}

	created, err := adapter.CreateIssue(context.Background(), IssueRequest{Title: "Crash", Assignee: "me"})
	if err != nil || created.Number != 5 || !slices.Equal(created.Assignees, []string{"me"}) {
		t.Fatalf("CreateIssue = %+v, %v", created, err)
	}
	if got := fmt.Sprint(f.body(create)["assignee_ids"]); got != "[42]" {
		t.Errorf("assignee_ids = %s, wil [42]", got)
	}
}

func TestGitLabCreatesTheIssueWithoutTheNumberOfTheUser(t *testing.T) {
	t.Parallel()

	const create = "POST /projects/g/p/issues"
	f := newIssueForge(t, map[string]string{create: `{"iid":5,"state":"opened"}`})
	adapter := &GitLabAdapter{Client: f.client(), API: f.server.URL, Project: "g/p"}

	created, err := adapter.CreateIssue(context.Background(), IssueRequest{Title: "Crash", Assignee: "me"})
	if err != nil || created.Number != 5 || len(created.Assignees) != 0 {
		t.Fatalf("CreateIssue = %+v, %v", created, err)
	}
	if _, sent := f.body(create)["assignee_ids"]; sent {
		t.Errorf("zonder nummer ging er toch een toewijzing mee: %v", f.body(create))
	}
}
