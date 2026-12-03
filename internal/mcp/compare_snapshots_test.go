package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

func TestCompareRefs(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	r.git("branch", "feature")
	r.git("switch", "--quiet", "feature")
	r.write("f.txt", "f\n")
	r.git("add", "f.txt")
	r.git("commit", "--quiet", "-m", "Feature commit")
	r.git("tag", "v1")
	r.git("switch", "--quiet", "main")
	r.git("commit", "--quiet", "--allow-empty", "-m", "Main commit")

	var result compareResult
	if err := json.Unmarshal([]byte(r.ok("compare_refs", `{"a":"main","b":"feature"}`)), &result); err != nil {
		t.Fatal(err)
	}
	if result.Mode != "merge_base" || result.OnlyA != 1 || result.OnlyB != 1 || result.HasMoreA || result.HasMoreB {
		t.Errorf("compare_refs = %+v", result)
	}
	if len(result.OnlyBCommits) != 1 || result.OnlyBCommits[0].Subject != "Feature commit" || result.OnlyACommits[0].Subject != "Main commit" {
		t.Errorf("commits = %+v / %+v", result.OnlyACommits, result.OnlyBCommits)
	}
	if len(result.Files) != 1 || result.Files[0].Path != "f.txt" || result.Files[0].Change != "added" || result.Insertions != 1 {
		t.Errorf("files = %+v (+%d)", result.Files, result.Insertions)
	}
	// Per bestand de regels erbij en eraf, zoals git diff --stat.
	if lines := result.Files[0].Lines; lines == nil || lines.Added != 1 || lines.Deleted != 0 {
		t.Errorf("lines van f.txt = %+v", lines)
	}
	if result.A.Rev != "main" || result.MergeBase == "" || result.MergeBase == result.B.Hash {
		t.Errorf("sides = %+v %+v base %q", result.A, result.B, result.MergeBase)
	}

	// Een tag werkt ook, en limit kapt de lijst af zonder de tellers te veranderen.
	var tagged compareResult
	if err := json.Unmarshal([]byte(r.ok("compare_refs", `{"a":"v1","b":"main","mode":"direct","limit":1}`)), &tagged); err != nil {
		t.Fatal(err)
	}
	if tagged.Mode != "direct" || tagged.OnlyB != 1 || len(tagged.Files) != 1 || tagged.Files[0].Change != "deleted" {
		t.Errorf("direct = %+v", tagged)
	}

	for args, want := range map[string]string{
		`{"a":"main","b":"bestaat-niet"}`:       "bestaat-niet",
		`{"a":"main~1","b":"feature"}`:          "main~1",
		`{"a":"--output=x","b":"feature"}`:      "--output=x",
		`{"a":"main","b":""}`:                   "both a and b",
		`{"a":"main","b":"feature","limit":0}`:  "limit",
		`{"a":"main","b":"feature","mode":"x"}`: "mode",
		`{"a":"main","b":"feature","extra":1}`:  "Invalid arguments",
	} {
		if text, failed := r.call("compare_refs", args); !failed || !strings.Contains(text, want) {
			t.Errorf("compare_refs(%s) = %v, %q; wil %q", args, failed, text, want)
		}
	}

	// Alleen lezen: de werkmap is niet veranderd.
	if status := r.git("status", "--porcelain"); !strings.Contains(status, "a.txt") {
		t.Errorf("status = %q", status)
	}
}

func TestPredictMerge(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	// feature en other beginnen allebei bij main en maken b.txt elk anders; main zelf blijft staan.
	for _, branch := range []string{"feature", "other"} {
		r.git("switch", "--quiet", "-c", branch, "main")
		r.write("b.txt", branch+"\n")
		r.git("add", "b.txt")
		r.git("commit", "--quiet", "-m", "b.txt in "+branch)
	}
	r.git("switch", "--quiet", "main")

	for args, want := range map[string]predictResult{
		// Zonder into: HEAD, de branch die in de app open staat.
		`{"ref":"feature"}`:                  {Into: compareSide{Rev: "HEAD"}, Ref: compareSide{Rev: "feature"}, Kind: "fast_forward", Files: []string{}},
		`{"into":"feature","ref":"other"}`:   {Into: compareSide{Rev: "feature"}, Ref: compareSide{Rev: "other"}, Kind: "conflicts", Files: []string{"b.txt"}},
		`{"into":"feature","ref":"main"}`:    {Into: compareSide{Rev: "feature"}, Ref: compareSide{Rev: "main"}, Kind: "up_to_date", Files: []string{}},
		`{"into":" other ","ref":"feature"}`: {Into: compareSide{Rev: "other"}, Ref: compareSide{Rev: "feature"}, Kind: "conflicts", Files: []string{"b.txt"}},
	} {
		var got predictResult
		if err := json.Unmarshal([]byte(r.ok("predict_merge", args)), &got); err != nil {
			t.Fatal(err)
		}
		if got.Into.Rev != want.Into.Rev || got.Ref.Rev != want.Ref.Rev || got.Kind != want.Kind || !slices.Equal(got.Files, want.Files) {
			t.Errorf("predict_merge(%s) = %+v, wil %+v", args, got, want)
		}
		if got.Into.Hash != r.git("rev-parse", want.Into.Rev) || got.Ref.Hash != r.git("rev-parse", want.Ref.Rev) {
			t.Errorf("predict_merge(%s): hashes %s %s", args, got.Into.Hash, got.Ref.Hash)
		}
	}

	for args, want := range map[string]string{
		`{"ref":""}`:                         "Give ref",
		`{"into":"main"}`:                    "Give ref",
		`{"into":"main","ref":"--output=x"}`: "--output=x",
		`{"into":"main~1","ref":"feature"}`:  "main~1",
		`{"ref":"bestaat-niet"}`:             "bestaat-niet",
		`{"ref":"feature","extra":1}`:        "Invalid arguments",
	} {
		if text, failed := r.call("predict_merge", args); !failed || !strings.Contains(text, want) {
			t.Errorf("predict_merge(%s) = %v, %q; wil %q", args, failed, text, want)
		}
	}

	// Alleen lezen: de werkmap van main heeft nog zijn eigen wijzigingen, en geen b.txt.
	if status := r.git("status", "--porcelain"); !strings.Contains(status, "a.txt") || strings.Contains(status, "b.txt") {
		t.Errorf("status = %q", status)
	}
	if head := r.git("rev-parse", "--abbrev-ref", "HEAD"); head != "main" {
		t.Errorf("HEAD = %q", head)
	}
}

func TestSnapshotTools(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	// Zonder SnapshotService zijn de tools er niet, compare_refs wel.
	if r.tools.Has("list_snapshots") || r.tools.Has("get_snapshot") || !r.tools.Has("compare_refs") {
		t.Fatal("de snapshot-tools horen er zonder SnapshotService niet te zijn")
	}

	snapshots := services.NewSnapshotService(r.workspace, nil)
	svc := r.tools.services
	svc.Snapshots = snapshots
	r.tools = NewTools(r.app, svc)

	var empty struct {
		Snapshots []services.Snapshot `json:"snapshots"`
	}
	if text := r.ok("list_snapshots", `{}`); !strings.Contains(text, `"snapshots":[]`) {
		t.Errorf("list_snapshots zonder snapshots = %s", text)
	} else if err := json.Unmarshal([]byte(text), &empty); err != nil {
		t.Fatal(err)
	}

	made, err := snapshots.Take(t.Context(), r.dir)
	if err != nil || !made {
		t.Fatalf("Take = %v, %v", made, err)
	}

	var list struct {
		Snapshots []services.Snapshot `json:"snapshots"`
		HasMore   bool                `json:"hasMore"`
	}
	if err := json.Unmarshal([]byte(r.ok("list_snapshots", `{}`)), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Snapshots) != 1 || list.HasMore || list.Snapshots[0].FileCount != 2 || list.Snapshots[0].Reason != services.SnapshotManual {
		t.Fatalf("list_snapshots = %+v", list)
	}
	hash := list.Snapshots[0].Hash

	var one struct {
		Hash      string        `json:"hash"`
		Files     []compareFile `json:"files"`
		FileCount int           `json:"fileCount"`
		MoreFiles int           `json:"moreFiles"`
	}
	if err := json.Unmarshal([]byte(r.ok("get_snapshot", `{"hash":"`+hash[:8]+`"}`)), &one); err != nil {
		t.Fatal(err)
	}
	if one.Hash != hash || one.FileCount != 2 || one.MoreFiles != 0 || len(one.Files) != 2 {
		t.Fatalf("get_snapshot = %+v", one)
	}
	paths := one.Files[0].Path + "," + one.Files[1].Path
	if paths != "a.txt,nieuw.txt" {
		t.Errorf("bestanden = %s", paths)
	}

	// Alleen snapshots: een gewone commit of onzin wordt geweigerd.
	head := r.git("rev-parse", "HEAD")
	for args, want := range map[string]string{
		`{"hash":"` + head + `"}`:       "no such snapshot",
		`{"hash":"abc"}`:                "at least 4",
		`{"hash":"zzzzzz"}`:             "no such snapshot",
		`{"hash":"` + hash + `","x":1}`: "Invalid arguments",
	} {
		if text, failed := r.call("get_snapshot", args); !failed || !strings.Contains(text, want) {
			t.Errorf("get_snapshot(%s) = %v, %q; wil %q", args, failed, text, want)
		}
	}

	if text, failed := r.call("list_snapshots", `{"limit":101}`); !failed || !strings.Contains(text, "limit") {
		t.Errorf("list_snapshots limit 101 = %v, %q", failed, text)
	}

	// Terugzetten is een actie: uit is uit, en geweigerd is geweigerd.
	if !r.tools.Has("restore_snapshot") {
		t.Fatal("restore_snapshot ontbreekt terwijl er een SnapshotService is")
	}
	r.git("checkout", "--", "a.txt")
	if err := os.Remove(filepath.Join(r.dir, "nieuw.txt")); err != nil {
		t.Fatal(err)
	}
	restore := `{"hash":"` + hash[:8] + `"}`
	if text, failed := r.call("restore_snapshot", restore); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("restore_snapshot while the group is off: %v, %q", failed, text)
	}
	r.app.actions = settings.MCPActions{Snapshots: true}
	if text, failed := r.call("restore_snapshot", restore); !failed || !strings.Contains(text, "refused") {
		t.Errorf("restore_snapshot refused: %v, %q", failed, text)
	}
	if status := r.git("status", "--porcelain"); status != "" {
		t.Fatalf("status after a refusal = %q", status)
	}

	// Alleen een snapshot uit de lijst, en met een hash die er één van is.
	for args, want := range map[string]string{
		`{"hash":"` + head + `"}`:       "no such snapshot",
		`{"hash":"abc"}`:                "at least 4",
		`{"hash":"` + hash + `","x":1}`: "Invalid arguments",
	} {
		if text, failed := r.call("restore_snapshot", args); !failed || !strings.Contains(text, want) {
			t.Errorf("restore_snapshot(%s) = %v, %q; wil %q", args, failed, text, want)
		}
	}

	r.app.approve = true
	if text := r.ok("restore_snapshot", restore); !strings.Contains(text, "Restored 2 files") {
		t.Errorf("restore_snapshot = %s", text)
	}
	asked := r.app.asked[len(r.app.asked)-1]
	if asked.Title != "Restore snapshot "+git.ShortHash(hash) || asked.Danger || !strings.Contains(strings.Join(asked.Details, "|"), "a.txt") {
		t.Errorf("confirmation = %+v", asked)
	}
	if status := r.git("status", "--porcelain"); !strings.Contains(status, "a.txt") || !strings.Contains(status, "nieuw.txt") {
		t.Errorf("status after restore_snapshot = %q", status)
	}
	if text := r.ok("restore_snapshot", restore); !strings.Contains(text, "Nothing to restore") {
		t.Errorf("second restore_snapshot = %s", text)
	}
}
