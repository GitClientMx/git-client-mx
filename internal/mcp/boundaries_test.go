package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

func TestWhoEditsNamesBoundaries(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	x := filepath.Join(r.dir, ".claude", "worktrees", "x")
	r.git("worktree", "add", "--quiet", "-b", "agent/x", x)

	// Dezelfde WorktreeService als in de app, met de grenzen uit de instellingen.
	worktrees := services.NewWorktreeService(r.workspace, nil, nil, nil, r.statuses)
	boundaries := services.NewBoundaryService(r.workspace, settings.NewStore(filepath.Join(t.TempDir(), "s.json")), worktrees)
	if _, err := boundaries.Save(context.Background(), r.dir, []settings.AgentBoundary{
		{Pattern: "database/migrations/**", Reason: "Migrations run on production"},
		{Pattern: "composer.lock"},
	}); err != nil {
		t.Fatal(err)
	}
	r.tools = NewTools(r.app, Services{Agents: services.NewAgentReporter(r.workspace, r.statuses), Worktrees: worktrees})

	worktree, err := json.Marshal(x)
	if err != nil {
		t.Fatal(err)
	}
	text := r.ok("who_edits", `{"worktree":`+string(worktree)+`,"paths":["database/migrations/001.sql","composer.lock","b.txt"]}`)
	for _, want := range []string{
		"database/migrations/001.sql is inside a boundary the user set for agents: \"database/migrations/**\", because: \"Migrations run on production\"\n",
		"database/migrations/001.sql: no other worktree changes it.\n",
		"composer.lock is inside a boundary the user set for agents: \"composer.lock\" (no reason given)\n",
		"b.txt: no other worktree changes it.",
		"ask the user first",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("who_edits mist %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "b.txt is inside") {
		t.Errorf("who_edits noemt een grens bij b.txt:\n%s", text)
	}

	// Een vrij bestand: geen advies over grenzen.
	if text := r.ok("who_edits", `{"worktree":`+string(worktree)+`,"paths":["b.txt"]}`); text != "b.txt: no other worktree changes it." {
		t.Errorf("who_edits voor een vrij bestand = %q", text)
	}

	// list_worktrees geeft de grenzen per worktree mee, zoals de cockpit ze toont.
	if err := os.WriteFile(filepath.Join(x, "composer.lock"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := `"boundaries":[{"file":"composer.lock","pattern":"composer.lock","reason":"","uncommitted":true,"committed":false}]`
	if list := r.ok("list_worktrees", `{}`); !strings.Contains(list, want) {
		t.Errorf("list_worktrees mist %s:\n%s", want, list)
	}
}

func TestInstructionsAskBeforeCrossingABoundary(t *testing.T) {
	t.Parallel()

	for _, want := range []string{"who_edits", "inside a boundary", "ask the user before you change it"} {
		if !strings.Contains(instructions, want) {
			t.Errorf("instructions noemt %q niet", want)
		}
	}
}
