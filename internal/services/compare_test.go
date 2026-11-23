package services

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// compareEnv maakt een repository waarin main en feature uit elkaar liepen, en opent die.
//
//	a - b - c        (main: c voegt c.txt toe)
//	     \
//	      f1 - f2    (feature, tag v1, origin/feature: f.txt erbij en aangepast)
func compareEnv(t *testing.T) (*env, *HistoryService) {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "a\n")
	e.commit("b.txt", "b\n")
	e.git("switch", "--quiet", "--create", "feature")
	e.commit("f.txt", "f\n")
	e.commit("f.txt", "f\nf2\n")
	e.git("tag", "--annotate", "--message", "release 1", "v1")
	e.git("update-ref", "refs/remotes/origin/feature", "HEAD")
	e.git("switch", "--quiet", "main")
	e.commit("c.txt", "c\n")

	return e, NewHistoryService(e.repos.workspace)
}

// lines zijn de regels van een bestand in de verwachte uitkomst van een test.
func lines(added, deleted int) *LineCount {
	return &LineCount{Added: added, Deleted: deleted}
}

// revParse geeft de hash van rev.
func (e *env) revParse(rev string) string {
	e.t.Helper()

	out, err := git.NewRunner().Read(context.Background(), e.dir, "rev-parse", rev+"^{commit}")
	if err != nil {
		e.t.Fatal(err)
	}

	return strings.TrimSpace(string(out))
}

func TestCompareBothDirectionsSinceMergeBase(t *testing.T) {
	t.Parallel()

	e, history := compareEnv(t)
	ctx := context.Background()

	c, err := history.Compare(ctx, e.root, "main", "feature", CompareMergeBase)
	if err != nil {
		t.Fatal(err)
	}
	if c.A != (CompareSide{Rev: "main", Hash: e.revParse("main")}) || c.B != (CompareSide{Rev: "feature", Hash: e.revParse("feature")}) {
		t.Errorf("A, B = %+v, %+v", c.A, c.B)
	}
	if c.MergeBase != e.revParse("main~1") || c.From != c.MergeBase || c.Mode != CompareMergeBase {
		t.Errorf("MergeBase %q, From %q, Mode %q; want de commit van b.txt", c.MergeBase, c.From, c.Mode)
	}

	// A..B: de twee commits van feature, de nieuwste eerst, met de refs erbij. B..A: die van main.
	if c.OnlyB != 2 || c.OnlyA != 1 {
		t.Errorf("OnlyB %d, OnlyA %d; want 2 en 1", c.OnlyB, c.OnlyA)
	}
	if got := subjects(c.OnlyBCommits); !reflect.DeepEqual(got, []string{"commit f.txt", "commit f.txt"}) || c.OnlyBCommits.HasMore || c.OnlyBCommits.Graph {
		t.Errorf("OnlyBCommits = %v, hasMore %v, graph %v", got, c.OnlyBCommits.HasMore, c.OnlyBCommits.Graph)
	}
	if c.OnlyBCommits.Entries[0].Hash != c.B.Hash || !hasRef(c.OnlyBCommits.Entries[0], "feature", RefBranch) || !hasRef(c.OnlyBCommits.Entries[0], "v1", RefTag) {
		t.Errorf("de nieuwste van B = %+v", c.OnlyBCommits.Entries[0])
	}
	if got := subjects(c.OnlyACommits); !reflect.DeepEqual(got, []string{"commit c.txt"}) {
		t.Errorf("OnlyACommits = %v", got)
	}

	// Sinds de merge-base: alleen wat feature zelf deed, niet c.txt van main.
	if !reflect.DeepEqual(c.Files, []CommitFile{{Path: "f.txt", Change: ChangeAdded, Lines: lines(2, 0)}}) || c.MoreFiles != 0 {
		t.Errorf("Files = %+v, MoreFiles %d", c.Files, c.MoreFiles)
	}
	if c.Insertions != 2 || c.Deletions != 0 {
		t.Errorf("Insertions %d, Deletions %d; want 2 en 0", c.Insertions, c.Deletions)
	}

	diff, err := history.CompareDiff(ctx, e.root, c.From, c.B.Hash, "f.txt", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Hunks) != 1 || len(diff.Hunks[0].Lines) != 2 || diff.Hunks[0].Lines[1].Content != "f2" {
		t.Errorf("CompareDiff = %+v", diff)
	}

	// Omgewisseld: alles spiegelt.
	swapped, err := history.Compare(ctx, e.root, "feature", "main", CompareMergeBase)
	if err != nil {
		t.Fatal(err)
	}
	if swapped.OnlyB != 1 || swapped.OnlyA != 2 || swapped.MergeBase != c.MergeBase ||
		!reflect.DeepEqual(swapped.OnlyBCommits.Entries, c.OnlyACommits.Entries) ||
		!reflect.DeepEqual(swapped.Files, []CommitFile{{Path: "c.txt", Change: ChangeAdded, Lines: lines(1, 0)}}) {
		t.Errorf("omgewisseld = %+v", swapped)
	}
}

func TestCompareDirectDiff(t *testing.T) {
	t.Parallel()

	e, history := compareEnv(t)
	ctx := context.Background()

	c, err := history.Compare(ctx, e.root, "main", "feature", CompareDirect)
	if err != nil {
		t.Fatal(err)
	}
	// Direct: de bestanden van feature tegenover die van main, dus ook c.txt, dat feature niet heeft.
	want := []CommitFile{{Path: "c.txt", Change: ChangeDeleted, Lines: lines(0, 1)}, {Path: "f.txt", Change: ChangeAdded, Lines: lines(2, 0)}}
	if c.Mode != CompareDirect || c.From != c.A.Hash || !reflect.DeepEqual(c.Files, want) {
		t.Errorf("Mode %q, From %q, Files %+v", c.Mode, c.From, c.Files)
	}
	if c.Insertions != 2 || c.Deletions != 1 {
		t.Errorf("Insertions %d, Deletions %d; want 2 en 1", c.Insertions, c.Deletions)
	}
	// De commits hangen niet af van de soort diff.
	if c.OnlyB != 2 || c.OnlyA != 1 || c.MergeBase != e.revParse("main~1") {
		t.Errorf("OnlyB %d, OnlyA %d, MergeBase %q", c.OnlyB, c.OnlyA, c.MergeBase)
	}

	diff, err := history.CompareDiff(ctx, e.root, c.From, c.B.Hash, "c.txt", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Hunks) != 1 || diff.Hunks[0].Lines[0].Content != "c" {
		t.Errorf("CompareDiff van het verwijderde bestand = %+v", diff)
	}
}

func TestCompareTagsRemoteBranchesAndHashes(t *testing.T) {
	t.Parallel()

	e, history := compareEnv(t)
	ctx := context.Background()

	// Een annotated tag wijst naar een tag-object; Compare geeft de commit erachter.
	c, err := history.Compare(ctx, e.root, e.revParse("main")[:7], "v1", CompareMergeBase)
	if err != nil {
		t.Fatal(err)
	}
	if c.B.Hash != e.revParse("feature") || c.A.Hash != e.revParse("main") || c.OnlyB != 2 {
		t.Errorf("met tag en verkorte hash = %+v", c)
	}

	same, err := history.Compare(ctx, e.root, "origin/feature", "v1", CompareMergeBase)
	if err != nil {
		t.Fatal(err)
	}
	if same.OnlyA != 0 || same.OnlyB != 0 || len(same.Files) != 0 || same.MergeBase != same.A.Hash || same.From != same.A.Hash {
		t.Errorf("remote branch en tag op dezelfde commit = %+v", same)
	}
}

func TestCompareSameRevision(t *testing.T) {
	t.Parallel()

	e, history := compareEnv(t)

	c, err := history.Compare(context.Background(), e.root, "main", "main", CompareDirect)
	if err != nil {
		t.Fatal(err)
	}
	hash := e.revParse("main")
	if c.A.Hash != hash || c.B.Hash != hash || c.MergeBase != hash || c.From != hash ||
		c.OnlyA != 0 || c.OnlyB != 0 || len(c.OnlyACommits.Entries) != 0 || len(c.OnlyBCommits.Entries) != 0 || len(c.Files) != 0 {
		t.Errorf("A gelijk aan B = %+v", c)
	}
	// Lege lijsten, geen null: de frontend telt ze.
	if c.Files == nil || c.OnlyACommits.Entries == nil || c.OnlyBCommits.Entries == nil {
		t.Errorf("nil in plaats van leeg: %+v", c)
	}
}

func TestCompareWithoutCommonHistory(t *testing.T) {
	t.Parallel()

	e, history := compareEnv(t)
	e.git("switch", "--quiet", "--orphan", "other")
	e.commit("o.txt", "o\n")
	ctx := context.Background()

	// Zonder merge-base is er alleen de directe diff, ook als om de andere gevraagd werd.
	c, err := history.Compare(ctx, e.root, "main", "other", CompareMergeBase)
	if err != nil {
		t.Fatal(err)
	}
	if c.MergeBase != "" || c.Mode != CompareDirect || c.From != c.A.Hash {
		t.Errorf("MergeBase %q, Mode %q, From %q", c.MergeBase, c.Mode, c.From)
	}
	// Alle commits van beide kanten: main heeft er drie, other één.
	if c.OnlyB != 1 || c.OnlyA != 3 || len(c.OnlyACommits.Entries) != 3 {
		t.Errorf("OnlyB %d, OnlyA %d", c.OnlyB, c.OnlyA)
	}
	want := []CommitFile{
		{Path: "a.txt", Change: ChangeDeleted, Lines: lines(0, 1)},
		{Path: "b.txt", Change: ChangeDeleted, Lines: lines(0, 1)},
		{Path: "c.txt", Change: ChangeDeleted, Lines: lines(0, 1)},
		{Path: "o.txt", Change: ChangeAdded, Lines: lines(1, 0)},
	}
	if !reflect.DeepEqual(c.Files, want) {
		t.Errorf("Files = %+v", c.Files)
	}
}

func TestCompareRefusesUnknownAndInvalidRevisions(t *testing.T) {
	t.Parallel()

	e, history := compareEnv(t)
	ctx := context.Background()

	// Geen opties, geen revisie-syntax en geen namen die niet bestaan: de naam staat in Detail,
	// zodat de frontend zegt welke kant niet klopt.
	for _, rev := range []string{"nope", "--all", "--output=x", "main~1", "main..feature", "HEAD@{1}", "main:a.txt", "-n1", "beefbeefbeef"} {
		_, err := history.Compare(ctx, e.root, "main", rev, CompareMergeBase)
		assertCode(t, err, CodeUnknownRevision)
		var serviceErr *Error
		if errors.As(err, &serviceErr) && serviceErr.Detail != rev {
			t.Errorf("Detail = %q, want %q", serviceErr.Detail, rev)
		}
	}
	_, err := history.Compare(ctx, e.root, "gone", "main", CompareMergeBase)
	assertCode(t, err, CodeUnknownRevision)
	// Allebei fout: de fout noemt A, hoe snel git ook antwoordt.
	for range 3 {
		_, err = history.Compare(ctx, e.root, "gone", "nope", CompareMergeBase)
		var serviceErr *Error
		if !errors.As(err, &serviceErr) || serviceErr.Detail != "gone" {
			t.Errorf("twee onbekende namen: %v, want de fout over gone", err)
		}
	}

	_, err = history.Compare(ctx, e.root, "", "main", CompareMergeBase)
	assertCode(t, err, CodeInvalidArgument)
	_, err = history.Compare(ctx, e.root, "main", "feature", CompareMode("tree"))
	assertCode(t, err, CodeInvalidArgument)

	// De vervolgaanroepen nemen alleen hashes, en paden binnen de repository.
	hash := e.revParse("main")
	_, err = history.CompareCommits(ctx, e.root, "main", hash, 0, 10)
	assertCode(t, err, CodeInvalidArgument)
	_, err = history.CompareCommits(ctx, e.root, hash, "--all", 0, 10)
	assertCode(t, err, CodeInvalidArgument)
	_, err = history.CompareCommits(ctx, e.root, hash, hash, 0, MaxLogLimit+1)
	assertCode(t, err, CodeInvalidArgument)
	_, err = history.CompareDiff(ctx, e.root, "--cached", hash, "a.txt", "", false)
	assertCode(t, err, CodeInvalidArgument)
	_, err = history.CompareDiff(ctx, e.root, hash, hash, "../a.txt", "", false)
	assertCode(t, err, CodeInvalidArgument)
	_, err = history.CompareImages(ctx, e.root, hash, hash, "a.txt", "")
	assertCode(t, err, CodeInvalidArgument)

	_, err = history.Compare(ctx, t.TempDir(), "main", "feature", CompareMergeBase)
	assertCode(t, err, CodeNotOpen)
}

func TestCompareCommitsInPages(t *testing.T) {
	t.Parallel()

	e, history := compareEnv(t)
	e.git("switch", "--quiet", "feature")
	for i := range 5 {
		e.commit("f.txt", strings.Repeat("f\n", i+3))
	}
	ctx := context.Background()

	c, err := history.Compare(ctx, e.root, "main", "feature", CompareMergeBase)
	if err != nil {
		t.Fatal(err)
	}
	if c.OnlyB != 7 || len(c.OnlyBCommits.Entries) != 7 {
		t.Fatalf("OnlyB %d, %d entries", c.OnlyB, len(c.OnlyBCommits.Entries))
	}

	// In pagina's van drie: dezelfde commits in dezelfde volgorde.
	var paged []LogEntry
	for offset := 0; ; offset += 3 {
		page, err := history.CompareCommits(ctx, e.root, c.A.Hash, c.B.Hash, offset, 3)
		if err != nil {
			t.Fatal(err)
		}
		if page.Graph {
			t.Error("een pagina van een vergelijking heeft geen graph")
		}
		paged = append(paged, page.Entries...)
		if !page.HasMore {
			break
		}
	}
	if !reflect.DeepEqual(paged, c.OnlyBCommits.Entries) {
		t.Errorf("gepagineerd:\n%+v\nin één keer:\n%+v", paged, c.OnlyBCommits.Entries)
	}

	// De pagina's gaan over de hashes van Compare: een branch die verschuift, verandert ze niet.
	e.commit("f.txt", "later\n")
	page, err := history.CompareCommits(ctx, e.root, c.A.Hash, c.B.Hash, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Entries) != 7 {
		t.Errorf("na een nieuwe commit op feature: %d commits, want 7", len(page.Entries))
	}
}

func TestCompareCanBeCancelled(t *testing.T) {
	t.Parallel()

	e, history := compareEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := history.Compare(ctx, e.root, "main", "feature", CompareMergeBase)
	assertCode(t, err, CodeCancelled)

	hash := e.revParse("main")
	_, err = history.CompareCommits(ctx, e.root, hash, e.revParse("feature"), 0, 10)
	assertCode(t, err, CodeCancelled)
	_, err = history.CompareDiff(ctx, e.root, hash, e.revParse("feature"), "f.txt", "", false)
	assertCode(t, err, CodeCancelled)
}

func TestCompareRenamedFileAndImages(t *testing.T) {
	t.Parallel()

	e, history := compareEnv(t)
	e.git("switch", "--quiet", "feature")
	e.commit("logo.png", "\x89PNG\r\n\x1a\nnot really")
	e.git("mv", "a.txt", "renamed.txt")
	e.git("commit", "--quiet", "-m", "rename")
	ctx := context.Background()

	c, err := history.Compare(ctx, e.root, "main", "feature", CompareMergeBase)
	if err != nil {
		t.Fatal(err)
	}
	var renamed *CommitFile
	for i := range c.Files {
		if c.Files[i].Path == "renamed.txt" {
			renamed = &c.Files[i]
		}
	}
	if renamed == nil || renamed.OrigPath != "a.txt" || renamed.Change != ChangeRenamed {
		t.Fatalf("Files = %+v", c.Files)
	}

	diff, err := history.CompareDiff(ctx, e.root, c.From, c.B.Hash, renamed.Path, renamed.OrigPath, false)
	if err != nil {
		t.Fatal(err)
	}
	if diff.NewPath != "renamed.txt" || diff.OldPath != "a.txt" || len(diff.Hunks) != 0 {
		t.Errorf("CompareDiff van een hernoeming = %+v", diff)
	}

	images, err := history.CompareImages(ctx, e.root, c.From, c.B.Hash, "logo.png", "")
	if err != nil {
		t.Fatal(err)
	}
	if images.Before != "" || !strings.HasPrefix(images.After, "data:image/png;base64,") {
		t.Errorf("CompareImages = %+v", images)
	}
}

func hasRef(entry LogEntry, name string, kind RefKind) bool {
	for _, ref := range entry.Refs {
		if ref.Name == name && ref.Kind == kind {
			return true
		}
	}

	return false
}
