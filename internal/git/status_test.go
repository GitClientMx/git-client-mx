package git

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseStatus(t *testing.T) {
	t.Parallel()

	records := []string{
		"# branch.oid 0123456789abcdef0123456789abcdef01234567",
		"# branch.head feature/x",
		"# branch.upstream origin/feature/x",
		"# branch.ab +2 -1",
		"# branch.stash 3",
		"1 .M N... 100644 100644 100644 aaa aaa src/main.go",
		"1 A. N... 000000 100644 100644 000 bbb nieuw bestand.txt",
		"1 MD N... 100644 100644 000000 ccc ddd weg.txt",
		"2 R. N... 100644 100644 100644 eee eee R100 docs/nieuw.md", "docs/oud.md",
		"u UU N... 100644 100644 100644 100644 f1 f2 f3 conflict.txt",
		"u AU N... 000000 100644 100644 100644 f1 f2 f3 van-ons.txt",
		"1 .M S.M. 160000 160000 160000 g1 g1 vendor/lib",
		"? notities/één.txt",
		"! genegeerd.log",
	}
	out := []byte(strings.Join(records, "\x00") + "\x00")

	got, err := ParseStatus(out)
	if err != nil {
		t.Fatal(err)
	}

	want := Status{
		Head:     Head{Branch: "feature/x", Commit: "0123456789abcdef0123456789abcdef01234567"},
		Upstream: "origin/feature/x",
		Ahead:    2,
		Behind:   1,
		Files: []FileStatus{
			{Path: "src/main.go", Unstaged: ChangeModified},
			{Path: "nieuw bestand.txt", Staged: ChangeAdded},
			{Path: "weg.txt", Staged: ChangeModified, Unstaged: ChangeDeleted},
			{Path: "docs/nieuw.md", OrigPath: "docs/oud.md", Staged: ChangeRenamed},
			{Path: "conflict.txt", Conflict: ConflictBothModified},
			{Path: "van-ons.txt", Conflict: ConflictAddedByUs},
			{Path: "vendor/lib", Unstaged: ChangeModified, Submodule: true, SubmoduleModified: true},
			{Path: "notities/één.txt", Unstaged: ChangeUntracked},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseStatus() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestParseStatusUnbornAndDetached(t *testing.T) {
	t.Parallel()

	got, err := ParseStatus([]byte("# branch.oid (initial)\x00# branch.head main\x00"))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Head{Branch: "main", Unborn: true}); got.Head != want {
		t.Errorf("Head = %+v, want %+v", got.Head, want)
	}

	got, err = ParseStatus([]byte("# branch.oid abc\x00# branch.head (detached)\x00"))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Head{Commit: "abc", Detached: true}); got.Head != want {
		t.Errorf("Head = %+v, want %+v", got.Head, want)
	}
}

func TestParseStatusRejectsGarbage(t *testing.T) {
	t.Parallel()

	for _, in := range []string{"1 .M kort\x00", "2 R. N... 1 2 3 a b R100 pad\x00", "x vreemd\x00", "# branch.ab nee\x00"} {
		if _, err := ParseStatus([]byte(in)); err == nil {
			t.Errorf("ParseStatus(%q): verwachtte een fout", in)
		}
	}
}

func TestStatusOfRepository(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "a\n")
	commit(t, dir, "b.txt", "b\n")
	write(t, dir, "a.txt", "a2\n")
	write(t, dir, "map/c.txt", "c\n")
	git(t, dir, "mv", "b.txt", "b2.txt")

	status, err := NewRunner().Status(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}

	want := []FileStatus{
		{Path: "a.txt", Unstaged: ChangeModified},
		{Path: "b2.txt", OrigPath: "b.txt", Staged: ChangeRenamed},
		{Path: "map/c.txt", Unstaged: ChangeUntracked},
	}
	if !reflect.DeepEqual(status.Files, want) {
		t.Errorf("Files =\n%+v\nwant\n%+v", status.Files, want)
	}
	if status.Head.Branch != "main" || status.Head.Commit == "" {
		t.Errorf("Head = %+v", status.Head)
	}
}

// write schrijft een bestand in de werkmap en maakt de map erheen aan.
func write(t *testing.T, dir, file, content string) {
	t.Helper()

	path := filepath.Join(dir, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
