package git

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestParseNameStatus(t *testing.T) {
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

	diff, err := r.CommitDiff(ctx, dir, h["a"], nil, "a.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	if diff.NewPath != "a.txt" || len(diff.Hunks) != 1 || diff.Hunks[0].Lines[0].Content != "a" {
		t.Errorf("diff van de eerste commit = %+v", diff)
	}
}

func TestCommitFilesWithRename(t *testing.T) {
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

	diff, err := r.CommitDiff(context.Background(), dir, second, []string{first}, "nieuw.txt", "oud.txt")
	if err != nil || diff.OldPath != "oud.txt" || diff.NewPath != "nieuw.txt" || len(diff.Hunks) != 0 {
		t.Errorf("CommitDiff() = %+v, %v", diff, err)
	}
}

func TestCommitFilesRejectsInvalidRevisions(t *testing.T) {
	r := NewRunner()

	if _, err := r.CommitFiles(context.Background(), ".", "--root", nil); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("hash: %v", err)
	}
	if _, err := r.CommitDiff(context.Background(), ".", "abcd", []string{"HEAD~1"}, "a", ""); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("ouder: %v", err)
	}
}
