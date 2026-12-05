package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// statusLines zijn de wijzigingen als "<index><werkmap> <pad>", gesorteerd.
func (e *env) statusLines() []string {
	e.t.Helper()

	status, err := e.workspace.git.Status(context.Background(), e.root)
	if err != nil {
		e.t.Fatal(err)
	}
	var lines []string
	for _, f := range status.Files {
		lines = append(lines, string(f.Staged)+"/"+string(f.Unstaged)+" "+f.Path)
	}
	slices.Sort(lines)

	return lines
}

func (e *env) assertStatus(want ...string) {
	e.t.Helper()

	slices.Sort(want)
	if got := e.statusLines(); !slices.Equal(got, want) {
		e.t.Errorf("status = %q, want %q", got, want)
	}
}

func TestStashPathsTakesOnlyTheSelection(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	for _, name := range []string{"a.txt", "b.txt", "gone.txt", "x[1].txt", "x1.txt", "old.txt"} {
		e.commit(name, name+"\n")
	}

	// De selectie: deels gestaged, nieuw gestaged, met git rm verwijderd, een naam die als patroon
	// gelezen kan worden, hernoemd en niet-gevolgd.
	e.write("a.txt", "gestaged\n")
	e.git("add", "a.txt")
	e.write("a.txt", "en verder\n")
	e.write("added.txt", "added\n")
	e.git("add", "added.txt")
	e.git("rm", "--quiet", "gone.txt")
	e.write("x[1].txt", "anders\n")
	e.git("mv", "old.txt", "renamed.txt")
	if err := os.Mkdir(filepath.Join(e.root, "map"), 0o700); err != nil {
		t.Fatal(err)
	}
	e.write("map/new.txt", "new\n")
	// Daarbuiten: hetzelfde soort wijzigingen, die moeten blijven staan.
	e.write("b.txt", "b gestaged\n")
	e.git("add", "b.txt")
	e.write("b.txt", "b verder\n")
	e.write("x1.txt", "x1 anders\n")
	e.write("other.txt", "other\n")

	before := e.statusLines()
	selection := []string{"a.txt", "added.txt", "gone.txt", "x[1].txt", "renamed.txt", "map/new.txt"}
	stash, err := e.stashes.PushPaths(ctx, e.root, " Deel ", selection)
	if err != nil {
		t.Fatal(err)
	}
	if stash.Message != "Deel" || stash.Branch != "main" || !stash.Untracked {
		t.Errorf("stash = %+v", stash)
	}

	e.assertStatus("modified/modified b.txt", "/modified x1.txt", "/untracked other.txt")
	e.assertContent("a.txt", "a.txt\n")
	e.assertContent("old.txt", "old.txt\n")
	if _, err := os.Stat(filepath.Join(e.root, "map")); !os.IsNotExist(err) {
		t.Errorf("de lege map staat er nog: %v", err)
	}

	files, err := e.stashes.Files(ctx, e.root, stash.Hash)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Path)
	}
	slices.Sort(names)
	if want := []string{"a.txt", "added.txt", "gone.txt", "map/new.txt", "renamed.txt", "x[1].txt"}; !slices.Equal(names, want) {
		t.Errorf("Files = %q, want %q", names, want)
	}

	// Terugzetten geeft precies de stand van ervoor.
	if err := e.stashes.Apply(ctx, e.root, 0, stash.Hash, true); err != nil {
		t.Fatal(err)
	}
	e.assertStatus(before...)
	e.assertContent("a.txt", "en verder\n")
	e.assertContent("map/new.txt", "new\n")
}

func TestStashPathsRefusals(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	e.commit("b.txt", "een\n")
	e.write("a.txt", "twee\n")

	_, err := e.stashes.PushPaths(ctx, e.root, "", nil)
	assertCode(t, err, CodeInvalidArgument)
	_, err = e.stashes.PushPaths(ctx, e.root, "", []string{"../buiten"})
	assertCode(t, err, CodeInvalidArgument)
	// Een bestand zonder wijzigingen: dan verandert er niets, ook niet aan wat wel gewijzigd is.
	_, err = e.stashes.PushPaths(ctx, e.root, "", []string{"a.txt", "b.txt"})
	assertCode(t, err, CodeInvalidArgument)
	e.assertStatus("/modified a.txt")
	if list, _ := e.stashes.List(ctx, e.root); len(list) != 0 {
		t.Errorf("List = %+v", list)
	}

	// Zonder bericht staat er wat git zelf zou zetten.
	stash, err := e.stashes.PushPaths(ctx, e.root, "", []string{"a.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if !stash.Auto || stash.Untracked {
		t.Errorf("stash = %+v", stash)
	}
	e.assertStatus()
}

// Verwijderd in de index en opnieuw aangemaakt: het pad staat twee keer in de status.
func TestStashPathsOfADeletedAndRecreatedFile(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	e.git("rm", "--quiet", "--cached", "a.txt")
	e.write("a.txt", "opnieuw\n")
	before := e.statusLines()

	stash, err := e.stashes.PushPaths(ctx, e.root, "", []string{"a.txt"})
	if err != nil {
		t.Fatal(err)
	}
	e.assertStatus()
	e.assertContent("a.txt", "een\n")

	if err := e.stashes.Apply(ctx, e.root, 0, stash.Hash, true); err != nil {
		t.Fatal(err)
	}
	e.assertStatus(before...)
	e.assertContent("a.txt", "opnieuw\n")
}

// `git stash apply --index` zou hier weigeren en other.txt onderweg uit de index halen.
func TestStashApplyKeepsWhatIsStagedNow(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	e.commit("other.txt", "een\n")
	e.write("a.txt", "gestaged\n")
	e.git("add", "a.txt")
	stash, err := e.stashes.Push(ctx, e.root, "", false)
	if err != nil {
		t.Fatal(err)
	}
	e.write("other.txt", "twee\n")
	e.git("add", "other.txt")

	if err := e.stashes.Apply(ctx, e.root, 0, stash.Hash, true); err != nil {
		t.Fatal(err)
	}
	e.assertStatus("modified/ a.txt", "modified/ other.txt")
	if list, _ := e.stashes.List(ctx, e.root); len(list) != 0 {
		t.Errorf("List after pop = %+v", list)
	}
}
