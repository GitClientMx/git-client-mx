// Package textutil heeft de kleine tekstbewerkingen die meer pakketten nodig hebben.
package textutil

import (
	"strings"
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
