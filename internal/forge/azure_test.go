package forge

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAzureRemoteForms(t *testing.T) {
	tests := map[string][3]string{
		"https://org@dev.azure.com/org/My%20Project/_git/app":      {"https://dev.azure.com/org", "My Project", "app"},
		"git@ssh.dev.azure.com:v3/org/project/app":                 {"https://dev.azure.com/org", "project", "app"},
		"org@vs-ssh.visualstudio.com:v3/org/project/app":           {"https://dev.azure.com/org", "project", "app"},
		"https://dev.azure.com/org/_git/app":                       {"https://dev.azure.com/org", "app", "app"},
		"https://team.visualstudio.com/project/_git/app":           {"https://team.visualstudio.com", "project", "app"},
		"https://team.visualstudio.com/DefaultCollection/_git/app": {"https://team.visualstudio.com", "app", "app"},
	}
	for raw, want := range tests {
		remote, _ := ParseRemote(raw)
		adapter, err := NewAdapter(Azure, remote, &Client{})
		a, ok := adapter.(*AzureAdapter)
		if err != nil || !ok {
			t.Errorf("%q: %v", raw, err)
			continue
		}
		if got := [3]string{a.API, a.Project, a.Repo}; got != want {
			t.Errorf("%q = %q, want %q", raw, got, want)
		}
	}

	remote, _ := ParseRemote("https://dev.azure.com/org/project/app")
	if _, err := NewAdapter(Azure, remote, &Client{}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("zonder _git: %v", err)
	}
}

func TestAzureSSHNamesTheSameRepositoryAsHTTPS(t *testing.T) {
	https, _ := ParseRemote("https://dev.azure.com/org/project/_git/app")
	for _, raw := range []string{"git@ssh.dev.azure.com:v3/org/project/app", "ssh://git@ssh.dev.azure.com/v3/org/project/app"} {
		if ssh, _ := ParseRemote(raw); ssh.Path != https.Path || ssh.Host != https.Host {
			t.Errorf("%q = %s/%s", raw, ssh.Host, ssh.Path)
		}
	}
}

func TestAzureCIStatusCombinesBuildsAndStatuses(t *testing.T) {
	builds := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if want := "Basic " + base64.StdEncoding.EncodeToString([]byte(":geheim")); r.Header.Get("Authorization") != want {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		body := `{"value":[]}`
		switch r.URL.Path {
		case "/p/_apis/git/repositories/app":
			body = `{"id":"abc"}`
		case "/p/_apis/build/builds":
			builds++
			body = `{"value":[
				{"status":"completed","result":"succeeded","sourceVersion":"aaa","definition":{"id":1}},
				{"status":"completed","result":"failed","sourceVersion":"aaa","definition":{"id":1}},
				{"status":"inProgress","sourceVersion":"merge","definition":{"id":2},"triggerInfo":{"pr.sourceSha":"bbb"}}]}`
		case "/p/_apis/git/repositories/abc/commits/ccc/statuses":
			body = `{"value":[{"state":"error"}]}`
		}
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()

	adapter := &AzureAdapter{
		Client:  &Client{HTTP: server.Client(), Token: "geheim", PasswordOnly: true},
		API:     server.URL,
		Project: "p",
		Repo:    "app",
	}
	for sha, want := range map[string]CIState{"aaa": CIPassed, "bbb": CIRunning, "ccc": CIFailed, "ddd": CINone} {
		if got, err := adapter.CIStatus(context.Background(), sha); err != nil || got != want {
			t.Errorf("CIStatus(%s) = %q, %v; want %q", sha, got, err, want)
		}
	}
	if builds != 1 {
		t.Errorf("de builds zijn %d keer gevraagd", builds)
	}
}

func TestAzureSignInPageIsNoAccess(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNonAuthoritativeInfo)
	}))
	defer server.Close()

	adapter := &AzureAdapter{Client: &Client{HTTP: server.Client()}, API: server.URL, Project: "p", Repo: "app"}
	if _, err := adapter.CIStatus(context.Background(), "aaa"); !errors.Is(err, ErrNoAccess) {
		t.Errorf("fout = %v", err)
	}
}
