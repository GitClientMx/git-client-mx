package services

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// absorbLines is een bestand van dertig regels, "line 01" tot "line 30", met per regel een eigen
// tekst die de tests kunnen aanpassen. Door de afstand maken wijzigingen in regel 5 en 25 elk een eigen hunk.
func absorbLines(changes map[int]string) string {
	var b strings.Builder
	for i := 1; i <= 30; i++ {
		if text, ok := changes[i]; ok {
			b.WriteString(text + "\n")

			continue
		}
		fmt.Fprintf(&b, "line %02d\n", i)
	}

	return b.String()
}

// absorbRepo maakt vier commits: one (het bestand), two (verandert regel 5), three (verandert regel
// 25) en four (een ander bestand). Het geeft hun hashes.
func absorbRepo(t *testing.T) (*env, []string) {
	t.Helper()

	e := openRepo(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	e.workspace.SetHelper(executable)

	var hashes []string
	for _, step := range []struct {
		name    string
		file    string
		content string
	}{
		{"one", "f.txt", absorbLines(nil)},
		{"two", "f.txt", absorbLines(map[int]string{5: "line 05 by two"})},
		{"three", "f.txt", absorbLines(map[int]string{5: "line 05 by two", 25: "line 25 by three"})},
		{"four", "other.txt", "four\n"},
	} {
		e.write(step.file, step.content)
		e.git("add", step.file)
		e.git("commit", "--quiet", "-m", step.name)
		hashes = append(hashes, e.rev("HEAD"))
	}

	return e, hashes
}

func TestAbsorbPlanSendsEachHunkToTheCommitThatLastChangedItsLines(t *testing.T) {
	t.Parallel()

	e, h := absorbRepo(t)
	e.write("f.txt", absorbLines(map[int]string{5: "line 05 fixed", 25: "line 25 fixed"}))
	e.git("add", "f.txt")

	plan, err := e.operations.AbsorbPlan(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}

	if plan.Head != h[3] || len(plan.Hunks) != 2 {
		t.Fatalf("plan = %+v, want head %s and two hunks", plan, h[3])
	}
	if plan.Hunks[0].Target != h[1] || plan.Hunks[0].Subject != "two" || plan.Hunks[1].Target != h[2] {
		t.Errorf("targets = %q and %q, want %q and %q", plan.Hunks[0].Target, plan.Hunks[1].Target, h[1], h[2])
	}
}

func TestAbsorbPlanKeepsWhatIsNotClear(t *testing.T) {
	t.Parallel()

	e, h := absorbRepo(t)
	// Eén hunk die regels van commit one én two raakt (regel 4 t/m 6), een nieuw bestand, en een
	// verandering van regel 25 die wel duidelijk is.
	e.write("f.txt", absorbLines(map[int]string{4: "line 04 new", 5: "line 05 new", 6: "line 06 new", 25: "line 25 fixed"}))
	e.write("fresh.txt", "new\n")
	e.git("add", "f.txt", "fresh.txt")

	plan, err := e.operations.AbsorbPlan(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}

	reasons := map[string]string{}
	var absorbed []string
	for _, hunk := range plan.Hunks {
		switch {
		case hunk.Target != "":
			absorbed = append(absorbed, hunk.Target)
		default:
			reasons[hunk.Path+hunk.Header] = hunk.Reason
		}
	}
	if !slices.Equal(absorbed, []string{h[2]}) {
		t.Errorf("absorbed into %v, want only commit three", absorbed)
	}
	if len(reasons) != 2 {
		t.Fatalf("reasons = %v, want two entries that stay", reasons)
	}
	seen := map[string]bool{}
	for _, reason := range reasons {
		seen[reason] = true
	}
	if !seen[absorbReasonSeveral] || !seen[absorbReasonWholeFile] {
		t.Errorf("reasons = %v", reasons)
	}
}

func TestAbsorbAddedLinesGoToTheCommitOfTheirNeighbours(t *testing.T) {
	t.Parallel()

	e, h := absorbRepo(t)
	// Een regel toevoegen tussen twee regels van commit one: hoort bij one. Een regel direct na regel
	// 25 (van three) en vóór regel 26 (van one): twee buren, dus onduidelijk.
	changed := strings.Replace(absorbLines(map[int]string{5: "line 05 by two", 25: "line 25 by three"}), "line 15\n", "line 15\nadded between\n", 1)
	changed = strings.Replace(changed, "line 25 by three\n", "line 25 by three\nadded after three\n", 1)
	e.write("f.txt", changed)
	e.git("add", "f.txt")

	plan, err := e.operations.AbsorbPlan(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}

	if len(plan.Hunks) != 2 {
		t.Fatalf("hunks = %+v", plan.Hunks)
	}
	if plan.Hunks[0].Target != h[0] {
		t.Errorf("first hunk target = %q, want commit one", plan.Hunks[0].Target)
	}
	if plan.Hunks[1].Target != "" || plan.Hunks[1].Reason != absorbReasonSeveral {
		t.Errorf("second hunk = %+v, want it to stay (neighbours of two commits)", plan.Hunks[1])
	}
}

func TestAbsorbFoldsEachHunkIntoItsCommit(t *testing.T) {
	t.Parallel()

	e, h := absorbRepo(t)
	ctx := context.Background()
	e.write("f.txt", absorbLines(map[int]string{5: "line 05 fixed", 25: "line 25 fixed"}))
	e.git("add", "f.txt")
	e.write("other.txt", "four, not ready\n")

	if err := e.operations.Absorb(ctx, e.root, h[3], false); err != nil {
		t.Fatal(err)
	}

	// Dezelfde berichten, geen fixup!-commits.
	if got := e.messages(); !slices.Equal(got, []string{"one", "two", "three", "four"}) {
		t.Errorf("messages = %v", got)
	}
	runner := git.NewRunner()
	atTwo, err := runner.Read(ctx, e.dir, "show", "HEAD~2:f.txt")
	if err != nil || string(atTwo) != absorbLines(map[int]string{5: "line 05 fixed"}) {
		t.Errorf("f.txt in commit two = %q, %v", atTwo, err)
	}
	atThree, err := runner.Read(ctx, e.dir, "show", "HEAD~1:f.txt")
	if err != nil || string(atThree) != absorbLines(map[int]string{5: "line 05 fixed", 25: "line 25 fixed"}) {
		t.Errorf("f.txt in commit three = %q, %v", atThree, err)
	}

	// De werkmap is hetzelfde gebleven, en wat niet gestaged was, staat er nog.
	e.assertContent("f.txt", absorbLines(map[int]string{5: "line 05 fixed", 25: "line 25 fixed"}))
	e.assertContent("other.txt", "four, not ready\n")
	if staged := e.staged(); len(staged) != 0 {
		t.Errorf("staged after absorb = %v", staged)
	}
	e.assertNoOperation()
}

func TestAbsorbLeavesWhatDoesNotMatchInTheWorkingTree(t *testing.T) {
	t.Parallel()

	e, h := absorbRepo(t)
	ctx := context.Background()
	// Regel 25 gaat naar commit three; het nieuwe bestand blijft.
	e.write("f.txt", absorbLines(map[int]string{5: "line 05 by two", 25: "line 25 fixed"}))
	e.write("fresh.txt", "new\n")
	e.git("add", "f.txt", "fresh.txt")

	if err := e.operations.Absorb(ctx, e.root, h[3], false); err != nil {
		t.Fatal(err)
	}

	e.assertContent("fresh.txt", "new\n")
	if got := e.messages(); !slices.Equal(got, []string{"one", "two", "three", "four"}) {
		t.Errorf("messages = %v", got)
	}
	if out, err := git.NewRunner().Read(ctx, e.dir, "ls-tree", "-r", "--name-only", "HEAD"); err != nil || strings.Contains(string(out), "fresh.txt") {
		t.Errorf("fresh.txt must not be in any commit: %q, %v", out, err)
	}
}

func TestAbsorbCanBeUndoneWithTheChangesStagedAgain(t *testing.T) {
	t.Parallel()

	e, h := absorbRepo(t)
	ctx := context.Background()
	e.write("f.txt", absorbLines(map[int]string{5: "line 05 fixed", 25: "line 25 fixed"}))
	e.git("add", "f.txt")

	if err := e.operations.Absorb(ctx, e.root, h[3], false); err != nil {
		t.Fatal(err)
	}

	items, err := e.undo.List(ctx, e.root)
	if err != nil || len(items) == 0 || items[0].Kind != UndoFixup || items[0].Blocked != "" {
		t.Fatalf("undo list = %+v, %v", items, err)
	}
	if !strings.HasPrefix(items[0].Title, "Absorbed 2 changes into 2 commits") {
		t.Errorf("undo title = %q", items[0].Title)
	}
	if err := e.undo.Undo(ctx, e.root, items[0].ID); err != nil {
		t.Fatal(err)
	}

	if e.rev("HEAD") != h[3] {
		t.Error("HEAD is not back where it was")
	}
	if staged := e.staged(); !slices.Equal(staged, []string{"f.txt"}) {
		t.Errorf("staged after undo = %v, want f.txt", staged)
	}
	e.assertContent("f.txt", absorbLines(map[int]string{5: "line 05 fixed", 25: "line 25 fixed"}))
}

func TestAbsorbRefusals(t *testing.T) {
	t.Parallel()

	e, h := absorbRepo(t)
	ctx := context.Background()

	// Niets gestaged.
	_, err := e.operations.AbsorbPlan(ctx, e.root)
	assertCode(t, err, CodeNothingToCommit)
	assertCode(t, e.operations.Absorb(ctx, e.root, h[3], false), CodeNothingToCommit)

	// Alleen een nieuw bestand: er is niets om op te nemen.
	e.write("fresh.txt", "new\n")
	e.git("add", "fresh.txt")
	assertCode(t, e.operations.Absorb(ctx, e.root, h[3], false), CodeUnsupported)
	e.git("reset", "--quiet")

	e.write("f.txt", absorbLines(map[int]string{5: "line 05 fixed", 25: "line 25 by three"}))
	e.git("add", "f.txt")
	// De branch is verschoven sinds het plan.
	assertCode(t, e.operations.Absorb(ctx, e.root, h[2], false), CodeRebaseStale)

	// "two" staat al op de remote: herschrijven vraagt toestemming.
	e.git("remote", "add", "origin", "https://example.invalid/repo.git")
	e.git("update-ref", "refs/remotes/origin/main", h[1])
	assertCode(t, e.operations.Absorb(ctx, e.root, h[3], false), CodePushedCommits)
	if e.rev("HEAD") != h[3] || !slices.Equal(e.staged(), []string{"f.txt"}) {
		t.Error("a refused absorb must change nothing")
	}

	if err := e.operations.Absorb(ctx, e.root, h[3], true); err != nil {
		t.Fatal(err)
	}
}

func TestHunkAnchors(t *testing.T) {
	t.Parallel()

	kept := func(n int) git.DiffLine { return git.DiffLine{Kind: git.LineContext, OldNumber: n} }
	deleted := func(n int) git.DiffLine { return git.DiffLine{Kind: git.LineDeleted, OldNumber: n} }
	added := git.DiffLine{Kind: git.LineAdded}

	tests := []struct {
		name  string
		lines []git.DiffLine
		want  []int
	}{
		{"changed lines", []git.DiffLine{kept(1), deleted(2), deleted(3), added, kept(4)}, []int{2, 3}},
		{"added between two lines", []git.DiffLine{kept(1), kept(2), added, kept(3), kept(4)}, []int{2, 3}},
		{"added at the start of the file", []git.DiffLine{added, kept(1), kept(2)}, []int{1}},
		{"added at the end of the file", []git.DiffLine{kept(8), kept(9), added}, []int{9}},
		{"added in an empty file", []git.DiffLine{added}, nil},
	}
	for _, test := range tests {
		if got := git.HunkAnchors(git.Hunk{Lines: test.lines}); !slices.Equal(got, test.want) {
			t.Errorf("%s: anchors = %v, want %v", test.name, got, test.want)
		}
	}
}
