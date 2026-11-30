package voice

import (
	"math"
	"testing"
)

func TestWordErrorRate(t *testing.T) {
	cases := []struct {
		name, reference, hypothesis string
		want                        float64
	}{
		{"identical", "git status", "git status", 0},
		{"case and punctuation do not count", "Doe een git status.", "doe een Git Status", 0},
		{"one substitution of four", "doe een git status", "doe een get status", 0.25},
		{"one deletion of four", "doe een git status", "doe git status", 0.25},
		{"one insertion of two", "git status", "git de status", 0.5},
		{"all wrong", "git status", "gittestaltes", 1},
		{"a hyphen separates words", "doe een cherry-pick", "doe een cherry pick", 0},
		{"a hyphen versus a joined word is an error", "de merge-editor", "de mergeeditor", 2.0 / 3},
		{"a version number is one word", "versie 0.39.0", "versie 0.39", 0.5},
		{"a sentence-ending dot is not part of a number", "tot versie 0.40.", "tot versie 0.40", 0},
		{"a comma between digits is part of the number", "kost 1,5 uur", "kost 1,5 uur", 0},
		{"an apostrophe stays in the word", "zo'n bestand", "zon bestand", 0.5},
		{"both empty", "", " ", 0},
		{"empty reference", "", "iets", 1},
		{"empty hypothesis", "git status", "", 1},
		{"more errors than words", "ja", "nee dat klopt niet", 4},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := WordErrorRate(c.reference, c.hypothesis); math.Abs(got-c.want) > 1e-9 {
				t.Errorf("WordErrorRate(%q, %q) = %v, want %v", c.reference, c.hypothesis, got, c.want)
			}
		})
	}
}
