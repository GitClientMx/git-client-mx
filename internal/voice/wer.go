package voice

import (
	"strings"
	"unicode"
)

// words maakt van tekst de woorden om te vergelijken: kleine letters, zonder leestekens.
//
//   - Een koppelteken scheidt woorden: "merge-conflict" en "merge conflict" zijn hetzelfde, want whisper kiest er zelf
//     een schrijfwijze voor en de gebruiker zegt het hetzelfde.
//   - Een punt of komma tussen twee cijfers hoort bij het getal: "0.39.0" is één woord, zodat een weggevallen ".0" één
//     fout is en geen twee.
//   - Een apostrof blijft in het woord ("zo'n").
func words(text string) []string {
	var (
		result  []string
		current []rune
	)

	flush := func() {
		if len(current) > 0 {
			result = append(result, string(current))
			current = current[:0]
		}
	}

	runes := []rune(strings.ToLower(text))

	for i, r := range runes {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'':
			current = append(current, r)
		case (r == '.' || r == ',') && i > 0 && i+1 < len(runes) && unicode.IsDigit(runes[i-1]) && unicode.IsDigit(runes[i+1]):
			current = append(current, r)
		default:
			flush()
		}
	}

	flush()

	return result
}

// WordErrorRate is het woordfoutpercentage van hypothesis ten opzichte van reference: het aantal woorden dat vervangen,
// weggelaten of toegevoegd moet worden om reference te krijgen, gedeeld door het aantal woorden in reference. 0 is
// foutloos; boven 1 kan, bij veel verzonnen woorden. Een lege reference geeft 0 als ook hypothesis leeg is, en anders 1.
func WordErrorRate(reference, hypothesis string) float64 {
	ref, hyp := words(reference), words(hypothesis)

	if len(ref) == 0 {
		if len(hyp) == 0 {
			return 0
		}

		return 1
	}

	// Levenshtein over woorden, met twee rijen.
	previous := make([]int, len(hyp)+1)
	current := make([]int, len(hyp)+1)

	for j := range previous {
		previous[j] = j
	}

	for i, r := range ref {
		current[0] = i + 1

		for j, h := range hyp {
			cost := 1
			if r == h {
				cost = 0
			}

			current[j+1] = min(previous[j]+cost, previous[j+1]+1, current[j]+1)
		}

		previous, current = current, previous
	}

	return float64(previous[len(hyp)]) / float64(len(ref))
}
