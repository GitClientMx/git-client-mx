package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"git-client-mx/internal/services"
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

func TestSnapshotTools(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	// Zonder SnapshotService zijn de tools er niet, compare_refs wel.
	if r.tools.Has("list_snapshots") || r.tools.Has("get_snapshot") || !r.tools.Has("compare_refs") {
		t.Fatal("de snapshot-tools horen er zonder SnapshotService niet te zijn")
	}

	snapshots := services.NewSnapshotService(r.workspace)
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

	// Er is geen tool om terug te zetten.
	if r.tools.Has("restore_snapshot") {
		t.Error("restore_snapshot hoort er niet te zijn")
	}
}
