package git

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestParseNameStatus(t *testing.T) {
	t.Parallel()

	out := []byte("M\x00a.txt\x00R087\x00oud.txt\x00nieuw.txt\x00A\x00map/b.txt\x00D\x00weg.txt\x00")

	files, err := parseNameStatus(out)
	if err != nil {
		t.Fatal(err)
	}

	want := []CommitFile{
		{Path: "a.txt", Change: ChangeModified},
		{Path: "nieuw.txt", OrigPath: "oud.txt", Change: ChangeRenamed},
		{Path: "map/b.txt", Change: ChangeAdded},
		{Path: "weg.txt", Change: ChangeDeleted},
	}
	if !reflect.DeepEqual(files, want) {
		t.Errorf("parseNameStatus() = %+v", files)
	}

	if _, err := parseNameStatus([]byte("R100\x00alleen-oud\x00")); err == nil {
		t.Error("verwachtte een fout bij een afgekapte hernoeming")
	}
}

func TestCommitFilesAndDiff(t *testing.T) {
	t.Parallel()

	dir, h := historyRepo(t)
	r := NewRunner()
	ctx := context.Background()

	root, err := r.CommitFiles(ctx, dir, h["a"], nil)
	if err != nil || !reflect.DeepEqual(root, []CommitFile{{Path: "a.txt", Change: ChangeAdded}}) {
		t.Errorf("eerste commit = %+v, %v", root, err)
	}

	// De merge brengt f.txt in main, gezien vanaf de eerste ouder (c).
	merge, err := r.CommitFiles(ctx, dir, h["m"], []string{h["c"], h["f"]})
	if err != nil || !reflect.DeepEqual(merge, []CommitFile{{Path: "f.txt", Change: ChangeAdded}}) {
		t.Errorf("merge = %+v, %v", merge, err)
	}

	// Per bestand de regels, ook bij de eerste commit en bij een merge.
	stats, err := r.CommitFileStats(ctx, dir, h["a"], nil)
	if err != nil || !reflect.DeepEqual(stats, map[string]LineStat{"a.txt": {Added: 1}}) {
		t.Errorf("regels van de eerste commit = %+v, %v", stats, err)
	}
	stats, err = r.CommitFileStats(ctx, dir, h["m"], []string{h["c"], h["f"]})
	if err != nil || len(stats) != 1 || stats["f.txt"].Added == 0 {
		t.Errorf("regels van de merge = %+v, %v", stats, err)
	}

	diff, err := r.CommitDiff(ctx, dir, h["a"], nil, "a.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	if diff.NewPath != "a.txt" || len(diff.Hunks) != 1 || diff.Hunks[0].Lines[0].Content != "a" {
		t.Errorf("diff van de eerste commit = %+v", diff)
	}
}

func TestCommitFilesWithRename(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "oud.txt", "inhoud die lang genoeg is om als hernoeming herkend te worden\n")
	git(t, dir, "mv", "oud.txt", "nieuw.txt")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "hernoemd")
	second := trim(git(t, dir, "rev-parse", "HEAD"))
	r := NewRunner()

	files, err := r.CommitFiles(context.Background(), dir, second, []string{first})
	if err != nil || !reflect.DeepEqual(files, []CommitFile{{Path: "nieuw.txt", OrigPath: "oud.txt", Change: ChangeRenamed}}) {
		t.Fatalf("CommitFiles() = %+v, %v", files, err)
	}

	// Op het nieuwe pad, zodat het bij het bestand van CommitFiles hoort.
	stats, err := r.CommitFileStats(context.Background(), dir, second, []string{first})
	if err != nil || !reflect.DeepEqual(stats, map[string]LineStat{"nieuw.txt": {}}) {
		t.Errorf("CommitFileStats() = %+v, %v", stats, err)
	}

	diff, err := r.CommitDiff(context.Background(), dir, second, []string{first}, "nieuw.txt", "oud.txt")
	if err != nil || diff.OldPath != "oud.txt" || diff.NewPath != "nieuw.txt" || len(diff.Hunks) != 0 {
		t.Errorf("CommitDiff() = %+v, %v", diff, err)
	}
}

func TestCommitFilesRejectsInvalidRevisions(t *testing.T) {
	t.Parallel()

	r := NewRunner()

	if _, err := r.CommitFiles(context.Background(), ".", "--root", nil); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("hash: %v", err)
	}
	if _, err := r.CommitFileStats(context.Background(), ".", "--root", nil); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("hash bij de regels: %v", err)
	}
	if _, err := r.CommitDiff(context.Background(), ".", "abcd", []string{"HEAD~1"}, "a", ""); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("ouder: %v", err)
	}
}

func TestTreeDiffGivesTheChangedFilesInParts(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "weg.txt", "weg\n")
	commit(t, dir, "oud.txt", "inhoud die lang genoeg is om als hernoeming herkend te worden\n")
	from := commit(t, dir, "a.txt", "a\n")
	write(t, dir, "a.txt", "a\nb\n")
	write(t, dir, "nieuw.txt", "c\n")
	git(t, dir, "rm", "--quiet", "weg.txt")
	git(t, dir, "mv", "oud.txt", "hernoemd.txt")
	git(t, dir, "add", "--", "a.txt", "nieuw.txt")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "alles")
	to := trim(git(t, dir, "rev-parse", "HEAD"))
	r := NewRunner()
	ctx := context.Background()

	files, err := r.CommitFiles(ctx, dir, to, []string{from})
	if err != nil {
		t.Fatal(err)
	}

	// Eén pad per aanroep: de hernoeming blijft heel, en het verwijderde bestand valt weg.
	r.treeDiffArgBytes = 1

	diffs, err := r.TreeDiff(ctx, dir, from, to, files)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]FileDiff{}
	for _, diff := range diffs {
		got[diff.OldPath+">"+diff.NewPath] = diff
	}
	if len(got) != 3 {
		t.Fatalf("TreeDiff() = %+v", diffs)
	}
	if a := got["a.txt>a.txt"]; len(a.Hunks) != 1 || a.Hunks[0].Lines[1].Kind != LineAdded || a.Hunks[0].Lines[1].Content != "b" {
		t.Errorf("a.txt = %+v", a)
	}
	if _, ok := got[">nieuw.txt"]; !ok {
		t.Errorf("nieuw.txt ontbreekt: %+v", got)
	}
	if _, ok := got["oud.txt>hernoemd.txt"]; !ok {
		t.Errorf("hernoeming ontbreekt: %+v", got)
	}

	if _, err := r.TreeDiff(ctx, dir, "HEAD", to, files); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("ongeldige revisie: %v", err)
	}
}
