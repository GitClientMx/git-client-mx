package git

import (
	"context"
	"errors"
	"testing"
)

var errChanged = errors.New("de regels zijn veranderd")

// sameLines is een DiffVerifier zoals een aanroeper hem schrijft die een selectie liet goedkeuren: elke gekozen regel moet in de diff
// waarmee de patch gebouwd wordt nog precies zo staan als in de diff die hij toonde.
func sameLines(approved FileDiff, choices []LineSelection) DiffVerifier {
	return func(diff FileDiff) error {
		for _, choice := range choices {
			if choice.Hunk >= len(diff.Hunks) {
				return errChanged
			}
			for _, index := range choice.Lines {
				if index >= len(diff.Hunks[choice.Hunk].Lines) || diff.Hunks[choice.Hunk].Lines[index] != approved.Hunks[choice.Hunk].Lines[index] {
					return errChanged
				}
			}
		}

		return nil
	}
}

func TestStageLinesVerifiedGetsTheDiffThePatchIsBuiltFrom(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\ntwee\ndrie\n")
	write(t, dir, "a.txt", "EEN\ntwee\nDRIE\n")
	r := NewRunner()

	diff := worktreeDiff(t, r, dir, "a.txt")
	var seen []FileDiff
	verify := func(shown FileDiff) error {
		seen = append(seen, shown)

		return nil
	}

	if err := r.StageLinesVerified(context.Background(), dir, "a.txt", false, pick(t, diff, "-een", "+EEN"), verify); err != nil {
		t.Fatal(err)
	}

	if len(seen) != 1 || len(seen[0].Hunks) != len(diff.Hunks) || seen[0].Hunks[0].Header != diff.Hunks[0].Header || len(seen[0].Hunks[0].Lines) != len(diff.Hunks[0].Lines) {
		t.Errorf("verify kreeg %+v, want één aanroep met de diff van de werkmap", seen)
	}
	assertIndex(t, dir, "a.txt", "EEN\ntwee\ndrie\n")
}

// Het geval waar het om gaat: het bestand verandert tussen het goedkeuren en het toepassen, met dezelfde kop. validate ziet dat niet
// (het controleert de kop en of de index in de hunk valt), en zonder verify gaat dus een andere regel naar de index dan de
// goedgekeurde.
func TestStageLinesVerifiedRefusesAFileThatChangedWithTheSameHeader(t *testing.T) {
	t.Parallel()

	for name, verified := range map[string]bool{"zonder verify": false, "met verify": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dir := newRepo(t)
			commit(t, dir, "a.txt", "een\ntwee\ndrie\n")
			write(t, dir, "a.txt", "een\nTWEE\ndrie\n")
			r := NewRunner()

			approved := worktreeDiff(t, r, dir, "a.txt")
			choices := pick(t, approved, "-twee", "+TWEE")

			// Zelfde vorm, zelfde kop, andere regel.
			write(t, dir, "a.txt", "een\nANDERS\ndrie\n")
			if header := worktreeDiff(t, r, dir, "a.txt").Hunks[0].Header; header != approved.Hunks[0].Header {
				t.Fatalf("de kop veranderde (%q), het geval klopt niet meer", header)
			}

			var verify DiffVerifier
			if verified {
				verify = sameLines(approved, choices)
			}
			err := r.StageLinesVerified(context.Background(), dir, "a.txt", false, choices, verify)

			if verified {
				if !errors.Is(err, errChanged) {
					t.Fatalf("StageLinesVerified() = %v, want de fout van verify", err)
				}
				assertIndex(t, dir, "a.txt", "een\ntwee\ndrie\n")

				return
			}
			// Dit is wat verify voorkomt: er is niets mis te melden, maar de index krijgt een regel die niemand goedkeurde.
			if err != nil {
				t.Fatal(err)
			}
			assertIndex(t, dir, "a.txt", "een\nANDERS\ndrie\n")
		})
	}
}

func TestStageLinesVerifiedWithoutAVerifierIsStageLines(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\ntwee\ndrie\n")
	write(t, dir, "a.txt", "EEN\ntwee\nDRIE\n")
	r := NewRunner()

	if err := r.StageLinesVerified(context.Background(), dir, "a.txt", false, pick(t, worktreeDiff(t, r, dir, "a.txt"), "-een", "+EEN"), nil); err != nil {
		t.Fatal(err)
	}

	assertIndex(t, dir, "a.txt", "EEN\ntwee\ndrie\n")
}

// Ook een selectie die alle wijzigingen omvat (dan stagen we het hele bestand) wordt eerst gecontroleerd.
func TestStageLinesVerifiedChecksBeforeStagingTheWholeFile(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\n")
	write(t, dir, "a.txt", "twee\n")
	r := NewRunner()

	err := r.StageLinesVerified(context.Background(), dir, "a.txt", false, pick(t, worktreeDiff(t, r, dir, "a.txt"), "-een", "+twee"), func(FileDiff) error { return errChanged })
	if !errors.Is(err, errChanged) {
		t.Fatalf("StageLinesVerified() = %v, want de fout van verify", err)
	}

	assertIndex(t, dir, "a.txt", "een\n")
}

func TestUnstageLinesVerified(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\ntwee\ndrie\n")
	write(t, dir, "a.txt", "EEN\ntwee\nDRIE\n")
	git(t, dir, "add", "a.txt")
	r := NewRunner()

	diff, err := r.DiffIndex(context.Background(), dir, "a.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	choices := pick(t, diff, "-drie", "+DRIE")

	// Geweigerd: de index blijft zoals hij was.
	if err := r.UnstageLinesVerified(context.Background(), dir, "a.txt", choices, func(FileDiff) error { return errChanged }); !errors.Is(err, errChanged) {
		t.Fatalf("UnstageLinesVerified() = %v, want de fout van verify", err)
	}
	assertIndex(t, dir, "a.txt", "EEN\ntwee\nDRIE\n")

	// Goedgekeurd: verify krijgt de diff van de index.
	calls := 0
	if err := r.UnstageLinesVerified(context.Background(), dir, "a.txt", choices, func(shown FileDiff) error {
		calls++
		if len(shown.Hunks) != len(diff.Hunks) || shown.Hunks[0].Header != diff.Hunks[0].Header {
			t.Errorf("verify kreeg %+v, want de diff van de index", shown)
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("verify is %d keer aangeroepen, want 1", calls)
	}
	assertIndex(t, dir, "a.txt", "EEN\ntwee\ndrie\n")
}

// Een niet-gevolgd bestand wordt eerst met --intent-to-add aangemeld. Wordt de selectie geweigerd, dan mag daar niets van te zien zijn.
func TestStageLinesVerifiedOfAnUntrackedFileChecksBeforeIntentToAdd(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "basis.txt", "basis\n")
	write(t, dir, "nieuw.txt", "1\n2\n3\n")
	r := NewRunner()

	diff, err := r.DiffUntracked(context.Background(), dir, "nieuw.txt")
	if err != nil {
		t.Fatal(err)
	}
	choices := pick(t, diff, "+1", "+3")

	if err := r.StageLinesVerified(context.Background(), dir, "nieuw.txt", true, choices, func(FileDiff) error { return errChanged }); !errors.Is(err, errChanged) {
		t.Fatalf("StageLinesVerified() = %v, want de fout van verify", err)
	}
	if listed := string(git(t, dir, "ls-files", "--", "nieuw.txt")); listed != "" {
		t.Errorf("het geweigerde bestand staat in de index: %q", listed)
	}

	// Goedgekeurd: eerst de diff van het nieuwe bestand, daarna die waarmee de patch gebouwd wordt.
	calls := 0
	if err := r.StageLinesVerified(context.Background(), dir, "nieuw.txt", true, choices, func(FileDiff) error {
		calls++

		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("verify is %d keer aangeroepen, want 2 (de diff van het nieuwe bestand, en die van de patch)", calls)
	}
	assertIndex(t, dir, "nieuw.txt", "1\n3\n")
}

// untrackedChoice maakt een nieuw bestand van drie regels en kiest de eerste en de laatste.
func untrackedChoice(t *testing.T) (dir string, choices []LineSelection) {
	t.Helper()

	dir = newRepo(t)
	commit(t, dir, "basis.txt", "basis\n")
	write(t, dir, "nieuw.txt", "1\n2\n3\n")

	diff, err := NewRunner().DiffUntracked(context.Background(), dir, "nieuw.txt")
	if err != nil {
		t.Fatal(err)
	}

	return dir, pick(t, diff, "+1", "+3")
}

// assertUntracked: het bestand staat niet in de index en git status noemt het nog niet gevolgd: er is niets achtergebleven van --intent-to-add.
func assertUntracked(t *testing.T, dir string) {
	t.Helper()

	if listed := string(git(t, dir, "ls-files", "--", "nieuw.txt")); listed != "" {
		t.Errorf("er staat nog een regel voor het bestand in de index: %q", listed)
	}
	if status := trim(git(t, dir, "status", "--porcelain", "--", "nieuw.txt")); status != "?? nieuw.txt" {
		t.Errorf("git status = %q, want %q", status, "?? nieuw.txt")
	}
}

// Mislukt het stagen nadat het bestand met --intent-to-add is aangemeld, dan blijft er geen lege regel in de index: elke fout vanaf dat punt ruimt op.
func TestStageLinesOfAnUntrackedFileLeavesNothingBehindWhenItFails(t *testing.T) {
	t.Parallel()

	t.Run("de controle van de patch weigert", func(t *testing.T) {
		t.Parallel()

		dir, choices := untrackedChoice(t)
		calls := 0
		err := NewRunner().StageLinesVerified(context.Background(), dir, "nieuw.txt", true, choices, func(FileDiff) error {
			calls++
			if calls == 2 {
				return errChanged
			}

			return nil
		})
		if !errors.Is(err, errChanged) || calls != 2 {
			t.Fatalf("StageLinesVerified() = %v na %d controles, want de fout van de tweede", err, calls)
		}
		assertUntracked(t, dir)
	})

	t.Run("de aanvraag wordt afgebroken", func(t *testing.T) {
		t.Parallel()

		dir, choices := untrackedChoice(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		calls := 0
		err := NewRunner().StageLinesVerified(ctx, dir, "nieuw.txt", true, choices, func(FileDiff) error {
			calls++
			if calls == 2 {
				// De regel staat er nu; vanaf hier faalt elk git-commando met deze context.
				cancel()
			}

			return nil
		})
		if err == nil {
			t.Fatal("een afgebroken aanvraag hoort een fout te geven")
		}
		assertUntracked(t, dir)
	})

	t.Run("de patch past niet", func(t *testing.T) {
		t.Parallel()

		dir, choices := untrackedChoice(t)
		calls := 0
		// Iemand anders stagede het bestand intussen helemaal: de patch (gebouwd voor een lege regel) past dan niet meer. Wat hij stagede is van hem en blijft.
		err := NewRunner().StageLinesVerified(context.Background(), dir, "nieuw.txt", true, choices, func(FileDiff) error {
			calls++
			if calls == 2 {
				git(t, dir, "add", "--", "nieuw.txt")
			}

			return nil
		})
		if err == nil {
			t.Fatal("een patch die niet past hoort een fout te geven")
		}
		assertIndex(t, dir, "nieuw.txt", "1\n2\n3\n")
	})
}

// Zonder mislukking blijft het zoals het was: alleen de gekozen regels in de index, de rest van het bestand in de werkmap.
func TestStageLinesOfAnUntrackedFileStagesOnlyTheChosenLines(t *testing.T) {
	t.Parallel()

	dir, choices := untrackedChoice(t)
	if err := NewRunner().StageLinesVerified(context.Background(), dir, "nieuw.txt", true, choices, nil); err != nil {
		t.Fatal(err)
	}

	assertIndex(t, dir, "nieuw.txt", "1\n3\n")
	if status := trim(git(t, dir, "status", "--porcelain", "--", "nieuw.txt")); status != "AM nieuw.txt" {
		t.Errorf("git status = %q, want %q", status, "AM nieuw.txt")
	}
}
