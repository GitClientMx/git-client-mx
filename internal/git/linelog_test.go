package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// lineHistoryRepo maakt de geschiedenis van een Go-bestand: aangemaakt, een regel in Een
// veranderd, hernoemd van a.go naar b.go, en daarna Een en Twee veranderd met een regel erboven.
// Het geeft de hashes van de vier commits, de oudste eerst.
func lineHistoryRepo(t *testing.T) (string, []string) {
	t.Helper()

	dir := newRepo(t)
	first := commit(t, dir, "a.go", "package a\n\nfunc Een() {\n\treturn 1\n}\n\nfunc Twee() {\n\treturn 2\n}\n")
	second := commit(t, dir, "a.go", "package a\n\nfunc Een() {\n\treturn 11\n}\n\nfunc Twee() {\n\treturn 2\n}\n")
	git(t, dir, "mv", "a.go", "b.go")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "hernoemd")
	renamed := trim(git(t, dir, "rev-parse", "HEAD"))
	third := commit(t, dir, "b.go", "package a\n\n// commentaar\nfunc Een() {\n\treturn 111\n}\n\nfunc Twee() {\n\treturn 22\n}\n")

	return dir, []string{first, second, renamed, third}
}

func TestLineLogFollowsLinesOverARename(t *testing.T) {
	t.Parallel()

	dir, hashes := lineHistoryRepo(t)
	first, second, third := hashes[0], hashes[1], hashes[3]

	// Regels 4-6 van b.go zijn de functie Een.
	commits, err := NewRunner().LineLogCounting(context.Background(), dir, "b.go", "HEAD", LineRange{Start: 4, End: 6}, 0, func(int) {})
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 3 {
		t.Fatalf("got %d commits, want 3 (the rename changed no lines): %+v", len(commits), commits)
	}
	if commits[0].Commit.Hash != third || commits[1].Commit.Hash != second || commits[2].Commit.Hash != first {
		t.Errorf("order = %s %s %s", commits[0].Commit.Hash, commits[1].Commit.Hash, commits[2].Commit.Hash)
	}

	newest := commits[0]
	if newest.Commit.Subject != "commit b.go" || newest.Commit.AuthorName != "Test" || newest.Commit.AuthorTime.IsZero() || len(newest.Commit.Parents) != 1 {
		t.Errorf("newest commit = %+v", newest.Commit)
	}
	if newest.Diff.OldPath != "b.go" || newest.Diff.NewPath != "b.go" || len(newest.Diff.Hunks) != 1 {
		t.Fatalf("newest diff = %+v", newest.Diff)
	}
	hunk := newest.Diff.Hunks[0]
	if hunk.OldStart != 3 || hunk.NewStart != 4 || !hasLine(hunk, LineDeleted, "\treturn 11") || !hasLine(hunk, LineAdded, "\treturn 111") {
		t.Errorf("newest hunk = %+v", hunk)
	}
	// Alleen de regels van Een, niet de wijziging in Twee of de regel erboven.
	if hasLine(hunk, LineAdded, "\treturn 22") || hasLine(hunk, LineAdded, "// commentaar") {
		t.Errorf("hunk has lines outside the range: %+v", hunk)
	}

	// Vóór de hernoeming heette het bestand a.go.
	if d := commits[1].Diff; d.OldPath != "a.go" || d.NewPath != "a.go" || !hasLine(d.Hunks[0], LineAdded, "\treturn 11") {
		t.Errorf("diff before the rename = %+v", d)
	}
	if d := commits[2].Diff; d.OldPath != "" || d.NewPath != "a.go" || !hasLine(d.Hunks[0], LineAdded, "func Een() {") {
		t.Errorf("diff of the first commit = %+v", d)
	}

	// Met een grens, en vanaf een oudere commit (met de regelnummers van die commit).
	commits, err = NewRunner().LineLogCounting(context.Background(), dir, "b.go", "HEAD", LineRange{Start: 4, End: 6}, 1, func(int) {})
	if err != nil || len(commits) != 1 || commits[0].Commit.Hash != third {
		t.Errorf("limit 1: %v, %+v", err, commits)
	}
	commits, err = NewRunner().LineLogCounting(context.Background(), dir, "a.go", second, LineRange{Start: 3, End: 5}, 0, func(int) {})
	if err != nil || len(commits) != 2 || commits[0].Commit.Hash != second {
		t.Errorf("from %s: %v, %+v", second, err, commits)
	}
}

func TestLineLogOfAFunction(t *testing.T) {
	t.Parallel()

	dir, hashes := lineHistoryRepo(t)
	runner := NewRunner()
	ctx := context.Background()

	// Twee veranderde alleen in de laatste commit; daarvoor kwam hij er in de eerste bij.
	commits, err := runner.LineLogCounting(ctx, dir, "b.go", "HEAD", LineRange{Function: "Twee"}, 0, func(int) {})
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 || commits[0].Commit.Hash != hashes[3] || commits[1].Commit.Hash != hashes[0] {
		t.Fatalf("Twee: %+v", commits)
	}
	if !hasLine(commits[0].Diff.Hunks[0], LineAdded, "\treturn 22") || hasLine(commits[0].Diff.Hunks[0], LineAdded, "\treturn 111") {
		t.Errorf("Twee diff = %+v", commits[0].Diff.Hunks)
	}

	// De hele kopregel, met tekens die in een reguliere expressie iets betekenen: letterlijk.
	commits, err = runner.LineLogCounting(ctx, dir, "b.go", "HEAD", LineRange{Function: "func Een() {"}, 0, func(int) {})
	if err != nil || len(commits) != 3 {
		t.Errorf("func Een() {: %v, %d commits", err, len(commits))
	}

	// Een ':' in de naam (C++) sluit de naam niet af, en "." is geen willekeurig teken.
	commit(t, dir, "c.cpp", "void Foo::bar(int x) {\n\treturn;\n}\n\nvoid FooXbar(int x) {\n}\n")
	commits, err = runner.LineLogCounting(ctx, dir, "c.cpp", "HEAD", LineRange{Function: "Foo::bar("}, 0, func(int) {})
	if err != nil || len(commits) != 1 || !hasLine(commits[0].Diff.Hunks[0], LineAdded, "void Foo::bar(int x) {") {
		t.Errorf("Foo::bar: %v, %+v", err, commits)
	}
	if _, err = runner.LineLogCounting(ctx, dir, "c.cpp", "HEAD", LineRange{Function: "Foo.bar"}, 0, func(int) {}); err == nil {
		t.Error(`"Foo.bar" matched; the dot should be literal`)
	}

	// Een functie die er niet is: git meldt het.
	_, err = runner.LineLogCounting(ctx, dir, "b.go", "HEAD", LineRange{Function: "Drie"}, 0, func(int) {})
	var gitErr *Error
	if !errors.As(err, &gitErr) || !strings.Contains(gitErr.Stderr, "Drie") {
		t.Errorf("unknown function: %v", err)
	}
}

func TestLineLogRefusesWhatIsNotARangeOrRevision(t *testing.T) {
	t.Parallel()

	dir, _ := lineHistoryRepo(t)
	runner := NewRunner()
	ctx := context.Background()

	for _, rev := range []string{"", "--output=x", "HEAD~1", "main..HEAD", "HEAD@{1}", "a:b", "-L1,2:b.go"} {
		if _, err := runner.LineLogCounting(ctx, dir, "b.go", rev, LineRange{Start: 1, End: 2}, 0, func(int) {}); !errors.Is(err, ErrInvalidRevision) {
			t.Errorf("rev %q: %v, want ErrInvalidRevision", rev, err)
		}
	}
	for _, lines := range []LineRange{{Start: 0, End: 2}, {Start: 3, End: 2}, {Start: 1, End: maxLineNumber + 1}, {Function: "a\nb"}, {Function: strings.Repeat("a", maxFunctionText+1)}} {
		if _, err := runner.LineLogCounting(ctx, dir, "b.go", "HEAD", lines, 0, func(int) {}); !errors.Is(err, ErrInvalidLineRange) {
			t.Errorf("lines %+v: %v, want ErrInvalidLineRange", lines, err)
		}
	}
	if _, err := runner.LineLogCounting(ctx, dir, "", "HEAD", LineRange{Start: 1, End: 2}, 0, func(int) {}); !errors.Is(err, ErrInvalidLineRange) {
		t.Errorf("empty path: %v", err)
	}
}

func TestValidRevision(t *testing.T) {
	t.Parallel()

	for _, rev := range []string{"HEAD", "main", "feature/x", "v1.0", "abc1234", "release-2026_11", strings.Repeat("a", 40)} {
		if !ValidRevision(rev) {
			t.Errorf("ValidRevision(%q) = false", rev)
		}
	}
	for _, rev := range []string{"", "-x", "--all", "HEAD^", "HEAD~2", "a..b", "a:b", "HEAD@{1}", "a b", "feature/", "x.lock", "a//b", "a/.b", "x.", ".x", "a\\b"} {
		if ValidRevision(rev) {
			t.Errorf("ValidRevision(%q) = true", rev)
		}
	}
}

// TestParseLineLog leest de uitvoer zoals git 2.43 hem geeft: zonder "index"-regel, en een
// eerste commit met "--- /dev/null" maar zonder "new file mode".
func TestParseLineLog(t *testing.T) {
	t.Parallel()

	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	out := "\x1e" + b + "\x00" + a + "\x00Ann\x00ann@example.invalid\x001795085946\x00Hernoemd en veranderd\x00\n\n" +
		"diff --git a/oud.go b/nieuw.go\n--- a/oud.go\n+++ b/nieuw.go\n@@ -3,1 +3,1 @@\n-\treturn 1\n+\treturn 2\n" +
		"\x1e" + a + "\x00\x00Bob\x00bob@example.invalid\x001795085900\x00Eerste\x00\n\n" +
		"diff --git a/oud.go b/oud.go\n--- /dev/null\n+++ b/oud.go\n@@ -0,0 +3,1 @@\n+\treturn 1\n"

	commits, err := parseLineLog([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 {
		t.Fatalf("got %d commits", len(commits))
	}
	if c := commits[0]; c.Commit.Hash != b || c.Commit.Parents[0] != a || c.Commit.Subject != "Hernoemd en veranderd" || c.Diff.OldPath != "oud.go" || c.Diff.NewPath != "nieuw.go" {
		t.Errorf("first = %+v", c)
	}
	if c := commits[1]; len(c.Commit.Parents) != 0 || c.Commit.AuthorName != "Bob" || c.Diff.OldPath != "" || c.Diff.Hunks[0].Lines[0].NewNumber != 3 {
		t.Errorf("second = %+v", c)
	}

	if _, err := parseLineLog([]byte("\x1enot a hash\x00x\n")); err == nil {
		t.Error("a broken record parsed")
	}
}

func TestLinesBefore(t *testing.T) {
	t.Parallel()

	// HEAD had tien regels. In de werkmap kwamen er twee bij na regel 2 (nu 3-4), werd regel 6
	// vervangen door twee regels (nu 8-9), en verdween regel 9 (na wat nu regel 11 is).
	hunks := []Hunk{
		{OldStart: 2, OldLines: 0, NewStart: 3, NewLines: 2},
		{OldStart: 6, OldLines: 1, NewStart: 8, NewLines: 2},
		{OldStart: 9, OldLines: 1, NewStart: 11, NewLines: 0},
	}
	cases := []struct {
		start, end       int
		oldStart, oldEnd int
		ok               bool
		description      string
	}{
		{1, 2, 1, 2, true, "voor alle hunks"},
		{3, 4, 3, 2, false, "alleen nieuwe regels"},
		{2, 5, 2, 3, true, "nieuwe regels in het midden vallen weg"},
		{5, 7, 3, 5, true, "na de toevoeging twee regels terug"},
		{8, 8, 6, 6, true, "een vervangen regel komt uit de regel die hij verving"},
		{9, 10, 6, 7, true, "tot na de vervanging"},
		{12, 12, 10, 10, true, "na de weggehaalde regel"},
		{11, 12, 8, 10, true, "over de weggehaalde regel heen"},
	}
	for _, c := range cases {
		oldStart, oldEnd, ok := linesBefore(hunks, c.start, c.end)
		if ok != c.ok || (ok && (oldStart != c.oldStart || oldEnd != c.oldEnd)) {
			t.Errorf("%s: %d-%d → %d-%d %v, want %d-%d %v", c.description, c.start, c.end, oldStart, oldEnd, ok, c.oldStart, c.oldEnd, c.ok)
		}
	}
}

func TestWorktreeLinesAtHead(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	runner := NewRunner()
	ctx := context.Background()

	if _, _, ok, err := runner.WorktreeLinesAtHead(ctx, dir, "a.txt", 1, 1); err != nil || ok {
		t.Errorf("without HEAD: ok %v, err %v", ok, err)
	}

	commit(t, dir, "a.txt", "een\ntwee\ndrie\n")
	write(t, dir, "a.txt", "nul\neen\ntwee\nDRIE\n")

	start, end, ok, err := runner.WorktreeLinesAtHead(ctx, dir, "a.txt", 2, 4)
	if err != nil || !ok || start != 1 || end != 3 {
		t.Errorf("2-4 → %d-%d %v %v, want 1-3", start, end, ok, err)
	}
	if _, _, ok, err = runner.WorktreeLinesAtHead(ctx, dir, "a.txt", 1, 1); err != nil || ok {
		t.Errorf("a new line: ok %v, err %v", ok, err)
	}

	// Ongewijzigd: dezelfde regels.
	commit(t, dir, "b.txt", "x\ny\n")
	if start, end, ok, err = runner.WorktreeLinesAtHead(ctx, dir, "b.txt", 1, 2); err != nil || !ok || start != 1 || end != 2 {
		t.Errorf("unchanged: %d-%d %v %v", start, end, ok, err)
	}
}

func hasLine(hunk Hunk, kind LineKind, content string) bool {
	for _, line := range hunk.Lines {
		if line.Kind == kind && line.Content == content {
			return true
		}
	}

	return false
}

func TestLineLogCountingReportsEveryCommitOnALongHistory(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	const total = 30
	for i := 0; i < total; i++ {
		commit(t, dir, "a.go", fmt.Sprintf("package a\n\nvar X = %q\n", strings.Repeat("1", i+1)))
	}

	var seen []int
	commits, err := NewRunner().LineLogCounting(context.Background(), dir, "a.go", "HEAD", LineRange{Start: 3, End: 3}, 0, func(count int) { seen = append(seen, count) })
	if err != nil || len(commits) != total {
		t.Fatalf("got %d commits, %v; want %d", len(commits), err, total)
	}
	if len(seen) == 0 || seen[len(seen)-1] != total {
		t.Fatalf("the last count = %v, want %d", seen, total)
	}
	for i := 1; i < len(seen); i++ {
		if seen[i] <= seen[i-1] {
			t.Fatalf("the count does not grow: %v", seen)
		}
	}
}
