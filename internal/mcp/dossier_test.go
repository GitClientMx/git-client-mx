package mcp

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/services"
)

func TestGetMergeDossier(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	x := filepath.Join(r.dir, ".claude", "worktrees", "x")
	r.git("worktree", "add", "--quiet", "-b", "agent/x", x)

	gitIn := func(args ...string) {
		t.Helper()

		if out, err := exec.CommandContext(context.Background(), "git", append([]string{"-C", x}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	quoted := func(s string) string {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}

		return string(b)
	}
	dossier := func() string {
		t.Helper()

		return r.ok("get_merge_dossier", `{"worktree":`+quoted(x)+`}`)
	}

	worktrees := services.NewWorktreeService(r.workspace, nil, nil, nil, r.statuses)
	r.tools = NewTools(r.app, Services{
		Agents:    services.NewAgentReporter(r.workspace, r.statuses),
		Worktrees: worktrees,
		Dossier:   services.NewAgentDossier(services.NewDossierService(r.workspace, worktrees, r.statuses, nil, nil)),
	})

	// Een branch zonder commits heeft nog niets te vertellen.
	if text := dossier(); !strings.Contains(text, "No commits yet") {
		t.Errorf("zonder commits: %s", text)
	}

	// Twee commits: een met en een zonder vraag.
	for name, subject := range map[string]string{"een.txt": "Eerste stap", "twee.txt": "Tweede stap"} {
		if err := os.WriteFile(filepath.Join(x, name), []byte(name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		gitIn("add", name)
		gitIn("commit", "--quiet", "-m", subject)
		if name == "een.txt" {
			r.app.state.Root = ""
			r.ok("record_intent", `{"worktree":`+quoted(x)+`,"request":"Maak fetch robuuster","approach":"Drie pogingen met backoff."}`)
		}
	}
	r.ok("report_status", `{"worktree":`+quoted(x)+`,"state":"working","message":"bijna klaar"}`)

	// Ook zonder gekozen repository in de app, zoals report_status.
	r.app.state.Root = ""
	text := dossier()
	for _, want := range []string{
		"Merge dossier of agent/x into main.",
		"Commits (",
		"Eerste stap\n",
		"Tweede stap (no record_intent)",
		"Questions you worked on:",
		"Maak fetch robuuster (1 commit)",
		"approach: Drie pogingen met backoff.",
		"Change: 2 files",
		"Your last report_status: working — bijna klaar.",
		"not in the merge queue",
		"Merge commit message:\nMerge branch 'agent/x': Maak fetch robuuster",
		"1 of the commits listed have no recorded question",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("get_merge_dossier mist %q:\n%s", want, text)
		}
	}

	// Alleen een absoluut pad in een worktree, en niet die van de hoofdwerkmap zelf.
	for name, args := range map[string]string{
		"leeg":       `{"worktree":""}`,
		"relatief":   `{"worktree":"x"}`,
		"onbekend":   `{"worktree":` + quoted(filepath.Join(t.TempDir(), "elders")) + `}`,
		"hoofdmap":   `{"worktree":` + quoted(r.dir) + `}`,
		"zonder":     `{}`,
		"extra":      `{"worktree":` + quoted(x) + `,"root":"/"}`,
		"geen tekst": `{"worktree":3}`,
	} {
		if text, failed := r.call("get_merge_dossier", args); !failed {
			t.Errorf("%s: get_merge_dossier lukte: %s", name, text)
		}
	}

	// Zonder de service is de tool er niet, en hij verandert niets: hij is alleen-lezen.
	if NewTools(r.app, Services{}).Has("get_merge_dossier") {
		t.Error("get_merge_dossier zonder dossier-service")
	}
	for _, tool := range r.tools.List() {
		if tool.Name == "get_merge_dossier" && !tool.ReadOnly {
			t.Error("get_merge_dossier is niet alleen-lezen")
		}
	}
}
