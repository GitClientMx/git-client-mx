package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/forge"
	"git-client-mx/internal/git"
)

// stackPR is een request op de nagebootste forge.
type stackPR struct {
	number int
	head   string
	base   string
	state  string // "open", "merged" of "closed"
	body   string
}

// stackForge is een nagebootste forge in het dialect van GitHub, GitLab of Forgejo: dezelfde requests, andere adressen en
// velden. Hij onthoudt wat er veranderde, in volgorde, als "create kop>basis", "retarget #n>basis" en "describe #n".
type stackForge struct {
	dialect string
	server  *httptest.Server

	mu   sync.Mutex
	prs  []*stackPR
	log  []string
	fail map[string]string // kop -> melding: het aanmaken van dit request weigert met 422
}

func newStackForge(t *testing.T, dialect string) *stackForge {
	t.Helper()

	f := &stackForge{dialect: dialect, fail: map[string]string{}}
	f.server = httptest.NewTLSServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.server.Close)

	return f
}

func (f *stackForge) prefix() string {
	if f.dialect == "gitlab" {
		return "/projects/g%2Fp/merge_requests"
	}

	return "/repos/o/r/pulls"
}

func (f *stackForge) object(pr *stackPR) map[string]any {
	url := "https://forge.example/o/r/pulls/" + strconv.Itoa(pr.number)
	sha := strings.Repeat("a", 40)
	switch f.dialect {
	case "gitlab":
		state := map[string]string{"open": "opened", "merged": "merged", "closed": "closed"}[pr.state]

		return map[string]any{"iid": pr.number, "web_url": url, "title": "t " + pr.head, "state": state, "sha": sha, "source_branch": pr.head, "target_branch": pr.base}
	case "github":
		return map[string]any{
			"number": pr.number, "html_url": url, "title": "t " + pr.head, "state": map[bool]string{true: "open", false: "closed"}[pr.state == "open"],
			"merged": pr.state == "merged", "head": map[string]any{"ref": pr.head, "sha": sha}, "base": map[string]any{"ref": pr.base},
		}
	default:
		return map[string]any{
			"number": pr.number, "html_url": url, "title": "t " + pr.head, "state": map[bool]string{true: "open", false: "closed"}[pr.state == "open"],
			"merged": pr.state == "merged", "head": map[string]any{"ref": pr.head, "label": pr.head, "sha": sha}, "base": map[string]any{"ref": pr.base},
		}
	}
}

func (f *stackForge) find(number string) *stackPR {
	for _, pr := range f.prs {
		if strconv.Itoa(pr.number) == number {
			return pr
		}
	}

	return nil
}

func (f *stackForge) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	path := r.URL.EscapedPath()
	if strings.HasSuffix(path, "/version") {
		_, _ = w.Write([]byte(`{"version":"11.0.1+gitea-1.22.0"}`))

		return
	}

	data, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)

		return
	}
	var body map[string]any
	_ = json.Unmarshal(data, &body)
	reply := func(status int, value any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(value)
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	rest, ok := strings.CutPrefix(path, f.prefix())
	if !ok {
		http.NotFound(w, r)

		return
	}
	rest = strings.Trim(rest, "/")
	number, tail, _ := strings.Cut(rest, "/")

	switch {
	case rest == "" && r.Method == http.MethodGet:
		head := r.URL.Query().Get("source_branch")
		if f.dialect == "github" {
			_, head, _ = strings.Cut(r.URL.Query().Get("head"), ":")
		}
		list := []map[string]any{}
		for i := len(f.prs) - 1; i >= 0; i-- {
			pr := f.prs[i]
			wantOpen := r.URL.Query().Get("state") == "open" || r.URL.Query().Get("state") == "opened"
			if (head != "" && pr.head != head) || (wantOpen && pr.state != "open") {
				continue
			}
			list = append(list, f.object(pr))
		}
		reply(http.StatusOK, list)
	case rest == "" && r.Method == http.MethodPost:
		headKey, baseKey, bodyKey := "head", "base", "body"
		if f.dialect == "gitlab" {
			headKey, baseKey, bodyKey = "source_branch", "target_branch", "description"
		}
		head, _ := body[headKey].(string)
		base, _ := body[baseKey].(string)
		text, _ := body[bodyKey].(string)
		if message, refused := f.fail[head]; refused {
			reply(http.StatusUnprocessableEntity, map[string]string{"message": message})

			return
		}
		pr := &stackPR{number: len(f.prs) + 1, head: head, base: base, state: "open", body: text}
		f.prs = append(f.prs, pr)
		f.log = append(f.log, "create "+head+">"+base)
		reply(http.StatusCreated, f.object(pr))
	case tail == "" && (r.Method == http.MethodGet):
		if pr := f.find(number); pr != nil {
			reply(http.StatusOK, f.object(pr))

			return
		}
		http.NotFound(w, r)
	case tail == "" && (r.Method == http.MethodPatch || r.Method == http.MethodPut):
		pr := f.find(number)
		if pr == nil {
			http.NotFound(w, r)

			return
		}
		baseKey, bodyKey := "base", "body"
		if f.dialect == "gitlab" {
			baseKey, bodyKey = "target_branch", "description"
		}
		if base, ok := body[baseKey].(string); ok {
			pr.base = base
			f.log = append(f.log, "retarget #"+number+">"+base)
		}
		if text, ok := body[bodyKey].(string); ok {
			pr.body = text
			f.log = append(f.log, "describe #"+number)
		}
		reply(http.StatusOK, f.object(pr))
	case tail == "reviews" || tail == "approvals":
		reply(http.StatusOK, []any{})
	default:
		http.NotFound(w, r)
	}
}

func (f *stackForge) changes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.log...)
}

func (f *stackForge) pull(number int) stackPR {
	f.mu.Lock()
	defer f.mu.Unlock()

	return *f.find(strconv.Itoa(number))
}

// land zet het request van head op gemerged, zoals de forge dat doet als iemand mergt.
func (f *stackForge) land(head string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, pr := range f.prs {
		if pr.head == head {
			pr.state = "merged"
		}
	}
}

// stackEnv is een repository met de keten agent/a, agent/b (op a) en agent/c (op b), en een forge in het dialect dialect.
type stackEnv struct {
	*worktreeEnv
	forge   *stackForge
	service *StackService
	// a, b en c zijn de worktrees van de agents.
	a, b, c string
	// bare is waar de pushes terechtkomen.
	bare string
}

func newStackEnv(t *testing.T, dialect, token string) *stackEnv {
	t.Helper()

	w := newWorktreeEnv(t)
	f := newStackForge(t, dialect)

	remote := "https://forge.example/o/r.git"
	bare := t.TempDir()
	if _, err := git.NewRunner().Read(context.Background(), bare, "init", "--bare", "-q", "."); err != nil {
		t.Fatal(err)
	}
	w.git("remote", "add", "origin", remote)
	w.git("config", "url."+bare+".pushInsteadOf", remote)

	forges := NewForgeService(w.workspace, ForgeOptions{Memory: &forgeMemory{}, HTTP: f.server.Client()})
	client := &forge.Client{HTTP: f.server.Client(), Token: token, UserAgent: "test"}
	target := &ciTarget{url: remote, hasToken: token != "", expires: time.Now().Add(time.Hour)}
	switch dialect {
	case "github":
		target.kind, target.adapter = forge.GitHub, &forge.GitHubAdapter{Client: client, API: f.server.URL, Owner: "o", Repo: "r"}
	case "gitlab":
		target.kind, target.adapter = forge.GitLab, &forge.GitLabAdapter{Client: client, API: f.server.URL, Project: "g/p"}
	default:
		target.kind, target.adapter = forge.Forgejo, &forge.ForgejoAdapter{Client: client, API: f.server.URL, Owner: "o", Repo: "r"}
	}
	forges.targets[remote] = target

	e := &stackEnv{worktreeEnv: w, forge: f, bare: bare, service: NewStackService(w.workspace, forges, w.service)}
	e.a = w.create("a")
	w.commitIn(e.a, "a.txt", "van a\n")
	var err error
	if e.b, err = w.service.Create(context.Background(), w.root, "b", "agent/a"); err != nil {
		t.Fatal(err)
	}
	w.commitIn(e.b, "b.txt", "van b\n")
	if e.c, err = w.service.Create(context.Background(), w.root, "c", "agent/b"); err != nil {
		t.Fatal(err)
	}
	w.commitIn(e.c, "c.txt", "van c\n")

	return e
}

func (e *stackEnv) plan(t *testing.T, path string) StackPlan {
	t.Helper()

	plan, err := e.service.StackPlan(context.Background(), e.root, path)
	if err != nil {
		t.Fatal(err)
	}

	return plan
}

var stackDialects = []string{"github", "gitlab", "forgejo"}

func TestAStackIsCreatedFromTheBottomUpWithTheParentAsBase(t *testing.T) {
	t.Parallel()

	for _, dialect := range stackDialects {
		t.Run(dialect, func(t *testing.T) {
			t.Parallel()

			e := newStackEnv(t, dialect, "geheim")
			plan := e.plan(t, e.c)

			if !plan.Supported || !plan.HasToken || plan.Main != "main" || len(plan.Blockers) != 0 || !strings.Contains(plan.Mode, "Ordinary") {
				t.Fatalf("plan = %+v", plan)
			}
			var got []string
			for _, step := range plan.Steps {
				got = append(got, step.Branch+">"+step.Base+" "+step.Action)
			}
			want := []string{"agent/a>main create", "agent/b>agent/a create", "agent/c>agent/b create"}
			if strings.Join(got, ", ") != strings.Join(want, ", ") {
				t.Fatalf("stappen = %v, wil %v", got, want)
			}
			if len(e.forge.changes()) != 0 {
				t.Fatalf("het plan veranderde iets op de forge: %v", e.forge.changes())
			}

			outcome, err := e.service.ApplyStack(context.Background(), e.root, e.c, plan.Key)
			if err != nil || outcome.Failed || len(outcome.Warnings) != 0 {
				t.Fatalf("ApplyStack = %+v, %v", outcome, err)
			}

			// Van onder naar boven aangemaakt, en daarna elke beschrijving bijgewerkt nu alle adressen er zijn.
			wantLog := []string{
				"create agent/a>main", "create agent/b>agent/a", "create agent/c>agent/b",
				"describe #1", "describe #2", "describe #3",
			}
			if log := e.forge.changes(); strings.Join(log, ", ") != strings.Join(wantLog, ", ") {
				t.Fatalf("de forge zag %v, wil %v", log, wantLog)
			}
			for _, branch := range []string{"agent/a", "agent/b", "agent/c"} {
				if out, err := git.NewRunner().Read(context.Background(), e.bare, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch); err != nil || len(out) == 0 {
					t.Errorf("%s staat niet op de remote", branch)
				}
			}

			// De beschrijving van het middelste request noemt de hele stapel met links, en wijst zichzelf aan.
			body := e.forge.pull(2).body
			for _, want := range []string{
				"stack of 3", "1. [agent/a](https://forge.example/o/r/pulls/1) (into `main`)",
				"2. **[agent/b](https://forge.example/o/r/pulls/2)** (into `agent/a`)", "3. [agent/c](https://forge.example/o/r/pulls/3) (into `agent/b`)",
			} {
				if !strings.Contains(body, want) {
					t.Errorf("de beschrijving mist %q:\n%s", want, body)
				}
			}
			if strings.Contains(e.forge.pull(1).body, "**[agent/b]") {
				t.Errorf("het onderste request wijst het middelste aan:\n%s", e.forge.pull(1).body)
			}
		})
	}
}

func TestWhenTheParentLandsTheNextBaseBecomesMain(t *testing.T) {
	t.Parallel()

	for _, dialect := range stackDialects {
		t.Run(dialect, func(t *testing.T) {
			t.Parallel()

			e := newStackEnv(t, dialect, "geheim")
			first := e.plan(t, e.c)
			if _, err := e.service.ApplyStack(context.Background(), e.root, e.c, first.Key); err != nil {
				t.Fatal(err)
			}
			before := len(e.forge.changes())

			// Niets is geland: een tweede keer laat alles staan.
			again := e.plan(t, e.c)
			for _, step := range again.Steps {
				if step.Action != StackKeep {
					t.Errorf("%s: %s, wil keep", step.Branch, step.Action)
				}
			}

			e.forge.land("agent/a")
			plan := e.plan(t, e.c)
			var got []string
			for _, step := range plan.Steps {
				got = append(got, step.Branch+" "+step.Action+">"+step.Base)
			}
			want := []string{"agent/a landed>main", "agent/b retarget>main", "agent/c keep>agent/b"}
			if strings.Join(got, ", ") != strings.Join(want, ", ") {
				t.Fatalf("stappen = %v, wil %v", got, want)
			}

			outcome, err := e.service.ApplyStack(context.Background(), e.root, e.c, plan.Key)
			if err != nil || outcome.Failed {
				t.Fatalf("ApplyStack = %+v, %v", outcome, err)
			}
			if log := e.forge.changes()[before:]; len(log) != 1 || log[0] != "retarget #2>main" {
				t.Errorf("de forge zag %v, wil alleen retarget #2>main", log)
			}
			if pull := e.forge.pull(3); pull.base != "agent/b" {
				t.Errorf("het bovenste request kreeg basis %q, wil agent/b", pull.base)
			}
		})
	}
}

func TestAFailureInTheMiddleStopsAndNamesWhatIsLeft(t *testing.T) {
	t.Parallel()

	for _, dialect := range stackDialects {
		t.Run(dialect, func(t *testing.T) {
			t.Parallel()

			e := newStackEnv(t, dialect, "geheim")
			e.forge.fail["agent/b"] = "Base does not exist"
			plan := e.plan(t, e.c)

			outcome, err := e.service.ApplyStack(context.Background(), e.root, e.c, plan.Key)
			if err != nil || !outcome.Failed {
				t.Fatalf("ApplyStack = %+v, %v", outcome, err)
			}

			var statuses []string
			for _, step := range outcome.Steps {
				statuses = append(statuses, step.Branch+" "+step.Status)
			}
			if want := "agent/a done, agent/b failed, agent/c skipped"; strings.Join(statuses, ", ") != want {
				t.Errorf("uitkomst = %q, wil %q", strings.Join(statuses, ", "), want)
			}
			if reason := outcome.Steps[1].Detail; !strings.Contains(reason, "Base does not exist") {
				t.Errorf("de reden van de forge ontbreekt: %q", reason)
			}
			for _, want := range []string{"agent/a (#1)", "still open", "Stopped at agent/b", "Not started: agent/c", "removes nothing"} {
				if !strings.Contains(outcome.Message, want) {
					t.Errorf("de melding mist %q: %s", want, outcome.Message)
				}
			}

			// Alleen het onderste request is gemaakt; er is niets beschreven, omgezet of weggehaald.
			if log := e.forge.changes(); len(log) != 1 || log[0] != "create agent/a>main" {
				t.Errorf("de forge zag %v", log)
			}
		})
	}
}

func TestApplyRefusesAChangedStackAndMissingAccess(t *testing.T) {
	t.Parallel()

	e := newStackEnv(t, "forgejo", "geheim")
	plan := e.plan(t, e.c)

	if _, err := e.service.ApplyStack(context.Background(), e.root, e.c, "iets anders"); err == nil {
		t.Error("een verouderde sleutel werd aangenomen")
	}

	none := newStackEnv(t, "forgejo", "")
	_, err := none.service.ApplyStack(context.Background(), none.root, none.c, none.plan(t, none.c).Key)
	var failure *Error
	if !errors.As(err, &failure) || failure.Code != CodeForgeNoToken {
		t.Errorf("zonder token: %v", err)
	}
	if len(none.forge.changes()) != 0 {
		t.Errorf("zonder token ging er toch iets naar de forge: %v", none.forge.changes())
	}
	if plan.Key == "" {
		t.Error("het plan heeft geen sleutel")
	}
}

func TestABranchWithoutAParentIsNoStack(t *testing.T) {
	t.Parallel()

	e := newStackEnv(t, "forgejo", "geheim")

	plan := e.plan(t, e.a)
	if len(plan.Blockers) == 0 || len(plan.Steps) != 0 {
		t.Errorf("plan = %+v", plan)
	}
	if _, err := e.service.ApplyStack(context.Background(), e.root, e.a, plan.Key); err == nil {
		t.Error("ApplyStack op een branch zonder keten")
	}
}

func TestAnExistingRequestKeepsItsDescription(t *testing.T) {
	t.Parallel()

	e := newStackEnv(t, "forgejo", "geheim")
	e.forge.prs = append(e.forge.prs, &stackPR{number: 1, head: "agent/a", base: "main", state: "open", body: "Eigen tekst"})

	plan := e.plan(t, e.c)
	if plan.Steps[0].Action != StackKeep || plan.Steps[1].Action != StackCreate {
		t.Fatalf("stappen = %+v", plan.Steps)
	}
	if _, err := e.service.ApplyStack(context.Background(), e.root, e.c, plan.Key); err != nil {
		t.Fatal(err)
	}

	if body := e.forge.pull(1).body; body != "Eigen tekst" {
		t.Errorf("de beschrijving van een bestaand request is overschreven: %q", body)
	}
	// De nieuwe requests noemen het bestaande wel, met zijn adres.
	if body := e.forge.pull(2).body; !strings.Contains(body, "[agent/a](https://forge.example/o/r/pulls/1)") {
		t.Errorf("het bestaande request staat niet in de stapel:\n%s", body)
	}
}

func TestAForgeThatCannotRetargetSaysSo(t *testing.T) {
	t.Parallel()

	e := newStackEnv(t, "forgejo", "geheim")
	first := e.plan(t, e.c)
	if _, err := e.service.ApplyStack(context.Background(), e.root, e.c, first.Key); err != nil {
		t.Fatal(err)
	}
	e.forge.land("agent/a")

	// Een adapter zonder RequestRetargeter: alleen lezen en maken.
	target := e.service.forges.targets["https://forge.example/o/r.git"]
	target.adapter = readOnlyStackAdapter{target.adapter.(interface {
		forge.PullRequester
		forge.RequestReader
	})}

	plan := e.plan(t, e.c)
	if plan.Steps[1].Action != StackManual || !strings.Contains(plan.Steps[1].Note, "cannot change the base") {
		t.Errorf("stap = %+v", plan.Steps[1])
	}
}

// readOnlyStackAdapter kan requests lezen en maken, maar niet omzetten of beschrijven.
type readOnlyStackAdapter struct {
	inner interface {
		forge.PullRequester
		forge.RequestReader
	}
}

func (r readOnlyStackAdapter) CIStatus(ctx context.Context, sha string) (forge.CIState, error) {
	return r.inner.CIStatus(ctx, sha)
}

func (r readOnlyStackAdapter) CreatePullRequest(ctx context.Context, req forge.PullRequestRequest) (forge.PullRequest, error) {
	return r.inner.CreatePullRequest(ctx, req)
}

func (r readOnlyStackAdapter) FindPullRequest(ctx context.Context, req forge.PullRequestRequest) (forge.PullRequest, bool, error) {
	return r.inner.FindPullRequest(ctx, req)
}

func (r readOnlyStackAdapter) ReadPullRequest(ctx context.Context, head string) (forge.RequestStatus, bool, error) {
	return r.inner.ReadPullRequest(ctx, head)
}
