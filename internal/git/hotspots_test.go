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

func TestFileChurnsFollowRenames(t *testing.T) {
	dir := newRepo(t)
	churnCommit(t, dir, "ann", "Add old", map[string]string{"old.go": "a\n"})
	churnCommit(t, dir, "bob", "Tweak old", map[string]string{"old.go": "a\nb\nc\nd\n"})
	git(t, dir, "mv", "old.go", "new.go")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "Rename old to new")
	churnCommit(t, dir, "cas", "Tweak new", map[string]string{"new.go": "a\nb\nc\nd\ne\n"})

	plain, err := NewRunner().FileChurns(context.Background(), dir, HotspotOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := churnByPath(plain)["new.go"]; got.Commits != 2 {
		t.Errorf("without following, new.go = %+v", got)
	}

	followed, err := NewRunner().FileChurns(context.Background(), dir, HotspotOptions{FollowRenames: true})
	if err != nil {
		t.Fatal(err)
	}
	files := churnByPath(followed)
	if got := files["new.go"]; got.Commits != 4 || got.Authors != 4 {
		t.Errorf("following, new.go = %+v", got)
	}
	if _, ok := files["old.go"]; ok {
		t.Error("the old name is still listed")
	}
}

func TestFileChurnsFollowRenamesAcrossAChain(t *testing.T) {
	dir := newRepo(t)
	churnCommit(t, dir, "ann", "Add a", map[string]string{"a.go": "1\n2\n3\n4\n"})
	git(t, dir, "mv", "a.go", "b.go")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "a to b")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "mv", "b.go", "sub/c.go")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "b to sub/c")

	report, err := NewRunner().FileChurns(context.Background(), dir, HotspotOptions{FollowRenames: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := churnByPath(report)["sub/c.go"]; got.Commits != 3 {
		t.Errorf("sub/c.go = %+v, files = %+v", got, report.Files)
	}
}

func TestFileChurnsAllBranches(t *testing.T) {
	dir := newRepo(t)
	churnCommit(t, dir, "ann", "Add a", map[string]string{"a.txt": "a\n"})
	git(t, dir, "switch", "--quiet", "-c", "feature")
	churnCommit(t, dir, "bob", "Change a on feature", map[string]string{"a.txt": "a\nb\n"})
	git(t, dir, "switch", "--quiet", "-")

	head, err := NewRunner().FileChurns(context.Background(), dir, HotspotOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := churnByPath(head)["a.txt"]; got.Commits != 1 {
		t.Errorf("HEAD only: a.txt = %+v", got)
	}

	all, err := NewRunner().FileChurns(context.Background(), dir, HotspotOptions{AllBranches: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := churnByPath(all)["a.txt"]; got.Commits != 2 || got.Authors != 2 {
		t.Errorf("all branches: a.txt = %+v", got)
	}
	if all.Commits != 2 {
		t.Errorf("all branches: commits = %d", all.Commits)
	}
}

func TestSplitRename(t *testing.T) {
	tests := []struct {
		spec, oldPath, newPath string
		renamed                bool
	}{
		{"old.go => new.go", "old.go", "new.go", true},
		{"dir/{old.go => new.go}", "dir/old.go", "dir/new.go", true},
		{"{a => b}/file.go", "a/file.go", "b/file.go", true},
		{"src/{ => sub}/file.go", "src/file.go", "src/sub/file.go", true},
		{"src/{sub => }/file.go", "src/sub/file.go", "src/file.go", true},
		{"plain/file.go", "", "", false},
		{"dir/{not a rename}/file.go", "", "", false},
	}

	for _, tt := range tests {
		oldPath, newPath, renamed := splitRename(tt.spec)
		if oldPath != tt.oldPath || newPath != tt.newPath || renamed != tt.renamed {
			t.Errorf("splitRename(%q) = %q, %q, %v", tt.spec, oldPath, newPath, renamed)
		}
	}
}
