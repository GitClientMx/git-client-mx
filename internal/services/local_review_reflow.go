package services

import (
	"strings"
	"unicode"
)

// Een gesprek volgen over samengevoegde of herverdeelde regels (nice 65): twee regels die één werden, of één regel die door gofmt
// of een formatter over drie regels is verdeeld, zijn dezelfde code op een andere plek. Een diff ziet dat als een wijziging, en
// het gesprek zou dan ten onrechte als opgelost gelden. Daarom vergelijken we de tekst van de regels zonder witruimte, en geven
// alleen een plek terug als die ondubbelzinnig is. Wat niet zeker is, blijft een wijziging: we verzinnen nooit een stand.

const (
	// minReflowChars is hoeveel tekens (zonder witruimte) de regels van een gesprek minstens hebben: korte regels als `}` of `return`
	// komen overal voor, en dan zegt een treffer niets.
	minReflowChars = 20
	// maxReflowWindow is over hoeveel regels de nieuwe tekst hoogstens verdeeld is.
	maxReflowWindow = 40
	// maxReflowBytes is de grootste versie van een bestand die we voor dit doel doorzoeken.
	maxReflowBytes = 1 << 20
)

// squashSpace is text zonder enige witruimte.
func squashSpace(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}

		return r
	}, text)
}

// findReflow zoekt de tekst van oldLines in lines, met andere regelafbreking en inspringing. Het geeft het eerste en laatste
// regelnummer (vanaf 1, inclusief) van de ene reeks regels waarvan de tekst zonder witruimte gelijk is. ok is onwaar als er geen
// reeks is, als er meer dan één is (dan weten we niet welke), of als de tekst te kort is om iets te bewijzen.
func findReflow(oldLines, lines []string) (start, end int, ok bool) {
	target := squashSpace(strings.Join(oldLines, ""))
	if len(target) < minReflowChars {
		return 0, 0, false
	}

	matches := 0
	for first := range lines {
		accumulated := squashSpace(lines[first])
		if accumulated == "" || !strings.HasPrefix(target, accumulated) {
			continue
		}

		for last := first; ; {
			if accumulated == target {
				matches++
				start, end = first+1, last+1

				break
			}

			last++
			if last >= len(lines) || last-first >= maxReflowWindow {
				break
			}
			accumulated += squashSpace(lines[last])
			if !strings.HasPrefix(target, accumulated) {
				break
			}
		}
	}

	if matches != 1 {
		return 0, 0, false
	}

	return start, end, true
}

// splitLines is text in regels, zonder regeleinden.
func splitLines(text string) []string {
	return strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}
