package git

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
)

// bisectRepo maakt een rij van n commits op main; vanaf commit bug (1-geteld) staat "bug" in
// f.txt. De hashes staan op volgorde, de oudste eerst.
func bisectRepo(t *testing.T, n, bug int) (dir string, hashes []string) {
	t.Helper()

	dir = newRepo(t)
	for i := 1; i <= n; i++ {
		content := fmt.Sprintf("%d\n", i)
		if i >= bug {
			content += "bug\n"
		}
		hashes = append(hashes, commit(t, dir, "f.txt", content))
	}

	return dir, hashes
}

func TestBisectFindsTheFirstBadCommit(t *testing.T) {
	t.Parallel()

	dir, hashes := bisectRepo(t, 10, 7)
	r := NewRunner()
	ctx := context.Background()

	if err := r.BisectStart(ctx, dir, hashes[9], hashes[0]); err != nil {
		t.Fatal(err)
	}

	op, err := r.Operation(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if op.Kind != OperationBisect || op.HeadName != "main" || !ValidHash(op.Incoming) {
		t.Fatalf("Operation = %+v", op)
	}

	for step := 0; ; step++ {
		b, ok, err := r.Bisect(ctx, dir)
		if err != nil || !ok {
			t.Fatalf("Bisect = %v, %v", ok, err)
		}
		rng, err := r.BisectRange(ctx, dir, b)
		if err != nil {
			t.Fatal(err)
		}
		if rng.Left == 1 {
			if b.Bad != hashes[6] {
				t.Errorf("first bad = %s, want %s", b.Bad, hashes[6])
			}
			if step > 4 {
				t.Errorf("%d steps for 10 commits", step)
			}

			break
		}
		if step > 10 {
			t.Fatal("bisect does not end")
		}

		term := b.TermGood
		if slices.Index(hashes, b.Current) >= 6 {
			term = b.TermBad
		}
		if err := r.BisectMark(ctx, dir, term, b.Current); err != nil {
			t.Fatal(err)
		}
	}

	if err := r.BisectReset(ctx, dir, false); err != nil {
		t.Fatal(err)
	}
	if op, _ := r.Operation(ctx, dir); op.Kind != OperationNone {
		t.Errorf("after reset: %+v", op)
	}
	if head := trim(git(t, dir, "symbolic-ref", "--short", "HEAD")); head != "main" {
		t.Errorf("HEAD = %s, want main", head)
	}
}

func TestBisectReadsMarksAndRange(t *testing.T) {
	t.Parallel()

	dir, hashes := bisectRepo(t, 10, 7)
	r := NewRunner()
	ctx := context.Background()

	// Eerst alleen fout: git wacht op een goede commit en laat HEAD staan.
	if err := r.BisectStart(ctx, dir, hashes[9]); err != nil {
		t.Fatal(err)
	}
	b, ok, err := r.Bisect(ctx, dir)
	if err != nil || !ok {
		t.Fatalf("Bisect = %v, %v", ok, err)
	}
	if b.Start != "main" || b.TermBad != "bad" || b.TermGood != "good" || b.Bad != hashes[9] || len(b.Good) != 0 || b.Current != hashes[9] {
		t.Errorf("only bad: %+v", b)
	}
	if rng, err := r.BisectRange(ctx, dir, b); err != nil || rng.Left != 0 {
		t.Errorf("BisectRange without good = %+v, %v", rng, err)
	}

	if err := r.BisectMark(ctx, dir, "good", hashes[0]); err != nil {
		t.Fatal(err)
	}
	b, _, _ = r.Bisect(ctx, dir)
	rng, err := r.BisectRange(ctx, dir, b)
	if err != nil {
		t.Fatal(err)
	}
	// Tussen 1 (goed) en 10 (fout) kunnen 2 tot en met 10 de eerste foute zijn; git schat 2 stappen
	// na deze.
	if rng.Left != 9 || rng.Steps != 2 || len(rng.Candidates) != 0 {
		t.Errorf("range = %+v", rng)
	}
	if b.Current == hashes[9] || !slices.Contains(hashes[1:9], b.Current) {
		t.Errorf("current = %s, want a commit in between", b.Current)
	}

	if err := r.BisectMark(ctx, dir, "skip", b.Current); err != nil {
		t.Fatal(err)
	}
	skipped := b.Current
	b, _, _ = r.Bisect(ctx, dir)
	if !slices.Equal(b.Skipped, []string{skipped}) || b.Current == skipped {
		t.Errorf("after skip: %+v", b)
	}
}

func TestBisectWithOnlySkippedCommitsLeft(t *testing.T) {
	t.Parallel()

	dir, hashes := bisectRepo(t, 5, 3)
	r := NewRunner()
	ctx := context.Background()

	// 2 goed, 5 fout: 3 en 4 blijven over, en die slaan we allebei over.
	if err := r.BisectStart(ctx, dir, hashes[4], hashes[1]); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		b, _, err := r.Bisect(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.BisectMark(ctx, dir, "skip", b.Current); err != nil {
			t.Fatalf("skip %s: %v", b.Current, err)
		}
	}

	b, _, _ := r.Bisect(ctx, dir)
	rng, err := r.BisectRange(ctx, dir, b)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{hashes[4], hashes[3], hashes[2]}
	if rng.Left != 3 || !slices.Equal(rng.Candidates, want) {
		t.Errorf("range = %+v, want candidates %v", rng, want)
	}
}

func TestBisectWithOwnTermsAndPaths(t *testing.T) {
	t.Parallel()

	dir, hashes := bisectRepo(t, 6, 4)
	commit(t, dir, "it's a!b.txt", "x\n")
	r := NewRunner()
	ctx := context.Background()

	// Zoals in de terminal: eigen termen, en alleen commits die f.txt of het vreemde pad raken.
	git(t, dir, "bisect", "start", "--term-new=broken", "--term-old=fixed", hashes[5], hashes[0], "--", "f.txt", "it's a!b.txt")

	b, ok, err := r.Bisect(ctx, dir)
	if err != nil || !ok {
		t.Fatalf("Bisect = %v, %v", ok, err)
	}
	if b.TermBad != "broken" || b.TermGood != "fixed" || b.Bad != hashes[5] || !slices.Equal(b.Good, []string{hashes[0]}) {
		t.Errorf("terms and marks: %+v", b)
	}
	if !slices.Equal(b.Paths, []string{"f.txt", "it's a!b.txt"}) {
		t.Errorf("paths = %q", b.Paths)
	}
	if err := r.BisectMark(ctx, dir, "bad", b.Current); err == nil {
		t.Error(`"bad" in a broken/fixed bisect is accepted`)
	}
	if err := r.BisectMark(ctx, dir, b.TermBad, b.Current); err != nil {
		t.Errorf("mark with own term: %v", err)
	}
}

func TestBisectRefusesOptionsAndOddTerms(t *testing.T) {
	t.Parallel()

	r := NewRunner()
	ctx := context.Background()
	dir := t.TempDir()

	if err := r.BisectStart(ctx, dir, "--output=x"); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("BisectStart(option) = %v", err)
	}
	if err := r.BisectStart(ctx, dir, "", "abc1234"); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("BisectStart(good without bad) = %v", err)
	}
	if err := r.BisectMark(ctx, dir, "good", "-n"); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("BisectMark(option) = %v", err)
	}
	for _, term := range []string{"reset", "run", "--help", "a b", ""} {
		if err := r.BisectMark(ctx, dir, term, "abc1234"); !errors.Is(err, ErrBisectTerm) {
			t.Errorf("BisectMark(term %q) = %v", term, err)
		}
	}
}

func TestBisectStartedInTheTerminalIsAnOperation(t *testing.T) {
	t.Parallel()

	dir, hashes := bisectRepo(t, 4, 3)
	git(t, dir, "switch", "--quiet", "--detach", hashes[3])
	git(t, dir, "bisect", "start")

	op, err := NewRunner().Operation(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	// Begonnen op een losse HEAD: er is geen branch om naar terug te gaan, alleen die commit.
	if op.Kind != OperationBisect || op.HeadName != "" || op.Incoming != hashes[3] {
		t.Errorf("Operation = %+v", op)
	}
}

func TestSqWords(t *testing.T) {
	t.Parallel()

	for text, want := range map[string][]string{
		"":                                   {},
		"\n":                                 {},
		"'--' 'a.txt'\n":                     {"--", "a.txt"},
		` 'it'\''s a'\!'b' 'c d'`:            {"it's a!b", "c d"},
		`'src/app' 'docs/ROADMAP.md'` + "\n": {"src/app", "docs/ROADMAP.md"},
	} {
		if got := sqWords(text); !slices.Equal(got, want) && (len(got) != 0 || len(want) != 0) {
			t.Errorf("sqWords(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestLogShowsTheBisectRange(t *testing.T) {
	t.Parallel()

	dir, hashes := bisectRepo(t, 8, 5)
	r := NewRunner()
	ctx := context.Background()

	if err := r.BisectStart(ctx, dir, hashes[7], hashes[0]); err != nil {
		t.Fatal(err)
	}
	commits, err := r.Log(ctx, dir, LogOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// HEAD staat in het midden; de foute commit erboven hoort er ook bij.
	if len(commits) != 8 || commits[0].Hash != hashes[7] {
		t.Errorf("log has %d commits, first %s; want 8 with %s first", len(commits), commits[0].Hash, hashes[7])
	}
}

func TestResolveCommitAcceptsOnlyHashesAndNames(t *testing.T) {
	t.Parallel()

	dir, hashes := bisectRepo(t, 2, 2)
	git(t, dir, "tag", "versie-één", hashes[0])
	r := NewRunner()
	ctx := context.Background()

	for rev, want := range map[string]string{"main": hashes[1], "versie-één": hashes[0], hashes[0][:8]: hashes[0]} {
		if got, err := r.ResolveCommit(ctx, dir, rev); err != nil || got != want {
			t.Errorf("ResolveCommit(%q) = %q, %v; want %q", rev, got, err, want)
		}
	}
	for _, rev := range []string{"--output=x", "main~1", "main^", "main@{0}", ":/commit", "a..b", "v9", "", "main.lock"} {
		if _, err := r.ResolveCommit(ctx, dir, rev); !errors.Is(err, ErrInvalidRevision) {
			t.Errorf("ResolveCommit(%q) = %v, want ErrInvalidRevision", rev, err)
		}
	}
	if !r.BranchExists(ctx, dir, "main") || r.BranchExists(ctx, dir, "weg") {
		t.Error("BranchExists klopt niet")
	}
}

// Git staat veel meer tekens in een naam toe dan letters en cijfers; zo'n branch moet gewoon werken.
func TestResolveCommitAcceptsNamesGitAllows(t *testing.T) {
	t.Parallel()

	dir, hashes := bisectRepo(t, 2, 2)
	r := NewRunner()

	for _, name := range []string{"feature/#12-login", "fix@home", "release=2.0", "#1", "a,b", "wip(ui)"} {
		git(t, dir, "branch", name, hashes[0])
		if got, err := r.ResolveCommit(context.Background(), dir, name); err != nil || got != hashes[0] {
			t.Errorf("ResolveCommit(%q) = %q, %v; wil %q", name, got, err, hashes[0])
		}
	}
	for _, rev := range []string{"@", "+main", "a b", "a?", "a*", "a[0]", `a\b`, "/main", ".main", "x/.main", "x.lock/y", "a\x7f"} {
		if _, err := r.ResolveCommit(context.Background(), dir, rev); !errors.Is(err, ErrInvalidRevision) {
			t.Errorf("ResolveCommit(%q) = %v, wil ErrInvalidRevision", rev, err)
		}
	}
}
