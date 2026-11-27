package git

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestParseOldRanges(t *testing.T) {
	t.Parallel()

	diff := strings.Join([]string{
		"diff --git a/a.txt b/a.txt",
		"--- a/a.txt",
		"+++ b/a.txt",
		"@@ -2 +2 @@ func x() {",
		"-old",
		"+new",
		"@@ -5,3 +5,2 @@",
		"@@ -9,0 +10,2 @@ pure addition",
		"@@ -20,2 +21,0 @@ pure removal",
		"@@ garbage @@",
		"@@ -0,0 +1 @@",
	}, "\n")

	want := []LineRange{{Start: 2, End: 2}, {Start: 5, End: 7}, {Start: 20, End: 21}}
	if got := parseOldRanges(diff); !reflect.DeepEqual(got, want) {
		t.Errorf("parseOldRanges = %+v, want %+v", got, want)
	}

	if got := parseOldRanges(""); got != nil {
		t.Errorf("lege diff: %+v", got)
	}
}

func TestParseOldRangesCapsTheNumberOfRanges(t *testing.T) {
	t.Parallel()

	var diff strings.Builder
	for i := range maxChangedRanges + 5 {
		diff.WriteString("@@ -" + strings.Repeat("1", 1) + string(rune('0'+i%10)) + " +1 @@\n")
	}

	if got := parseOldRanges(diff.String()); len(got) != maxChangedRanges {
		t.Errorf("%d bereiken, verwacht %d", len(got), maxChangedRanges)
	}
}

const tenLines = "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"

func TestChangedRangesAndLineLogHashesFollowOnlyTheChangedLines(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	runner := NewRunner()
	ctx := context.Background()

	created := commit(t, dir, "a.txt", tenLines)
	second := commit(t, dir, "a.txt", strings.Replace(tenLines, "2\n", "two\n", 1))
	ninth := commit(t, dir, "a.txt", strings.Replace(strings.Replace(tenLines, "2\n", "two\n", 1), "9\n", "nine\n", 1))
	head := commit(t, dir, "a.txt", strings.Replace(strings.Replace(tenLines, "2\n", "TWO\n", 1), "9\n", "nine\n", 1))

	ranges, err := runner.ChangedRanges(ctx, dir, ninth, head, "a.txt")
	if err != nil || !reflect.DeepEqual(ranges, []LineRange{{Start: 2, End: 2}}) {
		t.Fatalf("ChangedRanges = %+v, %v", ranges, err)
	}

	// De commits die regel 2 raakten, vanaf de basis: niet die van regel 9.
	hashes, err := runner.LineLogHashes(ctx, dir, "a.txt", ninth, ranges, 0)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{second, created}; !reflect.DeepEqual(hashes, want) {
		t.Errorf("LineLogHashes = %v, want %v", hashes, want)
	}

	// Met beide bereiken zijn het alle drie.
	both, err := runner.LineLogHashes(ctx, dir, "a.txt", ninth, []LineRange{{Start: 2, End: 2}, {Start: 9, End: 9}}, 0)
	if err != nil || !reflect.DeepEqual(both, []string{ninth, second, created}) {
		t.Errorf("twee bereiken = %v, %v", both, err)
	}

	// De grens telt.
	if limited, err := runner.LineLogHashes(ctx, dir, "a.txt", ninth, ranges, 1); err != nil || !reflect.DeepEqual(limited, []string{second}) {
		t.Errorf("limit 1 = %v, %v", limited, err)
	}
}

func TestChangedRangesOfAPureAdditionIsEmpty(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	base := commit(t, dir, "a.txt", tenLines)
	head := commit(t, dir, "a.txt", tenLines+"11\n")

	ranges, err := NewRunner().ChangedRanges(context.Background(), dir, base, head, "a.txt")
	if err != nil || len(ranges) != 0 {
		t.Errorf("ChangedRanges = %+v, %v", ranges, err)
	}
}

func TestLineLogHashesRejectsBadInput(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	head := commit(t, dir, "a.txt", tenLines)
	runner := NewRunner()
	ctx := context.Background()
	ok := []LineRange{{Start: 1, End: 2}}

	if _, err := runner.LineLogHashes(ctx, dir, "a.txt", "--output=x", ok, 0); err == nil {
		t.Error("een revisie die een optie is, hoort afgewezen te worden")
	}
	if _, err := runner.LineLogHashes(ctx, dir, "a.txt", head, nil, 0); err == nil {
		t.Error("zonder bereiken hoort een fout te geven")
	}
	if _, err := runner.LineLogHashes(ctx, dir, "a.txt", head, []LineRange{{Start: 3, End: 2}}, 0); err == nil {
		t.Error("een bereik achterstevoren hoort afgewezen te worden")
	}
	if _, err := runner.LineLogHashes(ctx, dir, "", head, ok, 0); err == nil {
		t.Error("zonder pad hoort een fout te geven")
	}
	if _, err := runner.ChangedRanges(ctx, dir, "--x", head, "a.txt"); err == nil {
		t.Error("een basis die geen hash is, hoort afgewezen te worden")
	}
}
