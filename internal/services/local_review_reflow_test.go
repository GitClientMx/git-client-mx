package services

import (
	"context"
	"strings"
	"testing"
)

func TestFindReflowFindsTheSameTextOnOtherLines(t *testing.T) {
	t.Parallel()

	old := []string{"\tresult, err := load(path, options)", "\tif err != nil {"}

	cases := map[string]struct {
		lines      []string
		start, end int
		ok         bool
	}{
		"joined on one line":   {[]string{"a", "result, err := load(path, options) if err != nil {", "b"}, 2, 2, true},
		"split over more":      {[]string{"a", "result, err :=", "\tload(path,", "\t\toptions)", "if err != nil {", "b"}, 2, 5, true},
		"only indentation":     {[]string{"a", "        result, err := load(path, options)", "        if err != nil {"}, 2, 3, true},
		"the code changed":     {[]string{"result, err := load(path, other)", "if err != nil {"}, 0, 0, false},
		"code that is removed": {[]string{"a", "b"}, 0, 0, false},
		"twice, so unclear":    {[]string{"result, err := load(path, options)", "if err != nil {", "x", "result, err := load(path, options)", "if err != nil {"}, 0, 0, false},
	}
	for name, c := range cases {
		start, end, ok := findReflow(old, c.lines)
		if ok != c.ok || start != c.start || end != c.end {
			t.Errorf("%s: got %d-%d %v, want %d-%d %v", name, start, end, ok, c.start, c.end, c.ok)
		}
	}

	// Korte regels bewijzen niets: `}` staat overal.
	if _, _, ok := findReflow([]string{"\t}", "}"}, []string{"}", "}"}); ok {
		t.Error("lines of a few characters must not be followed")
	}
}

// Regels die tot één regel zijn samengevoegd zijn niet veranderd: het gesprek loopt mee, tot de code echt verandert.
func TestLocalReviewStateFollowsMergedLines(t *testing.T) {
	t.Parallel()

	e, worktree, service := stateRepo(t)
	thread, err := service.Add(context.Background(), e.root, "agent/one", "f.txt", 5, 8, "new", "regel 5..8", "Merge these?")
	if err != nil {
		t.Fatal(err)
	}

	merged := strings.Replace(stateLines(), "regel 5\nregel 6\nregel 7\nregel 8\n", "regel 5 regel 6 regel 7 regel 8\n", 1)
	reviewCommit(t, worktree, "f.txt", merged, "put 5-8 on one line")

	if got := threadState(t, e, service, thread.ID); got.State != ThreadOpen || got.Commit != "" {
		t.Fatalf("na het samenvoegen = %+v, wil open", got)
	}

	// Op de samengevoegde regel (5) verandert de code nu echt.
	reviewCommit(t, worktree, "f.txt", strings.Replace(merged, "regel 6", "zes", 1), "change 6")
	fix := worktreeHead(t, worktree)

	if got := threadState(t, e, service, thread.ID); got.State != ThreadAddressed || got.Commit != fix {
		t.Fatalf("na het wijzigen = %+v, wil addressed door %s", got, fix)
	}
}
