package git

import (
	"context"
	"errors"
	"testing"
)

func TestNotes(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	r := NewRunner()
	ctx := context.Background()
	first := commit(t, dir, "a.txt", "a\n")
	second := commit(t, dir, "a.txt", "b\n")

	// Nog geen ref: niets, geen fout.
	notes, err := r.Notes(ctx, dir, IntentNotes, []string{first, second})
	if err != nil || len(notes) != 0 {
		t.Fatalf("Notes zonder ref = %v, %v", notes, err)
	}

	if err := r.AppendNote(ctx, dir, IntentNotes, second, "Request: -maak het sneller\nApproach: cache"); err != nil {
		t.Fatal(err)
	}
	if err := r.AppendNote(ctx, dir, IntentNotes, second, "Request: en nog iets"); err != nil {
		t.Fatal(err)
	}

	notes, err = r.Notes(ctx, dir, IntentNotes, []string{first, second})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := notes[first]; ok || len(notes) != 1 {
		t.Errorf("notes = %q", notes)
	}
	if want := "Request: -maak het sneller\nApproach: cache\n\nRequest: en nog iets"; notes[second] != want {
		t.Errorf("note = %q, hoort %q te zijn", notes[second], want)
	}

	// De hash bleef dezelfde, en de standaardnotes tellen niet mee.
	if head := trim(git(t, dir, "rev-parse", "HEAD")); head != second {
		t.Errorf("HEAD = %s na een note", head)
	}
	git(t, dir, "notes", "add", "-m", "standaard", first)
	if notes, _ := r.Notes(ctx, dir, IntentNotes, []string{first}); len(notes) != 0 {
		t.Errorf("standaardnote telt mee: %q", notes)
	}

	if err := r.AppendNote(ctx, dir, "refs/heads/main", second, "x"); !errors.Is(err, ErrInvalidNotesRef) {
		t.Errorf("AppendNote op een branch = %v", err)
	}
	if err := r.AppendNote(ctx, dir, IntentNotes, "HEAD", "x"); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("AppendNote met een naam = %v", err)
	}
	if _, err := r.Notes(ctx, dir, IntentNotes, []string{"--all"}); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("Notes met een optie = %v", err)
	}
}
