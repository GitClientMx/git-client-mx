package forge

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const sha = "0123456789abcdef0123456789abcdef01234567"

// api is een httptest-server met vaste antwoorden per pad (met query), die bijhoudt welke
// Authorization-headers hij kreeg.
type api struct {
	server  *httptest.Server
	answers map[string]answer
	mu      sync.Mutex
	auth    []string
	calls   atomic.Int32
}

type answer struct {
	status int
	body   string
	header map[string]string
}

func newAPI(t *testing.T, answers map[string]answer) *api {
	t.Helper()

	a := &api{answers: answers}
	a.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.calls.Add(1)
		a.mu.Lock()
		a.auth = append(a.auth, r.Header.Get("Authorization"))
		a.mu.Unlock()
		if r.Header.Get("User-Agent") != "git-client-mx-test" {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}

		got, ok := a.answers[r.URL.RequestURI()]
		if !ok {
			http.NotFound(w, r)
			return
		}
		for key, value := range got.header {
			w.Header().Set(key, value)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(cmpStatus(got.status))
		_, _ = w.Write([]byte(got.body))
	}))
	t.Cleanup(a.server.Close)

	return a
}

func cmpStatus(status int) int {
	if status == 0 {
		return http.StatusOK
	}

	return status
}

func (a *api) client() *Client {
	return &Client{HTTP: a.server.Client(), UserAgent: "git-client-mx-test"}
}

func checkRuns(runs ...string) string {
	var parts []string
	for _, run := range runs {
		status, conclusion, _ := strings.Cut(run, "/")
		c := "null"
		if conclusion != "" {
			c = strconv.Quote(conclusion)
		}
		parts = append(parts, `{"status":"`+status+`","conclusion":`+c+`}`)
	}

	return `{"total_count":` + strconv.Itoa(len(runs)) + `,"check_runs":[` + strings.Join(parts, ",") + `]}`
}

func combined(state string, count int) string {
	return `{"state":"` + state + `","total_count":` + strconv.Itoa(count) + `,"statuses":[]}`
}

func TestGitHubCombinesChecksAndStatuses(t *testing.T) {
	const base = "/repos/iemand/app/commits/" + sha
	tests := []struct {
		name   string
		checks string
		status string
		want   CIState
	}{
		{"geen CI", checkRuns(), combined("pending", 0), CINone},
		{"checks geslaagd", checkRuns("completed/success", "completed/skipped"), combined("pending", 0), CIPassed},
		{"een check faalt", checkRuns("completed/success", "completed/failure"), combined("success", 1), CIFailed},
		{"een check loopt", checkRuns("completed/success", "in_progress"), combined("pending", 0), CIRunning},
		{"een check wacht", checkRuns("queued"), combined("pending", 0), CIRunning},
		{"time-out", checkRuns("completed/timed_out"), combined("pending", 0), CIFailed},
		{"alleen geannuleerd", checkRuns("completed/cancelled", "completed/neutral"), combined("pending", 0), CINone},
		{"externe CI geslaagd", checkRuns(), combined("success", 2), CIPassed},
		{"externe CI faalt", checkRuns("completed/success"), combined("failure", 1), CIFailed},
		{"externe CI met fout", checkRuns(), combined("error", 1), CIFailed},
		{"externe CI loopt", checkRuns("completed/success"), combined("pending", 1), CIRunning},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newAPI(t, map[string]answer{
				base + "/check-runs?per_page=100": {body: tt.checks},
				base + "/status":                  {body: tt.status},
			})
			adapter := &GitHubAdapter{Client: a.client(), API: a.server.URL, Owner: "iemand", Repo: "app"}

			got, err := adapter.CIStatus(context.Background(), sha)
			if err != nil || got != tt.want {
				t.Errorf("CIStatus = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestGitHubSkipsTheStatusesAfterAFailedCheck(t *testing.T) {
	const base = "/repos/iemand/app/commits/" + sha
	a := newAPI(t, map[string]answer{base + "/check-runs?per_page=100": {body: checkRuns("completed/failure")}})
	adapter := &GitHubAdapter{Client: a.client(), API: a.server.URL, Owner: "iemand", Repo: "app"}

	if got, err := adapter.CIStatus(context.Background(), sha); err != nil || got != CIFailed {
		t.Fatalf("CIStatus = %q, %v", got, err)
	}
	if a.calls.Load() != 1 {
		t.Errorf("%d vragen, want 1", a.calls.Load())
	}
}

func TestGitHubUnknownCommitHasNoStatus(t *testing.T) {
	// GitHub geeft 422 voor de checks en 404 voor de status van een commit die hij niet kent.
	const base = "/repos/iemand/app/commits/" + sha
	a := newAPI(t, map[string]answer{
		base + "/check-runs?per_page=100": {status: http.StatusUnprocessableEntity, body: `{"message":"No commit found for SHA"}`},
	})
	adapter := &GitHubAdapter{Client: a.client(), API: a.server.URL, Owner: "iemand", Repo: "app"}

	if got, err := adapter.CIStatus(context.Background(), sha); err != nil || got != CINone {
		t.Errorf("CIStatus = %q, %v", got, err)
	}
}

func TestGitLabTakesTheNewestPipelinePerRef(t *testing.T) {
	const path = "/projects/groep%2Fsub%2Fapp/pipelines?sha=" + sha + "&order_by=id&sort=desc&per_page=50"
	tests := []struct {
		name      string
		pipelines string
		want      CIState
	}{
		{"geen pipelines", `[]`, CINone},
		{"geslaagd", `[{"id":3,"ref":"main","status":"success"}]`, CIPassed},
		// Opnieuw gedraaid en nu geslaagd: de oude mislukte telt niet meer.
		{"opnieuw gedraaid", `[{"id":4,"ref":"main","status":"success"},{"id":3,"ref":"main","status":"failed"}]`, CIPassed},
		// Dezelfde commit als tag: de branch slaagde, de tag faalde.
		{"tag faalt", `[{"id":5,"ref":"v0.8.0","status":"failed"},{"id":4,"ref":"main","status":"success"}]`, CIFailed},
		{"loopt", `[{"id":6,"ref":"main","status":"running"}]`, CIRunning},
		{"wacht", `[{"id":6,"ref":"main","status":"pending"},{"id":5,"ref":"v1","status":"success"}]`, CIRunning},
		{"handmatig of geannuleerd", `[{"id":7,"ref":"main","status":"manual"},{"id":6,"ref":"x","status":"canceled"}]`, CINone},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newAPI(t, map[string]answer{path: {body: tt.pipelines}})
			adapter := &GitLabAdapter{Client: a.client(), API: a.server.URL, Project: "groep/sub/app"}

			got, err := adapter.CIStatus(context.Background(), sha)
			if err != nil || got != tt.want {
				t.Errorf("CIStatus = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestForgejoReadsTheCombinedStatus(t *testing.T) {
	const path = "/repos/iemand/app/commits/" + sha + "/status"
	tests := []struct {
		name   string
		answer answer
		want   CIState
	}{
		{"geen statussen", answer{body: `{"state":"","total_count":0,"statuses":[]}`}, CINone},
		{"geslaagd", answer{body: combined("success", 2)}, CIPassed},
		{"waarschuwing", answer{body: combined("warning", 1)}, CIPassed},
		{"gefaald", answer{body: combined("failure", 2)}, CIFailed},
		{"fout", answer{body: combined("error", 1)}, CIFailed},
		{"loopt", answer{body: combined("pending", 1)}, CIRunning},
		// Oudere Gitea zonder total_count.
		{"zonder total_count", answer{body: `{"state":"success","statuses":[{}]}`}, CIPassed},
		{"onbekende commit", answer{status: http.StatusNotFound, body: `{"message":"not found"}`}, CINone},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newAPI(t, map[string]answer{path: tt.answer})
			adapter := &ForgejoAdapter{Client: a.client(), API: a.server.URL, Owner: "iemand", Repo: "app"}

			got, err := adapter.CIStatus(context.Background(), sha)
			if err != nil || got != tt.want {
				t.Errorf("CIStatus = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestClientRetriesWithoutARejectedToken(t *testing.T) {
	// Met token 401, zonder token het antwoord: een publieke repository en een verlopen token.
	var mu sync.Mutex
	var auth []string
	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		auth = append(auth, r.Header.Get("Authorization"))
		mu.Unlock()
		if r.Header.Get("Authorization") != "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(combined("success", 1)))
	}))
	t.Cleanup(tls.Close)
	adapter := &ForgejoAdapter{Client: &Client{HTTP: tls.Client(), Token: "verlopen"}, API: tls.URL, Owner: "iemand", Repo: "app"}

	for range 2 {
		if got, err := adapter.CIStatus(context.Background(), sha); err != nil || got != CIPassed {
			t.Fatalf("CIStatus = %q, %v", got, err)
		}
	}
	// Eén keer met token, daarna niet meer.
	if strings.Join(auth, ",") != "Bearer verlopen,," {
		t.Errorf("Authorization-headers: %q", auth)
	}
}

func TestClientSendsTheTokenOnlyOverHTTPS(t *testing.T) {
	const path = "/repos/iemand/app/commits/" + sha + "/status"
	a := newAPI(t, map[string]answer{path: {body: combined("success", 1)}})
	client := a.client()
	client.Token = "geheim"
	adapter := &ForgejoAdapter{Client: client, API: a.server.URL, Owner: "iemand", Repo: "app"}

	if _, err := adapter.CIStatus(context.Background(), sha); err != nil {
		t.Fatal(err)
	}
	if a.auth[0] != "" {
		t.Errorf("token over http: %q", a.auth[0])
	}

	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer geheim" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(combined("failure", 1)))
	}))
	t.Cleanup(tls.Close)
	secure := &ForgejoAdapter{Client: &Client{HTTP: tls.Client(), Token: "geheim"}, API: tls.URL, Owner: "iemand", Repo: "app"}
	if got, err := secure.CIStatus(context.Background(), sha); err != nil || got != CIFailed {
		t.Errorf("met token over https: %q, %v", got, err)
	}
}

func TestClientReportsRateLimitsAndNoAccess(t *testing.T) {
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	reset := now.Add(20 * time.Minute)
	const path = "/repos/iemand/app/commits/" + sha + "/status"

	tests := []struct {
		name   string
		answer answer
		until  time.Time
		err    error
	}{
		{"github 403 zonder verzoeken", answer{status: http.StatusForbidden, header: map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": strconv.FormatInt(reset.Unix(), 10)}}, reset, nil},
		{"gitlab 429", answer{status: http.StatusTooManyRequests, header: map[string]string{"RateLimit-Reset": strconv.FormatInt(reset.Unix(), 10)}}, reset, nil},
		{"retry-after", answer{status: http.StatusTooManyRequests, header: map[string]string{"Retry-After": "90"}}, now.Add(90 * time.Second), nil},
		{"429 zonder tijd", answer{status: http.StatusTooManyRequests}, now.Add(defaultRateLimitWait), nil},
		{"403 is geen toegang", answer{status: http.StatusForbidden, body: `{"message":"Forbidden"}`}, time.Time{}, ErrNoAccess},
		{"401 zonder token", answer{status: http.StatusUnauthorized}, time.Time{}, ErrNoAccess},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newAPI(t, map[string]answer{path: tt.answer})
			client := a.client()
			client.now = func() time.Time { return now }
			adapter := &ForgejoAdapter{Client: client, API: a.server.URL, Owner: "iemand", Repo: "app"}

			_, err := adapter.CIStatus(context.Background(), sha)
			var limit *RateLimitError
			switch {
			case tt.err != nil:
				if !errors.Is(err, tt.err) {
					t.Errorf("fout = %v, want %v", err, tt.err)
				}
			case !errors.As(err, &limit) || !limit.Until.Equal(tt.until):
				t.Errorf("fout = %v, want een rate limit tot %v", err, tt.until)
			}
		})
	}
}

func TestNewAdapterPerKind(t *testing.T) {
	client := &Client{}
	tests := []struct {
		kind Kind
		raw  string
		api  string
		err  error
	}{
		{GitHub, "git@github.com:iemand/app.git", "https://api.github.com", nil},
		{GitHub, "https://github.example.com/iemand/app.git", "https://github.example.com/api/v3", nil},
		{GitHub, "https://github.example.com/a/b/c.git", "", ErrUnsupported},
		{GitLab, "git@gitlab.com:groep/sub/app.git", "https://gitlab.com/api/v4", nil},
		{Forgejo, "http://192.168.1.33:3000/team/app.git", "http://192.168.1.33:3000/api/v1", nil},
		{Bitbucket, "git@bitbucket.org:team/app.git", "https://api.bitbucket.org/2.0", nil},
		{Bitbucket, "git@ssh.bitbucket.org:team/app.git", "https://api.bitbucket.org/2.0", nil},
		{Bitbucket, "https://bitbucket.org/a/b/c.git", "", ErrUnsupported},
		{Azure, "https://dev.azure.com/o/p/_git/app", "", ErrUnsupported},
		{None, "https://git.example.com/team/app", "", ErrUnsupported},
		{Unknown, "https://git.example.com/team/app", "", ErrUnsupported},
	}

	for _, tt := range tests {
		remote, _ := ParseRemote(tt.raw)
		adapter, err := NewAdapter(tt.kind, remote, client)
		if tt.err != nil {
			if !errors.Is(err, tt.err) {
				t.Errorf("NewAdapter(%q, %q) = %v, want %v", tt.kind, tt.raw, err, tt.err)
			}
			continue
		}

		var api string
		switch a := adapter.(type) {
		case *GitHubAdapter:
			api = a.API
		case *GitLabAdapter:
			api = a.API
		case *ForgejoAdapter:
			api = a.API
		case *BitbucketAdapter:
			api = a.API
		}
		if err != nil || api != tt.api {
			t.Errorf("NewAdapter(%q, %q): API %q, %v; want %q", tt.kind, tt.raw, api, err, tt.api)
		}
	}
}
