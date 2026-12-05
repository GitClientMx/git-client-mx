package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

func (r *repo) stashHash() string {
	r.t.Helper()

	var stashes []services.Stash
	if err := json.Unmarshal([]byte(r.ok("list_stashes", `{}`)), &stashes); err != nil || len(stashes) == 0 {
		r.t.Fatalf("list_stashes = %v, %v", stashes, err)
	}

	return stashes[0].Hash
}

func (r *repo) undoItems() []services.UndoItem {
	r.t.Helper()

	var items []services.UndoItem
	if err := json.Unmarshal([]byte(r.ok("list_undo", `{}`)), &items); err != nil {
		r.t.Fatal(err)
	}

	return items
}

func TestStashActions(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	// Uit is uit, en geweigerd is geweigerd: er gebeurt niets.
	if text, failed := r.call("stash_push", `{}`); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("stash_push while the group is off: %v, %q", failed, text)
	}
	r.app.actions = settings.MCPActions{Stash: true}
	if text, failed := r.call("stash_push", `{}`); !failed || !strings.Contains(text, "refused") {
		t.Errorf("stash_push refused: %v, %q", failed, text)
	}
	if got := r.git("stash", "list"); got != "" {
		t.Fatalf("stash list after a refusal = %q", got)
	}

	r.app.approve = true
	result := r.ok("stash_push", `{"message":"wip"}`)
	if !strings.Contains(result, `"message":"wip"`) {
		t.Errorf("stash_push = %s", result)
	}
	asked := r.app.asked[len(r.app.asked)-1]
	if asked.Title != "Stash 1 file" || strings.Join(asked.Details, "|") != "wip||a.txt" {
		t.Errorf("confirmation = %+v", asked)
	}
	if status := r.git("status", "--porcelain"); status != "?? nieuw.txt" {
		t.Errorf("status after stash_push = %q: the untracked file should stay", status)
	}
	if text, failed := r.call("stash_push", `{"message":"leeg"}`); !failed || !strings.Contains(text, "nothing to stash") {
		t.Errorf("stash_push of nothing: %v, %q", failed, text)
	}

	// Terugzetten met en zonder pop.
	hash := r.stashHash()
	r.ok("stash_apply", `{"hash":"`+hash[:8]+`"}`)
	if got := r.git("stash", "list"); got == "" {
		t.Error("stash_apply without pop dropped the stash")
	}
	if status := r.git("status", "--porcelain"); !strings.Contains(status, "a.txt") {
		t.Errorf("status after stash_apply = %q", status)
	}
	r.git("checkout", "--", "a.txt")
	r.ok("stash_apply", `{"hash":"`+hash+`","pop":true}`)
	if got := r.git("stash", "list"); got != "" {
		t.Errorf("stash list after pop = %q", got)
	}

	// Weggooien, en terughalen via Undo.
	r.ok("stash_push", `{}`)
	hash = r.stashHash()
	for name, args := range map[string]string{
		"te kort":    `{"hash":"ab"}`,
		"geen stash": `{"hash":"` + strings.TrimSpace(r.git("rev-parse", "HEAD")) + `"}`,
	} {
		if text, failed := r.call("stash_drop", args); !failed {
			t.Errorf("%s: stash_drop lukte: %s", name, text)
		}
	}
	r.ok("stash_drop", `{"hash":"`+hash+`"}`)
	if got := r.git("stash", "list"); got != "" {
		t.Errorf("stash list after drop = %q", got)
	}

	items := r.undoItems()
	if len(items) == 0 || !strings.HasPrefix(items[0].Title, "Dropped stash") || items[0].Blocked != "" {
		t.Fatalf("list_undo = %+v", items)
	}
	id := `{"id":"` + items[0].ID + `"}`
	if text, failed := r.call("undo_action", id); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("undo_action while the group is off: %v, %q", failed, text)
	}

	r.app.actions.Undo = true
	r.ok("undo_action", id)
	if got := r.git("stash", "list"); got == "" {
		t.Error("the stash did not come back")
	}
	if text, failed := r.call("undo_action", id); !failed || !strings.Contains(text, "no such action") {
		t.Errorf("undo_action twice: %v, %q", failed, text)
	}
}

func TestHistoryActions(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	r.git("stash", "push", "--include-untracked", "-m", "opzij")
	second := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	r.git("switch", "--quiet", "-c", "other", "HEAD~1")

	if text, failed := r.call("cherry_pick", `{"hash":"`+second+`"}`); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("cherry_pick while the group is off: %v, %q", failed, text)
	}

	r.app.actions = settings.MCPActions{History: true, Undo: true}
	r.app.approve = true

	if text, failed := r.call("cherry_pick", `{"hash":"nietbestaand"}`); !failed {
		t.Errorf("cherry_pick of an unknown commit: %s", text)
	}
	r.ok("cherry_pick", `{"hash":"`+second+`"}`)
	if got := r.git("log", "-1", "--format=%s"); got != "Tweede commit" {
		t.Errorf("subject after cherry_pick = %q", got)
	}
	asked := r.app.asked[len(r.app.asked)-1]
	if asked.Title != "Cherry-pick "+second[:7]+" on other" || strings.Join(asked.Details, "|") != "Tweede commit||1 file:|a.txt" {
		t.Errorf("confirmation = %+v", asked)
	}

	r.ok("revert", `{"hash":"`+strings.TrimSpace(r.git("rev-parse", "HEAD"))+`"}`)
	if got := r.git("log", "-1", "--format=%s"); got != `Revert "Tweede commit"` {
		t.Errorf("subject after revert = %q", got)
	}

	// Ongedaan maken: de revert gaat terug, en daarna kan dezelfde actie niet nog eens.
	items := r.undoItems()
	if len(items) < 2 || !strings.HasPrefix(items[0].Title, "Revert of") || items[0].Blocked != "" {
		t.Fatalf("list_undo = %+v", items)
	}
	r.ok("undo_action", `{"id":"`+items[0].ID+`"}`)
	if got := r.git("log", "-1", "--format=%s"); got != "Tweede commit" {
		t.Errorf("subject after undo = %q", got)
	}

	// Een merge-commit kan niet, en niet tijdens een andere bewerking.
	// Een eigen commit op other, anders is de cherry-pick (zelfde seconde, zelfde inhoud) dezelfde
	// commit als op main en is er niets te mergen.
	r.write("b.txt", "extra\n")
	r.git("add", "b.txt")
	r.git("commit", "--quiet", "-m", "Extra")
	r.git("switch", "--quiet", "main")
	r.git("merge", "--quiet", "--no-ff", "-m", "Merge other", "other")
	if text, failed := r.call("revert", `{"hash":"`+strings.TrimSpace(r.git("rev-parse", "HEAD"))+`"}`); !failed || !strings.Contains(text, "merge commit") {
		t.Errorf("revert of a merge commit: %v, %q", failed, text)
	}
	// Met de ouder erbij kan het wel, en zonder merge-commit hoort mainline er niet.
	merge := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	r.ok("revert", `{"hash":"`+merge+`","mainline":1}`)
	if question := r.app.asked[len(r.app.asked)-1]; !strings.HasPrefix(question.Title, "Revert merge ") {
		t.Errorf("vraag = %+v", question)
	}
	head := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	if text, failed := r.call("revert", `{"hash":"`+head+`","mainline":1}`); !failed || !strings.Contains(text, "only for a merge commit") {
		t.Errorf("mainline op een gewone commit: %v, %q", failed, text)
	}

	// Zonder de services zijn de tools er niet.
	bare := NewTools(r.app, Services{})
	for _, name := range []string{"stash_push", "stash_apply", "stash_drop", "cherry_pick", "revert", "list_undo", "undo_action"} {
		if bare.Has(name) {
			t.Errorf("%s zonder service", name)
		}
	}
}
