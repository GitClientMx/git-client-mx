package mcp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/services"
)

// fakeRepositories is de forge met de repositories van de gebruiker: wat hij geeft, en voor welke repository en host hij gevraagd werd.
type fakeRepositories struct {
	list  []services.ForgeRepository
	root  string
	host  string
	asked bool
	err   error
}

func (f *fakeRepositories) RepositoriesFor(_ context.Context, root, host string) ([]services.ForgeRepository, string, error) {
	f.asked, f.root, f.host = true, root, host
	if host == "" {
		host = "forge.example"
	}

	return f.list, host, f.err
}

func withRepositories(r *repo, forge *fakeRepositories) {
	svc := r.tools.services
	svc.Repositories = forge
	r.tools = NewTools(r.app, svc)
}

func listRepositories(t *testing.T, r *repo, args string) repositoriesResult {
	t.Helper()

	var result repositoriesResult
	if err := json.Unmarshal([]byte(r.ok("list_repositories", args)), &result); err != nil {
		t.Fatal(err)
	}

	return result
}

func TestListRepositoriesTool(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	if r.tools.Has("list_repositories") {
		t.Fatal("de tool hoort er zonder forge niet te zijn")
	}

	updated := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	forge := &fakeRepositories{list: []services.ForgeRepository{
		{Name: "ann/app", Description: "Mirror of https://ann:ghp_abcdefghijklmnopqrstuvwx@forge.example/team/app.git", Private: true, CloneURL: "https://forge.example/ann/app.git",
			SSHURL: "git@forge.example:ann/app.git", Updated: updated},
		{Name: "team/Site", Fork: true, CloneURL: "https://forge.example/team/site.git"},
		{Name: "ann/old", Archived: true, CloneURL: "https://forge.example/ann/old.git"},
	}}
	withRepositories(r, forge)

	result := listRepositories(t, r, `{}`)
	if forge.root == "" || forge.host != "" {
		t.Errorf("gevraagd voor root %q en host %q: de open repository en geen host", forge.root, forge.host)
	}
	if result.Host != "forge.example" || result.Total != 3 || len(result.Repositories) != 3 {
		t.Fatalf("uitkomst = %+v", result)
	}
	first := result.Repositories[0]
	if first.Name != "ann/app" || !first.Private || first.SSHURL != "git@forge.example:ann/app.git" || !first.Updated.Equal(updated) {
		t.Errorf("eerste = %+v", first)
	}
	if strings.Contains(first.Description, "ghp_abc") || !strings.Contains(first.Description, "<redacted>") {
		t.Errorf("een geheim in de beschrijving is niet weggehaald: %q", first.Description)
	}

	// query kijkt naar de naam, zonder op hoofdletters te letten; limit kapt af na het filter, total telt alles.
	if result := listRepositories(t, r, `{"query":"SITE"}`); len(result.Repositories) != 1 || result.Repositories[0].Name != "team/Site" || result.Total != 3 {
		t.Errorf("met query: %+v", result)
	}
	if result := listRepositories(t, r, `{"limit":2}`); len(result.Repositories) != 2 {
		t.Errorf("met limit 2: %+v", result)
	}

	// Een host gaat door naar de service.
	if result := listRepositories(t, r, `{"host":" codeberg.org "}`); forge.host != "codeberg.org" || result.Host != "codeberg.org" {
		t.Errorf("host %q, uitkomst %+v", forge.host, result)
	}

	if text, failed := r.call("list_repositories", `{"limit":301}`); !failed || !strings.Contains(text, "limit") {
		t.Errorf("limit 301: %v, %q", failed, text)
	}
}

func TestListRepositoriesWithoutAnOpenRepository(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	forge := &fakeRepositories{}
	withRepositories(r, forge)
	r.app.state.Root = ""

	if text, failed := r.call("list_repositories", `{}`); !failed || !strings.Contains(text, "host") || forge.asked {
		t.Errorf("zonder repository en zonder host: %v, %q (service gevraagd: %v)", failed, text, forge.asked)
	}

	if result := listRepositories(t, r, `{"host":"codeberg.org"}`); forge.host != "codeberg.org" || forge.root != "" || result.Repositories == nil {
		t.Errorf("met host: %+v (root %q, host %q)", result, forge.root, forge.host)
	}
}

func TestListRepositoriesExplainsAMissingToken(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	withRepositories(r, &fakeRepositories{err: &services.Error{Code: services.CodeForgeNoToken}})

	if text, failed := r.call("list_repositories", `{}`); !failed || !strings.Contains(text, "only the user can sign in") {
		t.Errorf("zonder token: %v, %q", failed, text)
	}
}

// Zet de gebruiker list_repositories uit, dan ziet een client hem niet in tools/list en weigert de aanroep zonder de forge te vragen.
func TestListRepositoriesCanBeTurnedOff(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	forge := &fakeRepositories{}
	withRepositories(r, forge)
	offered := func() bool {
		return slices.ContainsFunc(r.tools.Offered(), func(item Tool) bool { return item.Name == "list_repositories" })
	}
	if !offered() {
		t.Fatal("standaard hoort list_repositories in tools/list te staan")
	}

	r.app.repositoriesOff = true
	if offered() {
		t.Error("uitgezet staat list_repositories toch in tools/list")
	}
	if text, failed := r.call("list_repositories", `{}`); !failed || !strings.Contains(text, "Settings > MCP") || forge.asked {
		t.Errorf("uitgezet: %v, %q (forge gevraagd: %v)", failed, text, forge.asked)
	}
}
