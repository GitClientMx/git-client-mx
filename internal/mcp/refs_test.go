package mcp

import (
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

func TestRefToolsTagRenameAndDelete(t *testing.T) {
	t.Parallel()

	r := mergeRepo(t)
	r.app.approve = true

	r.git("branch", "oud")
	r.app.actions = settings.MCPActions{Branches: true}
	if text, failed := r.call("delete_branch", `{"name":"oud"}`); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("zonder de groep: %v, %q", failed, text)
	}
	r.app.actions = settings.MCPActions{Refs: true}

	r.ok("create_tag", `{"name":"v1","message":"Eerste versie"}`)
	if kind := strings.TrimSpace(r.git("cat-file", "-t", "v1")); kind != "tag" {
		t.Errorf("v1 is een %s, want an annotated tag", kind)
	}
	r.ok("create_tag", `{"name":"v1-licht","target":"oud"}`)

	r.ok("rename_branch", `{"name":"oud","new_name":"nieuw"}`)
	if branches := r.git("branch", "--list"); strings.Contains(branches, "oud") || !strings.Contains(branches, "nieuw") {
		t.Errorf("branches = %q", branches)
	}

	r.ok("delete_branch", `{"name":"nieuw"}`)
	if question := r.app.asked[len(r.app.asked)-1]; !question.Danger {
		t.Errorf("vraag = %+v", question)
	}

	// Een branch met eigen commits blijft, en daar komt geen vraag over.
	r.branchWith("eigen", "f.txt", "f\n")
	asked := len(r.app.asked)
	for _, args := range []string{`{"name":"eigen"}`, `{"name":"main"}`, `{"name":"bestaat-niet"}`} {
		if text, failed := r.call("delete_branch", args); !failed {
			t.Errorf("delete_branch %s hoort te weigeren: %q", args, text)
		}
	}
	if len(r.app.asked) != asked {
		t.Errorf("er is gevraagd naar iets dat toch geweigerd wordt")
	}
	if !strings.Contains(r.git("branch", "--list"), "eigen") {
		t.Error("eigen is weg")
	}
}

func TestRebaseToolReplaysOnlyUnpublishedCommits(t *testing.T) {
	t.Parallel()

	r := mergeRepo(t)
	r.app.approve = true
	r.app.actions = settings.MCPActions{Rebase: true}

	r.git("checkout", "--quiet", "-b", "werk")
	r.write("w.txt", "werk\n")
	r.git("add", "w.txt")
	r.git("commit", "--quiet", "-m", "Mijn werk")

	if text, failed := r.call("rebase", `{"onto":"main"}`); !failed || !strings.Contains(text, "Nothing to do") {
		t.Errorf("rebase zonder nieuwe commits op main: %v, %q", failed, text)
	}

	r.git("checkout", "--quiet", "main")
	r.write("m.txt", "main\n")
	r.git("add", "m.txt")
	r.git("commit", "--quiet", "-m", "Op main")
	r.git("checkout", "--quiet", "werk")

	// Staat de commit al op een remote, dan niet.
	r.git("update-ref", "refs/remotes/origin/werk", "HEAD")
	if text, failed := r.call("rebase", `{"onto":"main"}`); !failed || !strings.Contains(text, "remote branch") {
		t.Errorf("rebase van een gepushte commit: %v, %q", failed, text)
	}
	r.git("update-ref", "-d", "refs/remotes/origin/werk")

	// Met een ongecommitte wijziging ook niet.
	r.write("w.txt", "bezig\n")
	if text, failed := r.call("rebase", `{"onto":"main"}`); !failed || !strings.Contains(text, "clean working tree") {
		t.Errorf("rebase met wijzigingen: %v, %q", failed, text)
	}
	r.git("checkout", "--", "w.txt")

	r.ok("rebase", `{"onto":"main"}`)
	question := r.app.asked[len(r.app.asked)-1]
	if !question.Danger || !strings.Contains(strings.Join(question.Details, "\n"), "Mijn werk") {
		t.Errorf("vraag = %+v", question)
	}
	if parent := strings.TrimSpace(r.git("log", "-1", "--format=%s", "HEAD^")); parent != "Op main" {
		t.Errorf("ouder na de rebase = %q", parent)
	}
}
