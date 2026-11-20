package forge

import (
	"context"
	"net/http"
	"testing"
)

func TestFindReleasePerForge(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		adapter func(*Client, string) ReleaseFinder
		path    string
		reply   string
		want    ReleasePage
	}{
		"GitHub": {
			adapter: func(c *Client, api string) ReleaseFinder {
				return &GitHubAdapter{Client: c, API: api, Owner: "o", Repo: "r"}
			},
			path:  "/repos/o/r/releases/tags/v1.2.0",
			reply: `{"html_url":"https://github.com/o/r/releases/tag/v1.2.0","name":"v1.2.0","draft":false,"prerelease":true,"assets":[{"name":"a.zip"},{"name":"b.zip"}]}`,
			want:  ReleasePage{URL: "https://github.com/o/r/releases/tag/v1.2.0", Name: "v1.2.0", Assets: 2, Prerelease: true},
		},
		"GitLab": {
			adapter: func(c *Client, api string) ReleaseFinder { return &GitLabAdapter{Client: c, API: api, Project: "g/r"} },
			path:    "/projects/g%2Fr/releases/v1.2.0",
			reply:   `{"name":"v1.2.0","_links":{"self":"https://gitlab.com/g/r/-/releases/v1.2.0"},"assets":{"count":3,"links":[{"name":"a"}],"sources":[{},{}]}}`,
			want:    ReleasePage{URL: "https://gitlab.com/g/r/-/releases/v1.2.0", Name: "v1.2.0", Assets: 1},
		},
		"Forgejo": {
			adapter: func(c *Client, api string) ReleaseFinder {
				return &ForgejoAdapter{Client: c, API: api, Owner: "o", Repo: "r"}
			},
			path:  "/repos/o/r/releases/tags/v1.2.0",
			reply: `{"html_url":"https://codeberg.org/o/r/releases/tag/v1.2.0","name":"Versie 1.2.0","draft":true,"assets":[]}`,
			want:  ReleasePage{URL: "https://codeberg.org/o/r/releases/tag/v1.2.0", Name: "Versie 1.2.0", Draft: true},
		},
	} {
		server := newRouteServer(t, map[string]route{"GET " + tc.path: {http.StatusOK, tc.reply}})
		adapter := tc.adapter(&Client{HTTP: server.Client()}, server.URL)

		got, ok, err := adapter.FindRelease(context.Background(), "v1.2.0")
		if err != nil || !ok || got != tc.want {
			t.Errorf("%s: FindRelease = %+v, %v, %v; want %+v", name, got, ok, err, tc.want)
		}

		// Een tag zonder release is geen fout.
		if _, ok, err := adapter.FindRelease(context.Background(), "v9.9.9"); ok || err != nil {
			t.Errorf("%s: zonder release = %v, %v", name, ok, err)
		}
	}
}

func TestFindReleaseEscapesTheTag(t *testing.T) {
	t.Parallel()

	server := newRouteServer(t, map[string]route{"GET /repos/o/r/releases/tags/rc%2F1%20x": {http.StatusOK, `{"html_url":"u","assets":[]}`}})
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client()}, API: server.URL, Owner: "o", Repo: "r"}

	if _, ok, err := adapter.FindRelease(context.Background(), "rc/1 x"); !ok || err != nil {
		t.Errorf("tag met een schuine streep en spatie: %v, %v", ok, err)
	}
}
