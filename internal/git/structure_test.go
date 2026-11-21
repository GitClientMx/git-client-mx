package git

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// blockText maakt n regels die elk lang genoeg zijn om als verplaatst blok te tellen (git eist 20 letters en cijfers).
func blockText(prefix string, n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "%s line number %d of the function body\n", prefix, i)
	}

	return b.String()
}

func TestStructureWorktree(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	write(t, dir, "old_name.txt", blockText("renamed", 12))
	write(t, dir, "reformat.go", "package x\n\nfunc f() {\n\treturn\n}\n")
	write(t, dir, "indent.py", "def f():\n    return 1\n")
	write(t, dir, "src.txt", blockText("alpha", 30)+"keep one\nkeep two\n")
	write(t, dir, "dst.txt", "header\n")
	commit(t, dir, "base.txt", "base\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "setup")

	// Een zuivere verplaatsing, een herformattering, een Python-herformattering (telt niet), en een
	// blok dat van src.txt naar dst.txt gaat naast een echte wijziging.
	git(t, dir, "mv", "old_name.txt", "new_name.txt")
	write(t, dir, "reformat.go", "package x\n\nfunc f() {\n        return\n}\n")
	write(t, dir, "indent.py", "def f():\n        return 1\n")
	write(t, dir, "src.txt", "keep one\nkeep two\n")
	write(t, dir, "dst.txt", "header\n"+blockText("alpha", 30)+"a real change\n")
	git(t, dir, "add", "-A")

	got, err := NewRunner().StructureWorktree(context.Background(), dir, true)
	if err != nil {
		t.Fatal(err)
	}

	if want := []FileMove{{OldPath: "old_name.txt", NewPath: "new_name.txt"}}; !reflect.DeepEqual(got.Moved, want) {
		t.Errorf("Moved = %+v, want %+v", got.Moved, want)
	}
	if want := []string{"reformat.go"}; !reflect.DeepEqual(got.Reformatted, want) {
		t.Errorf("Reformatted = %v, want %v (indent.py is whitespace-sensitive)", got.Reformatted, want)
	}

	wantBlocks := []MovedBlock{{FromPath: "src.txt", FromStart: 1, ToPath: "dst.txt", ToStart: 2, Lines: 30}}
	if !reflect.DeepEqual(got.Blocks, wantBlocks) {
		t.Errorf("Blocks = %+v, want %+v", got.Blocks, wantBlocks)
	}
	if got.MovedLines != 30 {
		t.Errorf("MovedLines = %d, want 30", got.MovedLines)
	}

	wantLines := []MovedLines{
		{Path: "dst.txt", New: []StructureRange{{Start: 2, End: 31}}},
		{Path: "src.txt", Old: []StructureRange{{Start: 1, End: 30}}},
	}
	if !reflect.DeepEqual(sortedByPath(got.Lines), wantLines) {
		t.Errorf("Lines = %+v, want %+v", got.Lines, wantLines)
	}
}

func sortedByPath(lines []MovedLines) []MovedLines {
	out := append([]MovedLines(nil), lines...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j].Path < out[i].Path {
				out[i], out[j] = out[j], out[i]
			}
		}
	}

	return out
}

// Een echte wijziging naast een verplaatsing blijft gewoon in de diff: die regel is nergens als verplaatst gemarkeerd.
func TestStructureKeepsRealChanges(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	write(t, dir, "a.txt", blockText("block", 25))
	commit(t, dir, "b.txt", "x\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "setup")

	// Eén regel binnen het blok verandert: dan is het geen verplaatsing meer.
	write(t, dir, "a.txt", "")
	write(t, dir, "b.txt", "x\n"+strings.Replace(blockText("block", 25), "number 13 of", "number 13 CHANGED of", 1))
	git(t, dir, "add", "-A")

	got, err := NewRunner().StructureWorktree(context.Background(), dir, true)
	if err != nil {
		t.Fatal(err)
	}

	for _, file := range got.Lines {
		for _, r := range file.New {
			if r.Start <= 14 && r.End >= 14 {
				t.Errorf("de gewijzigde regel 14 van %s is als verplaatst gemarkeerd: %+v", file.Path, file.New)
			}
		}
	}
	for _, block := range got.Blocks {
		if block.Lines >= 25 {
			t.Errorf("een blok met een gewijzigde regel mag niet als geheel verplaatst gelden: %+v", block)
		}
	}
}

func TestStructureCommitAndRange(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "one.txt", blockText("move", 12))
	git(t, dir, "mv", "one.txt", "two.txt")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "move")
	second := trim(git(t, dir, "rev-parse", "HEAD"))
	runner := NewRunner()

	byCommit, err := runner.StructureCommit(context.Background(), dir, second, []string{first})
	if err != nil {
		t.Fatal(err)
	}
	byRange, err := runner.StructureRange(context.Background(), dir, first, second)
	if err != nil {
		t.Fatal(err)
	}

	want := []FileMove{{OldPath: "one.txt", NewPath: "two.txt"}}
	if !reflect.DeepEqual(byCommit.Moved, want) || !reflect.DeepEqual(byRange.Moved, want) {
		t.Errorf("Moved = %+v and %+v, want %+v", byCommit.Moved, byRange.Moved, want)
	}

	// De eerste commit (zonder ouder) heeft niets verplaatst.
	root, err := runner.StructureCommit(context.Background(), dir, first, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(root.Moved) != 0 || len(root.Blocks) != 0 {
		t.Errorf("root commit: %+v", root)
	}

	if _, err := runner.StructureRange(context.Background(), dir, "--output=x", second); err == nil {
		t.Error("StructureRange accepteert een optie als revisie")
	}
}

func TestStructureEmpty(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "a\n")

	got, err := NewRunner().StructureWorktree(context.Background(), dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Moved) != 0 || len(got.Reformatted) != 0 || len(got.Blocks) != 0 || got.MovedLines != 0 {
		t.Errorf("zonder wijzigingen: %+v", got)
	}
}

func TestParseFileMoves(t *testing.T) {
	t.Parallel()

	out := ":100644 100644 aaa bbb M\x00m.txt\x00" +
		":100644 100644 aaa aaa R100\x00a\x00b\x00" +
		":100644 100755 aaa aaa R100\x00modus\x00modus2\x00" +
		":100644 100644 aaa ccc R087\x00x\x00y\x00" +
		":100644 100644 aaa aaa C100\x00src\x00copy\x00"
	got, err := parseFileMoves([]byte(out))
	if err != nil {
		t.Fatal(err)
	}

	want := []FileMove{{OldPath: "a", NewPath: "b"}, {OldPath: "src", NewPath: "copy", Copy: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("moves = %+v, want %+v", got, want)
	}

	if _, err := parseFileMoves([]byte("kapot\x00")); err == nil {
		t.Error("parseFileMoves(kapot) = nil error")
	}
}

func TestParseMovedBlocksColors(t *testing.T) {
	t.Parallel()

	patch := strings.Join([]string{
		"diff --git a/a b/a\x1b[m",
		"--- a/a\x1b[m",
		"+++ b/a\x1b[m",
		"@@ -1,3 +1,1 @@\x1b[m",
		"\x1b[36m-\x1b[m\x1b[36mmoved one\x1b[m",
		"\x1b[36m-\x1b[m\x1b[36mmoved two\x1b[m",
		"\x1b[31m-\x1b[m\x1b[31mgone\x1b[m",
		" keep",
		"diff --git a/b b/b\x1b[m",
		"--- a/b\x1b[m",
		"+++ b/b\x1b[m",
		"@@ -0,0 +5,3 @@\x1b[m",
		"\x1b[35m+\x1b[m\x1b[35mmoved one\x1b[m",
		"\x1b[35m+\x1b[m\x1b[35mmoved two\x1b[m",
		"\x1b[32m+\x1b[m\x1b[32mnew\x1b[m",
		"",
	}, "\n")

	lines, blocks, count, err := parseMovedBlocks([]byte(patch))
	if err != nil {
		t.Fatal(err)
	}

	if want := []MovedBlock{{FromPath: "a", FromStart: 1, ToPath: "b", ToStart: 5, Lines: 2}}; !reflect.DeepEqual(blocks, want) {
		t.Errorf("blocks = %+v, want %+v", blocks, want)
	}
	if want := []MovedLines{{Path: "a", Old: []StructureRange{{Start: 1, End: 2}}}, {Path: "b", New: []StructureRange{{Start: 5, End: 6}}}}; !reflect.DeepEqual(lines, want) {
		t.Errorf("lines = %+v, want %+v", lines, want)
	}
	if count != 2 {
		t.Errorf("count = %d, want 2", count)
	}

	if _, _, _, err := parseMovedBlocks([]byte("@@ -1,1 +1,1 @@\nkapot\n")); err == nil {
		t.Error("parseMovedBlocks(kapot) = nil error")
	}
}

func TestWhitespaceSensitive(t *testing.T) {
	t.Parallel()

	for file, want := range map[string]bool{"a.py": true, "x/b.YAML": true, "Makefile": true, "src/Makefile": true, "a.go": false, "a.ts": false, "README.md": true} {
		if got := whitespaceSensitive(file); got != want {
			t.Errorf("whitespaceSensitive(%q) = %v, want %v", file, got, want)
		}
	}
}
