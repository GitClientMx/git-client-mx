package forge

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// requestServer is een https-server die één POST verwacht, en die body en header onthoudt.
func requestServer(t *testing.T, status int, reply string) (*httptest.Server, *recorded) {
	t.Helper()

	got := &recorded{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.method, got.path, got.auth = r.Method, r.URL.Path, r.Header.Get("Authorization")
		data, _ := io.ReadAll(r.Body) //nolint:errcheck // Een test.
		_ = json.Unmarshal(data, &got.body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(server.Close)

	return server, got
}

type recorded struct {
	method, path, auth string
	body               map[string]string
}

var pullRequest = PullRequestRequest{Title: "Add retries", Body: "Why:\n- flaky", Head: "agent/retry", Base: "main"}

func TestGitHubCreatesAPullRequest(t *testing.T) {
	t.Parallel()

	server, got := requestServer(t, http.StatusCreated, `{"html_url":"https://github.com/o/r/pull/7","number":7}`)
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), Token: "tok", UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	created, err := adapter.CreatePullRequest(context.Background(), pullRequest)
	if err != nil || created.URL != "https://github.com/o/r/pull/7" || created.Number != 7 {
		t.Fatalf("CreatePullRequest = %+v, %v", created, err)
	}
	if got.method != http.MethodPost || got.path != "/repos/o/r/pulls" || got.auth != "Bearer tok" {
		t.Errorf("verzoek = %+v", got)
	}
	if got.body["head"] != "agent/retry" || got.body["base"] != "main" || got.body["title"] != "Add retries" || got.body["body"] != "Why:\n- flaky" {
		t.Errorf("body = %v", got.body)
	}
}

func TestGitLabCreatesAMergeRequest(t *testing.T) {
	t.Parallel()

	server, got := requestServer(t, http.StatusCreated, `{"web_url":"https://gitlab.example/g/s/r/-/merge_requests/3","iid":3}`)
	adapter := &GitLabAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Project: "g/s/r"}

	created, err := adapter.CreatePullRequest(context.Background(), pullRequest)
	if err != nil || created.Number != 3 || created.URL == "" {
		t.Fatalf("CreatePullRequest = %+v, %v", created, err)
	}
	if got.path != "/projects/g%2Fs%2Fr/merge_requests" && got.path != "/projects/g/s/r/merge_requests" {
		t.Errorf("pad = %q", got.path)
	}
	if got.body["source_branch"] != "agent/retry" || got.body["target_branch"] != "main" || got.body["description"] != "Why:\n- flaky" {
		t.Errorf("body = %v", got.body)
	}
}

func TestForgejoCreatesAPullRequest(t *testing.T) {
	t.Parallel()

	server, got := requestServer(t, http.StatusCreated, `{"html_url":"https://codeberg.org/o/r/pulls/2","number":2}`)
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Owner: "o", Repo: "r"}

	created, err := adapter.CreatePullRequest(context.Background(), pullRequest)
	if err != nil || created.Number != 2 {
		t.Fatalf("CreatePullRequest = %+v, %v", created, err)
	}
	if got.path != "/repos/o/r/pulls" || got.body["head"] != "agent/retry" {
		t.Errorf("verzoek = %+v", got)
	}
}

func TestCreatePullRequestErrors(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		status int
		reply  string
		check  func(error) bool
	}{
		"bestaat al (GitHub)":  {http.StatusUnprocessableEntity, `{"message":"Validation Failed","errors":[{"message":"A pull request already exists for o:agent/retry."}]}`, func(err error) bool { return errors.Is(err, ErrRequestExists) }},
		"bestaat al (GitLab)":  {http.StatusConflict, `{"message":["Another open merge request already exists for this source branch: !4"]}`, func(err error) bool { return errors.Is(err, ErrRequestExists) }},
		"bestaat al (Forgejo)": {http.StatusConflict, `{"message":"pull request already exists for these targets"}`, func(err error) bool { return errors.Is(err, ErrRequestExists) }},
		"geen toegang":         {http.StatusForbidden, `{"message":"no"}`, func(err error) bool { return errors.Is(err, ErrNoAccess) }},
		"token geweigerd":      {http.StatusUnauthorized, `{"message":"bad"}`, func(err error) bool { return errors.Is(err, ErrNoAccess) }},
		"andere weigering": {http.StatusUnprocessableEntity, `{"message":"Validation Failed","errors":[{"message":"base does not exist"}]}`, func(err error) bool {
			var rejected *RejectedError

			return errors.As(err, &rejected) && rejected.Status == 422 && rejected.Message == "Validation Failed; base does not exist"
		}},
		"rate limit": {http.StatusTooManyRequests, `{}`, func(err error) bool { var limit *RateLimitError; return errors.As(err, &limit) }},
	} {
		server, _ := requestServer(t, tc.status, tc.reply)
		adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Owner: "o", Repo: "r"}

		if _, err := adapter.CreatePullRequest(context.Background(), pullRequest); err == nil || !tc.check(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCreatePullRequestNeedsAToken(t *testing.T) {
	t.Parallel()

	server, got := requestServer(t, http.StatusCreated, `{}`)

	// Zonder token, en met token over http: er gaat niets over de lijn.
	for name, adapter := range map[string]*ForgejoAdapter{
		"zonder token": {Client: &Client{HTTP: server.Client()}, API: server.URL, Owner: "o", Repo: "r"},
		"over http":    {Client: &Client{Token: "tok"}, API: "http://forge.example/api/v1", Owner: "o", Repo: "r"},
	} {
		if _, err := adapter.CreatePullRequest(context.Background(), pullRequest); !errors.Is(err, ErrNoAccess) {
			t.Errorf("%s: %v; want ErrNoAccess", name, err)
		}
	}
	if got.method != "" {
		t.Errorf("er ging toch een verzoek naar de forge: %+v", got)
	}
}

func TestRequestName(t *testing.T) {
	t.Parallel()

	if RequestName(GitLab) != "merge request" || RequestName(GitHub) != "pull request" || RequestName(Forgejo) != "pull request" {
		t.Error("de naam volgt de forge: GitLab zegt merge request")
	}
}

func TestFindPullRequest(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		adapter func(*httptest.Server) PullRequester
		reply   string
		path    string
		query   string
	}{
		"GitHub": {
			adapter: func(s *httptest.Server) PullRequester {
				return &GitHubAdapter{Client: &Client{HTTP: s.Client(), Token: "tok"}, API: s.URL, Owner: "o", Repo: "r"}
			},
			reply: `[{"html_url":"https://x/pull/7","number":7}]`,
			path:  "/repos/o/r/pulls",
			query: "base=main&head=o%3Aagent%2Fretry&per_page=1&state=open",
		},
		"GitLab": {
			adapter: func(s *httptest.Server) PullRequester {
				return &GitLabAdapter{Client: &Client{HTTP: s.Client(), Token: "tok"}, API: s.URL, Project: "g/r"}
			},
			reply: `[{"web_url":"https://x/-/merge_requests/7","iid":7}]`,
			path:  "/projects/g/r/merge_requests",
			query: "per_page=1&source_branch=agent%2Fretry&state=opened&target_branch=main",
		},
		"Forgejo": {
			adapter: func(s *httptest.Server) PullRequester {
				return &ForgejoAdapter{Client: &Client{HTTP: s.Client(), Token: "tok"}, API: s.URL, Owner: "o", Repo: "r"}
			},
			reply: `[{"html_url":"https://x/pulls/3","number":3,"head":{"ref":"x"},"base":{"ref":"main"}},{"html_url":"https://x/pulls/7","number":7,"head":{"ref":"agent/retry"},"base":{"ref":"main"}}]`,
			path:  "/repos/o/r/pulls",
			query: "limit=50&state=open",
		},
	} {
		var gotPath, gotQuery string
		var reply atomic.Value
		reply.Store(tc.reply)
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath, gotQuery = r.URL.EscapedPath(), r.URL.Query().Encode()
			_, _ = w.Write([]byte(reply.Load().(string)))
		}))
		t.Cleanup(server.Close)

		found, ok, err := tc.adapter(server).FindPullRequest(context.Background(), pullRequest)
		if err != nil || !ok || found.Number != 7 {
			t.Errorf("%s: FindPullRequest = %+v, %v, %v", name, found, ok, err)
		}
		if gotPath != tc.path && gotPath != strings.ReplaceAll(tc.path, "g/r", "g%2Fr") {
			t.Errorf("%s: pad = %s", name, gotPath)
		}
		if gotQuery != tc.query {
			t.Errorf("%s: query = %s; want %s", name, gotQuery, tc.query)
		}

		reply.Store(`[]`)
		if _, ok, err := tc.adapter(server).FindPullRequest(context.Background(), pullRequest); ok || err != nil {
			t.Errorf("%s: lege lijst = %v, %v", name, ok, err)
		}
	}
}
