package forge

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Forgejo geeft hoogstens 50 reviews per pagina, en alle losse reacties in één antwoord, ook al vraag je een pagina.
func TestForgejoReadsEveryPageOfReviewsAndTheCommentsOnce(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/me/app/pulls/5/reviews":
			first, count := 1, 50
			if r.URL.Query().Get("page") == "2" {
				first, count = 51, 1
			}
			reviews := make([]string, count)
			for i := range reviews {
				comments := 0
				if first+i == 51 {
					comments = 1
				}
				reviews[i] = fmt.Sprintf(`{"id":%d,"comments_count":%d}`, first+i, comments)
			}
			fmt.Fprintf(w, "[%s]", strings.Join(reviews, ","))
		case "/repos/me/app/pulls/5/reviews/51/comments":
			fmt.Fprint(w, `[{"id":510,"path":"a.go","position":3,"body":"on page two","user":{"login":"ann"}}]`)
		case "/repos/me/app/issues/5/comments":
			comments := make([]string, 120)
			for i := range comments {
				comments[i] = fmt.Sprintf(`{"id":%d,"body":"hi","user":{"login":"bob"}}`, i+1)
			}
			fmt.Fprintf(w, "[%s]", strings.Join(comments, ","))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "me", Repo: "app"}

	threads, err := adapter.ReadThreads(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}

	onLine, loose := 0, 0
	for _, thread := range threads {
		if thread.Path != "" {
			onLine++
		} else {
			loose++
		}
	}
	if onLine != 1 || loose != 120 {
		t.Errorf("threads on a line = %d, loose = %d, want 1 and 120", onLine, loose)
	}
}
