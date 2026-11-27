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

// publishForge is een forge over https die repositories aanneemt en de verzoeken bewaart.
type publishForge struct {
	server *httptest.Server
	mu     sync.Mutex
	// calls zijn de verzoeken als "METHODE pad", met per POST de body.
	calls  []string
	bodies []map[string]any
	// status en reply zijn het antwoord op het aanmaken.
	status int
	reply  string
	// owners zijn de antwoorden op de vragen om de gebruiker en zijn organisaties of groepen, op pad.
	owners map[string]string
}

func newPublishForge(t *testing.T, status int, reply string, owners map[string]string) *publishForge {
	t.Helper()

	f := &publishForge{status: status, reply: reply, owners: owners}
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()

		f.calls = append(f.calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			answer, ok := f.owners[r.URL.Path]
			if !ok {
				http.NotFound(w, r)

				return
			}
			_, _ = w.Write([]byte(answer))

			return
		}

		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("body lezen: %v", err)
		}
		var body map[string]any
		if err := json.Unmarshal(data, &body); err != nil {
			t.Errorf("de body is geen JSON: %v", err)
		}
		f.bodies = append(f.bodies, body)
		w.WriteHeader(f.status)
		_, _ = w.Write([]byte(f.reply))
	}))
	t.Cleanup(f.server.Close)

	return f
}

func (f *publishForge) client() *Client {
	return &Client{HTTP: f.server.Client(), Token: "tok", UserAgent: "test"}
}

// creators geeft per forge een adapter die tegen f praat, met de API-voorvoegsels die de forge heeft.
func (f *publishForge) creators() map[string]RepositoryCreator {
	return map[string]RepositoryCreator{
		"github":  &GitHubAdapter{Client: f.client(), API: f.server.URL},
		"gitlab":  &GitLabAdapter{Client: f.client(), API: f.server.URL},
		"forgejo": &ForgejoAdapter{Client: f.client(), API: f.server.URL},
	}
}

func (f *publishForge) lastBody(t *testing.T) map[string]any {
	t.Helper()

	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.bodies) == 0 {
		t.Fatal("de forge kreeg geen POST")
	}

	return f.bodies[len(f.bodies)-1]
}

func (f *publishForge) lastCall() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls[len(f.calls)-1]
}

const githubStyleCreated = `{"full_name":"me/app","private":true,"clone_url":"https://host.example/me/app.git","ssh_url":"git@host.example:me/app.git","html_url":"https://host.example/me/app"}`

const gitlabCreated = `{"path_with_namespace":"me/app","visibility":"private","http_url_to_repo":"https://host.example/me/app.git","ssh_url_to_repo":"git@host.example:me/app.git","web_url":"https://host.example/me/app"}`

func TestGitHubAndForgejoCreateARepositoryUnderTheUser(t *testing.T) {
	t.Parallel()

	for name, path := range map[string]string{"github": "/user/repos", "forgejo": "/user/repos"} {
		f := newPublishForge(t, http.StatusCreated, githubStyleCreated, nil)
		created, err := f.creators()[name].CreateRepository(context.Background(), RepositoryRequest{
			Owner: RepositoryOwner{Path: "me"}, Name: "app", Description: "My app", Private: true,
		})
		if err != nil || created.FullName != "me/app" || !created.Private || created.CloneURL != "https://host.example/me/app.git" ||
			created.SSHURL != "git@host.example:me/app.git" || created.WebURL != "https://host.example/me/app" || created.Description != "My app" {
			t.Fatalf("%s: CreateRepository = %+v, %v", name, created, err)
		}
		if got := f.lastCall(); got != "POST "+path {
			t.Errorf("%s: verzoek = %q, want POST %s", name, got, path)
		}
		body := f.lastBody(t)
		if body["name"] != "app" || body["description"] != "My app" || body["private"] != true {
			t.Errorf("%s: body = %v", name, body)
		}
	}
}

func TestGitHubAndForgejoCreateARepositoryUnderAnOrganization(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"github", "forgejo"} {
		f := newPublishForge(t, http.StatusCreated, strings.Replace(githubStyleCreated, "me/app", "team/app", 1), nil)
		created, err := f.creators()[name].CreateRepository(context.Background(), RepositoryRequest{
			Owner: RepositoryOwner{Path: "team", Group: true}, Name: "app", Private: false,
		})
		if err != nil || created.FullName != "team/app" {
			t.Fatalf("%s: CreateRepository = %+v, %v", name, created, err)
		}
		if got := f.lastCall(); got != "POST /orgs/team/repos" {
			t.Errorf("%s: verzoek = %q", name, got)
		}
		if body := f.lastBody(t); body["private"] != false {
			t.Errorf("%s: een publieke repository hoort private=false te sturen, body = %v", name, body)
		}
	}
}

func TestGitLabCreatesAProjectPrivateOrPublicUnderAGroup(t *testing.T) {
	t.Parallel()

	f := newPublishForge(t, http.StatusCreated, gitlabCreated, nil)
	adapter := f.creators()["gitlab"]

	created, err := adapter.CreateRepository(context.Background(), RepositoryRequest{Owner: RepositoryOwner{Path: "me"}, Name: "app", Description: "My app", Private: true})
	if err != nil || created.FullName != "me/app" || !created.Private || created.CloneURL != "https://host.example/me/app.git" {
		t.Fatalf("CreateRepository = %+v, %v", created, err)
	}
	body := f.lastBody(t)
	if f.lastCall() != "POST /projects" || body["visibility"] != "private" || body["path"] != "app" || body["description"] != "My app" {
		t.Errorf("verzoek = %q %v", f.lastCall(), body)
	}
	if _, has := body["namespace_id"]; has {
		t.Errorf("onder de gebruiker zelf hoort geen namespace_id mee: %v", body)
	}

	if _, err := adapter.CreateRepository(context.Background(), RepositoryRequest{Owner: RepositoryOwner{Path: "team/sub", Group: true, ID: 42}, Name: "app"}); err != nil {
		t.Fatal(err)
	}
	body = f.lastBody(t)
	if body["visibility"] != "public" || body["namespace_id"] != float64(42) {
		t.Errorf("publiek in groep 42: body = %v", body)
	}
}

func TestCreatingARepositoryWithANameThatExistsSaysSo(t *testing.T) {
	t.Parallel()

	for name, reply := range map[string]struct {
		status int
		body   string
	}{
		"github":  {http.StatusUnprocessableEntity, `{"message":"Repository creation failed.","errors":[{"message":"name already exists on this account"}]}`},
		"forgejo": {http.StatusConflict, `{"message":"The repository with the same name already exists."}`},
		"gitlab":  {http.StatusBadRequest, `{"message":{"name":["has already been taken"],"path":["has already been taken"]}}`},
	} {
		f := newPublishForge(t, reply.status, reply.body, nil)
		_, err := f.creators()[name].CreateRepository(context.Background(), RepositoryRequest{Owner: RepositoryOwner{Path: "me"}, Name: "app"})

		var rejected *RejectedError
		if !errors.As(err, &rejected) || !strings.Contains(rejected.Message, "already exists") {
			t.Errorf("%s: err = %v, want a rejection that says the name exists", name, err)
		}
	}
}

func TestCreatingARepositoryWithAnInvalidNameShowsTheReasonOfTheForge(t *testing.T) {
	t.Parallel()

	f := newPublishForge(t, http.StatusUnprocessableEntity, `{"message":"name is invalid"}`, nil)
	_, err := f.creators()["forgejo"].CreateRepository(context.Background(), RepositoryRequest{Owner: RepositoryOwner{Path: "me"}, Name: "a b"})

	var rejected *RejectedError
	if !errors.As(err, &rejected) || rejected.Message != "name is invalid" {
		t.Errorf("err = %v, want the message of the forge unchanged", err)
	}
}

func TestCreatingARepositoryWithoutTheRightNamesTheMissingRight(t *testing.T) {
	t.Parallel()

	want := map[string]string{"github": "'repo' scope", "gitlab": "'api' scope", "forgejo": "'write:repository'"}
	for name, text := range want {
		// Een 403 met de melding van de forge.
		f := newPublishForge(t, http.StatusForbidden, `{"message":"Resource not accessible"}`, nil)
		_, err := f.creators()[name].CreateRepository(context.Background(), RepositoryRequest{Owner: RepositoryOwner{Path: "team", Group: true, ID: 1}, Name: "app"})

		var rejected *RejectedError
		if !errors.As(err, &rejected) || rejected.Status != http.StatusForbidden || !strings.Contains(rejected.Message, "Resource not accessible") || !strings.Contains(rejected.Message, text) {
			t.Errorf("%s 403: err = %v, want the message of the forge and the missing right (%s)", name, err, text)
		}

		// Een 401: het token is geweigerd.
		f = newPublishForge(t, http.StatusUnauthorized, `{"message":"Bad credentials"}`, nil)
		_, err = f.creators()[name].CreateRepository(context.Background(), RepositoryRequest{Owner: RepositoryOwner{Path: "me"}, Name: "app"})
		if !errors.As(err, &rejected) || rejected.Status != http.StatusUnauthorized || !strings.Contains(rejected.Message, text) {
			t.Errorf("%s 401: err = %v, want the missing right (%s)", name, err, text)
		}
	}

	// Een organisatie die niet bestaat of waar je niet in zit, is bij GitHub een 404.
	f := newPublishForge(t, http.StatusNotFound, `{"message":"Not Found"}`, nil)
	_, err := f.creators()["github"].CreateRepository(context.Background(), RepositoryRequest{Owner: RepositoryOwner{Path: "other", Group: true}, Name: "app"})
	var rejected *RejectedError
	if !errors.As(err, &rejected) || !strings.Contains(rejected.Message, "organization") {
		t.Errorf("404 in een organisatie: err = %v", err)
	}
}

func TestCreatingARepositoryNeedsAToken(t *testing.T) {
	t.Parallel()

	f := newPublishForge(t, http.StatusCreated, githubStyleCreated, nil)
	adapter := &GitHubAdapter{Client: &Client{HTTP: f.server.Client(), UserAgent: "test"}, API: f.server.URL}

	// Zonder token gaat er niets naar buiten: het is een weigering met het recht erbij.
	if _, err := adapter.CreateRepository(context.Background(), RepositoryRequest{Owner: RepositoryOwner{Path: "me"}, Name: "app"}); err == nil {
		t.Error("zonder token gelukt")
	}
	if len(f.calls) != 0 {
		t.Errorf("de forge kreeg %v, want niets", f.calls)
	}
}

func TestOwnersAreTheUserAndTheirOrganizationsOrGroups(t *testing.T) {
	t.Parallel()

	f := newPublishForge(t, http.StatusCreated, "", map[string]string{
		"/user":      `{"login":"me","username":"me"}`,
		"/user/orgs": `[{"login":"team"},{"login":"club"}]`,
		"/groups":    `[{"id":7,"full_path":"team"},{"id":9,"full_path":"team/sub"}]`,
	})

	for _, name := range []string{"github", "forgejo"} {
		owners, err := f.creators()[name].RepositoryOwners(context.Background())
		if err != nil || len(owners) != 3 || owners[0] != (RepositoryOwner{Path: "me"}) || owners[1] != (RepositoryOwner{Path: "team", Group: true}) || owners[2].Path != "club" {
			t.Errorf("%s: RepositoryOwners = %+v, %v", name, owners, err)
		}
	}

	owners, err := f.creators()["gitlab"].RepositoryOwners(context.Background())
	if err != nil || len(owners) != 3 || owners[0] != (RepositoryOwner{Path: "me"}) || owners[2] != (RepositoryOwner{Path: "team/sub", Group: true, ID: 9}) {
		t.Errorf("gitlab: RepositoryOwners = %+v, %v", owners, err)
	}
}
