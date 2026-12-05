package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// mergedRepo geeft een repository op main waarin feature (met f.txt) gemerged is, en de hash van
// die merge-commit.
func mergedRepo(t *testing.T) (*env, string) {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.git("switch", "--quiet", "--create", "feature")
	e.commit("f.txt", "feature\n")
	e.git("switch", "--quiet", "main")
	e.commit("m.txt", "main\n")
	e.git("merge", "--quiet", "--no-ff", "--no-edit", "feature")

	return e, headHash(t, e)
}

func (e *env) has(file string) bool {
	_, err := os.Stat(filepath.Join(e.root, file))

	return err == nil
}

func TestRevertMergeTakesOutWhatTheBranchBrought(t *testing.T) {
	t.Parallel()

	e, merge := mergedRepo(t)
	ctx := context.Background()

	parents, err := e.operations.MergeParents(ctx, e.root, merge)
	if err != nil {
		t.Fatal(err)
	}
	if len(parents) != 2 || parents[0].Number != 1 || parents[0].Subject != "commit m.txt" || parents[1].Subject != "commit f.txt" {
		t.Errorf("MergeParents = %+v", parents)
	}

	// Zonder ouder blijft een merge-commit geweigerd.
	assertCode(t, e.operations.Revert(ctx, e.root, merge), CodeInvalidArgument)
	assertCode(t, e.operations.RevertMerge(ctx, e.root, merge, 0), CodeInvalidArgument)
	assertCode(t, e.operations.RevertMerge(ctx, e.root, merge, 3), CodeInvalidArgument)
	assertCode(t, e.operations.RevertMerge(ctx, e.root, parents[0].Hash, 1), CodeInvalidArgument)
	if headHash(t, e) != merge {
		t.Fatal("een geweigerde revert verschoof HEAD")
	}

	if err := e.operations.RevertMerge(ctx, e.root, merge, 1); err != nil {
		t.Fatal(err)
	}
	if e.has("f.txt") || !e.has("m.txt") {
		t.Errorf("na de revert: f.txt %v, m.txt %v; want alleen m.txt", e.has("f.txt"), e.has("m.txt"))
	}
}

func TestCherryPickMergeBringsOneSide(t *testing.T) {
	t.Parallel()

	e, merge := mergedRepo(t)
	ctx := context.Background()
	e.git("switch", "--quiet", "--create", "other", "HEAD~1^")

	if err := e.operations.CherryPickMerge(ctx, e.root, merge, 1); err != nil {
		t.Fatal(err)
	}
	if !e.has("f.txt") || e.has("m.txt") {
		t.Errorf("tegenover ouder 1: f.txt %v, m.txt %v; want alleen f.txt", e.has("f.txt"), e.has("m.txt"))
	}

	e.git("reset", "--quiet", "--hard", "HEAD~1")
	if err := e.operations.CherryPickMerge(ctx, e.root, merge, 2); err != nil {
		t.Fatal(err)
	}
	if e.has("f.txt") || !e.has("m.txt") {
		t.Errorf("tegenover ouder 2: f.txt %v, m.txt %v; want alleen m.txt", e.has("f.txt"), e.has("m.txt"))
	}
}
