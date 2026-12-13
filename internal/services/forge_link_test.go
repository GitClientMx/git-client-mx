package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"git-client-mx/internal/git"
)

// linkForge is een Forgejo over https die één bestaande repository kent en verder niets aanneemt.
type linkForge struct {
	server *httptest.Server
	mu     sync.Mutex
	// changes zijn de verzoeken die iets zouden veranderen op de forge.
	changes []string
}

func newLinkForge(t *testing.T) *linkForge {
	t.Helper()

	f := &linkForge{}
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v1/version":
			_, _ = w.Write([]byte(`{"version":"11.0.1+gitea-1.22.0"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/user/repos":
			if r.URL.Query().Get("page") != "1" && r.URL.Query().Get("page") != "" {
				_, _ = w.Write([]byte(`[]`))

				return
			}
			_, _ = w.Write([]byte(`[{"full_name":"me/hue-lights-plugin","private":true,"clone_url":"` + f.server.URL + `/me/hue-lights-plugin.git","ssh_url":"git@forge.example:me/hue-lights-plugin.git"}]`))
		default:
			if r.Method != http.MethodGet {
				f.mu.Lock()
				f.changes = append(f.changes, r.Method+" "+r.URL.Path)
				f.mu.Unlock()
			}
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.server.Close)

	return f
}

func (f *linkForge) host() string { return strings.TrimPrefix(f.server.URL, "https://") }

func linkService(t *testing.T, f *linkForge) (*env, *ForgeService) {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "1")

	vault := &memoryVault{}
	if err := vault.Set(f.host(), "geheim"); err != nil {
		t.Fatal(err)
	}

	return e, NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}, HTTP: f.server.Client(), Vault: vault})
}

func TestLinkSetsOriginToTheExistingRepositoryAndFetchesIt(t *testing.T) {
	t.Parallel()

	f := newLinkForge(t)
	e, service := linkService(t, f)

	// De forge heeft de repository met een branch erin; de fetch landt in een lokale kale repository.
	bare := t.TempDir()
	if _, err := git.NewRunner().Read(context.Background(), bare, "init", "--bare", "-q", "."); err != nil {
		t.Fatal(err)
	}
	e.git("push", bare, "main")
	e.git("config", "url."+bare+".insteadOf", f.server.URL+"/me/hue-lights-plugin.git")

	result, err := service.LinkRepository(context.Background(), e.root, f.host(), "Me/Hue-Lights-Plugin")
	if err != nil || result.Name != "me/hue-lights-plugin" || !result.Fetched || result.FetchError != "" || result.RemoteURL != f.server.URL+"/me/hue-lights-plugin.git" {
		t.Fatalf("LinkRepository = %+v, %v", result, err)
	}

	if url := gitOut(t, e, "config", "remote.origin.url"); url != f.server.URL+"/me/hue-lights-plugin.git" {
		t.Errorf("origin = %q", url)
	}
	if got := gitOut(t, e, "rev-parse", "refs/remotes/origin/main"); got != e.rev("refs/heads/main") {
		t.Errorf("origin/main = %q, want the commit of main", got)
	}
	if calls := f.changes; len(calls) != 0 {
		t.Errorf("verzoeken die iets veranderen = %q, want geen", calls)
	}
	if result.CanPush {
		t.Error("CanPush = true terwijl de forge al een branch heeft")
	}
}

func TestLinkOffersAPushWhenTheForgeRepositoryIsEmpty(t *testing.T) {
	t.Parallel()

	f := newLinkForge(t)
	e, service := linkService(t, f)

	// De forge-repository bestaat maar is leeg: de fetch slaagt zonder iets op te halen.
	bare := t.TempDir()
	if _, err := git.NewRunner().Read(context.Background(), bare, "init", "--bare", "-q", "."); err != nil {
		t.Fatal(err)
	}
	e.git("config", "url."+bare+".insteadOf", f.server.URL+"/me/hue-lights-plugin.git")

	result, err := service.LinkRepository(context.Background(), e.root, f.host(), "me/hue-lights-plugin")
	if err != nil || !result.Fetched || !result.CanPush || result.Branch != "main" {
		t.Fatalf("LinkRepository = %+v, %v", result, err)
	}
	if calls := f.changes; len(calls) != 0 {
		t.Errorf("verzoeken die iets veranderen = %q, want geen", calls)
	}
}

func TestLinkKeepsOriginWhenTheFetchFails(t *testing.T) {
	t.Parallel()

	f := newLinkForge(t)
	e, service := linkService(t, f)
	// Het adres van de forge is geen git-repository: de fetch mislukt, origin blijft.

	result, err := service.LinkRepository(context.Background(), e.root, f.host(), "me/hue-lights-plugin")
	if err != nil || result.Fetched || result.FetchError == "" || !strings.Contains(gitOut(t, e, "remote"), "origin") {
		t.Fatalf("LinkRepository = %+v, %v", result, err)
	}
}

func TestLinkRefusesBeforeChangingAnything(t *testing.T) {
	t.Parallel()

	f := newLinkForge(t)
	e, service := linkService(t, f)
	ctx := context.Background()

	for name, run := range map[string]func() error{
		"empty name":   func() error { _, err := service.LinkRepository(ctx, e.root, f.host(), "  "); return err },
		"unknown name": func() error { _, err := service.LinkRepository(ctx, e.root, f.host(), "me/other"); return err },
		"not a host name": func() error {
			_, err := service.LinkRepository(ctx, e.root, "no host", "me/hue-lights-plugin")
			return err
		},
	} {
		if err := run(); errorCode(err) != CodeInvalidArgument {
			t.Errorf("%s: error = %v, want invalid argument", name, err)
		}
	}

	other := NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}, HTTP: f.server.Client(), Vault: &memoryVault{}})
	if _, err := other.LinkRepository(ctx, e.root, f.host(), "me/hue-lights-plugin"); errorCode(err) != CodeForgeNoToken {
		t.Errorf("zonder token: error = %v, want CodeForgeNoToken", err)
	}

	if remotes := gitOut(t, e, "remote"); remotes != "" {
		t.Errorf("remotes = %q, want geen", remotes)
	}

	// Met een remote erop koppelt de app niet nog een.
	e.git("remote", "add", "upstream", "https://example.org/x.git")
	if _, err := service.LinkRepository(ctx, e.root, f.host(), "me/hue-lights-plugin"); errorCode(err) != CodeInvalidArgument {
		t.Errorf("met remote: error = %v, want invalid argument", err)
	}
	if _, err := git.NewRunner().Read(ctx, e.dir, "remote", "get-url", "origin"); err == nil {
		t.Error("origin is gezet terwijl er al een remote was")
	}
}
