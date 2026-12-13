package services

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"git-client-mx/internal/git"
)

// publishForge is een Forgejo over https die repositories aanneemt. Bij elk aanmaken schrijft hij op welke remotes de
// repository op dat moment had: dat bewijst dat origin pas na de forge komt.
type publishForge struct {
	t      *testing.T
	server *httptest.Server
	mu     sync.Mutex
	// root is de repository die gepubliceerd wordt.
	root string
	// status en reply zijn het antwoord op het aanmaken; bij 201 maakt de forge zelf het adres.
	status int
	reply  string
	// calls zijn de verzoeken die iets veranderden, als "METHODE pad body".
	calls []string
	// remotesAtCreate zijn de remotes van de repository op het moment van aanmaken.
	remotesAtCreate []string
}

func newPublishForge(t *testing.T, status int, reply string) *publishForge {
	t.Helper()

	f := &publishForge{t: t, status: status, reply: reply}
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v1/version":
			_, _ = w.Write([]byte(`{"version":"11.0.1+gitea-1.22.0"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/user":
			_, _ = w.Write([]byte(`{"login":"me"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/user/orgs":
			_, _ = w.Write([]byte(`[{"login":"team"}]`))
		case r.Method == http.MethodPost && (r.URL.Path == "/api/v1/user/repos" || r.URL.Path == "/api/v1/orgs/team/repos"):
			data, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("body lezen: %v", err)
			}

			remotes, err := git.NewRunner().Read(r.Context(), f.root, "remote")
			if err != nil {
				t.Errorf("git remote: %v", err)
			}

			f.mu.Lock()
			f.calls = append(f.calls, r.Method+" "+r.URL.Path+" "+string(data))
			f.remotesAtCreate = strings.Fields(string(remotes))
			status, reply := f.status, f.reply
			f.mu.Unlock()

			w.WriteHeader(status)
			_, _ = w.Write([]byte(reply))
		default:
			// De app mag niets op de forge verwijderen of veranderen buiten het aanmaken; het herkennen van de forge (GET) telt niet.
			if r.Method != http.MethodGet {
				f.mu.Lock()
				f.calls = append(f.calls, r.Method+" "+r.URL.Path)
				f.mu.Unlock()
			}
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.server.Close)

	return f
}

func (f *publishForge) host() string { return strings.TrimPrefix(f.server.URL, "https://") }

// created is het antwoord van een forge die de repository aanmaakte.
func (f *publishForge) created(fullName string, private bool) string {
	body, err := json.Marshal(map[string]any{
		"full_name": fullName, "private": private, "clone_url": f.server.URL + "/" + fullName + ".git",
		"ssh_url": "git@forge.example:" + fullName + ".git", "html_url": f.server.URL + "/" + fullName,
	})
	if err != nil {
		f.t.Fatal(err)
	}

	return string(body)
}

func (f *publishForge) changes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.calls...)
}

// publishRepo is een repository met een commit en zonder remote, en een service met een token voor de forge in de kluis.
func publishRepo(t *testing.T, f *publishForge) (*env, *ForgeService) {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "1")
	f.root = e.root

	vault := &memoryVault{}
	if err := vault.Set(f.host(), "geheim"); err != nil {
		t.Fatal(err)
	}

	return e, NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}, HTTP: f.server.Client(), Vault: vault})
}

// pushesTo laat de push van deze repository naar het adres van de forge in een lokale kale repository landen.
func pushesTo(t *testing.T, e *env, f *publishForge, fullName string) (bare string) {
	t.Helper()

	bare = t.TempDir()
	if _, err := git.NewRunner().Read(context.Background(), bare, "init", "--bare", "-q", "."); err != nil {
		t.Fatal(err)
	}
	e.git("config", "url."+bare+".pushInsteadOf", f.server.URL+"/"+fullName+".git")

	return bare
}

func TestPublishCreatesTheRepositorySetsOriginAndPushesWithUpstream(t *testing.T) {
	t.Parallel()

	f := newPublishForge(t, http.StatusCreated, "")
	f.reply = f.created("me/app", true)
	e, service := publishRepo(t, f)
	bare := pushesTo(t, e, f, "me/app")

	result, err := service.PublishRepository(context.Background(), e.root, PublishInput{Host: f.host(), Owner: "me", Name: " app ", Description: "My app", Private: true})
	if err != nil || !result.Created || !result.Pushed || result.PushError != "" || result.Name != "me/app" || !result.Private || result.Branch != "main" ||
		result.URL != f.server.URL+"/me/app" || result.RemoteURL != f.server.URL+"/me/app.git" {
		t.Fatalf("PublishRepository = %+v, %v", result, err)
	}

	calls := f.changes()
	if len(calls) != 1 || calls[0] != `POST /api/v1/user/repos {"description":"My app","name":"app","private":true}` {
		t.Errorf("verzoeken = %q", calls)
	}
	// Eerst de forge, dan origin: bij het aanmaken had de repository nog geen remote.
	if len(f.remotesAtCreate) != 0 {
		t.Errorf("remotes bij het aanmaken = %v, want geen", f.remotesAtCreate)
	}

	if url := gitOut(t, e, "remote", "get-url", "origin"); url != f.server.URL+"/me/app.git" {
		t.Errorf("origin = %q", url)
	}
	if upstream := gitOut(t, e, "rev-parse", "--abbrev-ref", "main@{upstream}"); upstream != "origin/main" {
		t.Errorf("upstream = %q, want origin/main", upstream)
	}
	if pushed(t, bare, "main") != e.rev("refs/heads/main") {
		t.Error("de branch staat niet op de remote")
	}
}

func TestPublishCommitsAReadmeAndAGitignoreAndPushesThemToo(t *testing.T) {
	t.Parallel()

	f := newPublishForge(t, http.StatusCreated, "")
	f.reply = f.created("me/app", true)
	e, service := publishRepo(t, f)
	bare := pushesTo(t, e, f, "me/app")

	// Wat de gebruiker al in de index heeft, hoort niet in de commit met de bestanden.
	e.write("staged.txt", "klaar")
	e.git("add", "staged.txt")

	result, err := service.PublishRepository(context.Background(), e.root, PublishInput{Host: f.host(), Owner: "me", Name: "app", Description: "My app", Private: true, Readme: true, Gitignore: "Go"})
	if err != nil || !result.Pushed || result.PushError != "" || strings.Join(result.Added, ",") != ".gitignore,README.md" || len(result.Skipped) != 0 {
		t.Fatalf("PublishRepository = %+v, %v", result, err)
	}

	if got := gitOut(t, e, "show", "HEAD:README.md"); got != "# app\n\nMy app" {
		t.Errorf("README.md = %q", got)
	}
	if got := gitOut(t, e, "show", "--name-only", "--format=", "HEAD"); got != ".gitignore\nREADME.md" {
		t.Errorf("bestanden in de commit = %q, want alleen de twee nieuwe", got)
	}
	if got := gitOut(t, e, "diff", "--cached", "--name-only"); got != "staged.txt" {
		t.Errorf("index = %q, want staged.txt nog gestaged", got)
	}
	if pushed(t, bare, "main") != e.rev("refs/heads/main") {
		t.Error("de commit met de bestanden staat niet op de remote")
	}
}

func TestPublishLeavesAnExistingReadmeAlone(t *testing.T) {
	t.Parallel()

	f := newPublishForge(t, http.StatusCreated, "")
	f.reply = f.created("me/app", true)
	e, service := publishRepo(t, f)
	pushesTo(t, e, f, "me/app")
	e.write("README.md", "van mij")

	result, err := service.PublishRepository(context.Background(), e.root, PublishInput{Host: f.host(), Owner: "me", Name: "app", Private: true, Readme: true})
	if err != nil || !result.Pushed || len(result.Added) != 0 || strings.Join(result.Skipped, ",") != "README.md" {
		t.Fatalf("PublishRepository = %+v, %v", result, err)
	}
	if got, _ := os.ReadFile(filepath.Join(e.root, "README.md")); string(got) != "van mij" {
		t.Errorf("README.md = %q, want ongewijzigd", got)
	}
}

func TestPublishRefusesAnUnknownGitignoreBeforeAskingTheForge(t *testing.T) {
	t.Parallel()

	f := newPublishForge(t, http.StatusCreated, "")
	e, service := publishRepo(t, f)

	_, err := service.PublishRepository(context.Background(), e.root, PublishInput{Host: f.host(), Owner: "me", Name: "app", Gitignore: "../../etc"})
	if errorCode(err) != CodeInvalidArgument || len(f.changes()) != 0 {
		t.Errorf("error = %v, verzoeken = %q, want invalid argument zonder verzoek", err, f.changes())
	}
}

func gitOut(t *testing.T, e *env, args ...string) string {
	t.Helper()

	out, err := git.NewRunner().Read(context.Background(), e.dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}

	return strings.TrimSpace(string(out))
}

func TestPublishCanCreateUnderAnOrganizationAndPublic(t *testing.T) {
	t.Parallel()

	f := newPublishForge(t, http.StatusCreated, "")
	f.reply = f.created("team/app", false)
	e, service := publishRepo(t, f)
	pushesTo(t, e, f, "team/app")

	result, err := service.PublishRepository(context.Background(), e.root, PublishInput{Host: f.host(), Owner: "team", Name: "app", Private: false})
	if err != nil || !result.Pushed || result.Private || result.Name != "team/app" {
		t.Fatalf("PublishRepository = %+v, %v", result, err)
	}
	if calls := f.changes(); len(calls) != 1 || !strings.HasPrefix(calls[0], "POST /api/v1/orgs/team/repos ") || !strings.Contains(calls[0], `"private":false`) {
		t.Errorf("verzoeken = %q", calls)
	}
}

func TestPublishKeepsTheEmptyRepositoryWhenThePushFails(t *testing.T) {
	t.Parallel()

	f := newPublishForge(t, http.StatusCreated, "")
	f.reply = f.created("me/app", true)
	e, service := publishRepo(t, f)
	// De push gaat naar een map die niet bestaat.
	e.git("config", "url."+filepath.Join(t.TempDir(), "missing")+".pushInsteadOf", f.server.URL+"/me/app.git")

	result, err := service.PublishRepository(context.Background(), e.root, PublishInput{Host: f.host(), Owner: "me", Name: "app", Private: true})
	if err != nil {
		t.Fatalf("een mislukte push is geen fout maar een uitkomst: %v", err)
	}
	if !result.Created || result.Pushed || result.PushError == "" || result.URL == "" {
		t.Errorf("result = %+v, want created, not pushed, with the reason", result)
	}

	// origin blijft gezet, zodat de gebruiker opnieuw kan pushen; en de app verwijdert niets op de forge.
	if url := gitOut(t, e, "remote", "get-url", "origin"); url != f.server.URL+"/me/app.git" {
		t.Errorf("origin = %q", url)
	}
	for _, call := range f.changes() {
		if !strings.HasPrefix(call, "POST ") {
			t.Errorf("de forge kreeg %q, want alleen het aanmaken", call)
		}
	}
}

func TestPublishSetsOriginWhenTheForgeGivesNoCloneURL(t *testing.T) {
	t.Parallel()

	f := newPublishForge(t, http.StatusCreated, "")
	f.reply = `{"full_name":"me/app","private":true,"html_url":"` + f.server.URL + `/me/app"}`
	e, service := publishRepo(t, f)
	pushesTo(t, e, f, "me/app")

	result, err := service.PublishRepository(context.Background(), e.root, PublishInput{Host: f.host(), Owner: "me", Name: "app", Private: true})
	if err != nil || !result.Created || !result.RemoteSet || !result.Pushed || result.RemoteURL != f.server.URL+"/me/app.git" {
		t.Fatalf("PublishRepository = %+v, %v", result, err)
	}

	if url := gitOut(t, e, "remote", "get-url", "origin"); url != f.server.URL+"/me/app.git" {
		t.Errorf("origin = %q", url)
	}
}

func TestPublishShowsWhyTheForgeRefused(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, reply, want string
		status            int
	}{
		{"exists", `{"message":"The repository with the same name already exists."}`, "already exists", http.StatusConflict},
		{"no right", `{"message":"token does not have at least one of required scope(s)"}`, "write:repository", http.StatusForbidden},
		{"invalid", `{"message":"name is reserved"}`, "name is reserved", http.StatusUnprocessableEntity},
	} {
		f := newPublishForge(t, test.status, test.reply)
		e, service := publishRepo(t, f)

		_, err := service.PublishRepository(context.Background(), e.root, PublishInput{Host: f.host(), Owner: "me", Name: "app"})
		assertCode(t, err, CodeForgeRejected)
		if !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: err = %v, want it to say %q", test.name, err, test.want)
		}
		// Geweigerd: geen origin, geen push.
		if remotes := gitOut(t, e, "remote"); remotes != "" {
			t.Errorf("%s: remotes = %q, want none", test.name, remotes)
		}
	}
}

func TestPublishRefusesWhatCannotWorkBeforeAskingTheForge(t *testing.T) {
	t.Parallel()

	f := newPublishForge(t, http.StatusCreated, "")
	f.reply = f.created("me/app", true)
	e, service := publishRepo(t, f)
	ctx := context.Background()

	for _, input := range []PublishInput{
		{Host: f.host(), Owner: "me", Name: "a b"},
		{Host: f.host(), Owner: "me", Name: ".hidden"},
		{Host: f.host(), Owner: "me", Name: "app.git"},
		{Host: f.host(), Owner: "", Name: "app"},
		{Host: f.host(), Owner: "me", Name: "app", Description: strings.Repeat("x", 351)},
		{Host: "not a host", Owner: "me", Name: "app"},
		// Een eigenaar die de forge niet noemde.
		{Host: f.host(), Owner: "someone-else", Name: "app"},
	} {
		if _, err := service.PublishRepository(ctx, e.root, input); errorCode(err) != CodeInvalidArgument {
			t.Errorf("%+v = %v, want %s", input, err, CodeInvalidArgument)
		}
	}

	// Zonder token in de kluis.
	other := NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}, HTTP: f.server.Client(), Vault: &memoryVault{}})
	if _, err := other.PublishRepository(ctx, e.root, PublishInput{Host: f.host(), Owner: "me", Name: "app"}); errorCode(err) != CodeForgeNoToken {
		t.Errorf("zonder token = %v, want %s", err, CodeForgeNoToken)
	}

	// Met een remote: niet publiceren.
	e.git("remote", "add", "origin", "https://example.com/x/y.git")
	if _, err := service.PublishRepository(ctx, e.root, PublishInput{Host: f.host(), Owner: "me", Name: "app"}); errorCode(err) != CodeInvalidArgument {
		t.Errorf("met remote = %v, want %s", err, CodeInvalidArgument)
	}

	for _, call := range f.changes() {
		t.Errorf("de forge kreeg %q, want niets", call)
	}
}

func TestPublishNeedsACommitOnABranch(t *testing.T) {
	t.Parallel()

	f := newPublishForge(t, http.StatusCreated, "")
	f.reply = f.created("me/app", true)
	e, service := publishRepo(t, f)
	e.git("checkout", "--quiet", "--detach")

	if _, err := service.PublishRepository(context.Background(), e.root, PublishInput{Host: f.host(), Owner: "me", Name: "app"}); errorCode(err) != CodeInvalidArgument {
		t.Errorf("detached = %v, want %s", err, CodeInvalidArgument)
	}

	empty := openRepo(t)
	f.root = empty.root
	vault := &memoryVault{}
	if err := vault.Set(f.host(), "geheim"); err != nil {
		t.Fatal(err)
	}
	emptyService := NewForgeService(empty.workspace, ForgeOptions{Memory: &forgeMemory{}, HTTP: f.server.Client(), Vault: vault})
	if _, err := emptyService.PublishRepository(context.Background(), empty.root, PublishInput{Host: f.host(), Owner: "me", Name: "app"}); errorCode(err) != CodeInvalidArgument {
		t.Errorf("zonder commit = %v, want %s", err, CodeInvalidArgument)
	}
	if calls := f.changes(); len(calls) != 0 {
		t.Errorf("de forge kreeg %q, want niets", calls)
	}
}

func TestPublishHostsAndOwnersComeFromTheVaultAndTheForge(t *testing.T) {
	t.Parallel()

	f := newPublishForge(t, http.StatusCreated, "")
	_, service := publishRepo(t, f)
	ctx := context.Background()

	hosts, err := service.PublishHosts(ctx)
	if err != nil || len(hosts) != 1 || hosts[0].Host != f.host() || hosts[0].Kind != "forgejo" || !hosts[0].Supported || hosts[0].OwnerName != "organization" {
		t.Fatalf("PublishHosts = %+v, %v", hosts, err)
	}

	owners, err := service.PublishOwners(ctx, f.host())
	if err != nil || len(owners) != 2 || owners[0] != (PublishOwner{Path: "me"}) || owners[1] != (PublishOwner{Path: "team", Group: true}) {
		t.Fatalf("PublishOwners = %+v, %v", owners, err)
	}

	if _, err := service.PublishOwners(ctx, "other.example"); errorCode(err) != CodeForgeNoToken {
		t.Errorf("zonder token = %v, want %s", err, CodeForgeNoToken)
	}
}
