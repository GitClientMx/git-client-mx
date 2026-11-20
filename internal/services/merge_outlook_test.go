package services

import (
	"context"
	"slices"
	"testing"

	"git-client-mx/internal/git"
)

func headOf(t *testing.T, e *env) string {
	t.Helper()

	out, err := git.NewRunner().Run(context.Background(), e.dir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}

	return string(out)
}

func TestPredictMergeSeesAConflictBeforeTheMerge(t *testing.T) {
	t.Parallel()

	e := conflicting(t)
	ctx := context.Background()
	before := headOf(t, e)

	got, err := e.operations.PredictMerge(ctx, e.root, "feature")
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != MergeConflicts || !slices.Equal(got.Files, []string{"a.txt"}) {
		t.Errorf("PredictMerge = %+v, want conflicts in a.txt", got)
	}

	// Voorspellen verandert niets: geen merge die loopt, dezelfde HEAD.
	status, err := e.changes.Status(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if status.Operation.Kind != OperationNone || headOf(t, e) != before {
		t.Errorf("de voorspelling raakte de repository: operation %q", status.Operation.Kind)
	}
}

func TestPredictMergeCleanFastForwardAndUpToDate(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.git("switch", "--quiet", "-c", "ahead")
	e.commit("b.txt", "nieuw\n")
	e.git("switch", "--quiet", "main")
	ctx := context.Background()

	got, err := e.operations.PredictMerge(ctx, e.root, "ahead")
	if err != nil || got.Kind != MergeFastForward {
		t.Errorf("main achter op ahead: %+v, %v, want fast_forward", got, err)
	}

	// Nu heeft main ook een eigen commit, in een ander bestand: schoon, maar geen fast-forward.
	e.commit("c.txt", "van main\n")
	got, err = e.operations.PredictMerge(ctx, e.root, "ahead")
	if err != nil || got.Kind != MergeClean || len(got.Files) != 0 {
		t.Errorf("uit elkaar gelopen zonder botsing: %+v, %v, want clean", got, err)
	}

	e.git("merge", "--quiet", "--no-edit", "ahead")
	got, err = e.operations.PredictMerge(ctx, e.root, "ahead")
	if err != nil || got.Kind != MergeUpToDate {
		t.Errorf("na de merge: %+v, %v, want up_to_date", got, err)
	}
}

func TestPredictMergeRefusesAnUnknownRef(t *testing.T) {
	t.Parallel()

	e := conflicting(t)

	_, err := e.operations.PredictMerge(context.Background(), e.root, "--upload-pack=x")
	assertCode(t, err, CodeInvalidArgument)
}
