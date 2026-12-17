package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestBuildPatchForwardAndReverse(t *testing.T) {
	t.Parallel()

	diff := FileDiff{Hunks: []Hunk{{
		Header: "@@ -1,4 +1,4 @@", OldStart: 1, OldLines: 4, NewStart: 1, NewLines: 4,
		Lines: []DiffLine{
			{Kind: LineContext, Content: "een"},
			{Kind: LineDeleted, Content: "twee"},
			{Kind: LineDeleted, Content: "drie"},
			{Kind: LineAdded, Content: "TWEE"},
			{Kind: LineAdded, Content: "DRIE"},
			{Kind: LineContext, Content: "vier"},
		},
	}}}
	choose := []LineSelection{{Hunk: 0, Header: "@@ -1,4 +1,4 @@", Lines: []int{1, 3}}}

	forward, err := BuildPatch(diff, "a.txt", choose, Forward)
	if err != nil {
		t.Fatal(err)
	}
	// Niet gekozen: "drie" blijft (context), "DRIE" komt er niet bij. Per paar: TWEE komt op de
	// plek van twee, dus voor drie.
	wantForward := "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1,4 +1,4 @@\n een\n-twee\n+TWEE\n drie\n vier\n"
	if string(forward) != wantForward {
		t.Errorf("Forward =\n%s\nwant\n%s", forward, wantForward)
	}

	reverse, err := BuildPatch(diff, "a.txt", choose, Reverse)
	if err != nil {
		t.Fatal(err)
	}
	// Achterstevoren: "DRIE" staat al in de nieuwe kant (context), "drie" valt weg.
	wantReverse := "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1,4 +1,4 @@\n een\n-twee\n+TWEE\n DRIE\n vier\n"
	if string(reverse) != wantReverse {
		t.Errorf("Reverse =\n%s\nwant\n%s", reverse, wantReverse)
	}
}

func TestBuildPatchRejectsStaleSelection(t *testing.T) {
	t.Parallel()

	diff := FileDiff{Hunks: []Hunk{{Header: "@@ -1 +1 @@", Lines: []DiffLine{{Kind: LineDeleted}, {Kind: LineAdded}}}}}

	for _, choose := range [][]LineSelection{
		{{Hunk: 0, Header: "@@ -9 +9 @@", Lines: []int{0}}},
		{{Hunk: 1, Header: "@@ -1 +1 @@", Lines: []int{0}}},
		{{Hunk: 0, Header: "@@ -1 +1 @@", Lines: []int{5}}},
	} {
		if _, err := BuildPatch(diff, "a.txt", choose, Forward); !errors.Is(err, ErrStaleDiff) {
			t.Errorf("BuildPatch(%+v) = %v, want ErrStaleDiff", choose, err)
		}
	}
	if _, err := BuildPatch(FileDiff{Binary: true}, "a.bin", nil, Forward); !errors.Is(err, ErrPartialNotSupported) {
		t.Errorf("binair: %v", err)
	}
}

// Twee hunks, alleen de tweede stagen: de index krijgt alleen die wijziging, en de kop van de
// tweede hunk klopt ondanks dat de eerste ontbreekt.
func TestStageLinesSecondHunk(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	original := numbered(1, 30)
	commit(t, dir, "a.txt", original)
	changed := strings.Replace(strings.Replace(original, "regel 3\n", "regel DRIE\n", 1), "regel 25\n", "regel 25\nnieuw na 25\n", 1)
	write(t, dir, "a.txt", changed)
	r := NewRunner()

	diff := worktreeDiff(t, r, dir, "a.txt")
	if len(diff.Hunks) != 2 {
		t.Fatalf("%d hunks, want 2", len(diff.Hunks))
	}
	if err := r.StageLinesVerified(context.Background(), dir, "a.txt", false, pick(t, diff, "nieuw na 25"), nil); err != nil {
		t.Fatal(err)
	}

	assertIndex(t, dir, "a.txt", strings.Replace(original, "regel 25\n", "regel 25\nnieuw na 25\n", 1))
	assertWorktree(t, dir, "a.txt", changed)
}

// Binnen één hunk alleen een deel van een vervanging.
func TestStageLinesInsideHunk(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\ntwee\ndrie\nvier\n")
	write(t, dir, "a.txt", "een\nTWEE\nDRIE\nvier\nvijf\n")
	r := NewRunner()

	diff := worktreeDiff(t, r, dir, "a.txt")
	if err := r.StageLinesVerified(context.Background(), dir, "a.txt", false, pick(t, diff, "-twee", "+TWEE", "+vijf"), nil); err != nil {
		t.Fatal(err)
	}

	assertIndex(t, dir, "a.txt", "een\nTWEE\ndrie\nvier\nvijf\n")
}

// Het einde van het bestand wisselt van "geen regeleinde" naar wel: alleen als geheel.
func TestStageLinesNoNewlineAtEnd(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\ntwee")
	write(t, dir, "a.txt", "een\ntwee\ndrie")
	r := NewRunner()

	diff := worktreeDiff(t, r, dir, "a.txt")
	if err := r.StageLinesVerified(context.Background(), dir, "a.txt", false, pick(t, diff, "+drie"), nil); err != nil {
		t.Fatal(err)
	}

	assertIndex(t, dir, "a.txt", "een\ntwee\ndrie")
}

// Een bestand zonder regeleinde aan het eind dat dat zo houdt; een regel ervoor stagen.
func TestStageLinesBeforeLineWithoutNewline(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\ntwee\nslot")
	write(t, dir, "a.txt", "een\nEXTRA\ntwee\nANDERS\nslot")
	r := NewRunner()

	diff := worktreeDiff(t, r, dir, "a.txt")
	if err := r.StageLinesVerified(context.Background(), dir, "a.txt", false, pick(t, diff, "+EXTRA"), nil); err != nil {
		t.Fatal(err)
	}

	assertIndex(t, dir, "a.txt", "een\nEXTRA\ntwee\nslot")
}

func TestStageLinesWithCRLF(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	git(t, dir, "config", "core.autocrlf", "true")
	commit(t, dir, "a.txt", "een\r\ntwee\r\ndrie\r\n")
	write(t, dir, "a.txt", "een\r\nTWEE\r\ndrie\r\nvier\r\n")
	r := NewRunner()

	diff := worktreeDiff(t, r, dir, "a.txt")
	if err := r.StageLinesVerified(context.Background(), dir, "a.txt", false, pick(t, diff, "+vier"), nil); err != nil {
		t.Fatal(err)
	}

	// In de index staat LF (autocrlf); alleen "vier" is erbij gekomen.
	assertIndex(t, dir, "a.txt", "een\ntwee\ndrie\nvier\n")
}

func TestStageLinesWithCRLFInIndex(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	git(t, dir, "config", "core.autocrlf", "false")
	commit(t, dir, "a.txt", "een\r\ntwee\r\ndrie\r\n")
	write(t, dir, "a.txt", "een\r\nTWEE\r\ndrie\r\nvier\r\n")
	r := NewRunner()

	diff := worktreeDiff(t, r, dir, "a.txt")
	if err := r.StageLinesVerified(context.Background(), dir, "a.txt", false, pick(t, diff, "-twee", "+TWEE"), nil); err != nil {
		t.Fatal(err)
	}

	// Zonder autocrlf staat de "\r" in de index; die moet byte voor byte mee in de patch.
	assertIndex(t, dir, "a.txt", "een\r\nTWEE\r\ndrie\r\n")
}

func TestStageLinesOfNewFile(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "basis.txt", "basis\n")
	write(t, dir, "nieuw.txt", "1\n2\n3\n")
	r := NewRunner()

	diff, err := r.DiffUntracked(context.Background(), dir, "nieuw.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.StageLinesVerified(context.Background(), dir, "nieuw.txt", true, pick(t, diff, "+1", "+3"), nil); err != nil {
		t.Fatal(err)
	}

	assertIndex(t, dir, "nieuw.txt", "1\n3\n")
	assertWorktree(t, dir, "nieuw.txt", "1\n2\n3\n")
}

func TestStageLinesOfDeletedFile(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "1\n2\n3\n")
	if err := os.Remove(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	r := NewRunner()

	diff := worktreeDiff(t, r, dir, "a.txt")
	if err := r.StageLinesVerified(context.Background(), dir, "a.txt", false, pick(t, diff, "-2"), nil); err != nil {
		t.Fatal(err)
	}

	assertIndex(t, dir, "a.txt", "1\n3\n")
}

// Alles gekozen bij een nieuw bestand: gewoon het hele bestand stagen.
func TestStageAllLinesOfNewFile(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	write(t, dir, "nieuw.txt", "1\n2\n")
	r := NewRunner()

	diff, err := r.DiffUntracked(context.Background(), dir, "nieuw.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.StageLinesVerified(context.Background(), dir, "nieuw.txt", true, pick(t, diff, "+1", "+2"), nil); err != nil {
		t.Fatal(err)
	}

	assertIndex(t, dir, "nieuw.txt", "1\n2\n")
}

func TestUnstageLines(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\ntwee\ndrie\n")
	write(t, dir, "a.txt", "EEN\ntwee\nDRIE\n")
	git(t, dir, "add", "a.txt")
	r := NewRunner()

	diff, err := r.DiffIndex(context.Background(), dir, "a.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.UnstageLinesVerified(context.Background(), dir, "a.txt", pick(t, diff, "-drie", "+DRIE"), nil); err != nil {
		t.Fatal(err)
	}

	assertIndex(t, dir, "a.txt", "EEN\ntwee\ndrie\n")
	assertWorktree(t, dir, "a.txt", "EEN\ntwee\nDRIE\n")
}

func TestUnstageLinesOfAddedFile(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "basis.txt", "basis\n")
	write(t, dir, "nieuw.txt", "1\n2\n3\n")
	git(t, dir, "add", "nieuw.txt")
	r := NewRunner()

	diff, err := r.DiffIndex(context.Background(), dir, "nieuw.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.UnstageLinesVerified(context.Background(), dir, "nieuw.txt", pick(t, diff, "+2"), nil); err != nil {
		t.Fatal(err)
	}

	assertIndex(t, dir, "nieuw.txt", "1\n3\n")
}

func TestDiscardLines(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	original := numbered(1, 30)
	commit(t, dir, "a.txt", original)
	changed := strings.Replace(strings.Replace(original, "regel 3\n", "regel DRIE\n", 1), "regel 25\n", "regel VIJFENTWINTIG\n", 1)
	write(t, dir, "a.txt", changed)
	r := NewRunner()

	diff := worktreeDiff(t, r, dir, "a.txt")
	if err := r.DiscardLines(context.Background(), dir, "a.txt", false, pick(t, diff, "-regel 3", "+regel DRIE")); err != nil {
		t.Fatal(err)
	}

	assertWorktree(t, dir, "a.txt", strings.Replace(original, "regel 25\n", "regel VIJFENTWINTIG\n", 1))
	assertIndex(t, dir, "a.txt", original)
}

func TestDiscardLinesWithCRLF(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	git(t, dir, "config", "core.autocrlf", "true")
	commit(t, dir, "a.txt", "een\r\ntwee\r\n")
	write(t, dir, "a.txt", "een\r\nTWEE\r\ndrie\r\n")
	r := NewRunner()

	diff := worktreeDiff(t, r, dir, "a.txt")
	if err := r.DiscardLines(context.Background(), dir, "a.txt", false, pick(t, diff, "+drie")); err != nil {
		t.Fatal(err)
	}

	// De werkmap houdt CRLF: git apply zet het terug zoals checkout dat zou doen.
	assertWorktree(t, dir, "a.txt", "een\r\nTWEE\r\n")
}

func TestDiscardLinesOfUntrackedFile(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "basis.txt", "basis\n")
	write(t, dir, "nieuw.txt", "1\n2\n3\n")
	r := NewRunner()

	diff, err := r.DiffUntracked(context.Background(), dir, "nieuw.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.DiscardLines(context.Background(), dir, "nieuw.txt", true, pick(t, diff, "+2")); err != nil {
		t.Fatal(err)
	}

	assertWorktree(t, dir, "nieuw.txt", "1\n3\n")
}

func TestDiscardLinesOfDeletedFileIsNotSupported(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "1\n2\n")
	if err := os.Remove(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	r := NewRunner()

	diff := worktreeDiff(t, r, dir, "a.txt")
	if err := r.DiscardLines(context.Background(), dir, "a.txt", false, pick(t, diff, "-1")); !errors.Is(err, ErrPartialNotSupported) {
		t.Errorf("DiscardLines() = %v, want ErrPartialNotSupported", err)
	}
}

func TestStageLinesWithStaleSelection(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\n")
	write(t, dir, "a.txt", "twee\n")
	r := NewRunner()

	diff := worktreeDiff(t, r, dir, "a.txt")
	choices := pick(t, diff, "+twee")
	write(t, dir, "a.txt", "nieuw\nheel anders\n")

	if err := r.StageLinesVerified(context.Background(), dir, "a.txt", false, choices, nil); !errors.Is(err, ErrStaleDiff) {
		t.Errorf("StageLinesVerified() = %v, want ErrStaleDiff", err)
	}
}

// pick kiest regels op inhoud: "+tekst" of "-tekst" voor een toegevoegde of verwijderde regel,
// of alleen de tekst voor beide.
func pick(t *testing.T, diff FileDiff, wanted ...string) []LineSelection {
	t.Helper()

	var choices []LineSelection
	found := map[string]bool{}

	for h, hunk := range diff.Hunks {
		selection := LineSelection{Hunk: h, Header: hunk.Header}
		for i, line := range hunk.Lines {
			for _, w := range wanted {
				content := strings.TrimRight(line.Content, "\r")
				match := w == content ||
					(line.Kind == LineAdded && w == "+"+content) ||
					(line.Kind == LineDeleted && w == "-"+content)
				if match && line.Kind != LineContext {
					selection.Lines = append(selection.Lines, i)
					found[w] = true
				}
			}
		}
		if len(selection.Lines) > 0 {
			choices = append(choices, selection)
		}
	}

	for _, w := range wanted {
		if !found[w] {
			t.Fatalf("regel %q niet in de diff:\n%+v", w, diff)
		}
	}

	return choices
}

func worktreeDiff(t *testing.T, r *Runner, dir, path string) FileDiff { //nolint:unparam // Het pad maakt de aanroep leesbaar, ook al is het nu steeds a.txt.
	t.Helper()

	diff, err := r.DiffWorktree(context.Background(), dir, path)
	if err != nil {
		t.Fatal(err)
	}

	return diff
}

func assertIndex(t *testing.T, dir, path, want string) {
	t.Helper()

	if got := string(git(t, dir, "show", ":"+path)); got != want {
		t.Errorf("index van %s =\n%q\nwant\n%q", path, got, want)
	}
}

func assertWorktree(t *testing.T, dir, path, want string) {
	t.Helper()

	got, err := os.ReadFile(filepath.Join(dir, path))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("werkmap van %s =\n%q\nwant\n%q", path, got, want)
	}
}

func numbered(from, to int) string {
	var b strings.Builder
	for i := from; i <= to; i++ {
		b.WriteString("regel " + strconv.Itoa(i) + "\n")
	}

	return b.String()
}
