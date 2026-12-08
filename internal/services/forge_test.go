package services

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"git-client-mx/internal/forge"
	"git-client-mx/internal/git"
)

// fakeForge is een Forgejo in een httptest-server: hij antwoordt op de vraag welke forge hij is,
// en geeft per commit de combined status die de test zet.
type fakeForge struct {
	server  *httptest.Server
	mu      sync.Mutex
	states  map[string]string
	auth    []string
	asked   atomic.Int32
	limited bool
}

func newFakeForge(t *testing.T, tls bool) *fakeForge {
	t.Helper()

	f := &fakeForge{states: map[string]string{}}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/version" {
			_, _ = w.Write([]byte(`{"version":"11.0.1+gitea-1.22.0"}`))
			return
		}

		hash, ok := strings.CutPrefix(r.URL.Path, "/api/v1/repos/team/app/commits/")
		hash, ok2 := strings.CutSuffix(hash, "/status")
		if !ok || !ok2 {
			http.NotFound(w, r)
			return
		}
		f.asked.Add(1)

		f.mu.Lock()
		defer f.mu.Unlock()
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		if f.limited {
			w.Header().Set("Retry-After", "600")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		state, ok := f.states[hash]
		if !ok {
			_, _ = w.Write([]byte(`{"state":"","total_count":0,"statuses":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"state":"` + state + `","total_count":1,"statuses":[{}]}`))
	})
	if tls {
		f.server = httptest.NewTLSServer(handler)
	} else {
		f.server = httptest.NewServer(handler)
	}
	t.Cleanup(f.server.Close)

	return f
}

func (f *fakeForge) set(hash, state string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.states[hash] = state
}

// forgeMemory onthoudt de forge per host in het geheugen, in plaats van in de instellingen.
type forgeMemory struct {
	mu    sync.Mutex
	kinds map[string]string
}

func (m *forgeMemory) ForgeKind(host string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.kinds[host], nil
}

func (m *forgeMemory) SetForgeKind(host, kind string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.kinds == nil {
		m.kinds = map[string]string{}
	}
	m.kinds[host] = kind

	return nil
}

// forgeRepo maakt een repository met drie commits en origin naar de forge; origin/main staat op
// de tweede, dus de derde is nog niet gepusht.
func forgeRepo(t *testing.T, remote string) (e *env, hashes []string) {
	t.Helper()

	e = openRepo(t)
	for _, content := range []string{"1", "2", "3"} {
		e.commit("a.txt", content)
		out, err := git.NewRunner().Read(context.Background(), e.dir, "rev-parse", "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, strings.TrimSpace(string(out)))
	}
	e.git("remote", "add", "origin", remote)
	e.git("update-ref", "refs/remotes/origin/main", hashes[1])

	return e, hashes
}

func TestCIStatusesAsksTheForgeForPublishedCommits(t *testing.T) {
	t.Parallel()

	f := newFakeForge(t, false)
	e, hashes := forgeRepo(t, f.server.URL+"/team/app.git")
	f.set(hashes[0], "success")
	f.set(hashes[1], "failure")
	f.set(hashes[2], "pending")
	memory := &forgeMemory{}
	service := NewForgeService(e.workspace, ForgeOptions{
		Memory: memory,
		Token: func(context.Context, string) (string, error) {
			t.Error("een token voor een remote over http")
			return "", nil
		},
		UserAgent: "git-client-mx-test",
	})
	ctx := context.Background()

	got, err := service.CIStatuses(ctx, e.root, hashes)
	want := map[string]forge.CIState{hashes[0]: forge.CIPassed, hashes[1]: forge.CIFailed}
	if err != nil || !maps.Equal(got, want) {
		t.Fatalf("CIStatuses = %v, %v; want %v", got, err, want)
	}
	// De derde staat nog niet op de forge: daar vraagt de app niet naar.
	if f.asked.Load() != 2 {
		t.Errorf("de forge kreeg %d vragen, want 2", f.asked.Load())
	}
	if host := strings.TrimPrefix(f.server.URL, "http://"); memory.kinds[host] != "forgejo" {
		t.Errorf("onthouden: %v", memory.kinds)
	}

	// Uit de cache: geen nieuwe vragen.
	if got, err := service.CIStatuses(ctx, e.root, hashes[:2]); err != nil || !maps.Equal(got, want) || f.asked.Load() != 2 {
		t.Errorf("tweede keer = %v, %v, %d vragen", got, err, f.asked.Load())
	}
}

func TestCIStatusesIsSilentAboutRateLimits(t *testing.T) {
	t.Parallel()

	f := newFakeForge(t, false)
	e, hashes := forgeRepo(t, f.server.URL+"/team/app.git")
	f.limited = true
	service := NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}})
	ctx := context.Background()

	got, err := service.CIStatuses(ctx, e.root, hashes[:1])
	if err != nil || len(got) != 0 {
		t.Fatalf("CIStatuses met rate limit = %v, %v", got, err)
	}

	// Tot de rate limit voorbij is, vraagt de app niets meer.
	f.set(hashes[1], "success")
	if got, err := service.CIStatuses(ctx, e.root, hashes[:2]); err != nil || len(got) != 0 || f.asked.Load() != 1 {
		t.Errorf("daarna = %v, %v, %d vragen", got, err, f.asked.Load())
	}
}

func TestCIStatusesUsesTheStoredTokenOnlyOverHTTPS(t *testing.T) {
	t.Parallel()

	f := newFakeForge(t, true)
	remote := f.server.URL + "/team/app.git"
	e, hashes := forgeRepo(t, remote)
	f.set(hashes[0], "success")

	var asked []string
	service := NewForgeService(e.workspace, ForgeOptions{
		Memory: &forgeMemory{},
		HTTP:   f.server.Client(),
		Token: func(_ context.Context, url string) (string, error) {
			asked = append(asked, url)
			return "geheim", nil
		},
	})

	got, err := service.CIStatuses(context.Background(), e.root, hashes[:1])
	if err != nil || got[hashes[0]] != forge.CIPassed {
		t.Fatalf("CIStatuses = %v, %v", got, err)
	}
	if len(asked) != 1 || asked[0] != remote {
		t.Errorf("token gevraagd voor %q", asked)
	}
	if len(f.auth) != 1 || f.auth[0] != "Bearer geheim" {
		t.Errorf("Authorization = %q", f.auth)
	}
}

func TestCIStatusesWithoutAForge(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	for _, remote := range []string{"", "../elders.git"} {
		e := openRepo(t)
		e.commit("a.txt", "1")
		if remote != "" {
			e.git("remote", "add", "origin", remote)
		}
		out, _ := git.NewRunner().Read(ctx, e.dir, "rev-parse", "HEAD")
		hash := strings.TrimSpace(string(out))
		e.git("update-ref", "refs/remotes/origin/main", hash)

		// Geen netwerk: elke vraag zou de test laten falen.
		service := NewForgeService(e.workspace, ForgeOptions{HTTP: &http.Client{Transport: noNetwork{t}}})
		if got, err := service.CIStatuses(ctx, e.root, []string{hash}); err != nil || len(got) != 0 {
			t.Errorf("remote %q: %v, %v", remote, got, err)
		}
	}
}

type noNetwork struct{ t *testing.T }

func (n noNetwork) RoundTrip(r *http.Request) (*http.Response, error) {
	n.t.Errorf("onverwachte vraag aan %s", r.URL)
	return nil, http.ErrHandlerTimeout
}

func TestCIStatusesChecksItsInput(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service := NewForgeService(e.workspace, ForgeOptions{HTTP: &http.Client{Transport: noNetwork{t}}})
	ctx := context.Background()

	_, err := service.CIStatuses(ctx, e.root, []string{"--all"})
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.CIStatuses(ctx, e.root, []string{"abc1234"})
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.CIStatuses(ctx, e.root, make([]string, MaxCIHashes+1))
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.CIStatuses(ctx, t.TempDir(), nil)
	assertCode(t, err, CodeNotOpen)
}

func TestCommitURLPointsAtTheForge(t *testing.T) {
	t.Parallel()

	f := newFakeForge(t, false)
	e, hashes := forgeRepo(t, f.server.URL+"/team/app.git")
	service := NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}})
	ctx := context.Background()

	got, err := service.CommitURL(ctx, e.root, hashes[0])
	if want := f.server.URL + "/team/app/commit/" + hashes[0]; err != nil || got != want {
		t.Errorf("CommitURL = %q, %v; want %q", got, err, want)
	}

	_, err = service.CommitURL(ctx, e.root, "--all")
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.CommitURL(ctx, t.TempDir(), hashes[0])
	assertCode(t, err, CodeNotOpen)

	// Zonder forge die de app kent is er geen pagina, en geen fout.
	plain := openRepo(t)
	plain.commit("a.txt", "1")
	nothing := NewForgeService(plain.workspace, ForgeOptions{HTTP: &http.Client{Transport: noNetwork{t}}})
	if got, err := nothing.CommitURL(ctx, plain.root, hashes[0]); err != nil || got != "" {
		t.Errorf("zonder forge = %q, %v", got, err)
	}
}

// memoryVault is een TokenVault in het geheugen.
type memoryVault struct {
	mu     sync.Mutex
	values map[string]string
}

func (v *memoryVault) Get(name string) string {
	v.mu.Lock()
	defer v.mu.Unlock()

	return v.values[name]
}

func (v *memoryVault) Set(name, value string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.values == nil {
		v.values = map[string]string{}
	}
	if value == "" {
		delete(v.values, name)
	} else {
		v.values[name] = value
	}

	return nil
}

func (v *memoryVault) Names() []string {
	v.mu.Lock()
	defer v.mu.Unlock()

	return slices.Sorted(maps.Keys(v.values))
}

func TestForgeTokenFromTheVault(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	e, _ := requestRepo(t, f)
	// Git heeft geen token voor deze server; de kluis wel, zodra de gebruiker er een zet.
	host := strings.TrimPrefix(f.server.URL, "https://")
	vault := &memoryVault{}
	service := NewForgeService(e.workspace, ForgeOptions{
		Memory: &forgeMemory{},
		HTTP:   f.server.Client(),
		Vault:  vault,
	})
	ctx := context.Background()

	if support, err := service.PullRequestSupport(ctx, e.root); err != nil || support.HasToken {
		t.Fatalf("zonder token: %+v, %v", support, err)
	}

	if err := service.SetForgeToken(host, "  geheim  "); err != nil {
		t.Fatal(err)
	}
	if got := vault.Get(host); got != "geheim" {
		t.Errorf("bewaard token = %q", got)
	}
	// Het kluis-token is meteen van kracht, ook na wat de app al onthield.
	if support, err := service.PullRequestSupport(ctx, e.root); err != nil || !support.HasToken || !support.Supported {
		t.Fatalf("met token: %+v, %v", support, err)
	}

	accounts, err := service.ForgeAccounts(ctx, e.root)
	if err != nil || len(accounts) != 1 || accounts[0].Host != host || !accounts[0].HasToken || !accounts[0].InRepository || accounts[0].Kind != "forgejo" {
		t.Fatalf("ForgeAccounts = %+v, %v", accounts, err)
	}
	if data, _ := json.Marshal(accounts); strings.Contains(string(data), "geheim") { //nolint:errcheck // Een test.
		t.Errorf("het token zit in wat de frontend krijgt: %s", data)
	}

	if err := service.SetForgeToken(host, ""); err != nil {
		t.Fatal(err)
	}
	if support, _ := service.PullRequestSupport(ctx, e.root); support.HasToken { //nolint:errcheck // Een test.
		t.Error("het token is weg, maar de app heeft het nog")
	}
}

func TestForgeTokenIsLookedUpByTheHostOfASSHRemote(t *testing.T) {
	t.Parallel()

	vault := &memoryVault{}
	service := NewForgeService(nil, ForgeOptions{Vault: vault})
	if err := service.SetForgeToken("git.example.org", "geheim"); err != nil {
		t.Fatal(err)
	}

	// Een SSH-remote heeft geen token bij git, maar zijn webserver heeft er een in de kluis.
	for _, url := range []string{"git@git.example.org:team/app.git", "ssh://git@git.example.org:2222/team/app.git", "https://git.example.org/team/app"} {
		remote, ok := forge.ParseRemote(url)
		if !ok || service.storedToken(remote) != "geheim" {
			t.Errorf("%s: token %q, ok %v", url, service.storedToken(remote), ok)
		}
	}
	if remote, _ := forge.ParseRemote("git@other.example.org:team/app.git"); service.storedToken(remote) != "" { //nolint:errcheck // Een test.
		t.Error("het token van een andere host")
	}
}

func TestChooseForgeAndTokenInput(t *testing.T) {
	t.Parallel()

	memory := &forgeMemory{}
	vault := &memoryVault{}
	service := NewForgeService(nil, ForgeOptions{Memory: memory, Vault: vault})

	if err := service.ChooseForge("Git.Example.org", "gitlab"); err != nil || memory.kinds["git.example.org"] != "gitlab" {
		t.Fatalf("ChooseForge: %v, %v", err, memory.kinds)
	}
	if err := service.ChooseForge("git.example.org", ""); err != nil || memory.kinds["git.example.org"] != "" {
		t.Errorf("weer automatisch: %v, %v", err, memory.kinds)
	}

	// Een host die de app zelf kent: zijn eigen forge (of Automatic) kiezen is goed en verandert niets, zoals bij
	// Add host met github.com en GitHub; een andere forge niet.
	for _, kind := range []string{"github", ""} {
		if err := service.ChooseForge("github.com", kind); err != nil {
			t.Errorf("ChooseForge(github.com, %q) = %v", kind, err)
		}
	}
	if _, set := memory.kinds["github.com"]; set {
		t.Errorf("de app bewaarde een keuze voor github.com: %v", memory.kinds)
	}

	for name, err := range map[string]error{
		"onbekende forge":   service.ChooseForge("git.example.org", "bitbucket"),
		"bekende host":      service.ChooseForge("github.com", "gitlab"),
		"met schema":        service.ChooseForge("https://git.example.org", "gitlab"),
		"met pad":           service.ChooseForge("git.example.org/team", "gitlab"),
		"token met spatie":  service.SetForgeToken("git.example.org", "a b"),
		"token met regel":   service.SetForgeToken("git.example.org", "a\nb"),
		"token te lang":     service.SetForgeToken("git.example.org", strings.Repeat("a", maxForgeToken+1)),
		"token zonder host": service.SetForgeToken("", "abc"),
	} {
		assertCode(t, err, CodeInvalidArgument)
		_ = name
	}
	if len(vault.Names()) != 0 {
		t.Errorf("er staat toch iets in de kluis: %v", vault.Names())
	}

	// Een poort hoort bij de host.
	if err := service.SetForgeToken("git.example.org:8443", "abc"); err != nil || vault.Get("git.example.org:8443") != "abc" {
		t.Errorf("host met poort: %v, %v", err, vault.Names())
	}
}

func TestAzureTokenPerOrganization(t *testing.T) {
	t.Parallel()

	vault := &memoryVault{}
	service := NewForgeService(nil, ForgeOptions{Vault: vault})
	if err := service.SetForgeToken("dev.azure.com", "voor-de-host"); err != nil {
		t.Fatal(err)
	}
	if err := service.SetForgeToken("dev.azure.com/Org", "voor-org"); err != nil {
		t.Fatal(err)
	}
	for raw, want := range map[string]string{
		"https://dev.azure.com/org/p/_git/app":    "voor-org",
		"https://dev.azure.com/ander/p/_git/app":  "voor-de-host",
		"git@ssh.dev.azure.com:v3/org/p/app":      "voor-org",
		"https://dev.azure.com/ORG/_git/app.git/": "voor-org",
	} {
		remote, _ := forge.ParseRemote(raw)
		if got := service.storedToken(remote); got != want {
			t.Errorf("%q: %q, want %q", raw, got, want)
		}
	}
	if err := service.SetForgeToken("dev.azure.com/org/project", "x"); errorCode(err) != CodeInvalidArgument {
		t.Errorf("met project: %v", err)
	}
	if _, err := service.Repositories(context.Background(), "dev.azure.com"); errorCode(err) != CodeInvalidArgument {
		t.Errorf("zonder organisatie: %v", err)
	}
}
