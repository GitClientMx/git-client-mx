package git

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestBranchTipsGivesTheTipsNewestFirst(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	base := commit(t, dir, "a.txt", "een\n")
	git(t, dir, "switch", "--quiet", "-c", "feature")
	one := commit(t, dir, "b.txt", "twee\n")
	two := commit(t, dir, "c.txt", "drie\n")

	tips, err := NewRunner().BranchTips(context.Background(), dir, "feature")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{two, one, base}; !slices.Equal(tips, want) {
		t.Errorf("tips = %q; want %q", tips, want)
	}

	// Een branch die niet bestaat is geen fout, maar ook geen standen.
	if tips, err := NewRunner().BranchTips(context.Background(), dir, "bestaat-niet"); err != nil || len(tips) != 0 {
		t.Errorf("onbekende branch: %q, %v", tips, err)
	}
	if _, err := NewRunner().BranchTips(context.Background(), dir, "--oops"); err == nil {
		t.Error("een optie als branchnaam is toegestaan")
	}
}

func TestRoundDiffShowsWhatChangedBetweenTwoVersions(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	base := commit(t, dir, "a.txt", "een\n")
	git(t, dir, "switch", "--quiet", "-c", "feature")
	commit(t, dir, "b.txt", "twee\n")
	oldTip := commit(t, dir, "c.txt", lines("zes"))

	// De agent past zijn laatste commit aan.
	commit(t, dir, "c.txt", lines("zeven"))
	git(t, dir, "reset", "--quiet", "--soft", "HEAD~1")
	git(t, dir, "commit", "--quiet", "--amend", "-m", "commit c.txt")
	newTip := trim(git(t, dir, "rev-parse", "HEAD"))

	out, err := NewRunner().RoundDiff(context.Background(), dir, base, oldTip, base, newTip)
	if err != nil {
		t.Fatal(err)
	}

	text := string(out)
	if !strings.Contains(text, " = ") || !strings.Contains(text, " ! ") {
		t.Errorf("verwacht een gelijke en een veranderde commit:\n%s", text)
	}
	if strings.Contains(text, "\x1b[") {
		t.Errorf("de uitvoer heeft kleurcodes:\n%q", text)
	}

	if _, err := NewRunner().RoundDiff(context.Background(), dir, "--oops", oldTip, base, newTip); err == nil {
		t.Error("een optie als hash is toegestaan")
	}
}

// lines geeft een bestand van twintig regels met last als laatste: genoeg om een kleine wijziging te
// herkennen als dezelfde commit.
func lines(last string) string {
	return strings.Repeat("regel\n", 20) + last + "\n"
}
