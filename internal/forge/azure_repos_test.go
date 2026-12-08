package forge

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestAzureTokenKey(t *testing.T) {
	for raw, want := range map[string]string{
		"https://dev.azure.com/Org/p/_git/app":     "dev.azure.com/org",
		"git@ssh.dev.azure.com:v3/org/p/app":       "dev.azure.com/org",
		"https://team.visualstudio.com/p/_git/app": "",
		"https://github.com/org/app":               "",
	} {
		remote, _ := ParseRemote(raw)
		if got := AzureTokenKey(remote); got != want {
			t.Errorf("%q = %q, want %q", raw, got, want)
		}
	}

	target, ok := AzureOrganizationURL("dev.azure.com/org")
	remote, _ := ParseRemote(target)
	adapter, err := NewAdapter(Azure, remote, &Client{})
	if a, is := adapter.(*AzureAdapter); !ok || err != nil || !is || a.API != "https://dev.azure.com/org" {
		t.Errorf("%q: %v", target, err)
	}
	if _, ok := AzureOrganizationURL("dev.azure.com"); ok {
		t.Error("zonder organisatie")
	}
}

func TestAzureRepositories(t *testing.T) {
	const one = `{"name":"app","remoteUrl":"https://o@dev.azure.com/o/P/_git/app","project":{"name":"My P","visibility":"private"}}`
	adapter := azureServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/_apis/git/repositories":
			_, _ = io.WriteString(w, `{"value":[`+one+`]}`)
		case r.URL.Path == "/_apis/projects":
			_, _ = io.WriteString(w, `{"value":[{"name":"My P"}]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/My P/_apis/git/repositories":
			if body, _ := io.ReadAll(r.Body); strings.Contains(string(body), "bestaat") {
				w.WriteHeader(http.StatusConflict)
				_, _ = io.WriteString(w, `{"message":"TF400948: A Git repository with the name bestaat already exists."}`)
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, one)
		default:
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
	})
	ctx := context.Background()

	list, err := adapter.ListRepositories(ctx, 10)
	if err != nil || len(list) != 1 || list[0].FullName != "My P/app" || !list[0].Private || list[0].CloneURL != "https://dev.azure.com/o/P/_git/app" {
		t.Errorf("%+v, %v", list, err)
	}
	owners, err := adapter.RepositoryOwners(ctx)
	if err != nil || len(owners) != 1 || owners[0].Path != "My P" {
		t.Fatalf("%+v, %v", owners, err)
	}

	created, err := adapter.CreateRepository(ctx, RepositoryRequest{Owner: owners[0], Name: "app", Private: true})
	if err != nil || created.FullName != "My P/app" || strings.Contains(created.CloneURL, "@") {
		t.Errorf("%+v, %v", created, err)
	}
	var rejected *RejectedError
	_, err = adapter.CreateRepository(ctx, RepositoryRequest{Owner: owners[0], Name: "bestaat", Private: true})
	if !errors.As(err, &rejected) || !strings.Contains(rejected.Message, "already exists under") {
		t.Errorf("bestaande naam: %v", err)
	}
	if _, err = adapter.CreateRepository(ctx, RepositoryRequest{Owner: owners[0], Name: "open"}); !errors.As(err, &rejected) {
		t.Errorf("publiek: %v", err)
	}
}
