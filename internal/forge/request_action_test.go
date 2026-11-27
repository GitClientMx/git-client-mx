package forge

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// actionCall is één verzoek dat een nagebootste forge kreeg.
type actionCall struct {
	method, path, auth string
	body               map[string]any
}

// actionReply is wat de nagebootste forge op een verzoek antwoordt.
type actionReply struct {
	status int
	body   string
}

// actionServer is een forge die elk verzoek onthoudt en antwoordt volgens routes, met als sleutel "METHODE pad". Een route
// die er niet is, geeft 404, zodat een test ziet dat de app een ander adres koos dan bedoeld.
func actionServer(t *testing.T, routes map[string]actionReply) (*httptest.Server, func() []actionCall) {
	t.Helper()

	var mu sync.Mutex
	var calls []actionCall
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)

			return
		}
		call := actionCall{method: r.Method, path: r.URL.EscapedPath(), auth: r.Header.Get("Authorization")}
		_ = json.Unmarshal(data, &call.body)

		mu.Lock()
		calls = append(calls, call)
		mu.Unlock()

		reply, ok := routes[r.Method+" "+r.URL.EscapedPath()]
		if !ok {
			reply = actionReply{status: http.StatusNotFound, body: `{"message":"no route"}`}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(reply.status)
		_, _ = w.Write([]byte(reply.body))
	}))
	t.Cleanup(server.Close)

	return server, func() []actionCall {
		mu.Lock()
		defer mu.Unlock()

		return append([]actionCall(nil), calls...)
	}
}

// actionAdapters zet de drie adapters op één nagebootste forge, met of zonder token. De GitLab-projectnaam is "g/p".
func actionAdapters(server *httptest.Server, token string) map[string]Adapter {
	client := func() *Client { return &Client{HTTP: server.Client(), Token: token, UserAgent: "test"} }

	return map[string]Adapter{
		"github":  &GitHubAdapter{Client: client(), API: server.URL, Owner: "o", Repo: "r"},
		"forgejo": &ForgejoAdapter{Client: client(), API: server.URL, Owner: "o", Repo: "r"},
		"gitlab":  &GitLabAdapter{Client: client(), API: server.URL, Project: "g/p"},
	}
}
