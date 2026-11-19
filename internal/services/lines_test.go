package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pick kiest in een diff de regels met deze inhoud ("+x" of "-x").
func pick(t *testing.T, diff FileDiff, wanted ...string) []LineSelection {
	t.Helper()

	var result []LineSelection
	for h, hunk := range diff.Hunks {
		selection := LineSelection{Hunk: h, Header: hunk.Header}
		for i, line := range hunk.Lines {
			prefix := map[LineKind]string{LineAdded: "+", LineDeleted: "-"}[line.Kind]
			for _, w := range wanted {
				if prefix != "" && w == prefix+line.Content {
					selection.Lines = append(selection.Lines, i)
				}
			}
		}
		if len(selection.Lines) > 0 {
			result = append(result, selection)
		}
	}
	if len(result) == 0 {
		t.Fatalf("niets gekozen uit %+v", diff)
	}

	return result
}

func (e *env) index(path string) string {
	e.t.Helper()

	out, err := e.repos.workspace.git.Read(context.Background(), e.root, "show", ":"+path)
	if err != nil {
		e.t.Fatal(err)
	}

	return string(out)
}

func TestStageAndUnstageLines(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\ntwee\ndrie\n")
	e.write("a.txt", "EEN\ntwee\nDRIE\n")

	diff, err := e.changes.Diff(ctx, e.root, "a.txt", "", AreaUnstaged, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.changes.StageLines(ctx, e.root, "a.txt", pick(t, diff, "-een", "+EEN")); err != nil {
		t.Fatal(err)
	}
	if got := e.index("a.txt"); got != "EEN\ntwee\ndrie\n" {
		t.Errorf("index = %q", got)
	}

	staged, err := e.changes.Diff(ctx, e.root, "a.txt", "", AreaStaged, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.changes.UnstageLines(ctx, e.root, "a.txt", pick(t, staged, "-een", "+EEN")); err != nil {
		t.Fatal(err)
	}
	if got := e.index("a.txt"); got != "een\ntwee\ndrie\n" {
		t.Errorf("index na unstagen = %q", got)
	}
}

func TestStageLinesWithStaleSelection(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	e.write("a.txt", "twee\n")

	diff, err := e.changes.Diff(ctx, e.root, "a.txt", "", AreaUnstaged, false)
	if err != nil {
		t.Fatal(err)
	}
	selection := pick(t, diff, "+twee")
	e.write("a.txt", "x\ny\nz\n")

	assertCode(t, e.changes.StageLines(ctx, e.root, "a.txt", selection), CodeStaleDiff)
}

func TestDiscardLinesTrashesACopyFirst(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	original := "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"
	e.commit("a.txt", original)
	changed := strings.Replace(strings.Replace(original, "2\n", "TWEE\n", 1), "9\n", "NEGEN\n", 1)
	e.write("a.txt", changed)

	// De nep-prullenbak verwijdert het bestand; hier willen we weten wat erin ging.
	var trashed string
	e.trash.inspect = func(path string) {
		content, _ := os.ReadFile(path)
		trashed = string(content)
	}

	diff, err := e.changes.Diff(ctx, e.root, "a.txt", "", AreaUnstaged, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.changes.DiscardLines(ctx, e.root, "a.txt", pick(t, diff, "-2", "+TWEE")); err != nil {
		t.Fatal(err)
	}

	if trashed != changed {
		t.Errorf("in de prullenbak = %q, want de versie van voor het weggooien", trashed)
	}
	if len(e.trash.moved) != 1 || filepath.Base(e.trash.moved[0]) != "a.txt" {
		t.Errorf("naar prullenbak = %v", e.trash.moved)
	}
	e.assertContent("a.txt", strings.Replace(original, "9\n", "NEGEN\n", 1))
}

func TestDiscardAllLinesIsWholeFileDiscard(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	e.write("a.txt", "twee\n")

	diff, err := e.changes.Diff(ctx, e.root, "a.txt", "", AreaUnstaged, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.changes.DiscardLines(ctx, e.root, "a.txt", pick(t, diff, "-een", "+twee")); err != nil {
		t.Fatal(err)
	}

	e.assertContent("a.txt", "een\n")
	if len(e.trash.moved) != 1 || e.trash.moved[0] != filepath.Join(e.root, "a.txt") {
		t.Errorf("naar prullenbak = %v, want het bestand zelf", e.trash.moved)
	}
}

func TestUnstageLinesOfRenameIsWholeFileOnly(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("oud.txt", "inhoud die lang genoeg is om als hernoeming herkend te worden\n")
	e.git("mv", "oud.txt", "nieuw.txt")

	assertCode(t, e.changes.UnstageLines(ctx, e.root, "nieuw.txt", []LineSelection{{Hunk: 0, Header: "x", Lines: []int{0}}}), CodePartial)
	assertCode(t, e.changes.StageLines(ctx, e.root, "../buiten.txt", nil), CodeInvalidArgument)
}
