package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// listServer geeft per verzoek het antwoord dat reply voor de pagina kiest, en onthoudt de verzoeken.
func listServer(t *testing.T, reply func(page string) string) (*httptest.Server, *[]string) {
	t.Helper()

	var seen []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Path+"?"+r.URL.RawQuery+" "+r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(reply(r.URL.Query().Get("page"))))
	}))
	t.Cleanup(server.Close)

	return server, &seen
}

func TestListRepositoriesPerForge(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		adapter func(*Client, string) RepositoryLister
		reply   string
		path    string
		want    Repository
	}{
		"GitHub": {
			adapter: func(c *Client, api string) RepositoryLister {
				return &GitHubAdapter{Client: c, API: api, Owner: "o", Repo: "r"}
			},
			reply: `[{"full_name":"o/app","description":"De app","private":true,"fork":false,"archived":false,"clone_url":"https://github.com/o/app.git","ssh_url":"git@github.com:o/app.git","pushed_at":"2026-11-01T10:00:00Z"}]`,
			path:  "/user/repos",
			want:  Repository{FullName: "o/app", Description: "De app", Private: true, CloneURL: "https://github.com/o/app.git", SSHURL: "git@github.com:o/app.git"},
		},
		"GitLab": {
			adapter: func(c *Client, api string) RepositoryLister {
				return &GitLabAdapter{Client: c, API: api, Project: "g/r"}
			},
			reply: `[{"path_with_namespace":"g/sub/app","description":null,"visibility":"internal","archived":false,"forked_from_project":{"id":1},"http_url_to_repo":"https://gitlab.com/g/sub/app.git","ssh_url_to_repo":"git@gitlab.com:g/sub/app.git","last_activity_at":"2026-11-01T10:00:00Z"}]`,
			path:  "/projects",
			want:  Repository{FullName: "g/sub/app", Private: true, Fork: true, CloneURL: "https://gitlab.com/g/sub/app.git", SSHURL: "git@gitlab.com:g/sub/app.git"},
		},
		"Forgejo": {
			adapter: func(c *Client, api string) RepositoryLister {
				return &ForgejoAdapter{Client: c, API: api, Owner: "o", Repo: "r"}
			},
			reply: `[{"full_name":"o/app","description":"","private":false,"fork":true,"archived":true,"clone_url":"https://codeberg.org/o/app.git","ssh_url":"git@codeberg.org:o/app.git","updated_at":"2026-11-01T10:00:00Z"}]`,
			path:  "/user/repos",
			want:  Repository{FullName: "o/app", Fork: true, Archived: true, CloneURL: "https://codeberg.org/o/app.git", SSHURL: "git@codeberg.org:o/app.git"},
		},
	} {
		server, seen := listServer(t, func(string) string { return tc.reply })

		got, err := tc.adapter(&Client{HTTP: server.Client(), Token: "tok", UserAgent: "test"}, server.URL).ListRepositories(context.Background(), 100)
		if err != nil || len(got) != 1 {
			t.Fatalf("%s: %v, %v", name, got, err)
		}
		updated := got[0].Updated
		got[0].Updated = tc.want.Updated
		if got[0] != tc.want || updated.Year() != 2026 {
			t.Errorf("%s: repository = %+v, updated %v; want %+v", name, got[0], updated, tc.want)
		}
		if len(*seen) != 1 || !strings.HasPrefix((*seen)[0], tc.path+"?") || !strings.HasSuffix((*seen)[0], " Bearer tok") {
			t.Errorf("%s: verzoeken = %v", name, *seen)
		}
	}
}

func TestListRepositoriesPagesAndLimits(t *testing.T) {
	t.Parallel()

	item := func(i int) string {
		return fmt.Sprintf(`{"full_name":"o/r%d","clone_url":"https://x/o/r%d.git"}`, i, i)
	}
	page := func(first, n int) string {
		items := make([]string, 0, n)
		for i := first; i < first+n; i++ {
			items = append(items, item(i))
		}

		return "[" + strings.Join(items, ",") + "]"
	}

	// Twee volle pagina's en dan een halve: alles komt mee, tot het maximum.
	server, seen := listServer(t, func(p string) string {
		switch p {
		case "1":
			return page(0, pageSize)
		case "2":
			return page(pageSize, pageSize)
		default:
			return page(2*pageSize, 5)
		}
	})
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Owner: "o", Repo: "r"}

	all, err := adapter.ListRepositories(context.Background(), 1000)
	if err != nil || len(all) != 2*pageSize+5 || len(*seen) != 3 {
		t.Fatalf("alles: %d repositories, %d verzoeken, %v", len(all), len(*seen), err)
	}
	if limited, err := adapter.ListRepositories(context.Background(), 60); err != nil || len(limited) != 60 {
		t.Errorf("met maximum: %d, %v", len(limited), err)
	}
}

func TestListRepositoriesNeedsAToken(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	t.Cleanup(server.Close)

	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client()}, API: server.URL, Owner: "o", Repo: "r"}
	if _, err := adapter.ListRepositories(context.Background(), 10); !errors.Is(err, ErrNoAccess) {
		t.Errorf("zonder token = %v; want ErrNoAccess", err)
	}
}
