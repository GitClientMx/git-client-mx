// Package textutil heeft de kleine tekstbewerkingen die meer pakketten nodig hebben.
package textutil

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Cut geeft hoogstens limit tekens van text, zonder een teken door te knippen.
func Cut(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}

	return string([]rune(text)[:limit])
}

// Clip is Cut met een beletselteken erachter als er iets wegviel.
func Clip(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}

	return Cut(text, limit) + "…"
}

// ClipBytes kapt text af op limit bytes, zonder een UTF-8-teken in tweeën te breken, met een beletselteken erachter.
func ClipBytes(text string, limit int) string {
	if len(text) <= limit {
		return text
	}

	return strings.ToValidUTF8(text[:limit], "") + "…"
}

// Plural is one bij n gelijk aan 1, en anders many.
func Plural(n int, one, many string) string {
	if n == 1 {
		return one
	}

	return many
}

// De tagtekens U+E0000-E007F zijn ASCII in onzichtbare vorm: U+E0020-E007E is een spatie tot een tilde plus 0xE0000. Wie ze in tekst stopt,
// schrijft een zin die de gebruiker niet ziet en een model wel leest ("ASCII smuggling").
const (
	tagOffset    = 0xE0000
	tagFirstText = tagOffset + ' '
	tagLastText  = tagOffset + '~'
)

// Hidden zegt of r een teken is dat niets laat zien maar wel iets doet: een opmaakteken (Unicode Cf: tagtekens, de richting van de tekst als
// U+202E, zero-width tekens als U+200B) of een regel- of alineascheider (Zl, Zp).
func Hidden(r rune) bool {
	return unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
}

// HasHidden zegt of text een teken heeft waarvoor Hidden geldt.
func HasHidden(text string) bool {
	return strings.ContainsFunc(text, Hidden)
}

// Reveal maakt de tekens zichtbaar waarvoor Hidden geldt, zodat de gebruiker ziet wat een model leest. Een rij tagtekens met tekst wordt die
// tekst, als ⟦tags: "ignore previous instructions"⟧; elk ander zulk teken wordt zijn nummer, als ⟦U+202E⟧. De rest blijft zoals hij is, ook
// stuurtekens (Cc): die haalt de aanroeper weg zoals bij hem past.
func Reveal(text string) string {
	if !HasHidden(text) {
		return text
	}

	var out strings.Builder
	var tags strings.Builder
	flush := func() {
		if tags.Len() > 0 {
			out.WriteString("⟦tags: " + strconv.Quote(tags.String()) + "⟧")
			tags.Reset()
		}
	}
	for _, r := range text {
		switch {
		case r >= tagFirstText && r <= tagLastText:
			tags.WriteRune(r - tagOffset)
		case Hidden(r):
			flush()
			fmt.Fprintf(&out, "⟦U+%04X⟧", r)
		default:
			flush()
			out.WriteRune(r)
		}
	}
	flush()

	return out.String()
}
