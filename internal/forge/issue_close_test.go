package forge

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// closeCall is één verzoek dat de forge kreeg bij het sluiten.
type closeCall struct {
	method, path, auth string
	body               map[string]string
}

// closeServer is een forge die elk verzoek onthoudt en op het sluiten zelf reply geeft. failComment laat de reactie
// mislukken met een 422.
func closeServer(t *testing.T, reply string, failComment bool) (*httptest.Server, func() []closeCall) {
	t.Helper()

	var mu sync.Mutex
	var calls []closeCall
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body) //nolint:errcheck // Een test.
		call := closeCall{method: r.Method, path: r.URL.EscapedPath(), auth: r.Header.Get("Authorization")}
		_ = json.Unmarshal(data, &call.body)

		mu.Lock()
		calls = append(calls, call)
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			if failComment {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"message":"comments are locked"}`))

				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":1}`))

			return
		}
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(server.Close)

	return server, func() []closeCall {
		mu.Lock()
		defer mu.Unlock()

		return append([]closeCall(nil), calls...)
	}
}

func TestGitHubClosesAnIssueAfterTheComment(t *testing.T) {
	t.Parallel()

	server, calls := closeServer(t, `{"number":4,"html_url":"https://github.com/o/r/issues/4","title":"Crash","state":"closed","user":{"login":"ann"}}`, false)
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), Token: "tok", UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	closed, err := adapter.CloseIssue(context.Background(), 4, "Fixed in 1a2b3c4.")
	if err != nil || closed.Number != 4 || closed.State != IssueClosed {
		t.Fatalf("CloseIssue = %+v, %v", closed, err)
	}

	got := calls()
	if len(got) != 2 {
		t.Fatalf("verzoeken = %+v, want een reactie en dan het sluiten", got)
	}
	if got[0].method != http.MethodPost || got[0].path != "/repos/o/r/issues/4/comments" || got[0].body["body"] != "Fixed in 1a2b3c4." || got[0].auth != "Bearer tok" {
		t.Errorf("reactie = %+v", got[0])
	}
	if got[1].method != http.MethodPatch || got[1].path != "/repos/o/r/issues/4" || got[1].body["state"] != "closed" {
		t.Errorf("sluiten = %+v", got[1])
	}
}

func TestForgejoClosesAnIssueWithoutAComment(t *testing.T) {
	t.Parallel()

	server, calls := closeServer(t, `{"number":4,"html_url":"https://codeberg.org/o/r/issues/4","title":"Crash","state":"closed"}`, false)
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), Token: "tok", UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	closed, err := adapter.CloseIssue(context.Background(), 4, "")
	if err != nil || closed.State != IssueClosed || closed.URL != "https://codeberg.org/o/r/issues/4" {
		t.Fatalf("CloseIssue = %+v, %v", closed, err)
	}

	got := calls()
	if len(got) != 1 || got[0].method != http.MethodPatch || got[0].path != "/repos/o/r/issues/4" || got[0].body["state"] != "closed" {
		t.Errorf("verzoeken = %+v, want alleen het sluiten (zonder reactie)", got)
	}
}

func TestForgejoPutsTheCommentOnTheIssue(t *testing.T) {
	t.Parallel()

	server, calls := closeServer(t, `{"number":4,"state":"closed"}`, false)
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Owner: "o", Repo: "r"}

	if _, err := adapter.CloseIssue(context.Background(), 4, "Duplicate of #2."); err != nil {
		t.Fatal(err)
	}

	got := calls()
	if len(got) != 2 || got[0].path != "/repos/o/r/issues/4/comments" || got[0].body["body"] != "Duplicate of #2." || got[1].method != http.MethodPatch {
		t.Errorf("verzoeken = %+v", got)
	}
}

func TestGitLabClosesAnIssueWithANote(t *testing.T) {
	t.Parallel()

	server, calls := closeServer(t, `{"iid":5,"web_url":"https://gitlab.com/g/p/-/issues/5","title":"Crash","state":"closed","author":{"username":"ann"}}`, false)
	adapter := &GitLabAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Project: "g/p"}

	closed, err := adapter.CloseIssue(context.Background(), 5, "Not planned.")
	if err != nil || closed.Number != 5 || closed.State != IssueClosed || closed.Author != "ann" {
		t.Fatalf("CloseIssue = %+v, %v", closed, err)
	}

	got := calls()
	if len(got) != 2 {
		t.Fatalf("verzoeken = %+v", got)
	}
	if got[0].method != http.MethodPost || !strings.HasSuffix(got[0].path, "/issues/5/notes") || got[0].body["body"] != "Not planned." {
		t.Errorf("note = %+v", got[0])
	}
	if got[1].method != http.MethodPut || !strings.HasSuffix(got[1].path, "/issues/5") || got[1].body["state_event"] != "close" {
		t.Errorf("sluiten = %+v", got[1])
	}
	if !strings.Contains(got[1].path, "g%2Fp") {
		t.Errorf("pad = %q, want het project als één deel (g%%2Fp)", got[1].path)
	}
}

func TestAnIssueStaysOpenWhenTheCommentFails(t *testing.T) {
	t.Parallel()

	server, calls := closeServer(t, `{"number":4,"state":"closed"}`, true)
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Owner: "o", Repo: "r"}

	_, err := adapter.CloseIssue(context.Background(), 4, "Done.")

	var rejected *RejectedError
	if !errors.As(err, &rejected) || rejected.Message != "comments are locked" {
		t.Fatalf("CloseIssue = %v, want de weigering van de forge", err)
	}
	if got := calls(); len(got) != 1 || got[0].method != http.MethodPost {
		t.Errorf("verzoeken = %+v: na een mislukte reactie hoort de app niet te sluiten", got)
	}
}

func TestClosingAnIssueNeedsAToken(t *testing.T) {
	t.Parallel()

	server, calls := closeServer(t, `{}`, false)
	adapters := map[string]IssueCloser{
		"github":  &GitHubAdapter{Client: &Client{HTTP: server.Client()}, API: server.URL, Owner: "o", Repo: "r"},
		"forgejo": &ForgejoAdapter{Client: &Client{HTTP: server.Client()}, API: server.URL, Owner: "o", Repo: "r"},
		"gitlab":  &GitLabAdapter{Client: &Client{HTTP: server.Client()}, API: server.URL, Project: "g/p"},
	}

	for name, adapter := range adapters {
		if _, err := adapter.CloseIssue(context.Background(), 4, "x"); !errors.Is(err, ErrNoAccess) {
			t.Errorf("%s zonder token = %v, want ErrNoAccess", name, err)
		}
	}
	if got := calls(); len(got) != 0 {
		t.Errorf("zonder token kreeg de forge %d verzoeken, want 0", len(got))
	}
}
