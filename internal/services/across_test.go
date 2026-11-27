package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

// acrossForgejo is een nagebootste Forgejo voor de pagina Across repositories: team/app, met de gebruiker die bij het token hoort.
type acrossForgejo struct {
	server *httptest.Server
	mu     sync.Mutex
	// user is wat /user antwoordt; leeg is een 401.
	user string
	// limited laat de lijst met pull requests met een 429 antwoorden.
	limited bool
	asked   map[string]int
}

const (
	acrossRuns = `{"workflow_runs":[` +
		`{"name":"Go","status":"running","head_sha":"aaa","head_branch":"feature","url":"https://forge.example/team/app/actions/runs/3","workflow_id":"ci.yml","event":"push"},` +
		`{"name":"Go","status":"failure","head_sha":"bbb","head_branch":"main","url":"https://forge.example/team/app/actions/runs/2","workflow_id":"ci.yml","event":"push"},` +
		`{"name":"Go","status":"success","head_sha":"ccc","head_branch":"main","url":"https://forge.example/team/app/actions/runs/1","workflow_id":"ci.yml","event":"push"}]}`
	acrossPulls = `[` +
		`{"number":1,"html_url":"https://forge.example/team/app/pulls/1","title":"Mine","user":{"login":"Me"},"head":{"ref":"a"},"base":{"ref":"main"}},` +
		`{"number":2,"html_url":"https://forge.example/team/app/pulls/2","title":"Please review","user":{"login":"bob"},"head":{"ref":"b"},"base":{"ref":"main"},"requested_reviewers":[{"login":"me"}]},` +
		`{"number":3,"html_url":"https://forge.example/team/app/pulls/3","title":"Not for me","user":{"login":"bob"},"head":{"ref":"c"},"base":{"ref":"main"},"requested_reviewers":[{"login":"carol"}]}]`
	acrossIssues = `[` +
		`{"number":7,"html_url":"https://forge.example/team/app/issues/7","title":"Mine to fix","user":{"login":"ann"},"assignees":[{"login":"me"}]},` +
		`{"number":8,"html_url":"https://forge.example/team/app/issues/8","title":"Someone else","user":{"login":"ann"},"assignees":[{"login":"carol"}]},` +
		`{"number":9,"html_url":"https://forge.example/team/app/issues/9","title":"Nobody","user":{"login":"ann"}}]`
)

func newAcrossForgejo(t *testing.T, user string) *acrossForgejo {
	t.Helper()

	f := &acrossForgejo{user: user, asked: map[string]int{}}
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.asked[r.URL.Path]++
		user, limited := f.user, f.limited
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/version":
			_, _ = w.Write([]byte(`{"version":"11.0.1+gitea-1.22.0"}`))
		case "/api/v1/user":
			if user == "" {
				http.Error(w, "no", http.StatusUnauthorized)

				return
			}
			_, _ = w.Write([]byte(`{"login":"` + user + `"}`))
		case "/api/v1/repos/team/app/actions/tasks":
			_, _ = w.Write([]byte(acrossRuns))
		case "/api/v1/repos/team/app/issues":
			_, _ = w.Write([]byte(acrossIssues))
		case "/api/v1/repos/team/app/pulls":
			if limited {
				w.Header().Set("Retry-After", "120")
				http.Error(w, "slow down", http.StatusTooManyRequests)

				return
			}
			_, _ = w.Write([]byte(acrossPulls))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.server.Close)

	return f
}

func (f *acrossForgejo) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.asked[path]
}

// acrossService is een ForgeService voor e met het token dat de tests geven; leeg is zonder token.
func acrossService(e *env, client *http.Client, token string) *ForgeService {
	return NewForgeService(e.workspace, ForgeOptions{
		Memory: &forgeMemory{},
		HTTP:   client,
		Token:  func(context.Context, string) (string, error) { return token, nil },
	})
}

// acrossSetup is een AcrossService voor de repositories van e, met een groep "Work" die de gegeven mappen heeft.
func acrossSetup(t *testing.T, e *env, forges *ForgeService, folders ...string) *AcrossService {
	t.Helper()

	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	if err := store.CreateRepositoryGroup("Work"); err != nil {
		t.Fatal(err)
	}
	for _, folder := range folders {
		if err := store.AddToRepositoryGroup("Work", folder); err != nil {
			t.Fatal(err)
		}
	}

	return NewAcrossService(e.workspace, forges, store)
}

func TestAcrossGivesTheMainBranchCIYourReviewsYourRequestsAndYourIssues(t *testing.T) {
	t.Parallel()

	f := newAcrossForgejo(t, "me")
	e, _ := forgeRepo(t, f.server.URL+"/team/app.git")
	forges := acrossService(e, f.server.Client(), "secret")
	across := acrossSetup(t, e, forges, e.root)

	got, err := across.Repository(context.Background(), "Work", e.root, false)
	if err != nil || got.Problem != "" || got.Local == nil {
		t.Fatalf("Repository = %+v, %v", got, err)
	}
	if got.Local.Branch != "main" || got.Local.Changes != 0 {
		t.Errorf("local = %+v", got.Local)
	}

	forge := got.Forge
	if forge.Reason != "" || forge.User != "me" || forge.Base != "main" || forge.Name != "pull request" {
		t.Fatalf("forge = %+v", forge)
	}
	// De nieuwste run op main, niet de run van de andere branch en niet de oudere run op main.
	if forge.CI == nil || forge.CI.State != "failed" || forge.CI.SHA != "bbb" {
		t.Errorf("ci = %+v, want the failed run bbb on main", forge.CI)
	}
	if len(forge.Mine) != 1 || forge.Mine[0].Number != 1 {
		t.Errorf("mine = %+v, want #1 (the login differs in case only)", forge.Mine)
	}
	if len(forge.Review) != 1 || forge.Review[0].Number != 2 {
		t.Errorf("review = %+v, want #2", forge.Review)
	}
	if len(forge.Issues) != 1 || forge.Issues[0].Number != 7 {
		t.Errorf("issues = %+v, want #7", forge.Issues)
	}
}

func TestAcrossAsksEachHostForItsOwnUserAndTheCacheStopsASecondAsk(t *testing.T) {
	t.Parallel()

	first, second := newAcrossForgejo(t, "me"), newAcrossForgejo(t, "carol")
	one, _ := forgeRepo(t, first.server.URL+"/team/app.git")
	two, _ := forgeRepo(t, second.server.URL+"/team/app.git")
	// Eén workspace en één service voor twee forges: de tweede repository opent in dezelfde workspace.
	if _, err := one.repos.Open(context.Background(), two.root); err != nil {
		t.Fatal(err)
	}
	// De twee servers hebben elk een eigen certificaat: één client die ze allebei kent.
	forges := acrossService(one, trustingBoth(first, second), "secret")
	across := acrossSetup(t, one, forges, one.root, two.root)

	a, err := across.Repository(context.Background(), "Work", one.root, false)
	if err != nil || a.Forge.User != "me" || len(a.Forge.Review) != 1 || len(a.Forge.Issues) != 1 {
		t.Fatalf("first host = %+v, %v", a.Forge, err)
	}
	b, err := across.Repository(context.Background(), "Work", two.root, false)
	if err != nil || b.Forge.User != "carol" || len(b.Forge.Review) != 1 || b.Forge.Review[0].Number != 3 || len(b.Forge.Mine) != 0 {
		t.Fatalf("second host = %+v, %v", b.Forge, err)
	}
	// Carol heeft op de tweede host één toegewezen issue (#8), "me" op de eerste host één (#7).
	if len(b.Forge.Issues) != 1 || b.Forge.Issues[0].Number != 8 {
		t.Errorf("second host issues = %+v, want #8", b.Forge.Issues)
	}

	if _, err := across.Repository(context.Background(), "Work", one.root, false); err != nil {
		t.Fatal(err)
	}
	if got := first.count("/api/v1/user"); got != 1 {
		t.Errorf("/user is %d keer gevraagd, want 1", got)
	}
	if got := first.count("/api/v1/repos/team/app/pulls"); got != 1 {
		t.Errorf("de pull requests zijn %d keer gevraagd, want 1: de tweede keer hoort uit de cache te komen", got)
	}

	if _, err := across.Repository(context.Background(), "Work", one.root, true); err != nil {
		t.Fatal(err)
	}
	if got := first.count("/api/v1/repos/team/app/pulls"); got != 2 {
		t.Errorf("na Refresh zijn de pull requests %d keer gevraagd, want 2", got)
	}
}

func TestAcrossShowsRateLimitedInsteadOfFailingSilently(t *testing.T) {
	t.Parallel()

	f := newAcrossForgejo(t, "me")
	f.limited = true
	e, _ := forgeRepo(t, f.server.URL+"/team/app.git")
	forges := acrossService(e, f.server.Client(), "secret")
	across := acrossSetup(t, e, forges, e.root)

	got, err := across.Repository(context.Background(), "Work", e.root, false)
	if err != nil || got.Local == nil {
		t.Fatalf("Repository = %+v, %v", got, err)
	}
	if got.Forge.Reason != ActivityRateLimited {
		t.Errorf("reason = %q, want %q", got.Forge.Reason, ActivityRateLimited)
	}
	// De lijsten die wel lukten, staan er nog.
	if len(got.Forge.Issues) != 1 || got.Forge.CI == nil {
		t.Errorf("forge = %+v, want the issues and the CI that did arrive", got.Forge)
	}

	// Een tweede vraag laat de forge met rust: hij vroeg zelf om te wachten.
	before := f.count("/api/v1/repos/team/app/pulls")
	again, err := across.Repository(context.Background(), "Work", e.root, true)
	if err != nil || again.Forge.Reason != ActivityRateLimited {
		t.Fatalf("second ask = %+v, %v", again.Forge, err)
	}
	if after := f.count("/api/v1/repos/team/app/pulls"); after != before {
		t.Errorf("de forge kreeg nog %d vragen terwijl hij om wachten vroeg", after-before)
	}
}

func TestAcrossWithoutATokenShowsTheLocalStateAndSaysWhy(t *testing.T) {
	t.Parallel()

	f := newAcrossForgejo(t, "me")
	e, _ := forgeRepo(t, f.server.URL+"/team/app.git")
	e.write("a.txt", "changed")
	forges := acrossService(e, f.server.Client(), "")
	across := acrossSetup(t, e, forges, e.root)

	got, err := across.Repository(context.Background(), "Work", e.root, false)
	if err != nil || got.Local == nil || got.Local.Changes != 1 {
		t.Fatalf("Repository = %+v, %v; want the local state with one change", got, err)
	}
	if got.Forge.Reason != AcrossNoToken || got.Forge.Host == "" || got.Forge.CI != nil {
		t.Errorf("forge = %+v, want no-token with the host", got.Forge)
	}
	if n := f.count("/api/v1/user") + f.count("/api/v1/repos/team/app/pulls"); n != 0 {
		t.Errorf("zonder token kreeg de forge %d vragen", n)
	}
}

func TestAcrossLocalReadsOnlyTheLocalStateAndAsksTheForgeNothing(t *testing.T) {
	t.Parallel()

	f := newAcrossForgejo(t, "me")
	e, _ := forgeRepo(t, f.server.URL+"/team/app.git")
	e.write("a.txt", "changed")
	forges := acrossService(e, f.server.Client(), "secret")
	across := acrossSetup(t, e, forges, e.root)

	got, err := across.Local(context.Background(), "Work", e.root)
	if err != nil || got.Local == nil || got.Local.Branch != "main" || got.Local.Changes != 1 {
		t.Fatalf("Local = %+v, %v; want main with one change", got, err)
	}
	if got.Forge.CI != nil || len(got.Forge.Mine) != 0 || got.Forge.Host != "" {
		t.Errorf("forge = %+v, want nothing from the forge", got.Forge)
	}
	if n := f.count("/api/v1/user") + f.count("/api/v1/repos/team/app/pulls") + f.count("/api/v1/repos/team/app/issues"); n != 0 {
		t.Errorf("Local vroeg de forge %d keer", n)
	}

	if _, err := across.Local(context.Background(), "Work", t.TempDir()); err == nil {
		t.Error("Local las een map buiten de groep")
	}
}

func TestAcrossWithATokenTheForgeRefusesIsNoAccess(t *testing.T) {
	t.Parallel()

	f := newAcrossForgejo(t, "")
	e, _ := forgeRepo(t, f.server.URL+"/team/app.git")
	forges := acrossService(e, f.server.Client(), "stale")
	across := acrossSetup(t, e, forges, e.root)

	got, err := across.Repository(context.Background(), "Work", e.root, false)
	if err != nil || got.Local == nil || got.Forge.Reason != ActivityNoAccess || got.Forge.User != "" {
		t.Errorf("Repository = %+v, %v; want the local state and no-access", got, err)
	}
}

func TestAcrossWithoutAForgeShowsTheLocalState(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "1")
	forges := NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}})
	across := acrossSetup(t, e, forges, e.root)

	got, err := across.Repository(context.Background(), "Work", e.root, false)
	if err != nil || got.Local == nil || got.Local.Branch != "main" || got.Forge.Reason != ActivityNoForge {
		t.Errorf("Repository = %+v, %v", got, err)
	}
	if got.Forge.Review == nil || got.Forge.Mine == nil || got.Forge.Issues == nil {
		t.Errorf("de lijsten moeten leeg zijn, niet nil: %+v", got.Forge)
	}
}

func TestAcrossReportsAMissingFolderAndAFolderThatIsNoRepository(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	forges := NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}})
	missing := filepath.Join(t.TempDir(), "gone")
	plain := t.TempDir()
	across := acrossSetup(t, e, forges, missing, plain)

	got, err := across.Repository(context.Background(), "Work", missing, false)
	if err != nil || got.Problem != ProblemMissing || got.Local != nil || got.Name != "gone" {
		t.Errorf("missing folder = %+v, %v", got, err)
	}

	got, err = across.Repository(context.Background(), "Work", plain, false)
	if err != nil || got.Problem != ProblemNotRepository || got.Local != nil {
		t.Errorf("plain folder = %+v, %v", got, err)
	}
}

func TestAcrossOnlyReadsFoldersOfTheGroupOrOpenRepositories(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	forges := NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}})
	across := acrossSetup(t, e, forges)
	elsewhere := t.TempDir()

	if _, err := across.Repository(context.Background(), "Work", elsewhere, false); errorCode(toError(err)) != CodeNotFound {
		t.Errorf("a folder outside the group = %v, want not_found", err)
	}
	if _, err := across.Repository(context.Background(), "Nope", e.root, false); errorCode(toError(err)) != CodeNotFound {
		t.Errorf("an unknown group = %v, want not_found", err)
	}

	// Zonder groep zijn het de open tabs.
	got, err := across.Repository(context.Background(), "", e.root, false)
	if err != nil || got.Local == nil {
		t.Errorf("open tab = %+v, %v", got, err)
	}
	members, err := across.Members("")
	if err != nil || len(members) != 1 || members[0] != e.root {
		t.Errorf("Members(\"\") = %v, %v, want the open tab", members, err)
	}
}

func TestAcrossAsksOnlyAFewRepositoriesAtATime(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	forges := NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}})
	across := acrossSetup(t, e, forges, e.root)

	for range acrossConcurrency {
		across.slots <- struct{}{}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	if _, err := across.Repository(ctx, "Work", e.root, false); err == nil {
		t.Error("with every slot taken the ask should wait, and give up with the context")
	}
}

// trustingBoth is een client die de certificaten van beide nagebootste forges vertrouwt.
func trustingBoth(first, second *acrossForgejo) *http.Client {
	secondClient := second.server.Client()
	firstClient := first.server.Client()

	return &http.Client{
		Timeout: 10 * time.Second,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasPrefix(r.URL.String(), second.server.URL) {
				return secondClient.Transport.RoundTrip(r)
			}

			return firstClient.Transport.RoundTrip(r)
		}),
	}
}
