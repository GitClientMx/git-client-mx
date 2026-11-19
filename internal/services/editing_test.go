package services

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

// writeIn zet een bestand in de werkmap dir, zonder te committen.
func (w *worktreeEnv) writeIn(dir, file, content string) {
	w.t.Helper()

	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// editing geeft Editing van info als naam van de andere worktree → bestanden.
func editing(info WorktreeInfo) map[string][]string {
	result := map[string][]string{}
	for _, overlap := range info.Editing {
		result[overlap.Name] = overlap.Files
	}

	return result
}

func TestEditingSeesWorkThatIsNotCommittedYet(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	one, two, three, four := w.create("one"), w.create("two"), w.create("three"), w.create("four")

	// one werkt nog aan a.txt; two en four hebben het al gecommit.
	w.writeIn(one, "a.txt", "one\n")
	w.commitIn(two, "a.txt", "two\n")
	w.commitIn(four, "a.txt", "four\n")
	// De gebruiker en three maken allebei een nieuw bestand met dezelfde naam.
	w.writeIn(three, "new.txt", "three\n")
	w.writeIn(w.root, "new.txt", "main\n")

	list := w.list()
	main := list.Worktrees[0].Name

	if got := editing(findWorktree(t, list, "one")); !reflect.DeepEqual(got, map[string][]string{"two": {"a.txt"}, "four": {"a.txt"}}) {
		t.Errorf("one.Editing = %v", got)
	}
	// two en four hebben het allebei gecommit: dat beoordeelt merge-tree (Overlaps), niet Editing.
	if got := editing(findWorktree(t, list, "two")); !reflect.DeepEqual(got, map[string][]string{"one": {"a.txt"}}) {
		t.Errorf("two.Editing = %v", got)
	}
	if got := editing(findWorktree(t, list, "three")); !reflect.DeepEqual(got, map[string][]string{main: {"new.txt"}}) {
		t.Errorf("three.Editing = %v", got)
	}
	if got := editing(findWorktree(t, list, main)); !reflect.DeepEqual(got, map[string][]string{"three": {"new.txt"}}) {
		t.Errorf("%s.Editing = %v", main, got)
	}

	// Zonder botsing een lege lijst, geen null: de frontend en list_worktrees rekenen op [].
	w.commitIn(three, "new.txt", "three\n")
	runIn(t, w.root, "clean", "--quiet", "--force", "--", "new.txt")
	if got := findWorktree(t, w.list(), "three"); got.Editing == nil || len(got.Editing) != 0 {
		t.Errorf("three.Editing na opruimen = %#v", got.Editing)
	}
}

func TestWhoEdits(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one, two, three := w.create("one"), w.create("two"), w.create("three")

	w.writeIn(one, "a.txt", "one\n")
	w.commitIn(two, "a.txt", "two\n")
	runIn(t, w.root, "worktree", "lock", "--reason", "claude agent", two)
	w.statuses.set(two, AgentWorking, "refactoring a.txt")
	// Wat three zelf verandert, telt niet: het gaat om de anderen.
	w.writeIn(three, "a.txt", "three\n")

	got, err := w.service.WhoEdits(ctx, three, []string{"a.txt", filepath.Join(three, "b.txt")})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].File != "a.txt" || got[1].File != "b.txt" {
		t.Fatalf("WhoEdits = %+v", got)
	}

	editors := map[string]FileEditor{}
	for _, editor := range got[0].Editors {
		editors[editor.Name] = editor
	}
	if len(editors) != 2 {
		t.Fatalf("a.txt: %+v", got[0].Editors)
	}
	if e := editors["one"]; !e.Uncommitted || e.Committed || e.Running || e.Branch != "agent/one" {
		t.Errorf("one = %+v", e)
	}
	if e := editors["two"]; e.Uncommitted || !e.Committed || !e.Running || e.Status == nil || e.Status.Message != "refactoring a.txt" {
		t.Errorf("two = %+v", e)
	}
	if got[1].Editors == nil || len(got[1].Editors) != 0 {
		t.Errorf("b.txt: %#v, hoort een lege lijst te zijn", got[1].Editors)
	}

	// Op Windows is A.TXT hetzelfde bestand.
	if runtime.GOOS == "windows" {
		upper, err := w.service.WhoEdits(ctx, three, []string{"A.TXT"})
		if err != nil || len(upper[0].Editors) != 2 {
			t.Errorf("A.TXT = %+v, %v", upper, err)
		}
	}

	// Een map in de worktree is ook goed, zoals de werkmap van een agent.
	sub := filepath.Join(three, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := w.service.WhoEdits(ctx, sub, []string{"a.txt"}); err != nil {
		t.Errorf("vanuit een submap: %v", err)
	}
}

func TestWhoEditsRefusesBadInput(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one, three := w.create("one"), w.create("three")

	tooMany := make([]string, MaxWhoEditsFiles+1)
	for i := range tooMany {
		tooMany[i] = "a.txt"
	}

	for name, call := range map[string]struct {
		worktree string
		files    []string
	}{
		"relatieve worktree":      {"three", []string{"a.txt"}},
		"geen bestanden":          {three, nil},
		"te veel bestanden":       {three, tooMany},
		"buiten de worktree":      {three, []string{"../one/a.txt"}},
		"bestand van een ander":   {three, []string{filepath.Join(one, "a.txt")}},
		"de worktree zelf":        {three, []string{three}},
		"geen open repository":    {t.TempDir(), []string{"a.txt"}},
		"absoluut buiten de repo": {three, []string{filepath.Join(t.TempDir(), "a.txt")}},
	} {
		_, err := w.service.WhoEdits(ctx, call.worktree, call.files)
		assertCode(t, err, CodeInvalidArgument)
		if t.Failed() {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestWorktreeOfPrefersTheMainWorktree(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()

	// Een worktree náást de repository, met een naam die vóór de hoofdwerkmap sorteert, en ook als
	// eigen tab open: roots() geeft hem dan eerst. Toch hoort de hoofdwerkmap de root te zijn, zodat
	// List tegen de branch van de hoofdwerkmap vergelijkt.
	side := filepath.Join(filepath.Dir(w.root), "0")
	runIn(t, w.root, "worktree", "add", "--quiet", "-b", "side", side)
	w.workspace.add(side)
	if roots := w.workspace.roots(); len(roots) != 2 || !samePath(roots[0], side) {
		t.Fatalf("roots = %v; de test hoort side eerst te hebben", roots)
	}

	root, worktree := w.workspace.worktreeOf(ctx, filepath.Join(side, "a.txt"))
	if !samePath(worktree, side) || !samePath(root, w.root) {
		t.Errorf("worktreeOf = %s, %s; hoort %s in %s te zijn", root, worktree, side, w.root)
	}

	// Een agent-worktree ligt ook in de hoofdwerkmap: de diepste wint.
	one := w.create("one")
	if _, worktree := w.workspace.worktreeOf(ctx, filepath.Join(one, "a.txt")); !samePath(worktree, one) {
		t.Errorf("worktreeOf in one = %s", worktree)
	}
	if root, worktree := w.workspace.worktreeOf(ctx, t.TempDir()); root != "" || worktree != "" {
		t.Errorf("buiten elke repository: %q, %q", root, worktree)
	}
}
