package git

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestParseDiff(t *testing.T) {
	t.Parallel()

	out := strings.Join([]string{
		"diff --git a/src/main.go b/src/main.go",
		"index 1111111..2222222 100644",
		"--- a/src/main.go",
		"+++ b/src/main.go",
		"@@ -1,3 +1,4 @@ package main",
		" eerste",
		"-oud",
		"+nieuw",
		"+++ lijkt op een header maar is inhoud",
		"",
		"@@ -10 +10,0 @@",
		"-laatste",
		"\\ No newline at end of file",
		"",
	}, "\n")

	diffs, err := ParseDiff([]byte(out))
	if err != nil {
		t.Fatal(err)
	}

	want := []FileDiff{{
		OldPath: "src/main.go",
		NewPath: "src/main.go",
		Hunks: []Hunk{
			{
				Header: "@@ -1,3 +1,4 @@ package main", OldStart: 1, OldLines: 3, NewStart: 1, NewLines: 4,
				Lines: []DiffLine{
					{Kind: LineContext, Content: "eerste", OldNumber: 1, NewNumber: 1},
					{Kind: LineDeleted, Content: "oud", OldNumber: 2},
					{Kind: LineAdded, Content: "nieuw", NewNumber: 2},
					{Kind: LineAdded, Content: "++ lijkt op een header maar is inhoud", NewNumber: 3},
					{Kind: LineContext, Content: "", OldNumber: 3, NewNumber: 4},
				},
			},
			{
				Header: "@@ -10 +10,0 @@", OldStart: 10, OldLines: 1, NewStart: 10, NewLines: 0,
				Lines: []DiffLine{{Kind: LineDeleted, Content: "laatste", OldNumber: 10, NoNewline: true}},
			},
		},
	}}
	if !reflect.DeepEqual(diffs, want) {
		t.Errorf("ParseDiff() =\n%+v\nwant\n%+v", diffs, want)
	}
}

func TestParseDiffHeaders(t *testing.T) {
	t.Parallel()

	out := strings.Join([]string{
		"diff --git a/oud.txt b/nieuw.txt",
		"similarity index 100%",
		"rename from oud.txt",
		"rename to nieuw.txt",
		"diff --git a/plaatje.png b/plaatje.png",
		"new file mode 100644",
		"index 0000000..3333333",
		"Binary files /dev/null and b/plaatje.png differ",
		"diff --git a/script.sh b/script.sh",
		"old mode 100644",
		"new mode 100755",
		"diff --git \"a/tab\\there.txt\" \"b/tab\\there.txt\"",
		"deleted file mode 100644",
		"--- \"a/tab\\there.txt\"",
		"+++ /dev/null",
		"@@ -1 +0,0 @@",
		"-x",
		"",
	}, "\n")

	diffs, err := ParseDiff([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if len(diffs) != 4 {
		t.Fatalf("len = %d, want 4", len(diffs))
	}

	if d := diffs[0]; d.OldPath != "oud.txt" || d.NewPath != "nieuw.txt" || len(d.Hunks) != 0 {
		t.Errorf("hernoemd = %+v", d)
	}
	if d := diffs[1]; !d.Binary || d.NewMode != "100644" {
		t.Errorf("binair = %+v", d)
	}
	if d := diffs[2]; d.OldMode != "100644" || d.NewMode != "100755" {
		t.Errorf("modus = %+v", d)
	}
	if d := diffs[3]; d.OldPath != "tab\there.txt" || d.NewPath != "" || d.OldMode != "100644" || len(d.Hunks) != 1 {
		t.Errorf("verwijderd = %+v", d)
	}
}

func TestParseDiffRejectsGarbage(t *testing.T) {
	t.Parallel()

	for _, in := range []string{
		"diff --git a/x b/x\n@@ kapot @@\n",
		"diff --git a/x b/x\n@@ -1 +1 @@\n?vreemd\n",
	} {
		if _, err := ParseDiff([]byte(in)); err == nil {
			t.Errorf("ParseDiff(%q): verwachtte een fout", in)
		}
	}
}

func TestDiffsOfRepository(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\ntwee\n")
	write(t, dir, "a.txt", "een\ndrie\n")
	write(t, dir, "nieuw.txt", "hallo\nwereld")
	r := NewRunner()
	ctx := context.Background()

	worktree, err := r.DiffWorktree(ctx, dir, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	assertKinds(t, "werkmap", worktree, []LineKind{LineContext, LineDeleted, LineAdded})

	if err := r.Stage(ctx, dir, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	index, err := r.DiffIndex(ctx, dir, "a.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	assertKinds(t, "index", index, []LineKind{LineContext, LineDeleted, LineAdded})

	untracked, err := r.DiffUntracked(ctx, dir, "nieuw.txt")
	if err != nil {
		t.Fatal(err)
	}
	assertKinds(t, "nieuw", untracked, []LineKind{LineAdded, LineAdded})
	if untracked.NewPath != "nieuw.txt" || untracked.OldPath != "" || !untracked.Hunks[0].Lines[1].NoNewline {
		t.Errorf("nieuw = %+v", untracked)
	}

	// Na het stagen is er in de werkmap niets meer te zien.
	empty, err := r.DiffWorktree(ctx, dir, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.Hunks) != 0 {
		t.Errorf("werkmap na stagen = %+v", empty)
	}
}

func TestDiffOfRenamedFile(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "oud.txt", "inhoud\n")
	git(t, dir, "mv", "oud.txt", "nieuw.txt")

	diff, err := NewRunner().DiffIndex(context.Background(), dir, "nieuw.txt", "oud.txt")
	if err != nil {
		t.Fatal(err)
	}
	if diff.OldPath != "oud.txt" || diff.NewPath != "nieuw.txt" || len(diff.Hunks) != 0 {
		t.Errorf("DiffIndex() = %+v", diff)
	}
}

func assertKinds(t *testing.T, name string, diff FileDiff, want []LineKind) {
	t.Helper()

	if len(diff.Hunks) != 1 {
		t.Fatalf("%s: %d hunks, want 1: %+v", name, len(diff.Hunks), diff)
	}

	var got []LineKind
	for _, line := range diff.Hunks[0].Lines {
		got = append(got, line.Kind)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: soorten = %v, want %v", name, got, want)
	}
}
