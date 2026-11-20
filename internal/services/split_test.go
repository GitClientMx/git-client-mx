package services

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// numbered geeft een bestand van twintig regels "regel 1" tot "regel 20", met vervangingen.
func numbered(replace map[int]string) string {
	var b strings.Builder
	for i := 1; i <= 20; i++ {
		if text, ok := replace[i]; ok {
			b.WriteString(text + "\n")
		} else {
			fmt.Fprintf(&b, "regel %d\n", i)
		}
	}

	return b.String()
}

// splitRepo maakt een basiscommit met a.txt en b.txt, en daarna één grote commit die a.txt op twee
// plekken verandert (twee hunks), c.txt toevoegt en b.txt verwijdert. base en big zijn hun hashes.
func splitRepo(t *testing.T) (e *env, base, big string) {
	t.Helper()

	e = openRepo(t)
	e.write("a.txt", numbered(nil))
	e.write("b.txt", "bestand b\n")
	e.git("add", ".")
	e.git("commit", "--quiet", "-m", "base")
	base = e.rev("HEAD")

	e.write("a.txt", numbered(map[int]string{2: "regel 2 aangepast", 19: "regel 19 aangepast"}))
	e.write("c.txt", "nieuw bestand c\n")
	e.git("rm", "--quiet", "b.txt")
	e.git("add", ".")
	e.git("commit", "--quiet", "-m", "wip: alles tegelijk")

	return e, base, e.rev("HEAD")
}

func (e *env) fileAt(rev, path string) string {
	e.t.Helper()

	out, err := git.NewRunner().Read(context.Background(), e.dir, "show", rev+":"+path)
	if err != nil {
		return "<ontbreekt>"
	}

	return string(out)
}

// threeWay is de verdeling: de eerste hunk van a.txt met c.txt, de tweede hunk, en het verwijderen van b.txt.
func threeWay(plan SplitPlan, request SplitRequest) SplitRequest {
	a := plan.Files[slices.IndexFunc(plan.Files, func(f SplitFile) bool { return f.Path == "a.txt" })]
	request.Commits = []SplitCommit{
		{Message: "Pas regel 2 aan", Units: []SplitUnit{{Path: "a.txt", Hunk: 0, Header: a.Hunks[0].Header}, {Path: "c.txt", Hunk: -1}}},
		{Message: "Pas regel 19 aan", Units: []SplitUnit{{Path: "a.txt", Hunk: 1, Header: a.Hunks[1].Header}}},
		{Message: "Haal b.txt weg", Units: []SplitUnit{{Path: "b.txt", Hunk: -1}}},
	}

	return request
}

func TestSplitPlanListsHunksAndWholeFiles(t *testing.T) {
	t.Parallel()

	e, base, big := splitRepo(t)

	plan, err := e.operations.SplitPlan(context.Background(), e.root, big)
	if err != nil {
		t.Fatal(err)
	}

	if plan.Base != base || plan.Head != big || plan.Branch != "main" || len(plan.Commits) != 1 {
		t.Errorf("plan = %+v", plan)
	}
	byPath := map[string]SplitFile{}
	for _, f := range plan.Files {
		byPath[f.Path] = f
	}
	if a := byPath["a.txt"]; a.Whole || len(a.Hunks) != 2 || a.Hunks[0].Added != 1 || a.Hunks[0].Removed != 1 || !strings.Contains(a.Hunks[0].Preview, "+regel 2 aangepast") {
		t.Errorf("a.txt = %+v", a)
	}
	if c, b := byPath["c.txt"], byPath["b.txt"]; !c.Whole || c.Change != "added" || !b.Whole || b.Change != "deleted" {
		t.Errorf("c.txt = %+v, b.txt = %+v, want both as whole files", c, b)
	}
}

func TestSplitCommitsBuildsTheCommitsAndKeepsTheTree(t *testing.T) {
	t.Parallel()

	e, _, big := splitRepo(t)
	ctx := context.Background()
	// Werk dat niet bij het bereik hoort, gestaged en niet: blijft precies zo.
	e.write("los.txt", "ongecommit\n")
	e.write("c.txt", "nieuw bestand c\nmet een lokale regel erbij\n")
	oldTree := strings.TrimSpace(e.fileAt(big, "a.txt"))

	plan, err := e.operations.SplitPlan(ctx, e.root, big)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.operations.SplitCommits(ctx, e.root, threeWay(plan, SplitRequest{From: big, Head: plan.Head})); err != nil {
		t.Fatal(err)
	}

	if got := e.messages(); !slices.Equal(got, []string{"base", "Pas regel 2 aan", "Pas regel 19 aan", "Haal b.txt weg"}) {
		t.Errorf("messages = %v", got)
	}

	// Na de eerste commit: alleen regel 2 en het nieuwe bestand; b.txt staat er nog.
	if got := e.fileAt("HEAD~2", "a.txt"); got != numbered(map[int]string{2: "regel 2 aangepast"}) {
		t.Errorf("a.txt after the first commit = %q", got)
	}
	if e.fileAt("HEAD~2", "c.txt") != "nieuw bestand c\n" || e.fileAt("HEAD~2", "b.txt") != "bestand b\n" {
		t.Error("the first commit must add c.txt and keep b.txt")
	}
	// Na de tweede ook regel 19, en na de derde is b.txt weg.
	if got := e.fileAt("HEAD~1", "a.txt"); got != numbered(map[int]string{2: "regel 2 aangepast", 19: "regel 19 aangepast"}) {
		t.Errorf("a.txt after the second commit = %q", got)
	}
	if e.fileAt("HEAD", "b.txt") != "<ontbreekt>" {
		t.Error("the last commit must delete b.txt")
	}

	// De garantie: dezelfde boom als de oude kop, en de werkmap is onaangeroerd.
	if strings.TrimSpace(e.fileAt("HEAD", "a.txt")) != oldTree {
		t.Error("the tree changed")
	}
	e.assertContent("los.txt", "ongecommit\n")
	e.assertContent("c.txt", "nieuw bestand c\nmet een lokale regel erbij\n")
}

func TestSplitCommitsCanBeUndone(t *testing.T) {
	t.Parallel()

	e, _, big := splitRepo(t)
	ctx := context.Background()

	plan, err := e.operations.SplitPlan(ctx, e.root, big)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.operations.SplitCommits(ctx, e.root, threeWay(plan, SplitRequest{From: big, Head: plan.Head})); err != nil {
		t.Fatal(err)
	}

	items, err := e.undo.List(ctx, e.root)
	if err != nil || len(items) == 0 || items[0].Kind != UndoSplit || items[0].Blocked != "" {
		t.Fatalf("undo list = %+v, %v", items, err)
	}
	if err := e.undo.Undo(ctx, e.root, items[0].ID); err != nil {
		t.Fatal(err)
	}

	if e.rev("HEAD") != big {
		t.Error("HEAD is not back on the big commit")
	}
}

func TestSplitCommitsRefusesAnIncompleteOrStaleSplit(t *testing.T) {
	t.Parallel()

	e, _, big := splitRepo(t)
	ctx := context.Background()

	plan, err := e.operations.SplitPlan(ctx, e.root, big)
	if err != nil {
		t.Fatal(err)
	}
	good := threeWay(plan, SplitRequest{From: big, Head: plan.Head})
	before := e.rev("HEAD")

	missing := good
	missing.Commits = good.Commits[:2]
	assertCode(t, e.operations.SplitCommits(ctx, e.root, missing), CodeInvalidArgument)

	twice := good
	twice.Commits = slices.Clone(good.Commits)
	twice.Commits[1] = SplitCommit{Message: "Dubbel", Units: slices.Concat(good.Commits[1].Units, good.Commits[0].Units[:1])}
	assertCode(t, e.operations.SplitCommits(ctx, e.root, twice), CodeInvalidArgument)

	noMessage := good
	noMessage.Commits = slices.Clone(good.Commits)
	noMessage.Commits[0].Message = "  "
	assertCode(t, e.operations.SplitCommits(ctx, e.root, noMessage), CodeInvalidArgument)

	stale := good
	stale.Commits = slices.Clone(good.Commits)
	stale.Commits[0].Units = slices.Clone(good.Commits[0].Units)
	stale.Commits[0].Units[0].Header = "@@ -9,9 +9,9 @@"
	assertCode(t, e.operations.SplitCommits(ctx, e.root, stale), CodeRebaseStale)

	moved := good
	moved.Head = strings.Repeat("a", 40)
	assertCode(t, e.operations.SplitCommits(ctx, e.root, moved), CodeRebaseStale)

	if e.rev("HEAD") != before {
		t.Error("a refused split must not move the branch")
	}
}

func TestSplitCommitsNeedsPermissionForPushedCommits(t *testing.T) {
	t.Parallel()

	e, base, big := splitRepo(t)
	ctx := context.Background()
	e.git("remote", "add", "origin", "https://example.invalid/repo.git")
	e.git("update-ref", "refs/remotes/origin/main", big)

	plan, err := e.operations.SplitPlan(ctx, e.root, big)
	if err != nil {
		t.Fatal(err)
	}
	request := threeWay(plan, SplitRequest{From: big, Head: plan.Head})

	assertCode(t, e.operations.SplitCommits(ctx, e.root, request), CodePushedCommits)

	request.AllowPushed = true
	if err := e.operations.SplitCommits(ctx, e.root, request); err != nil {
		t.Fatal(err)
	}
	if e.rev("HEAD~3") != base {
		t.Error("the new commits must sit on the old base")
	}
}

func TestSplitPlanRefusesTheFirstCommit(t *testing.T) {
	t.Parallel()

	e, base, _ := splitRepo(t)

	_, err := e.operations.SplitPlan(context.Background(), e.root, base)
	assertCode(t, err, CodeUnsupported)
}
