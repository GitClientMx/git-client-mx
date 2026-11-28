package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

// rebaseRepo is newRepo met een schone werkmap en drie commits erbovenop, elk met een eigen bestand: genoeg om een wijziging
// aan één ervan toe te kennen.
func rebaseRepo(t *testing.T) *repo {
	t.Helper()

	r := newRepo(t)
	r.git("checkout", "--", "a.txt")
	if err := os.Remove(filepath.Join(r.dir, "nieuw.txt")); err != nil {
		t.Fatal(err)
	}

	// Een lijst, geen map: de volgorde van de commits moet vastliggen.
	for _, file := range [][2]string{{"b.txt", "x\ny\nz\n"}, {"c.txt", "1\n2\n3\n"}, {"d.txt", "p\nq\nr\n"}} {
		r.write(file[0], file[1])
		r.git("add", file[0])
		r.git("commit", "--quiet", "-m", "Add "+file[0])
	}

	return r
}

// hashOf is de commit met dit onderwerp.
func (r *repo) hashOf(subject string) string {
	r.t.Helper()

	return r.git("log", "--format=%H", "-1", "--grep=^"+subject+"$")
}

func (r *repo) fixupPlan() services.FixupPlan {
	r.t.Helper()

	var plan services.FixupPlan
	if err := json.Unmarshal([]byte(r.ok("get_fixup_plan", `{}`)), &plan); err != nil {
		r.t.Fatal(err)
	}

	return plan
}

func TestFixupPlanAndFixup(t *testing.T) {
	t.Parallel()

	r := rebaseRepo(t)

	if text, failed := r.call("get_fixup_plan", `{}`); !failed || !strings.Contains(text, "nothing is staged") {
		t.Errorf("get_fixup_plan zonder gestagede wijzigingen: %v, %q", failed, text)
	}

	r.write("b.txt", "x\nY\nz\n")
	r.git("add", "b.txt")
	plan := r.fixupPlan()
	target := r.hashOf("Add b.txt")
	if plan.Suggested != target || plan.Head != r.git("rev-parse", "HEAD") {
		t.Fatalf("plan = %+v, verwacht de suggestie %s", plan, target)
	}
	arguments := `{"target":"` + target[:8] + `","head":"` + plan.Head + `"}`

	// Uit is uit, en geweigerd is geweigerd: er gebeurt niets.
	if text, failed := r.call("fixup", arguments); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("fixup terwijl de groep uit staat: %v, %q", failed, text)
	}
	r.app.actions = settings.MCPActions{Rebase: true}
	if text, failed := r.call("fixup", arguments); !failed || !strings.Contains(text, "refused") {
		t.Errorf("fixup geweigerd: %v, %q", failed, text)
	}
	if got := r.git("log", "--format=%s", "-1"); got != "Add d.txt" {
		t.Fatalf("na een weigering is de geschiedenis veranderd: %q", got)
	}

	// Wat niet klopt, komt de gebruiker niet eens als vraag onder ogen.
	r.app.approve = true
	asked := len(r.app.asked)
	for name, bad := range map[string]string{
		"head ontbreekt":        `{"target":"` + target + `"}`,
		"head verouderd":        `{"target":"` + target + `","head":"` + strings.Repeat("a", 40) + `"}`,
		"doel te kort":          `{"target":"ab","head":"` + plan.Head + `"}`,
		"doel niet in het plan": `{"target":"` + strings.Repeat("b", 12) + `","head":"` + plan.Head + `"}`,
		"onbekend argument":     `{"target":"` + target + `","head":"` + plan.Head + `","allowPushed":true}`,
	} {
		if text, failed := r.call("fixup", bad); !failed {
			t.Errorf("%s: fixup lukte: %s", name, text)
		}
	}
	if len(r.app.asked) != asked {
		t.Errorf("een afgekeurde aanroep kwam toch als vraag bij de gebruiker: %+v", r.app.asked[asked:])
	}

	if text := r.ok("fixup", arguments); !strings.Contains(text, "Done") {
		t.Errorf("fixup = %s", text)
	}
	question := r.app.asked[len(r.app.asked)-1]
	if !question.Danger || !strings.HasPrefix(question.Title, "Fold the staged changes into "+target[:7]) || !strings.Contains(strings.Join(question.Details, "\n"), "b.txt") {
		t.Errorf("vraag = %+v", question)
	}

	if got := r.git("log", "--format=%s"); got != "Add d.txt\nAdd c.txt\nAdd b.txt\nTweede commit\nEerste commit" {
		t.Errorf("geschiedenis na fixup:\n%s", got)
	}
	if got := r.git("show", r.hashOf("Add b.txt")+":b.txt"); got != "x\nY\nz" {
		t.Errorf("b.txt in de commit = %q", got)
	}
	if got := r.git("status", "--porcelain"); got != "" {
		t.Errorf("na fixup staat er nog iets: %q", got)
	}
}

func TestFixupNeverRewritesPushedCommits(t *testing.T) {
	t.Parallel()

	r := rebaseRepo(t)

	remote := t.TempDir()
	if _, err := git.NewRunner().Run(context.Background(), remote, "init", "--quiet", "--bare"); err != nil {
		t.Fatal(err)
	}
	r.git("remote", "add", "origin", remote)
	r.git("push", "--quiet", "-u", "origin", "main")

	r.write("c.txt", "1\nTWEE\n3\n")
	r.git("add", "c.txt")
	plan := r.fixupPlan()
	pushed := false
	for _, candidate := range plan.Candidates {
		pushed = pushed || candidate.Pushed
	}
	if !pushed {
		t.Fatalf("het plan ziet de gepushte commits niet: %+v", plan.Candidates)
	}

	r.app.actions = settings.MCPActions{Rebase: true}
	r.app.approve = true
	text, failed := r.call("fixup", `{"target":"`+r.hashOf("Add c.txt")+`","head":"`+plan.Head+`"}`)
	if !failed || !strings.Contains(text, "remote branch") {
		t.Errorf("fixup van een gepushte commit: %v, %q", failed, text)
	}
	if len(r.app.asked) != 0 {
		t.Errorf("de gebruiker kreeg een vraag over een commit die niet herschreven mag worden: %+v", r.app.asked)
	}
	if got := r.git("rev-parse", "HEAD"); got != plan.Head {
		t.Errorf("HEAD verschoof: %s", got)
	}
}

func TestAbsorbPlanAndAbsorb(t *testing.T) {
	t.Parallel()

	r := rebaseRepo(t)

	// Een nieuw bestand hoort bij geen commit: er valt niets op te nemen.
	r.write("nieuw.txt", "nieuw\n")
	r.git("add", "nieuw.txt")
	r.app.actions = settings.MCPActions{Rebase: true}
	r.app.approve = true

	var plan services.AbsorbPlan
	if err := json.Unmarshal([]byte(r.ok("get_absorb_plan", `{}`)), &plan); err != nil {
		t.Fatal(err)
	}
	if len(plan.Hunks) != 1 || plan.Hunks[0].Target != "" || plan.Hunks[0].Reason == "" {
		t.Fatalf("plan met alleen een nieuw bestand = %+v", plan)
	}
	if text, failed := r.call("absorb", `{"head":"`+plan.Head+`"}`); !failed || !strings.Contains(text, "nothing to absorb") {
		t.Errorf("absorb zonder doel: %v, %q", failed, text)
	}

	// Twee wijzigingen, in twee commits, en het nieuwe bestand blijft staan.
	r.write("b.txt", "x\nY\nz\n")
	r.write("d.txt", "p\nQ\nr\n")
	r.git("add", "b.txt", "d.txt")
	if err := json.Unmarshal([]byte(r.ok("get_absorb_plan", `{}`)), &plan); err != nil {
		t.Fatal(err)
	}
	targets := map[string]string{}
	for _, hunk := range plan.Hunks {
		targets[hunk.Path] = hunk.Target
	}
	if targets["b.txt"] != r.hashOf("Add b.txt") || targets["d.txt"] != r.hashOf("Add d.txt") || targets["nieuw.txt"] != "" {
		t.Fatalf("plan = %+v", plan.Hunks)
	}

	arguments := `{"head":"` + plan.Head + `"}`
	r.app.actions = settings.MCPActions{}
	if text, failed := r.call("absorb", arguments); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("absorb terwijl de groep uit staat: %v, %q", failed, text)
	}
	r.app.actions = settings.MCPActions{Rebase: true}
	if text, failed := r.call("absorb", `{"head":"`+strings.Repeat("a", 40)+`"}`); !failed || !strings.Contains(text, "moved") {
		t.Errorf("absorb met een verouderde head: %v, %q", failed, text)
	}

	if text := r.ok("absorb", arguments); !strings.Contains(text, "2 hunks into 2 commits") {
		t.Errorf("absorb = %s", text)
	}
	question := r.app.asked[len(r.app.asked)-1]
	details := strings.Join(question.Details, "\n")
	if !question.Danger || !strings.Contains(details, "Add b.txt (1 hunk)") || !strings.Contains(details, "Add d.txt (1 hunk)") || !strings.Contains(details, "1 hunk stay staged") {
		t.Errorf("vraag = %+v", question)
	}

	if got := r.git("show", r.hashOf("Add b.txt")+":b.txt"); got != "x\nY\nz" {
		t.Errorf("b.txt in zijn commit = %q", got)
	}
	if got := r.git("show", r.hashOf("Add d.txt")+":d.txt"); got != "p\nQ\nr" {
		t.Errorf("d.txt in zijn commit = %q", got)
	}
	if got := r.git("status", "--porcelain"); got != "A  nieuw.txt" {
		t.Errorf("na absorb: %q, alleen het nieuwe bestand blijft gestaged", got)
	}
}

func TestChainRebaseRefusals(t *testing.T) {
	t.Parallel()

	r := rebaseRepo(t)
	r.app.actions = settings.MCPActions{Rebase: true}
	r.app.approve = true

	for name, test := range map[string]struct{ tool, arguments string }{
		"plan zonder pad":      {"get_chain_rebase_plan", `{}`},
		"plan voor een map":    {"get_chain_rebase_plan", `{"path":"` + filepath.ToSlash(t.TempDir()) + `"}`},
		"plan van de hoofdmap": {"get_chain_rebase_plan", `{"path":"` + filepath.ToSlash(r.dir) + `"}`},
		"head ontbreekt":       {"chain_rebase", `{"path":"` + filepath.ToSlash(r.dir) + `"}`},
		"geen agent-keten":     {"chain_rebase", `{"path":"` + filepath.ToSlash(r.dir) + `","head":"` + strings.Repeat("a", 40) + `"}`},
	} {
		if text, failed := r.call(test.tool, test.arguments); !failed {
			t.Errorf("%s: %s lukte: %s", name, test.tool, text)
		}
	}
	if len(r.app.asked) != 0 {
		t.Errorf("een geweigerde aanroep kwam bij de gebruiker: %+v", r.app.asked)
	}
}

func TestRebaseToolsNeedTheirServices(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	svc := r.tools.services
	svc.Operations = nil
	names := map[string]bool{}
	for _, item := range NewTools(r.app, svc).tools {
		names[item.Name] = true
	}
	for _, name := range []string{"get_fixup_plan", "fixup", "get_absorb_plan", "absorb"} {
		if names[name] {
			t.Errorf("%s bestaat zonder OperationService", name)
		}
	}
	if !names["chain_rebase"] || !names["get_chain_rebase_plan"] {
		t.Error("chain_rebase hoort bij de WorktreeService en die was er wel")
	}
}
