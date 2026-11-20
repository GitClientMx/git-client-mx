package forge

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// call is één verzoek aan de nepforge.
type call struct {
	method, path string
	body         map[string]any
}

// routeServer antwoordt per "METHODE pad" met een status en een antwoord, en onthoudt de verzoeken.
// Wat niet in routes staat, is een 404.
type routeServer struct {
	*httptest.Server
	mu    sync.Mutex
	calls []call
}

type route struct {
	status int
	reply  string
}

func newRouteServer(t *testing.T, routes map[string]route) *routeServer {
	t.Helper()

	s := &routeServer{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body) //nolint:errcheck // Een test.
		var body map[string]any
		_ = json.Unmarshal(data, &body)

		s.mu.Lock()
		s.calls = append(s.calls, call{method: r.Method, path: r.URL.EscapedPath(), body: body})
		s.mu.Unlock()

		found, ok := routes[r.Method+" "+r.URL.EscapedPath()]
		if !ok {
			http.NotFound(w, r)

			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(found.status)
		_, _ = w.Write([]byte(found.reply))
	}))
	t.Cleanup(s.Close)

	return s
}

// findPost geeft het eerste POST-verzoek met dit pad.
func (s *routeServer) findPost(path string) call {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, c := range s.calls {
		if c.method == http.MethodPost && c.path == path {
			return c
		}
	}

	return call{}
}

var extras = PullRequestRequest{
	Title: "Add retries", Body: "Why", Head: "agent/retry", Base: "main",
	Draft: true, Labels: []string{"bug", "Urgent"}, Reviewers: []string{"jan", "piet"},
}

func TestGitHubPullRequestWithExtras(t *testing.T) {
	t.Parallel()

	server := newRouteServer(t, map[string]route{
		"POST /repos/o/r/pulls":                       {http.StatusCreated, `{"html_url":"https://github.com/o/r/pull/7","number":7}`},
		"POST /repos/o/r/issues/7/labels":             {http.StatusOK, `[{"name":"bug"}]`},
		"POST /repos/o/r/pulls/7/requested_reviewers": {http.StatusCreated, `{}`},
	})
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Owner: "o", Repo: "r"}

	created, err := adapter.CreatePullRequest(context.Background(), extras)
	if err != nil || created.Number != 7 || len(created.Warnings) != 0 {
		t.Fatalf("CreatePullRequest = %+v, %v", created, err)
	}
	if c := server.findPost("/repos/o/r/pulls"); c.body["draft"] != true {
		t.Errorf("concept: %v", c.body)
	}
	if c := server.findPost("/repos/o/r/issues/7/labels"); strings.Join(anyStrings(c.body["labels"]), ",") != "bug,Urgent" {
		t.Errorf("labels: %v", c.body)
	}
	if c := server.findPost("/repos/o/r/pulls/7/requested_reviewers"); strings.Join(anyStrings(c.body["reviewers"]), ",") != "jan,piet" {
		t.Errorf("reviewers: %v", c.body)
	}
}

func TestGitHubExtrasThatFailAreWarnings(t *testing.T) {
	t.Parallel()

	server := newRouteServer(t, map[string]route{
		"POST /repos/o/r/pulls":                       {http.StatusCreated, `{"html_url":"https://github.com/o/r/pull/7","number":7}`},
		"POST /repos/o/r/issues/7/labels":             {http.StatusForbidden, `{}`},
		"POST /repos/o/r/pulls/7/requested_reviewers": {http.StatusUnprocessableEntity, `{"message":"Reviews may only be requested from collaborators."}`},
	})
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Owner: "o", Repo: "r"}

	created, err := adapter.CreatePullRequest(context.Background(), extras)
	if err != nil || created.Number != 7 {
		t.Fatalf("de request hoort te bestaan: %+v, %v", created, err)
	}
	want := []string{
		"Could not add the labels: the token is not allowed to do that.",
		"Could not ask the reviewers: Reviews may only be requested from collaborators.",
	}
	if strings.Join(created.Warnings, "|") != strings.Join(want, "|") {
		t.Errorf("waarschuwingen = %q; want %q", created.Warnings, want)
	}
}

func TestGitLabMergeRequestWithExtras(t *testing.T) {
	t.Parallel()

	server := newRouteServer(t, map[string]route{
		"GET /users":                          {http.StatusOK, `[{"id":42}]`},
		"POST /projects/g%2Fr/merge_requests": {http.StatusCreated, `{"web_url":"https://gitlab.com/g/r/-/merge_requests/3","iid":3}`},
	})
	adapter := &GitLabAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Project: "g/r"}

	created, err := adapter.CreatePullRequest(context.Background(), extras)
	if err != nil || created.Number != 3 || len(created.Warnings) != 0 {
		t.Fatalf("CreatePullRequest = %+v, %v", created, err)
	}
	c := server.findPost("/projects/g%2Fr/merge_requests")
	if c.body["title"] != "Draft: Add retries" || c.body["labels"] != "bug,Urgent" {
		t.Errorf("body = %v", c.body)
	}
	if ids, _ := c.body["reviewer_ids"].([]any); len(ids) != 2 || ids[0] != float64(42) { //nolint:errcheck // Een test.
		t.Errorf("reviewer_ids = %v", c.body["reviewer_ids"])
	}
}

func TestGitLabUnknownReviewerIsAWarning(t *testing.T) {
	t.Parallel()

	server := newRouteServer(t, map[string]route{
		"GET /users":                          {http.StatusOK, `[]`},
		"POST /projects/g%2Fr/merge_requests": {http.StatusCreated, `{"web_url":"https://gitlab.com/g/r/-/merge_requests/3","iid":3}`},
	})
	adapter := &GitLabAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Project: "g/r"}

	created, err := adapter.CreatePullRequest(context.Background(), PullRequestRequest{Title: "T", Head: "a", Base: "b", Reviewers: []string{"nobody"}})
	if err != nil || len(created.Warnings) != 1 || created.Warnings[0] != "Could not find the reviewer nobody." {
		t.Fatalf("CreatePullRequest = %+v, %v", created, err)
	}
	if c := server.findPost("/projects/g%2Fr/merge_requests"); c.body["reviewer_ids"] != nil || c.body["title"] != "T" {
		t.Errorf("body = %v", c.body)
	}
}

func TestForgejoPullRequestWithExtras(t *testing.T) {
	t.Parallel()

	server := newRouteServer(t, map[string]route{
		"GET /repos/o/r/labels":                       {http.StatusOK, `[{"id":5,"name":"Bug"},{"id":6,"name":"Other"}]`},
		"POST /repos/o/r/pulls":                       {http.StatusCreated, `{"html_url":"https://codeberg.org/o/r/pulls/9","number":9}`},
		"POST /repos/o/r/pulls/9/requested_reviewers": {http.StatusCreated, `[]`},
	})
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Owner: "o", Repo: "r"}

	created, err := adapter.CreatePullRequest(context.Background(), extras)
	if err != nil || created.Number != 9 {
		t.Fatalf("CreatePullRequest = %+v, %v", created, err)
	}
	// "bug" bestaat (hoofdletters tellen niet), "Urgent" niet.
	if len(created.Warnings) != 1 || created.Warnings[0] != "Could not find the label Urgent." {
		t.Errorf("waarschuwingen = %q", created.Warnings)
	}
	c := server.findPost("/repos/o/r/pulls")
	if ids, _ := c.body["labels"].([]any); len(ids) != 1 || ids[0] != float64(5) || c.body["title"] != "WIP: Add retries" { //nolint:errcheck // Een test.
		t.Errorf("body = %v", c.body)
	}
	if r := server.findPost("/repos/o/r/pulls/9/requested_reviewers"); strings.Join(anyStrings(r.body["reviewers"]), ",") != "jan,piet" {
		t.Errorf("reviewers = %v", r.body)
	}
}

func anyStrings(value any) []string {
	items, _ := value.([]any) //nolint:errcheck // Een test.
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.(string)) //nolint:forcetypeassert // Een test.
	}

	return out
}
