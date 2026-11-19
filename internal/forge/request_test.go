package forge

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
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
