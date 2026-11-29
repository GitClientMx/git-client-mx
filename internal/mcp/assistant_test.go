package mcp

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

// De assistent in de app krijgt alleen leestools, en zonder de tools die over de GUI of een agent-worktree gaan. Alles
// wat een actie is, komt er niet door, ook niet als Claude de naam verzint.
func TestForAssistantOffersOnlyReadTools(t *testing.T) {
	tools := NewTools(&fakeApp{}, Services{})
	offered := tools.ForAssistant()

	names := make([]string, 0, len(offered))
	for _, tool := range offered {
		names = append(names, tool.Name)
		if !tool.ReadOnly {
			t.Errorf("%s is offered but not read-only", tool.Name)
		}
	}

	for _, want := range []string{"get_status", "get_log", "predict_merge", "get_reflog"} {
		if !slices.Contains(names, want) {
			t.Errorf("%s is missing from the tools for the assistant", want)
		}
	}
	for name := range notForAssistant {
		if slices.Contains(names, name) {
			t.Errorf("%s must not be offered to the assistant", name)
		}
	}

	for _, name := range []string{"commit", "push", "stage_files", "get_state", "no_such_tool"} {
		text, isError := tools.CallForAssistant(context.Background(), t.TempDir(), name, []byte(`{}`))
		if !isError {
			t.Errorf("%s ran for the assistant: %q", name, text)
		}
	}
}

// De proefaanroep voor een plan geeft wat de tool zou vragen zonder iets te doen; een stap die van een eerdere afhangt is "zacht", een
// groep die uit staat weigert, en de uitvoering vraagt het plan in plaats van het venster van het endpoint.
func TestPreviewAndPerformForAssistant(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	ctx := context.Background()
	actions := settings.MCPActions{Stage: true, Commit: true}

	if _, problem := r.tools.PreviewForAssistant(ctx, r.dir, "commit", []byte(`{"message":"x"}`), actions); problem == nil || !problem.Soft {
		t.Fatalf("commit without staged files: %+v, want a soft problem", problem)
	}
	if _, problem := r.tools.PreviewForAssistant(ctx, r.dir, "commit", []byte(`{"message":"x"}`), settings.MCPActions{}); problem == nil || problem.Soft {
		t.Fatalf("commit with its group off: %+v, want a hard problem", problem)
	}

	r.git("add", "a.txt")
	headBefore := r.git("rev-parse", "HEAD")
	request, problem := r.tools.PreviewForAssistant(ctx, r.dir, "commit", []byte(`{"message":"Voorbeeld"}`), actions)
	if problem != nil || !strings.Contains(request.Title, "Commit") || len(r.app.asked) != 0 || r.git("rev-parse", "HEAD") != headBefore {
		t.Fatalf("preview: %+v, problem %+v, asked %d", request, problem, len(r.app.asked))
	}

	var asked ConfirmRequest
	text, failed := r.tools.PerformForAssistant(ctx, r.dir, "commit", []byte(`{"message":"Voorbeeld"}`), actions, func(_ context.Context, q ConfirmRequest) (bool, error) {
		asked = q
		return true, nil
	})
	if failed || asked.Title != request.Title || len(r.app.asked) != 0 || r.git("log", "-1", "--format=%s") != "Voorbeeld" {
		t.Errorf("perform: failed %v, %q, asked %+v, endpoint asked %d", failed, text, asked, len(r.app.asked))
	}
}

// Agents starten en opruimen is alleen voor de assistent: een MCP-client ziet de tools niet en kan ze niet aanroepen, ook niet met de groep aan.
// Voor de assistent toont de proefaanroep de opdracht volledig, een start zonder terminal laat geen worktree of branch achter, en opruimen
// weigert wat geen agent-worktree is.
func TestAgentToolsAreForTheAssistantOnly(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	ctx := context.Background()
	actions := settings.MCPActions{Agents: true}
	r.app.actions = actions
	r.app.approve = true

	for _, tool := range r.tools.Offered() {
		if tool.Name == "start_agent" || tool.Name == "remove_worktree" {
			t.Errorf("%s is offered to an MCP client", tool.Name)
		}
	}
	if r.tools.Has("start_agent") || slices.Contains(r.tools.Names(), "remove_worktree") {
		t.Error("an agent tool is known to the MCP endpoint")
	}
	if text, failed := r.call("start_agent", `{"name":"x","task":"Doe iets nuttigs hier"}`); !failed || !strings.Contains(text, "Unknown tool") {
		t.Errorf("an MCP client called start_agent: %v, %q", failed, text)
	}

	task := "Voeg een test toe voor de parser.\nLaat de rest ongemoeid."
	request, problem := r.tools.PreviewForAssistant(ctx, r.dir, "start_agent", []byte(`{"name":"parser-test","task":"`+strings.ReplaceAll(task, "\n", `\n`)+`","attempts":2}`), actions)
	if problem != nil || !strings.Contains(request.Title, "2 agents") || !slices.Contains(request.Details, "Laat de rest ongemoeid.") || !slices.Contains(request.Details, "Task:") {
		t.Fatalf("preview: %+v, problem %+v", request, problem)
	}
	for _, bad := range []string{
		`{"name":"../x","task":"Doe iets nuttigs hier"}`,
		`{"name":"x","task":"Eenwoord"}`,
		`{"name":"x","task":"Doe iets nuttigs hier","attempts":9}`,
	} {
		if _, problem := r.tools.PreviewForAssistant(ctx, r.dir, "start_agent", []byte(bad), actions); problem == nil || problem.Soft {
			t.Errorf("%s was accepted: %+v", bad, problem)
		}
	}

	// Zonder terminal lukt het starten niet; de nieuwe worktree en branch moeten dan weer weg zijn.
	text, failed := r.tools.PerformForAssistant(ctx, r.dir, "start_agent", []byte(`{"name":"nergens","task":"Doe iets nuttigs hier"}`), actions, func(context.Context, ConfirmRequest) (bool, error) { return true, nil })
	if !failed {
		t.Fatalf("start without a terminal succeeded: %q", text)
	}
	if list := r.git("worktree", "list"); strings.Count(list, "\n") != 0 || r.git("branch", "--list", "agent/*") != "" {
		t.Errorf("a failed start left something behind:\n%s\n%s", list, r.git("branch", "--list", "agent/*"))
	}

	// Opruimen: alleen een agent-worktree, en de vraag is gevaarlijk.
	path := filepath.Join(r.dir, ".claude", "worktrees", "klaar")
	r.git("worktree", "add", "--quiet", "-b", "agent/klaar", path)

	for _, bad := range []string{`{"worktree":"main"}`, `{"worktree":"bestaat-niet"}`, `{"worktree":""}`} {
		if _, problem := r.tools.PreviewForAssistant(ctx, r.dir, "remove_worktree", []byte(bad), actions); problem == nil {
			t.Errorf("remove_worktree accepted %s", bad)
		}
	}
	request, problem = r.tools.PreviewForAssistant(ctx, r.dir, "remove_worktree", []byte(`{"worktree":"klaar","delete_branch":true}`), actions)
	if problem != nil || !request.Danger || !strings.Contains(request.Title, "klaar") {
		t.Fatalf("remove preview: %+v, problem %+v", request, problem)
	}
	text, failed = r.tools.PerformForAssistant(ctx, r.dir, "remove_worktree", []byte(`{"worktree":"klaar","delete_branch":true}`), actions, func(_ context.Context, q ConfirmRequest) (bool, error) { return q.Danger, nil })
	if failed || strings.Count(r.git("worktree", "list"), "\n") != 0 || r.git("branch", "--list", "agent/klaar") != "" {
		t.Errorf("remove_worktree: failed %v, %q", failed, text)
	}
}

// De prompts van het endpoint zijn ook draaiboeken voor de assistent, met dezelfde controle van de argumenten als bij prompts/get.
func TestPlaybooksAreThePromptsOfTheEndpoint(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	names := map[string]bool{}
	for _, playbook := range r.tools.Playbooks() {
		names[playbook.Name] = true
		if playbook.Description == "" || len(playbook.Needs) == 0 {
			t.Errorf("playbook %+v has no description or tools", playbook)
		}
	}
	if !names["explain_commit"] || !names["review_staged"] {
		t.Errorf("playbooks = %v", names)
	}

	hash := r.git("rev-parse", "HEAD")
	if text, err := r.tools.Playbook("explain_commit", map[string]string{"hash": hash}); err != nil || !strings.Contains(text, hash) {
		t.Errorf("explain_commit: %q, %v", text, err)
	}
	for _, bad := range []struct {
		name string
		args map[string]string
	}{
		{"explain_commit", nil},
		{"explain_commit", map[string]string{"hash": "niet een hash!"}},
		{"explain_commit", map[string]string{"hash": hash, "extra": "x"}},
		{"bestaat_niet", nil},
	} {
		if _, err := r.tools.Playbook(bad.name, bad.args); err == nil {
			t.Errorf("playbook %s accepted %v", bad.name, bad.args)
		}
	}
}
