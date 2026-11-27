package services

import (
	"context"
	"errors"
	"testing"
)

// errVerify is de fout die een aanroeper geeft als de regels veranderd zijn; de service moet hem ongewijzigd teruggeven, niet als *Error.
var errVerify = errors.New("de regels zijn veranderd")

func TestStageLinesVerifiedGivesTheDiffAndKeepsTheErrorOfTheVerifier(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\ntwee\ndrie\n")
	e.write("a.txt", "EEN\ntwee\nDRIE\n")

	diff, err := e.changes.Diff(ctx, e.root, "a.txt", "", AreaUnstaged, false)
	if err != nil {
		t.Fatal(err)
	}
	selection := pick(t, diff, "-een", "+EEN")

	// Geweigerd: dezelfde fout terug, met zijn eigen type, en niets in de index.
	var seen []FileDiff
	err = e.changes.StageLinesVerified(ctx, e.root, "a.txt", selection, func(shown FileDiff) error {
		seen = append(seen, shown)

		return errVerify
	})
	var serviceErr *Error
	if !errors.Is(err, errVerify) || errors.As(err, &serviceErr) {
		t.Fatalf("StageLinesVerified() = %v (%T), want de fout van verify, ongewijzigd", err, err)
	}
	if len(seen) != 1 || len(seen[0].Hunks) != len(diff.Hunks) || seen[0].Hunks[0].Header != diff.Hunks[0].Header || seen[0].Hunks[0].Lines[1].Content != diff.Hunks[0].Lines[1].Content {
		t.Errorf("verify kreeg %+v, want de diff van de werkmap als services.FileDiff", seen)
	}
	if got := e.index("a.txt"); got != "een\ntwee\ndrie\n" {
		t.Errorf("de index na een geweigerde selectie = %q", got)
	}

	// Goedgekeurd.
	if err := e.changes.StageLinesVerified(ctx, e.root, "a.txt", selection, func(FileDiff) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if got := e.index("a.txt"); got != "EEN\ntwee\ndrie\n" {
		t.Errorf("de index = %q", got)
	}
}

func TestUnstageLinesVerified(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\ntwee\ndrie\n")
	e.write("a.txt", "EEN\ntwee\nDRIE\n")
	if err := e.changes.Stage(ctx, e.root, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}

	staged, err := e.changes.Diff(ctx, e.root, "a.txt", "", AreaStaged, false)
	if err != nil {
		t.Fatal(err)
	}
	selection := pick(t, staged, "-drie", "+DRIE")

	if err := e.changes.UnstageLinesVerified(ctx, e.root, "a.txt", selection, func(FileDiff) error { return errVerify }); !errors.Is(err, errVerify) {
		t.Fatalf("UnstageLinesVerified() = %v, want de fout van verify", err)
	}
	if got := e.index("a.txt"); got != "EEN\ntwee\nDRIE\n" {
		t.Errorf("de index na een geweigerde selectie = %q", got)
	}

	if err := e.changes.UnstageLinesVerified(ctx, e.root, "a.txt", selection, nil); err != nil {
		t.Fatal(err)
	}
	if got := e.index("a.txt"); got != "EEN\ntwee\ndrie\n" {
		t.Errorf("de index = %q", got)
	}
}

// De controles van de service zelf komen vóór die van de aanroeper: bij een bestand zonder wijzigingen of een fout pad wordt
// verify niet eens aangeroepen.
func TestLinesVerifiedChecksTheFileBeforeTheVerifier(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")

	called := false
	verify := func(FileDiff) error {
		called = true

		return nil
	}

	assertCode(t, e.changes.StageLinesVerified(ctx, e.root, "a.txt", []LineSelection{{Hunk: 0, Header: "x", Lines: []int{0}}}, verify), CodeInvalidArgument)
	assertCode(t, e.changes.UnstageLinesVerified(ctx, e.root, "a.txt", []LineSelection{{Hunk: 0, Header: "x", Lines: []int{0}}}, verify), CodeInvalidArgument)
	assertCode(t, e.changes.StageLinesVerified(ctx, e.root, "../buiten.txt", nil, verify), CodeInvalidArgument)

	if called {
		t.Error("verify is aangeroepen voor een bestand dat de service al weigerde")
	}
}
