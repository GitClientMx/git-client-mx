package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

// gitStops draait een git-commando dat voor een conflict hoort te stoppen.
func (r *repo) gitStops(args ...string) {
	r.t.Helper()

	if _, err := git.NewRunner().Run(context.Background(), r.dir, args...); err == nil {
		r.t.Fatalf("git %v stopte niet", args)
	}
}

// De vraag noemt een commit; is die intussen al overgeslagen, dan mag de goedkeuring niet de volgende raken. HEAD, de
// soort bewerking en de conflicten zijn dan gelijk.
func TestSkipCommitRefusesWhenTheRebaseMovedOnWhileAsking(t *testing.T) {
	t.Parallel()

	r := mergeRepo(t)
	r.app.actions = settings.MCPActions{Operation: true}
	r.write("a.txt", "basis\n")
	r.git("commit", "--quiet", "-am", "Basis")
	r.git("checkout", "--quiet", "-b", "werk")
	r.write("a.txt", "een\n")
	r.git("commit", "--quiet", "-am", "Eerste")
	r.write("a.txt", "twee\n")
	r.git("commit", "--quiet", "-am", "Tweede")
	r.git("checkout", "--quiet", "main")
	r.write("a.txt", "main\n")
	r.git("commit", "--quiet", "-am", "Op main")
	r.git("checkout", "--quiet", "werk")
	r.gitStops("rebase", "main")

	// Het overslaan van de eerste stopt meteen weer, nu bij de tweede.
	r.app.onConfirm = func() { r.gitStops("rebase", "--skip") }

	text, failed := r.call("skip_commit", `{}`)
	if !failed || !strings.Contains(text, "changed while the user was being asked") {
		t.Errorf("skip na een verschoven rebase: %v, %q", failed, text)
	}
	if got := r.git("log", "-1", "--format=%s", "REBASE_HEAD"); got != "Tweede" {
		t.Errorf("de rebase staat bij %q, want Tweede", got)
	}
}

// stackedRepo is werk met twee commits, een branch onderaan op de eerste, en een main die verder is. werk staat uit.
func stackedRepo(t *testing.T) *repo {
	t.Helper()

	r := mergeRepo(t)
	r.app.actions = settings.MCPActions{Rebase: true}
	r.git("checkout", "--quiet", "-b", "werk")
	r.write("w1.txt", "1\n")
	r.git("add", "w1.txt")
	r.git("commit", "--quiet", "-m", "Werk een")
	r.git("branch", "onderaan")
	r.write("w2.txt", "2\n")
	r.git("add", "w2.txt")
	r.git("commit", "--quiet", "-m", "Werk twee")
	r.git("checkout", "--quiet", "main")
	r.write("m.txt", "m\n")
	r.git("add", "m.txt")
	r.git("commit", "--quiet", "-m", "Op main")
	r.git("checkout", "--quiet", "werk")

	return r
}

// De vraag noemt alleen de huidige branch; rebase.updateRefs mag geen andere meenemen.
func TestRebaseToolLeavesOtherBranchesAlone(t *testing.T) {
	t.Parallel()

	r := stackedRepo(t)
	r.git("config", "rebase.updateRefs", "true")
	before := r.git("rev-parse", "onderaan")

	r.ok("rebase", `{"onto":"main"}`)

	if got := r.git("rev-parse", "onderaan"); got != before {
		t.Errorf("onderaan verschoof mee: %s", got)
	}
}

// De vraag zegt dat merge-commits wegvallen; rebase.rebaseMerges mag ze niet opnieuw opbouwen.
func TestRebaseToolDropsMergesAsItSays(t *testing.T) {
	t.Parallel()

	r := stackedRepo(t)
	r.git("checkout", "--quiet", "-b", "zij", "onderaan")
	r.write("z.txt", "z\n")
	r.git("add", "z.txt")
	r.git("commit", "--quiet", "-m", "Zijwerk")
	r.git("checkout", "--quiet", "werk")
	r.git("merge", "--quiet", "--no-ff", "--no-edit", "zij")
	r.git("config", "rebase.rebaseMerges", "true")

	r.ok("rebase", `{"onto":"main"}`)

	question := r.app.asked[len(r.app.asked)-1]
	if !strings.Contains(strings.Join(question.Details, "\n"), "merge commits are left out") {
		t.Errorf("vraag = %+v", question)
	}
	if merges := r.git("rev-list", "--merges", "main..HEAD"); merges != "" {
		t.Errorf("merge-commits na de rebase: %s", merges)
	}
}

// Wisselt HEAD tijdens de vraag naar een branch op dezelfde commit, dan zou de verkeerde branch geraakt worden.
func TestMergeAndRebaseRefuseWhenTheBranchSwitchesWhileAsking(t *testing.T) {
	t.Parallel()

	for tool, args := range map[string]string{"merge": `{"ref":"main"}`, "rebase": `{"onto":"main"}`} {
		t.Run(tool, func(t *testing.T) {
			t.Parallel()

			r := stackedRepo(t)
			r.app.actions = settings.MCPActions{Merge: true, Rebase: true}
			before := r.git("rev-parse", "HEAD")
			r.app.onConfirm = func() { r.git("checkout", "--quiet", "-b", "ander") }

			text, failed := r.call(tool, args)
			if !failed || !strings.Contains(text, "changed while the user was being asked") {
				t.Errorf("%s na een wissel van branch: %v, %q", tool, failed, text)
			}
			if got := r.git("rev-parse", "ander"); got != before {
				t.Errorf("ander verschoof: %s", got)
			}
		})
	}
}

// De hele tekst die de vraag toont, komt in de tag; git haalt anders regels met # weg.
func TestCreateTagKeepsTheMessageAsShown(t *testing.T) {
	t.Parallel()

	r := mergeRepo(t)
	r.app.actions = settings.MCPActions{Refs: true}

	r.ok("create_tag", `{"name":"v2","message":"Versie 2\n\n#123 opgelost"}`)

	if got := r.git("tag", "--list", "--format=%(contents)", "v2"); got != "Versie 2\n\n#123 opgelost" {
		t.Errorf("bericht van de tag = %q", got)
	}
}

// De vraag zegt op welke branch de agent opnieuw wordt afgespeeld: de branch van de hoofdwerkmap. Wisselt die tijdens
// de vraag, ook naar een branch op dezelfde commit, dan gebeurt er niets.
func TestChainRebaseRefusesWhenTheBaseSwitchesWhileAsking(t *testing.T) {
	t.Parallel()

	r := mergeRepo(t)
	r.app.actions = settings.MCPActions{Rebase: true}
	ctx := context.Background()
	worktrees := r.tools.services.Worktrees

	commitIn := func(dir, file string) {
		t.Helper()

		if err := os.WriteFile(filepath.Join(dir, file), []byte(file+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"add", "--", file}, {"commit", "--quiet", "-m", "commit " + file}} {
			if _, err := git.NewRunner().Run(ctx, dir, args...); err != nil {
				t.Fatal(err)
			}
		}
	}
	a, err := worktrees.Create(ctx, r.app.state.Root, "a", "")
	if err != nil {
		t.Fatal(err)
	}
	commitIn(a, "a-werk.txt")
	b, err := worktrees.Create(ctx, r.app.state.Root, "b", "agent/a")
	if err != nil {
		t.Fatal(err)
	}
	commitIn(b, "b-werk.txt")
	r.git("merge", "--squash", "agent/a")
	r.git("commit", "--quiet", "-m", "squash a")

	plan, err := worktrees.ChainRebasePlan(ctx, r.app.state.Root, b)
	if err != nil || len(plan.Blockers) != 0 {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	r.app.onConfirm = func() { r.git("checkout", "--quiet", "-b", "ander") }

	text, failed := r.call("chain_rebase", `{"path":"`+filepath.ToSlash(b)+`","head":"`+plan.Head+`"}`)
	if !failed || !strings.Contains(text, "changed while the user was being asked") {
		t.Errorf("chain_rebase na een wissel van de basis: %v, %q", failed, text)
	}
	if got := r.git("rev-parse", "agent/b"); got != plan.Head {
		t.Errorf("agent/b verschoof: %s", got)
	}
}
