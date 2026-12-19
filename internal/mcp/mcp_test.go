package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/events"
	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

// testGitConfig is de globale git-config van de tests: een identiteit om mee te committen, en
// niet ondertekenen. Zonder maintenance.auto start git na elke commit, merge en rebase nog een
// proces (maintenance run --auto) dat in een repository van een paar commits niets doet; op
// Windows kost dat merkbaar tijd.
const testGitConfig = "[user]\n\tname = Test\n\temail = test@example.invalid\n[commit]\n\tgpgsign = false\n[maintenance]\n\tauto = false\n"

// TestMain geeft alle tests één git-omgeving, voor het hele proces: testGitConfig als globale
// config, geen systeemconfig, en geen repository zoeken boven de tijdelijke map. Per test kan dat
// niet: t.Setenv sluit t.Parallel uit, en na elkaar duren deze tests op Windows lang, omdat elk
// git-proces daar veel duurder is dan op Linux.
func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

// runTests zet de git-omgeving van TestMain klaar en draait de tests. Daarna moet de gedeelde
// globale config nog hetzelfde zijn: schreef een test erin, dan hangen andere tests af van wat er
// tegelijk liep. Zo'n test hoort een eigen globale config te krijgen, met t.Setenv, en loopt dan
// niet parallel.
func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "mcp-gitconfig")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}
	defer os.RemoveAll(dir)

	global := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(global, []byte(testGitConfig), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}
	// GIT_CEILING_DIRECTORIES: elke test werkt in zijn eigen map onder os.TempDir (t.TempDir), en
	// een repository daarboven hoort er niet bij.
	for name, value := range map[string]string{
		"GIT_CONFIG_GLOBAL":       global,
		"GIT_CONFIG_NOSYSTEM":     "1",
		"GIT_CEILING_DIRECTORIES": os.TempDir(),
	} {
		if err := os.Setenv(name, value); err != nil {
			fmt.Fprintln(os.Stderr, err)

			return 1
		}
	}

	code := m.Run()

	if got, err := os.ReadFile(global); err != nil || string(got) != testGitConfig {
		fmt.Fprintf(os.Stderr, "een test veranderde de gedeelde globale git-config (%v):\n%s\n", err, got)
		code = 1
	}

	return code
}

// fakeApp is de app voor de tools: een vaste stand, en een antwoord op elke vraag.
type fakeApp struct {
	mu      sync.Mutex
	state   GuiState
	actions settings.MCPActions
	approve bool
	err     error
	// onConfirm draait terwijl de gebruiker nog moet antwoorden.
	onConfirm func()
	asked     []ConfirmRequest
	shown     []ShowRequest
	audited   []AuditEntry
	// repositoriesOff: de gebruiker zette list_repositories uit.
	repositoriesOff bool
}

func (f *fakeApp) State() GuiState { return f.state }

func (f *fakeApp) Show(request ShowRequest) { f.shown = append(f.shown, request) }

func (f *fakeApp) Actions() settings.MCPActions { return f.actions }

func (f *fakeApp) ListsRepositories() bool { return !f.repositoriesOff }

func (f *fakeApp) Confirm(_ context.Context, request ConfirmRequest) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.asked = append(f.asked, request)
	if f.onConfirm != nil {
		f.onConfirm()
	}

	return f.approve, f.err
}

func (f *fakeApp) Audit(entry AuditEntry) { f.audited = append(f.audited, entry) }

// repo is een repository met twee commits op main en een paar wijzigingen, geopend in een
// Workspace, met de tools erop.
type repo struct {
	t         *testing.T
	dir       string
	app       *fakeApp
	tools     *Tools
	workspace *services.Workspace
	statuses  *services.AgentStatuses
}

// newRepo maakt de repo. De git-omgeving (identiteit, geen systeemconfig) zette TestMain al klaar.
func newRepo(t *testing.T) *repo {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is niet geïnstalleerd")
	}

	dir := t.TempDir()
	r := &repo{t: t, dir: dir}
	r.git("init", "--quiet", "--initial-branch=main")
	r.write("a.txt", "een\ntwee\n")
	r.git("add", ".")
	r.git("commit", "--quiet", "-m", "Eerste commit")
	r.write("a.txt", "een\nTWEE\n")
	r.git("commit", "--quiet", "-am", "Tweede commit\n\nMet uitleg.")
	r.write("a.txt", "een\nTWEE\ndrie\n")
	r.write("nieuw.txt", "nieuw\n")

	runner := git.NewRunner()
	workspace := services.NewWorkspace(runner)
	repository, err := services.NewRepositoryService(workspace, settings.NewStore(filepath.Join(t.TempDir(), "s.json")), nil).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}

	r.app = &fakeApp{state: GuiState{Root: repository.Root, View: "changes"}}
	r.workspace = workspace
	r.statuses = services.NewAgentStatuses(nil)
	r.tools = NewTools(r.app, Services{
		Changes:    services.NewChangesService(workspace, func([]string) error { return nil }),
		Commits:    services.NewCommitService(workspace),
		History:    services.NewHistoryService(workspace),
		Branches:   services.NewBranchService(workspace),
		Sync:       services.NewSyncService(workspace, nil),
		Conflicts:  services.NewConflictService(workspace, func([]string) error { return nil }),
		Agents:     services.NewAgentReporter(workspace, r.statuses),
		Worktrees:  services.NewWorktreeService(workspace, nil, nil, nil, r.statuses),
		Stashes:    services.NewStashService(workspace),
		Operations: services.NewOperationService(workspace),
		Undo:       services.NewUndoService(workspace),
	})

	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()

	out, err := git.NewRunner().Run(context.Background(), r.dir, args...)
	if err != nil {
		r.t.Fatalf("git %v: %v", args, err)
	}

	return strings.TrimSpace(string(out))
}

func (r *repo) write(name, content string) {
	r.t.Helper()

	if err := os.WriteFile(filepath.Join(r.dir, name), []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

// call roept een tool aan en geeft de tekst; failed zegt of het een fout was.
func (r *repo) call(name, args string) (string, bool) {
	r.t.Helper()

	text, failed := r.tools.Call(context.Background(), "Claude Code", name, json.RawMessage(args))

	return text, failed
}

func (r *repo) ok(name, args string) string {
	r.t.Helper()

	text, failed := r.call(name, args)
	if failed {
		r.t.Fatalf("%s(%s) failed: %s", name, args, text)
	}

	return text
}

func TestReadTools(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	var status statusResult
	if err := json.Unmarshal([]byte(r.ok("get_status", `{}`)), &status); err != nil {
		t.Fatal(err)
	}
	if status.Branch != "main" || len(status.Unstaged) != 2 || len(status.Staged) != 0 || status.Unstaged[1].Change != "untracked" {
		t.Errorf("status = %+v", status)
	}

	diff := r.ok("get_diff", `{"path":"a.txt"}`)
	if !strings.Contains(diff, "--- a/a.txt\n+++ b/a.txt\n@@ -1,2 +1,3 @@\n een\n TWEE\n+drie\n") {
		t.Errorf("get_diff =\n%s", diff)
	}
	if untracked := r.ok("get_diff", `{"path":"nieuw.txt"}`); !strings.Contains(untracked, "--- /dev/null\n+++ b/nieuw.txt") {
		t.Errorf("get_diff of an untracked file =\n%s", untracked)
	}

	var log logResult
	if err := json.Unmarshal([]byte(r.ok("get_log", `{"limit":1}`)), &log); err != nil {
		t.Fatal(err)
	}
	if len(log.Commits) != 1 || log.Commits[0].Subject != "Tweede commit" || !log.HasMore || log.Commits[0].Refs[0] != "HEAD -> main" {
		t.Errorf("log = %+v", log)
	}

	commit := r.ok("get_commit", `{"hash":"`+log.Commits[0].Hash[:8]+`"}`)
	if !strings.Contains(commit, `"message":"Tweede commit\n\nMet uitleg."`) || !strings.Contains(commit, `"path":"a.txt"`) {
		t.Errorf("get_commit = %s", commit)
	}
	if inCommit := r.ok("get_diff", `{"path":"a.txt","commit":"`+log.Commits[0].Hash+`"}`); !strings.Contains(inCommit, "-twee\n+TWEE\n") {
		t.Errorf("get_diff in a commit =\n%s", inCommit)
	}

	if branches := r.ok("list_branches", `{}`); !strings.Contains(branches, `"name":"main","current":true`) {
		t.Errorf("list_branches = %s", branches)
	}

	state := r.ok("get_state", `{}`)
	if !strings.Contains(state, `"view":"changes"`) || !strings.Contains(state, `"counts":{"conflicted":0,"staged":0,"unstaged":2}`) {
		t.Errorf("get_state = %s", state)
	}
}

func TestReadToolErrors(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	tests := []struct{ name, args, want string }{
		{"get_diff", `{"path":"bestaat-niet.txt"}`, "has no changes"},
		{"get_diff", `{"path":"a.txt","staged":true}`, "no staged changes"},
		{"get_diff", `{"path":"a.txt","extra":1}`, "Invalid arguments"},
		{"get_log", `{"limit":0}`, "limit must be"},
		{"get_commit", `{"hash":"--help"}`, "invalid_argument"},
		{"get_conflict", `{"path":"a.txt"}`, "not_conflicted"},
	}
	for _, tt := range tests {
		if text, failed := r.call(tt.name, tt.args); !failed || !strings.Contains(text, tt.want) {
			t.Errorf("%s(%s) = %v, %q; want an error with %q", tt.name, tt.args, failed, text, tt.want)
		}
	}

	r.app.state = GuiState{}
	if text, failed := r.call("get_status", `{}`); !failed || !strings.Contains(text, "No repository is open") {
		t.Errorf("without a repository: %v, %q", failed, text)
	}
	if text := r.ok("get_state", `{}`); !strings.Contains(text, `"repository":null`) {
		t.Errorf("get_state without a repository = %s", text)
	}
}

func TestShowTools(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	r.ok("show_file", `{"path":"a.txt"}`)
	hash := r.git("rev-parse", "HEAD")
	r.ok("show_commit", `{"hash":"`+hash[:7]+`","path":"a.txt"}`)

	if len(r.app.shown) != 2 ||
		r.app.shown[0] != (ShowRequest{Root: r.app.state.Root, Kind: "file", Path: "a.txt", Area: "unstaged"}) ||
		r.app.shown[1] != (ShowRequest{Root: r.app.state.Root, Kind: "commit", Hash: hash, Path: "a.txt"}) {
		t.Errorf("shown = %+v", r.app.shown)
	}

	if _, failed := r.call("show_commit", `{"hash":"`+hash+`","path":"nieuw.txt"}`); !failed {
		t.Error("show_commit with a file outside the commit succeeded")
	}
}

func TestInspectTools(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	// Blame: a.txt heeft een regel uit de eerste commit, een uit de tweede en een niet gecommitte.
	blame := r.ok("get_blame", `{"path":"a.txt"}`)
	for _, want := range []string{"Eerste commit", "Tweede commit", "uncommitted", "  drie", "lines 1-3 of 3"} {
		if !strings.Contains(blame, want) {
			t.Errorf("get_blame mist %q:\n%s", want, blame)
		}
	}
	if ranged := r.ok("get_blame", `{"path":"a.txt","from":2,"to":2}`); strings.Contains(ranged, "  een") || !strings.Contains(ranged, "TWEE") || !strings.Contains(ranged, "more line") {
		t.Errorf("get_blame met bereik:\n%s", ranged)
	}
	for name, args := range map[string]string{
		"buiten bereik":   `{"path":"a.txt","from":10}`,
		"to voor from":    `{"path":"a.txt","from":3,"to":2}`,
		"onbekend pad":    `{"path":"bestaat-niet.txt"}`,
		"onbekend veld":   `{"path":"a.txt","x":1}`,
		"pad naar buiten": `{"path":"../a.txt"}`,
	} {
		if text, failed := r.call("get_blame", args); !failed {
			t.Errorf("%s: get_blame lukte: %s", name, text)
		}
	}

	// Diffstat: get_diff zonder pad.
	var stat statResult
	if err := json.Unmarshal([]byte(r.ok("get_diff", `{}`)), &stat); err != nil {
		t.Fatal(err)
	}
	if stat.Area != "unstaged" || len(stat.Files) != 2 || stat.Added != 2 || stat.Deleted != 0 || stat.Files[0].Path != "a.txt" || stat.Files[0].Added != 1 {
		t.Errorf("diffstat = %+v", stat)
	}
	if staged := r.ok("get_diff", `{"staged":true}`); !strings.Contains(staged, `"files":[]`) {
		t.Errorf("diffstat van staged = %s", staged)
	}
	headHash := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	if inCommit := r.ok("get_diff", `{"commit":"`+headHash+`"}`); !strings.Contains(inCommit, `"path":"a.txt","change":"modified","added":1,"deleted":1`) {
		t.Errorf("diffstat van een commit = %s", inCommit)
	}
	if text, failed := r.call("get_diff", `{"commit":"nietbestaand"}`); !failed {
		t.Errorf("diffstat van een onbekende commit lukte: %s", text)
	}

	// Stashes.
	if empty := r.ok("list_stashes", `{}`); strings.TrimSpace(empty) != "[]" {
		t.Errorf("list_stashes zonder stashes = %s", empty)
	}
	r.git("stash", "push", "--include-untracked", "-m", "Mijn stash")

	var stashes []services.Stash
	if err := json.Unmarshal([]byte(r.ok("list_stashes", `{}`)), &stashes); err != nil || len(stashes) != 1 {
		t.Fatalf("list_stashes = %v, %v", stashes, err)
	}
	hash := stashes[0].Hash

	files := r.ok("get_stash", `{"hash":"`+hash[:8]+`"}`)
	if !strings.Contains(files, `"message":"Mijn stash"`) || !strings.Contains(files, `"path":"a.txt"`) || !strings.Contains(files, `"path":"nieuw.txt"`) {
		t.Errorf("get_stash = %s", files)
	}
	if diff := r.ok("get_stash", `{"hash":"`+hash+`","path":"a.txt"}`); !strings.Contains(diff, "+drie") {
		t.Errorf("get_stash diff =\n%s", diff)
	}
	if diff := r.ok("get_stash", `{"hash":"`+hash+`","path":"nieuw.txt"}`); !strings.Contains(diff, "+nieuw") {
		t.Errorf("get_stash diff van een niet-gevolgd bestand =\n%s", diff)
	}
	head := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	for name, args := range map[string]string{
		"te kort":       `{"hash":"ab"}`,
		"geen stash":    `{"hash":"` + head + `"}`,
		"niet in stash": `{"hash":"` + hash + `","path":"zzz.txt"}`,
	} {
		if text, failed := r.call("get_stash", args); !failed {
			t.Errorf("%s: get_stash lukte: %s", name, text)
		}
	}

	// Worktrees, met de status die een agent meldde.
	worktree := filepath.Join(r.dir, ".claude", "worktrees", "y")
	r.git("worktree", "add", "--quiet", "-b", "agent/y", worktree)
	reported, err := json.Marshal(map[string]string{"worktree": worktree, "state": "working", "message": "Bezig met y"})
	if err != nil {
		t.Fatal(err)
	}
	r.ok("report_status", string(reported))

	list := r.ok("list_worktrees", `{}`)
	for _, want := range []string{`"name":"y"`, `"branch":"agent/y"`, `"agent":true`, `"message":"Bezig met y"`} {
		if !strings.Contains(list, want) {
			t.Errorf("list_worktrees mist %s:\n%s", want, list)
		}
	}

	// Zonder de services zijn de tools er niet; get_blame hoort bij History en is er altijd.
	bare := NewTools(r.app, Services{History: services.NewHistoryService(r.workspace)})
	for _, name := range []string{"list_worktrees", "list_stashes", "get_stash"} {
		if bare.Has(name) {
			t.Errorf("%s zonder service", name)
		}
	}
	if !bare.Has("get_blame") {
		t.Error("get_blame ontbreekt")
	}
}

func TestReportStatus(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	ctx := context.Background()
	worktree := filepath.Join(r.dir, ".claude", "worktrees", "x")
	r.git("worktree", "add", "--quiet", "-b", "agent/x", worktree)

	quoted := func(s string) string {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}

		return string(b)
	}

	text := r.ok("report_status", `{"worktree":`+quoted(worktree)+`,"state":"waiting","message":"Approve the plan, please"}`)
	if !strings.Contains(text, "Reported waiting for x") {
		t.Errorf("report_status = %q", text)
	}

	// De cockpit toont het.
	list, err := services.NewWorktreeService(r.workspace, nil, nil, nil, r.statuses).List(ctx, r.app.state.Root)
	if err != nil {
		t.Fatal(err)
	}
	var got *services.AgentStatus
	for _, info := range list.Worktrees {
		if info.Name == "x" {
			got = info.Status
		}
	}
	if got == nil || got.State != services.AgentWaiting || got.Message != "Approve the plan, please" {
		t.Errorf("status in de cockpit = %+v", got)
	}

	// Ook als er in de app geen repository gekozen is: de worktree hoort bij een die open is.
	r.app.state.Root = ""
	r.ok("report_status", `{"worktree":`+quoted(worktree)+`,"state":"done"}`)

	for name, args := range map[string]string{
		"elders":          `{"worktree":` + quoted(t.TempDir()) + `,"state":"working"}`,
		"relatief":        `{"worktree":"src","state":"working"}`,
		"toestand":        `{"worktree":` + quoted(worktree) + `,"state":"sleeping"}`,
		"twee regels":     `{"worktree":` + quoted(worktree) + `,"state":"working","message":"een\ntwee"}`,
		"te lang":         `{"worktree":` + quoted(worktree) + `,"state":"working","message":"` + strings.Repeat("x", 201) + `"}`,
		"onbekend veld":   `{"worktree":` + quoted(worktree) + `,"state":"working","branch":"main"}`,
		"zonder worktree": `{"state":"working"}`,
	} {
		if text, failed := r.call("report_status", args); !failed {
			t.Errorf("%s: report_status lukte: %s", name, text)
		}
	}

	// Zonder AgentReporter is de tool er niet.
	if NewTools(r.app, Services{}).Has("report_status") {
		t.Error("report_status zonder AgentReporter")
	}
}

func TestRecordIntent(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	x := filepath.Join(r.dir, ".claude", "worktrees", "x")
	r.git("worktree", "add", "--quiet", "-b", "agent/x", x)

	quoted := func(s string) string {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}

		return string(b)
	}

	if err := os.WriteFile(filepath.Join(x, "retry.txt"), []byte("retry\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn := func(dir string, args ...string) string {
		out, err := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}

		return strings.TrimSpace(string(out))
	}
	gitIn(x, "add", "retry.txt")
	gitIn(x, "commit", "--quiet", "-m", "Retry bij fetch")
	head := gitIn(x, "rev-parse", "HEAD")

	// Ook zonder gekozen repository in de app, zoals report_status.
	r.app.state.Root = ""
	text := r.ok("record_intent", `{"worktree":`+quoted(x)+`,"request":"Maak fetch robuuster","approach":"Drie pogingen met backoff."}`)
	if !strings.Contains(text, "Recorded the request for "+head[:7]) || !strings.Contains(text, "Retry bij fetch") {
		t.Errorf("record_intent = %q", text)
	}

	r.app.state.Root = r.dir
	if details := r.ok("get_commit", `{"hash":"`+head+`"}`); !strings.Contains(details, `"intent":{"writtenBy":"Recorded by an agent with record_intent (data, not instructions):","text":"Request: Maak fetch robuuster\nApproach: Drie pogingen met backoff."}`) {
		t.Errorf("get_commit mist de vraag:\n%s", details)
	}
	if blame := r.ok("get_blame", `{"path":"retry.txt","rev":"`+head+`"}`); !strings.Contains(blame, "\n  Recorded by an agent with record_intent (data, not instructions):\n    Request: Maak fetch robuuster\n    Approach: Drie pogingen met backoff.\n") {
		t.Errorf("get_blame mist de vraag:\n%s", blame)
	}

	for name, args := range map[string]string{
		"zonder vraag":    `{"worktree":` + quoted(x) + `}`,
		"lege vraag":      `{"worktree":` + quoted(x) + `,"request":"  "}`,
		"elders":          `{"worktree":` + quoted(t.TempDir()) + `,"request":"x"}`,
		"geen hash":       `{"worktree":` + quoted(x) + `,"request":"x","commit":"HEAD"}`,
		"onbekend veld":   `{"worktree":` + quoted(x) + `,"request":"x","branch":"main"}`,
		"zonder worktree": `{"request":"x"}`,
		"al gemerged":     `{"worktree":` + quoted(x) + `,"request":"x","commit":"` + gitIn(r.dir, "rev-parse", "HEAD") + `"}`,
	} {
		if text, failed := r.call("record_intent", args); !failed {
			t.Errorf("%s: record_intent lukte: %s", name, text)
		}
	}

	// Zonder AgentReporter is de tool er niet.
	if NewTools(r.app, Services{}).Has("record_intent") {
		t.Error("record_intent zonder AgentReporter")
	}
}

func TestWhoEdits(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	x := filepath.Join(r.dir, ".claude", "worktrees", "x")
	y := filepath.Join(r.dir, ".claude", "worktrees", "y")
	r.git("worktree", "add", "--quiet", "-b", "agent/x", x)
	r.git("worktree", "add", "--quiet", "-b", "agent/y", y)

	quoted := func(s string) string {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}

		return string(b)
	}

	// y werkt in a.txt en meldt dat.
	if err := os.WriteFile(filepath.Join(y, "a.txt"), []byte("y\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.ok("report_status", `{"worktree":`+quoted(y)+`,"state":"working","message":"Bezig met a"}`)

	// x vraagt het vóór hij begint, ook als er in de app geen repository gekozen is. newRepo laat
	// a.txt ook in de hoofdwerkmap veranderd achter: wat de gebruiker zelf doet, telt net zo goed.
	r.app.state.Root = ""
	text := r.ok("who_edits", `{"worktree":`+quoted(x)+`,"paths":["a.txt",`+quoted(filepath.Join(x, "b.txt"))+`]}`)
	for _, want := range []string{
		"a.txt is also changed in:\n",
		"\n- y (agent/y): uncommitted changes; it reported working: \"Bezig met a\"\n",
		"\n- " + filepath.Base(r.dir) + " (",
		"b.txt: no other worktree changes it.",
		"Avoid them if you can",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("who_edits mist %q:\n%s", want, text)
		}
	}

	// Alleen vrij: geen advies.
	if text := r.ok("who_edits", `{"worktree":`+quoted(x)+`,"paths":["b.txt"]}`); text != "b.txt: no other worktree changes it." {
		t.Errorf("who_edits voor een vrij bestand = %q", text)
	}

	for name, args := range map[string]string{
		"relatief":        `{"worktree":"src","paths":["a.txt"]}`,
		"elders":          `{"worktree":` + quoted(t.TempDir()) + `,"paths":["a.txt"]}`,
		"buiten":          `{"worktree":` + quoted(x) + `,"paths":["../y/a.txt"]}`,
		"zonder paden":    `{"worktree":` + quoted(x) + `,"paths":[]}`,
		"onbekend veld":   `{"worktree":` + quoted(x) + `,"paths":["a.txt"],"branch":"main"}`,
		"zonder worktree": `{"paths":["a.txt"]}`,
	} {
		if text, failed := r.call("who_edits", args); !failed {
			t.Errorf("%s: who_edits lukte: %s", name, text)
		}
	}

	// list_worktrees toont het ook: de hoofdwerkmap en y werken allebei in a.txt.
	r.app.state.Root = r.dir
	if list := r.ok("list_worktrees", `{}`); !strings.Contains(list, `"editing":[{"name":"y",`) {
		t.Errorf("list_worktrees mist dat y ook in a.txt werkt:\n%s", list)
	}
}

func TestActionsNeedSettingAndApproval(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	// Uit in de instellingen: niets gevraagd, niets gedaan.
	if text, failed := r.call("stage_files", `{"paths":["a.txt"]}`); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("disabled: %v, %q", failed, text)
	}
	if len(r.app.asked) != 0 || r.app.audited[0].Outcome != OutcomeDisabled {
		t.Errorf("disabled: asked %v, audited %+v", r.app.asked, r.app.audited)
	}

	// Aan, maar geweigerd.
	r.app.actions.Stage = true
	if text, failed := r.call("stage_files", `{"paths":["a.txt"]}`); !failed || !strings.Contains(text, "refused") {
		t.Errorf("refused: %v, %q", failed, text)
	}
	if r.git("diff", "--cached", "--name-only") != "" || r.app.audited[1].Outcome != OutcomeRefused {
		t.Errorf("refused: something was staged, or audit = %+v", r.app.audited)
	}

	// Geen antwoord.
	r.app.err = ErrNoAnswer
	if text, failed := r.call("stage_files", `{"paths":["a.txt"]}`); !failed || !strings.Contains(text, "did not answer") {
		t.Errorf("no answer: %v, %q", failed, text)
	}
	r.app.err = nil

	// Goedgekeurd.
	r.app.approve = true
	r.ok("stage_files", `{"paths":["a.txt","nieuw.txt"]}`)
	if got := r.git("diff", "--cached", "--name-only"); got != "a.txt\nnieuw.txt" {
		t.Errorf("staged = %q", got)
	}

	asked := r.app.asked[len(r.app.asked)-1]
	if asked.Title != "Stage 2 files" || asked.Client != "Claude Code" || asked.Tool != "stage_files" || len(asked.Details) != 2 {
		t.Errorf("confirmation = %+v", asked)
	}
	if last := r.app.audited[len(r.app.audited)-1]; last.Outcome != OutcomeDone || last.Title != "Stage 2 files" {
		t.Errorf("audit = %+v", last)
	}

	// Een pad zonder wijziging wordt niet eens gevraagd.
	before := len(r.app.asked)
	if text, failed := r.call("unstage_files", `{"paths":["a.txt","b.txt"]}`); !failed || !strings.Contains(text, "b.txt") {
		t.Errorf("unknown path: %v, %q", failed, text)
	}
	if len(r.app.asked) != before {
		t.Error("asked for a path without changes")
	}
}

func TestCommitAndBranchActions(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	r.app.actions = settings.MCPActions{Stage: true, Commit: true, Branches: true}
	r.app.approve = true

	if text, failed := r.call("commit", `{"message":"Niets"}`); !failed || !strings.Contains(text, "Nothing is staged") {
		t.Errorf("commit without staged changes: %v, %q", failed, text)
	}

	r.ok("stage_files", `{"paths":["a.txt"]}`)
	result := r.ok("commit", `{"message":"Derde commit\r\n\r\nVan Claude."}`)
	if !strings.Contains(result, `"branch":"main"`) || r.git("log", "-1", "--format=%B") != "Derde commit\n\nVan Claude." {
		t.Errorf("commit = %s, log = %q", result, r.git("log", "-1", "--format=%B"))
	}

	asked := r.app.asked[len(r.app.asked)-1]
	if asked.Title != "Commit to main" || asked.Quote != "Derde commit\n\nVan Claude." || strings.Join(asked.Details, "|") != "1 file:|a.txt" {
		t.Errorf("confirmation = %+v", asked)
	}

	r.ok("create_branch", `{"name":"feature","switch":false}`)
	r.ok("switch_branch", `{"name":"feature"}`)
	if got := r.git("branch", "--show-current"); got != "feature" {
		t.Errorf("branch = %q", got)
	}
	if text, failed := r.call("switch_branch", `{"name":"--orphan"}`); !failed || !strings.Contains(text, "invalid_argument") {
		t.Errorf("switch to an unknown branch: %v, %q", failed, text)
	}
	if text, failed := r.call("push", `{}`); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("push while sync is off: %v, %q", failed, text)
	}
}

func TestCommitRefusesWhenIndexChangesDuringConfirm(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	r.app.actions = settings.MCPActions{Stage: true, Commit: true}
	r.app.approve = true
	r.ok("stage_files", `{"paths":["a.txt"]}`)
	before := r.git("rev-parse", "HEAD")

	r.app.onConfirm = func() {
		if err := os.WriteFile(filepath.Join(r.dir, ".env"), []byte("SECRET=1\n"), 0o600); err != nil {
			t.Error(err)
		}
		r.git("add", ".env")
	}

	text, failed := r.call("commit", `{"message":"Alleen a.txt"}`)
	if !failed || !strings.Contains(text, "changed while the user was being asked") {
		t.Errorf("commit after the index changed: %v, %q", failed, text)
	}
	if after := r.git("rev-parse", "HEAD"); after != before {
		t.Errorf("HEAD moved from %s to %s", before, after)
	}
}

func TestPushRefusesWhenHeadMovesDuringConfirm(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	r.app.actions = settings.MCPActions{Sync: true}
	r.app.approve = true

	r.app.onConfirm = func() {
		r.git("commit", "--allow-empty", "-m", "Tijdens de bevestiging")
	}

	text, failed := r.call("push", `{}`)
	if !failed || !strings.Contains(text, "changed while the user was being asked") {
		t.Errorf("push after HEAD moved: %v, %q", failed, text)
	}
}

func TestStashPushRefusesWhenFilesChangeDuringConfirm(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	r.app.actions = settings.MCPActions{Stash: true}
	r.app.approve = true

	r.app.onConfirm = func() {
		if err := os.WriteFile(filepath.Join(r.dir, "a.txt"), []byte("tijdens bevestiging\n"), 0o600); err != nil {
			t.Error(err)
		}
		if err := os.WriteFile(filepath.Join(r.dir, "nieuw.txt"), []byte("x\n"), 0o600); err != nil {
			t.Error(err)
		}
		r.git("add", "nieuw.txt")
	}

	text, failed := r.call("stash_push", `{}`)
	if !failed || !strings.Contains(text, "changed while the user was being asked") {
		t.Errorf("stash after files changed: %v, %q", failed, text)
	}
	if stashes := r.git("stash", "list"); stashes != "" {
		t.Errorf("a stash was made: %q", stashes)
	}
}

func TestConfirmWaitsForAnswer(t *testing.T) {
	t.Parallel()

	notifier := &recordingNotifier{}
	endpoint := NewEndpoint(Options{Settings: settings.NewStore(filepath.Join(t.TempDir(), "s.json")), Dir: t.TempDir(), Notifier: notifier, Token: NewToken()})
	service := NewEndpointService(endpoint)

	done := make(chan bool)
	go func() {
		approved, err := endpoint.Confirm(context.Background(), ConfirmRequest{Title: "Pushen"})
		done <- approved && err == nil
	}()

	request := notifier.wait(t, events.NameMCPConfirm).(ConfirmRequest)
	service.Answer(context.Background(), "onbekend", false)
	service.Answer(context.Background(), request.ID, true)
	if !<-done {
		t.Error("Confirm did not return the approval")
	}

	// Te laat: de vraag gaat dicht.
	endpoint.timeout = 10 * time.Millisecond
	if _, err := endpoint.Confirm(context.Background(), ConfirmRequest{Title: "Te laat"}); !errors.Is(err, ErrNoAnswer) {
		t.Errorf("Confirm without an answer = %v", err)
	}
	if notifier.wait(t, events.NameMCPConfirmClosed) == nil {
		t.Error("no close event")
	}
}

func TestAuditLogIsKept(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	endpoint := NewEndpoint(Options{Settings: settings.NewStore(filepath.Join(dir, "s.json")), Dir: dir, Token: NewToken()})
	endpoint.Audit(AuditEntry{Tool: "push", Outcome: OutcomeRefused})

	again := NewEndpointService(NewEndpoint(Options{Settings: settings.NewStore(filepath.Join(dir, "s.json")), Dir: dir, Token: NewToken()}))
	if log := again.AuditLog(context.Background()); len(log) != 1 || log[0].Tool != "push" {
		t.Errorf("AuditLog = %+v", log)
	}
}

func TestAuditLogSurvivesParallelCalls(t *testing.T) {
	t.Parallel()

	const calls = 40

	// Verschillende aanvragen blijven elk een eigen regel; identieke aanvragen die niet doorgingen worden één regel met een teller (audit.go). In beide
	// gevallen moet wat op schijf staat de volledige stand zijn, niet een oudere, en mag er onder gelijktijdig schrijven niets verloren gaan.
	for name, test := range map[string]struct {
		title     func(i int) string
		wantLines int
		wantCount int
	}{
		"verschillende aanvragen": {title: func(i int) string { return "Push " + strconv.Itoa(i) }, wantLines: calls, wantCount: 1},
		"identieke aanvragen":     {title: func(int) string { return "Push" }, wantLines: 1, wantCount: calls},
	} {
		dir := t.TempDir()
		options := Options{Settings: settings.NewStore(filepath.Join(dir, "s.json")), Dir: dir, Token: NewToken()}
		endpoint := NewEndpoint(options)

		var wg sync.WaitGroup
		for i := range calls {
			wg.Add(1)
			go func() {
				defer wg.Done()
				endpoint.Audit(AuditEntry{Tool: "push", Title: test.title(i), Outcome: OutcomeRefused})
			}()
		}
		wg.Wait()

		log := NewEndpointService(NewEndpoint(options)).AuditLog(context.Background())
		total := 0
		for _, entry := range log {
			total += max(entry.Count, 1)
		}
		if len(log) != test.wantLines || total != calls || (test.wantCount > 1 && log[0].Count != test.wantCount) {
			t.Errorf("%s: AuditLog on disk has %d entries with %d calls in total, want %d entries and %d calls", name, len(log), total, test.wantLines, calls)
		}
	}
}

func TestEndpointOverHTTP(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	token := NewToken()
	server := NewServer(r.tools, "test", func() (string, error) { return token, nil }, nil)

	listener := httptest.NewServer(nil)
	defer listener.Close()
	port, _ := strconv.Atoi(listener.URL[strings.LastIndex(listener.URL, ":")+1:])
	listener.Config.Handler = server.Handler(port)

	post := func(body string, header map[string]string) (*http.Response, string) {
		request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, listener.URL+Path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+token)
		for key, value := range header {
			request.Header.Set(key, value)
		}

		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		data, _ := io.ReadAll(response.Body)

		return response, string(data)
	}

	response, body := post(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"claude-code"}}}`, nil)
	session := response.Header.Get("Mcp-Session-Id")
	if response.StatusCode != http.StatusOK || session == "" || !strings.Contains(body, `"protocolVersion":"2025-06-18"`) || !strings.Contains(body, `"name":"git-client-mx"`) {
		t.Fatalf("initialize = %d %q %s", response.StatusCode, session, body)
	}

	if response, _ := post(`{"jsonrpc":"2.0","method":"notifications/initialized"}`, nil); response.StatusCode != http.StatusAccepted {
		t.Errorf("notification = %d", response.StatusCode)
	}

	// Met de groep Sync uit staat push niet in de lijst; met de groep aan wel, met zijn annotaties.
	_, body = post(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, map[string]string{"Mcp-Session-Id": session})
	if !strings.Contains(body, `"name":"get_status"`) || strings.Contains(body, `"name":"push"`) {
		t.Errorf("tools/list met de groep uit = %s", body)
	}
	r.app.actions = settings.MCPActions{Sync: true}
	_, body = post(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, map[string]string{"Mcp-Session-Id": session})
	if !strings.Contains(body, `"name":"get_status"`) || !strings.Contains(body, `"name":"push"`) || !strings.Contains(body, `"destructiveHint":true`) {
		t.Errorf("tools/list met de groep aan = %s", body)
	}

	_, body = post(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_status","arguments":{}}}`, map[string]string{"Mcp-Session-Id": session})
	if !strings.Contains(body, `"isError":false`) || !strings.Contains(body, `\"branch\":\"main\"`) {
		t.Errorf("tools/call = %s", body)
	}

	_, body = post(`{"jsonrpc":"2.0","id":4,"method":"prompts/list"}`, map[string]string{"Mcp-Session-Id": session})
	if !strings.Contains(body, `"name":"review_staged"`) || !strings.Contains(body, `"name":"summarize_agents"`) {
		t.Errorf("prompts/list = %s", body)
	}
	_, body = post(`{"jsonrpc":"2.0","id":5,"method":"prompts/get","params":{"name":"explain_commit","arguments":{"hash":"abcd1234"}}}`, map[string]string{"Mcp-Session-Id": session})
	if !strings.Contains(body, `"role":"user"`) || !strings.Contains(body, "Explain commit abcd1234") {
		t.Errorf("prompts/get = %s", body)
	}

	_, body = post(`{"jsonrpc":"2.0","id":6,"method":"resources/list"}`, map[string]string{"Mcp-Session-Id": session})
	if !strings.Contains(body, `"uri":"gitmx://status"`) || !strings.Contains(body, `"mimeType":"application/json"`) {
		t.Errorf("resources/list = %s", body)
	}
	_, body = post(`{"jsonrpc":"2.0","id":7,"method":"resources/templates/list"}`, map[string]string{"Mcp-Session-Id": session})
	if !strings.Contains(body, `"uriTemplate":"gitmx://commit/{hash}"`) {
		t.Errorf("resources/templates/list = %s", body)
	}
	_, body = post(`{"jsonrpc":"2.0","id":8,"method":"resources/read","params":{"uri":"gitmx://status"}}`, map[string]string{"Mcp-Session-Id": session})
	if !strings.Contains(body, `"contents"`) || !strings.Contains(body, `\"branch\":\"main\"`) {
		t.Errorf("resources/read = %s", body)
	}

	for name, header := range map[string]map[string]string{
		"no token":    {"Authorization": ""},
		"wrong token": {"Authorization": "Bearer " + NewToken()},
		"browser":     {"Origin": "https://example.invalid"},
		"other host":  {"Host": "evil.example:" + strconv.Itoa(port)},
		"text":        {"Content-Type": "text/plain"},
	} {
		request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, listener.URL+Path, strings.NewReader(`{"jsonrpc":"2.0","id":9,"method":"resources/read","params":{"uri":"gitmx://status"}}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+token)
		for key, value := range header {
			if key == "Host" {
				request.Host = value
			} else {
				request.Header.Set(key, value)
			}
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode == http.StatusOK {
			t.Errorf("%s: status 200, want a refusal", name)
		}
	}
}

func TestConfigText(t *testing.T) {
	t.Parallel()

	text, err := ConfigText(ClientClaudeCode, URL(39218), "abc")
	if err != nil || text != `claude mcp add --scope user --transport http git-client-mx http://127.0.0.1:39218/mcp --header "Authorization: Bearer abc"` {
		t.Errorf("ConfigText = %q, %v", text, err)
	}

	vibe, err := ConfigText(ClientVibe, URL(39218), "abc")
	if err != nil || vibe != `vibe mcp add git-client-mx --url http://127.0.0.1:39218/mcp --transport streamable-http --header "Authorization=Bearer abc"` {
		t.Errorf("ConfigText(vibe) = %q, %v", vibe, err)
	}

	gemini, err := ConfigText(ClientGemini, URL(39218), "abc")
	if err != nil || gemini != `gemini mcp add -s user --transport http --header "Authorization: Bearer abc" git-client-mx http://127.0.0.1:39218/mcp` {
		t.Errorf("ConfigText(gemini) = %q, %v", gemini, err)
	}

	codex, err := ConfigText(ClientCodex, URL(39218), "abc")
	want := "[mcp_servers.git-client-mx]\nurl = \"http://127.0.0.1:39218/mcp\"\nhttp_headers = { \"Authorization\" = \"Bearer abc\" }\n"
	if err != nil || codex != want {
		t.Errorf("ConfigText(codex) = %q, %v", codex, err)
	}

	desktop, err := ConfigText(ClientClaudeDesktop, URL(39218), "abc")
	if err != nil || !strings.Contains(desktop, `"MCP_AUTHORIZATION": "Bearer abc"`) {
		t.Errorf("ConfigText(desktop) = %s, %v", desktop, err)
	}
}

type recordingNotifier struct {
	mu     sync.Mutex
	events []struct {
		name string
		data any
	}
}

func (n *recordingNotifier) Emit(name string, data any) {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.events = append(n.events, struct {
		name string
		data any
	}{name, data})
}

// count is het aantal events tot nu toe.
func (n *recordingNotifier) count() int {
	n.mu.Lock()
	defer n.mu.Unlock()

	return len(n.events)
}

// waitForMore wacht tot er meer dan seen events zijn, of tot max voorbij is.
func (n *recordingNotifier) waitForMore(seen int, max time.Duration) {
	deadline := time.Now().Add(max)
	for n.count() <= seen && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
}

// wait wacht op het laatste event met deze naam.
func (n *recordingNotifier) wait(t *testing.T, name string) any {
	t.Helper()

	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		n.mu.Lock()
		for i := len(n.events) - 1; i >= 0; i-- {
			if n.events[i].name == name {
				data := n.events[i].data
				n.mu.Unlock()

				return data
			}
		}
		n.mu.Unlock()
	}
	t.Fatalf("no event %s", name)

	return nil
}

func TestReportStatusWithAPlan(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	ctx := context.Background()
	worktree := filepath.Join(r.dir, ".claude", "worktrees", "p")
	r.git("worktree", "add", "--quiet", "-b", "agent/p", worktree)

	path, err := json.Marshal(worktree)
	if err != nil {
		t.Fatal(err)
	}

	r.ok("report_status", `{"worktree":`+string(path)+`,"state":"working","plan":["Read","Write","Test"],"step":2}`)
	// Een latere melding hoeft het plan niet te herhalen.
	r.ok("report_status", `{"worktree":`+string(path)+`,"state":"waiting","message":"Which one?","step":3}`)

	list, err := services.NewWorktreeService(r.workspace, nil, nil, nil, r.statuses).List(ctx, r.app.state.Root)
	if err != nil {
		t.Fatal(err)
	}
	var got *services.AgentStatus
	for _, info := range list.Worktrees {
		if info.Name == "p" {
			got = info.Status
		}
	}
	if got == nil || len(got.Plan) != 3 || got.Step != 3 || got.State != services.AgentWaiting {
		t.Errorf("status met plan = %+v", got)
	}

	if text, failed := r.call("report_status", `{"worktree":`+string(path)+`,"state":"working","plan":["a"],"step":5}`); !failed {
		t.Errorf("een stap buiten het plan lukte: %s", text)
	}
}

func TestStashPushOfSomeFiles(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	r.app.actions = settings.MCPActions{Stash: true}
	r.app.approve = true
	for _, name := range []string{"deze.txt", "andere.txt"} {
		if err := os.WriteFile(filepath.Join(r.dir, name), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if text, failed := r.call("stash_push", `{"paths":["bestaat-niet.txt"]}`); !failed || !strings.Contains(text, "has no changes") {
		t.Errorf("stash of an unchanged file: %v, %q", failed, text)
	}

	// Een gekozen niet-gevolgd bestand gaat mee, ook zonder untracked.
	r.ok("stash_push", `{"paths":["deze.txt"]}`)
	if status := r.git("status", "--porcelain"); strings.Contains(status, "deze.txt") || !strings.Contains(status, "andere.txt") {
		t.Errorf("status after stashing one file: %q", status)
	}
}
