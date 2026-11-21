package git

import (
	"context"
	"fmt"
	"testing"
)

func TestTourDirs(t *testing.T) {
	for file, want := range map[string][2]string{
		"main.go":         {".", ""},
		"cmd/main.go":     {"cmd", ""},
		"a/b/c.go":        {"a", "a/b"},
		"a/b/c/d/file.go": {"a", "a/b"},
	} {
		top, second := tourDirs(file)
		if top != want[0] || second != want[1] {
			t.Errorf("tourDirs(%q) = %q, %q; want %q, %q", file, top, second, want[0], want[1])
		}
	}
}

func dirByPath(scan TourScan) map[string]DirActivity {
	out := map[string]DirActivity{}
	for _, dir := range scan.Dirs {
		out[dir.Path] = dir
	}

	return out
}

func TestDirActivities(t *testing.T) {
	dir := newRepo(t)
	churnCommit(t, dir, "ann", "Add api", map[string]string{"api/a.go": "1\n", "api/v1/b.go": "1\n", "README.md": "r\n"})
	churnCommit(t, dir, "bob", "Add ui", map[string]string{"ui/x.ts": "1\n", "api/v1/b.go": "2\n"})
	churnCommit(t, dir, "ann", "Change api and ui", map[string]string{"api/a.go": "2\n", "ui/x.ts": "2\n"})
	churnCommit(t, dir, "ann", "Change api again", map[string]string{"api/a.go": "3\n"})

	scan, err := NewRunner().DirActivities(context.Background(), dir, TourOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if scan.Commits != 4 || scan.Bulk != 0 || scan.Truncated {
		t.Fatalf("scan = %+v", scan)
	}

	dirs := dirByPath(scan)
	api := dirs["api"]
	if api.Depth != 1 || api.Commits != 4 || api.Authors != 2 || api.Top.Name != "ann" || api.Top.Commits != 3 || api.Last.Name != "ann" {
		t.Errorf("api = %+v", api)
	}
	if len(api.Samples) != 3 {
		t.Errorf("api samples = %v, want the 3 newest commits", api.Samples)
	}
	if v1 := dirs["api/v1"]; v1.Depth != 2 || v1.Commits != 2 || v1.Authors != 2 {
		t.Errorf("api/v1 = %+v", v1)
	}
	if ui := dirs["ui"]; ui.Commits != 2 || ui.Last.Name != "ann" {
		t.Errorf("ui = %+v", ui)
	}
	if root := dirs[RootDir]; root.Commits != 1 {
		t.Errorf("root = %+v", root)
	}

	var pair *DirPair
	for i := range scan.Pairs {
		if scan.Pairs[i].A == "api" && scan.Pairs[i].B == "ui" {
			pair = &scan.Pairs[i]
		}
	}
	if pair == nil || pair.Depth != 1 || pair.Commits != 2 || len(pair.Samples) != 2 {
		t.Errorf("pair api+ui = %+v (all: %+v)", pair, scan.Pairs)
	}
}

func TestDirActivitiesSkipsBulkAndTruncates(t *testing.T) {
	dir := newRepo(t)
	bulk := map[string]string{}
	for i := range BulkCommitFiles {
		bulk[fmt.Sprintf("gen%d/f.txt", i)] = "x\n"
	}
	churnCommit(t, dir, "ann", "Import everything", bulk)
	churnCommit(t, dir, "ann", "Add one", map[string]string{"one/a.go": "1\n"})
	churnCommit(t, dir, "ann", "Add two", map[string]string{"two/a.go": "1\n"})

	scan, err := NewRunner().DirActivities(context.Background(), dir, TourOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if scan.Commits != 3 || scan.Bulk != 1 || len(scan.Dirs) != 2 || len(scan.Pairs) != 0 {
		t.Errorf("scan = %d commits, %d bulk, %d dirs, %d pairs", scan.Commits, scan.Bulk, len(scan.Dirs), len(scan.Pairs))
	}

	limited, err := NewRunner().DirActivities(context.Background(), dir, TourOptions{MaxCommits: 1})
	if err != nil {
		t.Fatal(err)
	}
	if limited.Commits != 1 || !limited.Truncated || dirByPath(limited)["two"].Commits != 1 {
		t.Errorf("limited = %+v", limited)
	}
}

func TestDirActivitiesCancelledAndEmpty(t *testing.T) {
	dir := newRepo(t)

	scan, err := NewRunner().DirActivities(context.Background(), dir, TourOptions{})
	if err != nil || scan.Commits != 0 {
		t.Fatalf("empty repository: %+v, %v", scan, err)
	}

	churnCommit(t, dir, "ann", "Add", map[string]string{"a/b.go": "1\n"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewRunner().DirActivities(ctx, dir, TourOptions{}); err == nil {
		t.Error("a cancelled context gave no error")
	}
}
