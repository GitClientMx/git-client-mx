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

func TestIntentRequests(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		note string
		want []string
	}{
		"een vraag met aanpak":    {"Request: Maak het sneller\nApproach: cache", []string{"Maak het sneller"}},
		"meer vragen":             {"Request: Eerste\nApproach: a\n\nRequest: Tweede", []string{"Eerste", "Tweede"}},
		"een vraag over regels":   {"Request: Eerste regel\nvervolg\nApproach: x\nmeer aanpak", []string{"Eerste regel vervolg"}},
		"tekst zonder Request":    {"Gewoon wat tekst", []string{"Gewoon wat tekst"}},
		"CRLF en lege regels":     {"Request: A\r\n\r\nApproach: b\r\n", []string{"A"}},
		"een aanpak zonder vraag": {"Approach: x", []string{"Approach: x"}},
		"lege note":               {"", nil},
		"een vraag zonder tekst":  {"Request:\nApproach: x", nil},
	} {
		got := IntentRequests(tc.note)
		if len(got) != len(tc.want) {
			t.Errorf("%s: %q; wil %q", name, got, tc.want)

			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%s: %q; wil %q", name, got, tc.want)
			}
		}
	}
}

func TestPushNotes(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	remote := t.TempDir()
	r := NewRunner()
	ctx := context.Background()
	head := commit(t, dir, "a.txt", "a\n")

	if _, err := r.Run(ctx, remote, "init", "--quiet", "--bare"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(ctx, dir, "remote", "add", "origin", remote); err != nil {
		t.Fatal(err)
	}

	// Er zijn geen notes: niets te pushen, geen fout, en de remote krijgt de ref niet.
	if err := r.PushNotes(ctx, dir, "origin", IntentNotes); err != nil {
		t.Fatalf("zonder notes: %v", err)
	}
	if r.NotesRefExists(ctx, remote, IntentNotes) {
		t.Fatal("de remote kreeg een ref zonder notes")
	}

	if err := r.AppendNote(ctx, dir, IntentNotes, head, "Request: Iets"); err != nil {
		t.Fatal(err)
	}
	if err := r.PushNotes(ctx, dir, "origin", IntentNotes); err != nil {
		t.Fatal(err)
	}
	if !r.NotesRefExists(ctx, remote, IntentNotes) {
		t.Fatal("de notes kwamen niet op de remote")
	}

	// De remote heeft er een andere bij: niet forceren.
	other := t.TempDir()
	if _, err := r.Run(ctx, other, "clone", "--quiet", remote, "."); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(ctx, other, "fetch", "--quiet", "origin", IntentNotes+":"+IntentNotes); err != nil {
		t.Fatal(err)
	}
	if err := r.AppendNote(ctx, other, IntentNotes, head, "Request: Van een ander"); err != nil {
		t.Fatal(err)
	}
	if err := r.PushNotes(ctx, other, "origin", IntentNotes); err != nil {
		t.Fatal(err)
	}
	if err := r.AppendNote(ctx, dir, IntentNotes, head, "Request: Lokaal erbij"); err != nil {
		t.Fatal(err)
	}
	if err := r.PushNotes(ctx, dir, "origin", IntentNotes); !errors.Is(err, ErrPushRejected) {
		t.Errorf("een push die zou forceren = %v; want ErrPushRejected", err)
	}

	for _, bad := range []string{"", "--all", "-x"} {
		if err := r.PushNotes(ctx, dir, bad, IntentNotes); !errors.Is(err, ErrInvalidRevision) {
			t.Errorf("remote %q = %v", bad, err)
		}
	}
	if err := r.PushNotes(ctx, dir, "origin", "refs/heads/main"); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("geen notes-ref = %v", err)
	}
}
