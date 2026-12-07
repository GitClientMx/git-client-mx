package services

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
)

// De rebase heeft de testbinary als editor van git nodig, zoals in rebaseRepo.
func TestRebaseMovesStackedBranchesAndUndoPutsThemBack(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	e.workspace.SetHelper(executable)
	service := NewOperationService(e.workspace)
	ctx := context.Background()
	e.commit("base.txt", "base\n")
	base := headHash(t, e)
	e.commit("a.txt", "a\n")
	a := headHash(t, e)
	e.git("branch", "onderste")
	e.commit("b.txt", "b\n")
	b := headHash(t, e)
	e.git("branch", "blijft")
	e.commit("c.txt", "c\n")
	top := headHash(t, e)

	tip := e.rev

	plan, err := service.InteractiveRebasePlan(ctx, e.root, a)
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.Commits[0].Branches; !slices.Equal(got, []string{"onderste"}) || plan.Commits[0].Hash == base {
		t.Errorf("branches op de eerste commit = %v", got)
	}

	// b wordt in a gesquasht: onderste hoort het geheel te krijgen.
	request := RebaseRequest{From: a, Head: top, MoveBranches: []string{"onderste"}, Steps: []RebaseStep{
		{Hash: a, Action: RebasePick},
		{Hash: b, Action: RebaseSquash, Message: "a en b"},
		{Hash: top, Action: RebasePick},
	}}
	stale := request
	stale.MoveBranches = []string{"bestaat-niet"}
	assertCode(t, service.InteractiveRebase(ctx, e.root, stale), CodeRebaseStale)

	if err := service.InteractiveRebase(ctx, e.root, request); err != nil {
		t.Fatal(err)
	}
	moved := tip("onderste")
	rebased := tip("HEAD")
	if tip("blijft") != b {
		t.Error("een niet gekozen branch hoort te blijven staan")
	}
	out, err := e.workspace.git.Read(ctx, e.root, "log", "-1", "--format=%s", moved)
	if err != nil {
		t.Fatal(err)
	}
	if moved == a || strings.TrimSpace(string(out)) != "a en b" || tip("onderste") != tip("HEAD~1") {
		t.Errorf("onderste = %s (%s)", moved, out)
	}

	undo := NewUndoService(e.workspace)
	list, err := undo.List(ctx, e.root)
	if err != nil || len(list) == 0 {
		t.Fatalf("List = %v, %v", list, err)
	}
	if err := undo.Undo(ctx, e.root, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if headHash(t, e) != top || tip("onderste") != a {
		t.Errorf("na undo: HEAD %s, onderste %s", headHash(t, e), tip("onderste"))
	}

	// Opnieuw doen neemt de meeverplaatste branch mee.
	redo, err := undo.RedoList(ctx, e.root)
	if err != nil || len(redo) != 1 || redo[0].Blocked != "" {
		t.Fatalf("RedoList = %v, %v", redo, err)
	}
	if err := undo.Redo(ctx, e.root, redo[0].ID); err != nil {
		t.Fatal(err)
	}
	if headHash(t, e) != rebased || tip("onderste") != moved {
		t.Errorf("na redo: HEAD %s, onderste %s", headHash(t, e), tip("onderste"))
	}
}
