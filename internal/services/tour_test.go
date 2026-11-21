package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tourCommit maakt een commit met bestanden in (sub)mappen.
func tourCommit(e *env, subject string, files map[string]string) {
	e.t.Helper()

	for name, content := range files {
		full := filepath.Join(e.dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			e.t.Fatal(err)
		}
		e.write(filepath.FromSlash(name), content)
		e.git("add", "--", name)
	}
	e.git("commit", "--quiet", "--no-gpg-sign", "-m", subject)
}

func TestTour(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	tourCommit(e, "Add api", map[string]string{"api/a.go": "0\n", "ui/x.ts": "0\n"})
	for i := range 21 {
		files := map[string]string{"api/a.go": fmt.Sprint(i + 1)}
		if i%2 == 0 {
			files["ui/x.ts"] = fmt.Sprint(i + 1)
		}
		tourCommit(e, fmt.Sprintf("Change %d", i), files)
	}
	tourCommit(e, "Deep", map[string]string{"api/v1/b.go": "1\n"})

	service := NewTourService(e.workspace, NewHotspotService(e.workspace))
	ctx := context.Background()

	tour, err := service.Tour(ctx, e.root, TourQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if tour.Commits != 23 || tour.Months != DefaultHotspotMonths || tour.Head == "" || tour.HeadShort == "" || tour.HeadSubject != "Deep" {
		t.Fatalf("tour = %+v", tour)
	}

	var api, v1 *TourDir
	for i := range tour.Dirs {
		switch tour.Dirs[i].Path {
		case "api":
			api = &tour.Dirs[i]
		case "api/v1":
			v1 = &tour.Dirs[i]
		}
	}
	if api == nil || api.Commits != 23 || api.Depth != 1 || len(api.Samples) == 0 {
		t.Fatalf("api = %+v", api)
	}
	if len(api.Hotspots) == 0 || api.Hotspots[0].Path != "api/a.go" {
		t.Errorf("hotspots of api = %+v, want api/a.go from the hotspot report", api.Hotspots)
	}
	if v1 == nil || v1.Parent != "api" || v1.Depth != 2 {
		t.Errorf("api/v1 = %+v", v1)
	}
	if tour.Dirs[0].Path != "api" {
		t.Errorf("the busiest folder is not first: %s", tour.Dirs[0].Path)
	}

	if len(tour.Pairs) != 1 || tour.Pairs[0].A != "api" || tour.Pairs[0].B != "ui" || tour.Pairs[0].Commits != 12 {
		t.Errorf("pairs = %+v", tour.Pairs)
	}

	for _, want := range []string{"# Map from history", "can differ from the real structure", tour.HeadShort, "### `api/`", "`api/a.go`", "`api/` and `ui/`: 12 commits"} {
		if !strings.Contains(tour.Markdown, want) {
			t.Errorf("markdown lacks %q:\n%s", want, tour.Markdown)
		}
	}

	again, err := service.Tour(ctx, e.root, TourQuery{})
	if err != nil || again.GeneratedAt != tour.GeneratedAt {
		t.Errorf("the second call did not come from the cache (err %v)", err)
	}

	tourCommit(e, "More", map[string]string{"api/a.go": "x\n"})
	changed, err := service.Tour(ctx, e.root, TourQuery{})
	if err != nil || changed.Commits != 24 {
		t.Errorf("after a new commit: %d commits, err %v", changed.Commits, err)
	}
}

func TestTourCancelled(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	tourCommit(e, "Add", map[string]string{"a/b.go": "1\n"})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewTourService(e.workspace, NewHotspotService(e.workspace)).Tour(ctx, e.root, TourQuery{}); err == nil {
		t.Error("a cancelled tour gave no error")
	}
}
