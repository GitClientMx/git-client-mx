package services

import (
	"slices"
	"strings"
	"sync"
	"unicode"
)

// Namen die alleen in Unicode-normalisatie verschillen. "é" is één teken (U+00E9, NFC) of een "e"
// met een los accent (U+0065 U+0301, NFD): op het scherm hetzelfde, voor git twee namen. macOS
// (APFS en HFS+) en sommige Windows-programma's zien ze als één naam, en een bestand dat in NFD
// is gemaakt, staat na een checkout onder een andere naam. golang.org/x/text/unicode/norm staat
// niet in go.mod; deze eigen vergelijking ontleedt de tekens die in namen voorkomen (Latijn,
// Grieks, Cyrillisch en Hangul), uit de tabel in health_unicode_data.go.

// NormalizationCheck zijn de namen die alleen in normalisatie verschillen.
type NormalizationCheck struct {
	Groups []NormalizationCollision `json:"groups"`
	Count  int                      `json:"count"`
}

// NormalizationCollision is een groep namen die voor git verschillen en voor macOS dezelfde zijn.
// Forms zegt per pad hoe het geschreven is: "composed" (NFC), "decomposed" (NFD) of "mixed".
type NormalizationCollision struct {
	Paths []string `json:"paths"`
	Forms []string `json:"forms"`
}

// Hangul-lettergrepen ontleden met een formule (Unicode 3.12).
const (
	hangulBase  = 0xAC00
	hangulEnd   = 0xD7A3
	jamoLBase   = 0x1100
	jamoVBase   = 0x1161
	jamoTBase   = 0x11A7
	jamoVCount  = 21
	jamoTCount  = 28
	hangulNCont = jamoVCount * jamoTCount
)

// nfdTable is de tabel uit health_unicode_data.go, één keer ingelezen.
var nfdTable = sync.OnceValue(func() map[rune]string {
	table := map[rune]string{}

	for line := range strings.SplitSeq(nfdData, "\n") {
		composed, decomposed, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		for _, r := range composed {
			table[r] = decomposed

			break
		}
	}

	return table
})

// decompose maakt van name de ontlede vorm (NFD) voor de tekens die de tabel kent. Een naam in
// NFC en dezelfde naam in NFD geven dezelfde uitkomst.
func decompose(name string) string {
	table := nfdTable()
	var out strings.Builder
	out.Grow(len(name) + 8)

	for _, r := range name {
		switch {
		case r >= hangulBase && r <= hangulEnd:
			index := r - hangulBase
			out.WriteRune(jamoLBase + index/hangulNCont)
			out.WriteRune(jamoVBase + (index%hangulNCont)/jamoTCount)
			if t := index % jamoTCount; t != 0 {
				out.WriteRune(jamoTBase + t)
			}
		case r < 0xC0:
			out.WriteRune(r)
		default:
			if decomposed, ok := table[r]; ok {
				out.WriteString(decomposed)
			} else {
				out.WriteRune(r)
			}
		}
	}

	return out.String()
}

// nameForm zegt hoe name geschreven is, voor wat de vergelijking kent.
func nameForm(name string) string {
	hasMark := false
	for _, r := range name {
		if unicode.Is(unicode.Mn, r) || (r >= jamoLBase && r <= 0x11FF) {
			hasMark = true

			break
		}
	}
	composed := decompose(name) != name

	switch {
	case hasMark && composed:
		return "mixed"
	case hasMark:
		return "decomposed"
	default:
		return "composed"
	}
}

// isASCII zegt of s alleen ASCII is: zulke namen kunnen niet alleen in normalisatie verschillen.
func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= 0x80 {
			return false
		}
	}

	return true
}

// normalizationCollisions zoekt namen (van bestanden en mappen) die alleen in normalisatie
// verschillen. Alleen paden met een teken buiten ASCII doen mee; de rest kan niet botsen, en in
// een grote repository scheelt dat bijna alles.
func normalizationCollisions(paths []string) NormalizationCheck {
	names := map[string][]string{}
	seenFolders := map[string]bool{}
	add := func(name string) {
		key := decompose(strings.TrimSuffix(name, "/"))
		names[key] = append(names[key], name)
	}

	for _, p := range paths {
		if isASCII(p) {
			continue
		}
		for i := range len(p) {
			if p[i] == '/' && !seenFolders[p[:i]] {
				seenFolders[p[:i]] = true
				add(p[:i+1])
			}
		}
		add(p)
	}

	check := NormalizationCheck{Groups: []NormalizationCollision{}}
	groups := collidingGroups(names)

	check.Count = len(groups)
	for _, group := range groups[:min(len(groups), MaxHealthPaths)] {
		found := NormalizationCollision{Paths: group, Forms: make([]string, len(group))}
		for i, name := range group {
			found.Forms[i] = nameForm(name)
		}
		check.Groups = append(check.Groups, found)
	}

	return check
}

// collidingGroups kiest uit names (sleutel naar schrijfwijzen) de groepen met meer dan één
// schrijfwijze, op volgorde. Een groep mappen binnen een map die zelf al botst, laat het weg: die
// volgt uit de bovenste. Een groep met een bestand noemt het altijd.
func collidingGroups(names map[string][]string) [][]string {
	var groups [][]string

	for key, spellings := range names {
		if len(spellings) < 2 {
			continue
		}
		onlyFolders := !slices.ContainsFunc(spellings, func(name string) bool { return !strings.HasSuffix(name, "/") })
		if parent := parentKey(key); onlyFolders && parent != "" && len(names[parent]) > 1 {
			continue
		}
		slices.Sort(spellings)
		groups = append(groups, spellings)
	}
	slices.SortFunc(groups, func(a, b []string) int { return strings.Compare(a[0], b[0]) })

	return groups
}

// parentKey is de sleutel van de map boven key; leeg op het hoogste niveau.
func parentKey(key string) string {
	i := strings.LastIndexByte(key, '/')
	if i < 0 {
		return ""
	}

	return key[:i]
}
