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

func TestPredictMergeOfTwoRefsWithoutCheckingThemOut(t *testing.T) {
	t.Parallel()

	e := conflicting(t)
	ctx := context.Background()
	history := NewHistoryService(e.repos.workspace)
	split := e.rev("feature~1")

	// other begint bij de splitsing en verandert alleen b.txt; daarna staat main weer uitgecheckt.
	e.git("switch", "--quiet", "-c", "other", split)
	e.commit("b.txt", "b\n")
	e.git("switch", "--quiet", "main")
	e.git("update-ref", "refs/remotes/origin/feature", "feature")
	before := headOf(t, e)

	cases := []struct {
		into, ref string
		kind      MergeOutlookKind
		files     []string
	}{
		{"main", "feature", MergeConflicts, []string{"a.txt"}},
		// Geen van beide uitgecheckt, ook een remote branch en een verkorte hash.
		{"origin/feature", "other", MergeClean, []string{}},
		{e.rev("main")[:10], "origin/feature", MergeConflicts, []string{"a.txt"}},
		{split, "feature", MergeFastForward, []string{}},
		{"feature", split, MergeUpToDate, []string{}},
	}
	for _, c := range cases {
		got, err := history.PredictMergeOf(ctx, e.root, c.into, c.ref)
		if err != nil {
			t.Fatalf("PredictMergeOf(%s, %s): %v", c.into, c.ref, err)
		}
		if got.Outlook.Kind != c.kind || !slices.Equal(got.Outlook.Files, c.files) {
			t.Errorf("PredictMergeOf(%s, %s) = %+v, want %s %v", c.into, c.ref, got.Outlook, c.kind, c.files)
		}
		if got.Into.Rev != c.into || got.Ref.Rev != c.ref || got.Into.Hash != e.rev(c.into) || got.Ref.Hash != e.rev(c.ref) {
			t.Errorf("PredictMergeOf(%s, %s): sides %+v %+v", c.into, c.ref, got.Into, got.Ref)
		}
	}

	// Alleen gewone namen: geen opties, geen revisie-syntax, niets wat niet bestaat.
	for _, pair := range [][2]string{{"main", "--upload-pack=x"}, {"main~1", "feature"}, {"main", "bestaat-niet"}} {
		_, err := history.PredictMergeOf(ctx, e.root, pair[0], pair[1])
		assertCode(t, err, CodeUnknownRevision)
	}

	// Voorspellen verandert niets: geen merge die loopt, dezelfde HEAD, een schone werkmap.
	status, err := e.changes.Status(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if status.Operation.Kind != OperationNone || headOf(t, e) != before || len(status.Files) != 0 {
		t.Errorf("de voorspelling raakte de repository: operation %q, %d bestanden", status.Operation.Kind, len(status.Files))
	}
}
