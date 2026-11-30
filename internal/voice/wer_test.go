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
		{"hyphen stays in the word", "doe een cherry-pick", "doe een cherry pick", 2.0 / 3},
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
