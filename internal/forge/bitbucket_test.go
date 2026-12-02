package forge

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBitbucketCIStatus(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		code int
		body string
		want CIState
		err  error
	}{
		"geslaagd":          {200, `{"values":[{"state":"SUCCESSFUL"}]}`, CIPassed, nil},
		"gefaald gaat voor": {200, `{"values":[{"state":"INPROGRESS"},{"state":"FAILED"}]}`, CIFailed, nil},
		"bezig":             {200, `{"values":[{"state":"SUCCESSFUL"},{"state":"INPROGRESS"}]}`, CIRunning, nil},
		"gestopt":           {200, `{"values":[{"state":"STOPPED"}]}`, CINone, nil},
		"zonder statussen":  {200, `{"values":[]}`, CINone, nil},
		"onbekende commit":  {404, `{}`, CINone, nil},
		"geen toegang":      {403, `{}`, CINone, ErrNoAccess},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var asked string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked = r.URL.RequestURI()
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			adapter := &BitbucketAdapter{Client: &Client{HTTP: server.Client()}, API: server.URL, Owner: "team", Repo: "app"}
			got, err := adapter.CIStatus(context.Background(), "abc123")
			if got != tc.want || !errors.Is(err, tc.err) {
				t.Errorf("CIStatus = %q, %v; want %q, %v", got, err, tc.want, tc.err)
			}
			if asked != "/repositories/team/app/commit/abc123/statuses?pagelen=100" {
				t.Errorf("gevraagd: %q", asked)
			}
		})
	}
}

func TestClientAuthorization(t *testing.T) {
	t.Parallel()

	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("ik@example.com:geheim"))
	for name, tc := range map[string]struct {
		client *Client
		want   string
	}{
		"API-token":           {&Client{Token: "ik@example.com:geheim", AllowBasic: true}, basic},
		"access token":        {&Client{Token: "geheim", AllowBasic: true}, "Bearer geheim"},
		"andere forge blijft": {&Client{Token: "a:b"}, "Bearer a:b"},
	} {
		if got := tc.client.authorization(); got != tc.want {
			t.Errorf("%s: authorization = %q; want %q", name, got, tc.want)
		}
	}
}
