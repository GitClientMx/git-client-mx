package mcp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/services"
)

func withInsight(r *repo) {
	svc := r.tools.services
	svc.Hotspots = services.NewHotspotService(r.workspace)
	svc.Health = services.NewHealthService(r.workspace)
	r.tools = NewTools(r.app, svc)
}

func TestGetHotspots(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	if r.tools.Has("get_hotspots") || r.tools.Has("get_health") {
		t.Fatal("get_hotspots en get_health horen er zonder service niet te zijn")
	}
	withInsight(r)

	r.write("b.txt", "b\n")
	r.git("add", "b.txt")
	r.git("commit", "--quiet", "-m", "Fix: b")

	var report services.HotspotReport
	if err := json.Unmarshal([]byte(r.ok("get_hotspots", `{}`)), &report); err != nil {
		t.Fatal(err)
	}
	if report.Total != 2 || len(report.Files) != 2 || report.Months != services.DefaultHotspotMonths || report.Files[0].Path != "a.txt" || report.Files[0].Commits != 2 {
		t.Fatalf("report = %+v", report)
	}

	var one services.HotspotReport
	if err := json.Unmarshal([]byte(r.ok("get_hotspots", `{"limit":1,"months":6}`)), &one); err != nil {
		t.Fatal(err)
	}
	if len(one.Files) != 1 || one.Total != 2 || one.Months != 6 {
		t.Errorf("limit 1 = %+v", one)
	}

	// Met paden alleen wat medium of hoog is: in deze kleine repository niets, en dus een lege lijst en geen null.
	if text := r.ok("get_hotspots", `{"paths":["a.txt","b.txt"]}`); !strings.Contains(text, `"files":[]`) {
		t.Errorf("paths = %s", text)
	}
}

func TestGetHotspotsRejectsBadArguments(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	withInsight(r)

	cases := []struct{ args, want string }{
		{`{"months":-1}`, "months must be between"},
		{`{"months":241}`, "months must be between"},
		{`{"limit":101}`, "limit must be between"},
		{`{"paths":["a.txt"],"months":3}`, "cannot be combined"},
		{`{"paths":["a.txt"],"allBranches":true}`, "cannot be combined"},
		{`{"paths":["a.txt"],"limit":5}`, "cannot be combined"},
		{`{"nope":1}`, "Invalid arguments"},
	}

	for _, item := range cases {
		if text, failed := r.call("get_hotspots", item.args); !failed || !strings.Contains(text, item.want) {
			t.Errorf("get_hotspots(%s) = %q, failed=%v, want an error with %q", item.args, text, failed, item.want)
		}
	}
}

func TestGetHealth(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	withInsight(r)

	// Twee namen die alleen in hoofdletters verschillen, zonder bestanden: via de index, zodat het ook op Windows kan.
	blob := r.git("hash-object", "-w", "a.txt")
	r.git("update-index", "--add", "--cacheinfo", "100644,"+blob+",Readme.md")
	r.git("update-index", "--add", "--cacheinfo", "100644,"+blob+",README.md")

	// Een tekstbestand met CRLF in de index.
	r.write("dos.txt", "een\r\ntwee\r\n")
	r.git("-c", "core.autocrlf=false", "add", "dos.txt")

	text := r.ok("get_health", `{}`)

	var health healthResult
	if err := json.Unmarshal([]byte(text), &health); err != nil {
		t.Fatal(err)
	}
	if health.Files < 4 || health.CaseCollisions.Count != 1 || len(health.CaseCollisions.Groups) != 1 || len(health.CaseCollisions.Groups[0]) != 2 {
		t.Errorf("case collisions = %+v (files %d)", health.CaseCollisions, health.Files)
	}
	if health.LineEndings.CRLF.Count != 1 || len(health.LineEndings.CRLF.Paths) != 1 || health.LineEndings.CRLF.Paths[0] != "dos.txt" {
		t.Errorf("line endings = %+v", health.LineEndings)
	}
	if health.LongPaths.Paths == nil || health.ReservedNames.Paths == nil || health.LargeFiles.Paths == nil {
		t.Errorf("een lege controle hoort [] te zijn en geen null: %s", text)
	}

	// Wat de gebruiker in de app beslist of wat op zijn schijf staat, hoort er niet in.
	for _, hidden := range []string{"gitattributes", "proposal", `"base"`, r.app.state.Root} {
		if strings.Contains(strings.ToLower(text), strings.ToLower(hidden)) {
			t.Errorf("get_health noemt %q:\n%s", hidden, text)
		}
	}
}

func TestFirstPathsCutsTheList(t *testing.T) {
	t.Parallel()

	paths := make([]string, 0, maxHealthPaths+5)
	for range maxHealthPaths + 5 {
		paths = append(paths, "x")
	}

	if cut := firstPaths(paths, len(paths)); len(cut.Paths) != maxHealthPaths || !cut.More || cut.Count != maxHealthPaths+5 {
		t.Errorf("cut = %+v", cut)
	}
	// De service kapt zelf af op MaxHealthPaths en noemt het echte aantal: dan zijn er meer dan getoond.
	if cut := firstPaths([]string{"a"}, 9); !cut.More || cut.Count != 9 {
		t.Errorf("service cut = %+v", cut)
	}
	if whole := firstPaths(nil, 0); whole.Paths == nil || whole.More {
		t.Errorf("empty = %+v", whole)
	}
}

func TestOriginOfKeepsTheRequestOut(t *testing.T) {
	t.Parallel()

	if originOf(nil) != nil {
		t.Error("geen herkomst hoort nil te blijven")
	}

	data, err := json.Marshal(originOf(&services.Origin{Agent: "Claude Code", Model: "opus", Time: time.Unix(1700000000, 0).UTC(), Request: "GEHEIME OPDRACHT"}))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(data); strings.Contains(text, "GEHEIME") || !strings.Contains(text, `"agent":"Claude Code"`) || !strings.Contains(text, `"model":"opus"`) {
		t.Errorf("origin = %s", text)
	}
}

func TestPlainCommitsHaveNoOrigin(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	if text := r.ok("get_log", `{"limit":2}`); strings.Contains(text, `"origin"`) {
		t.Errorf("get_log: %s", text)
	}
	head := r.git("rev-parse", "HEAD")
	if text := r.ok("get_commit", `{"hash":"`+head+`"}`); strings.Contains(text, `"origin"`) {
		t.Errorf("get_commit: %s", text)
	}
}
