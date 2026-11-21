package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// churnCommit maakt een commit met de gegeven titel en auteur, voor een of meer bestanden.
func churnCommit(t *testing.T, dir, author, subject string, files map[string]string) {
	t.Helper()

	for name, content := range files {
		write(t, dir, name, content)
		git(t, dir, "add", "--", name)
	}
	git(t, dir, "-c", "user.name="+author, "-c", "user.email="+author+"@example.com",
		"commit", "--quiet", "--no-gpg-sign", "-m", subject)
}

func churnByPath(report ChurnReport) map[string]FileChurn {
	out := map[string]FileChurn{}
	for _, file := range report.Files {
		out[file.Path] = file
	}

	return out
}

func TestIsFixSubject(t *testing.T) {
	for subject, want := range map[string]bool{
		"Fix crash on start":       true,
		"fixes #12":                true,
		"Bugfix: nil pointer":      true,
		"hotfix for login":         true,
		"Add prefix handling":      false,
		"Revert \"Fix crash\"":     false,
		"Add feature":              false,
		"Fixed the build":          true,
		"Refactor the suffix code": false,
	} {
		if got := IsFixSubject(subject); got != want {
			t.Errorf("IsFixSubject(%q) = %v, want %v", subject, got, want)
		}
	}

	if !IsRevertSubject(`Revert "Add feature"`) || IsRevertSubject("Add feature") {
		t.Error("IsRevertSubject is wrong")
	}
}

func TestFileChurns(t *testing.T) {
	dir := newRepo(t)
	churnCommit(t, dir, "ann", "Add parser", map[string]string{"parser.go": "a\n", "util.go": "u\n"})
	churnCommit(t, dir, "bob", "Fix parser crash", map[string]string{"parser.go": "a\nb\n"})
	churnCommit(t, dir, "ann", `Revert "Fix parser crash"`, map[string]string{"parser.go": "a\n"})
	churnCommit(t, dir, "cas", "Tweak parser", map[string]string{"parser.go": "a\nc\n", "gone.go": "x\n"})
	git(t, dir, "rm", "--quiet", "gone.go")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "Remove gone.go")

	report, err := NewRunner().FileChurns(context.Background(), dir, HotspotOptions{})
	if err != nil {
		t.Fatal(err)
	}

	if report.Commits != 5 || report.Truncated || report.Bulk != 0 {
		t.Fatalf("report = %+v", report)
	}

	files := churnByPath(report)
	if _, ok := files["gone.go"]; ok {
		t.Error("a file that no longer exists on HEAD is listed")
	}

	parser := files["parser.go"]
	if parser.Commits != 4 || parser.Authors != 3 || parser.Fixes != 1 || parser.Reverts != 1 {
		t.Errorf("parser.go = %+v", parser)
	}
	if parser.Size != int64(len("a\nc\n")) {
		t.Errorf("parser.go size = %d", parser.Size)
	}
	if parser.Added != 3 || parser.Deleted != 1 {
		t.Errorf("parser.go lines = +%d -%d", parser.Added, parser.Deleted)
	}

	if util := files["util.go"]; util.Commits != 1 || util.Authors != 1 {
		t.Errorf("util.go = %+v", util)
	}
}

func TestFileChurnsLimitAndWindow(t *testing.T) {
	dir := newRepo(t)
	for i := range 5 {
		churnCommit(t, dir, "ann", fmt.Sprintf("Change %d", i), map[string]string{"a.txt": strings.Repeat("x\n", i+1)})
	}

	report, err := NewRunner().FileChurns(context.Background(), dir, HotspotOptions{MaxCommits: 3})
	if err != nil {
		t.Fatal(err)
	}
	if report.Commits != 3 || !report.Truncated || churnByPath(report)["a.txt"].Commits != 3 {
		t.Errorf("limit: report = %+v", report)
	}

	// Een venster in de toekomst laat niets over.
	report, err = NewRunner().FileChurns(context.Background(), dir, HotspotOptions{Since: time.Now().Add(24 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if report.Commits != 0 || len(report.Files) != 0 {
		t.Errorf("window: report = %+v", report)
	}
}

func TestFileChurnsSkipsBulkCommits(t *testing.T) {
	dir := newRepo(t)
	churnCommit(t, dir, "ann", "Add a", map[string]string{"a.txt": "a\n"})

	bulk := map[string]string{}
	for i := range BulkCommitFiles {
		bulk[filepath.Join("vendor", fmt.Sprintf("f%d.txt", i))] = "v\n"
	}
	churnCommit(t, dir, "ann", "Import vendor", bulk)

	report, err := NewRunner().FileChurns(context.Background(), dir, HotspotOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Bulk != 1 || report.Commits != 2 || len(report.Files) != 1 {
		t.Errorf("report: commits %d, bulk %d, files %d", report.Commits, report.Bulk, len(report.Files))
	}
}

func TestFileChurnsEmptyRepository(t *testing.T) {
	report, err := NewRunner().FileChurns(context.Background(), newRepo(t), HotspotOptions{})
	if err != nil || report.Commits != 0 || len(report.Files) != 0 {
		t.Errorf("report = %+v, err = %v", report, err)
	}
}

func TestFileChurnsCanceled(t *testing.T) {
	dir := newRepo(t)
	commit(t, dir, "a.txt", "a\n")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := NewRunner().FileChurns(ctx, dir, HotspotOptions{}); err == nil {
		t.Error("a canceled context gave no error")
	}
}

func TestFileChurnsPathWithSpacesAndUnicode(t *testing.T) {
	dir := newRepo(t)
	if err := os.MkdirAll(filepath.Join(dir, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	commit(t, dir, "dir/één bestand.txt", "a\n")

	report, err := NewRunner().FileChurns(context.Background(), dir, HotspotOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if churnByPath(report)["dir/één bestand.txt"].Commits != 1 {
		t.Errorf("files = %+v", report.Files)
	}
}
