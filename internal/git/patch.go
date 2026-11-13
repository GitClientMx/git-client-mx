package git

import (
	"errors"
	"fmt"
	"strings"
)

// ErrStaleDiff betekent dat de diff veranderd is sinds de gebruiker regels koos: de selectie
// past er niet meer op.
var ErrStaleDiff = errors.New("git: diff changed since it was shown")

// ErrPartialNotSupported betekent dat dit bestand alleen in zijn geheel kan, zoals een binair of
// hernoemd bestand.
var ErrPartialNotSupported = errors.New("git: line selection not supported for this file")

// LineSelection kiest regels uit één hunk van een diff.
type LineSelection struct {
	// Hunk is de index van de hunk in de diff.
	Hunk int
	// Header is de kop van die hunk zoals de gebruiker hem zag; past die niet meer, dan is de
	// diff intussen veranderd.
	Header string
	// Lines zijn indexen in Hunk.Lines. Alleen toegevoegde en verwijderde regels tellen.
	Lines []int
}

// PatchDirection zegt hoe een gedeeltelijke patch toegepast wordt.
type PatchDirection int

const (
	// Forward past de gekozen wijzigingen toe op de oude kant: stagen (index krijgt een deel van
	// de werkmap).
	Forward PatchDirection = iota
	// Reverse draait de gekozen wijzigingen terug op de nieuwe kant: unstagen (index terug naar
	// HEAD) en weggooien (werkmap terug naar index).
	Reverse
)

// selection is per hunk de set gekozen regelindexen.
type selection map[int]map[int]bool

// BuildPatch maakt uit diff een patch met alleen de gekozen regels.
//
// Bij Forward wordt een niet-gekozen toegevoegde regel weggelaten en een niet-gekozen verwijderde
// regel context: die blijft immers staan. Bij Reverse is het andersom, want de patch wordt
// achterstevoren toegepast op een kant die al alle toevoegingen heeft.
//
// Een hunk waarin het einde van het bestand van "geen regeleinde" wisselt, kan alleen als geheel:
// half toepassen zou een regel zonder regeleinde midden in het bestand zetten. Wie daar iets kiest,
// krijgt de hele hunk.
func BuildPatch(diff FileDiff, path string, choices []LineSelection, direction PatchDirection) ([]byte, error) {
	if diff.Binary || diff.TooLarge {
		return nil, ErrPartialNotSupported
	}

	chosen, err := validate(diff, choices)
	if err != nil {
		return nil, err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n", path, path, path, path)

	// delta is hoeveel regels de eerdere hunks van deze patch de "andere" kant laten verschuiven
	// ten opzichte van de kant waarop toegepast wordt.
	delta := 0
	emitted := 0

	for i, hunk := range diff.Hunks {
		lines := chosen[i]
		if len(lines) == 0 {
			continue
		}
		if endsWithoutNewlineChange(hunk) {
			lines = allChanges(hunk)
		}

		body, oldCount, newCount := hunkBody(hunk, lines, direction)

		// De kant waarop toegepast wordt, verandert niet (Forward: oud = context plus alle
		// verwijderde regels; Reverse: nieuw = context plus alle toegevoegde), dus die houdt zijn
		// kop. De andere kant schuift mee met wat eerdere hunks toevoegden of weghaalden.
		var oldStart, newStart int
		if direction == Forward {
			oldStart = hunk.OldStart
			newStart = startFor(firstLine(hunk.OldStart, hunk.OldLines)+delta, newCount)
			delta += newCount - oldCount
		} else {
			newStart = hunk.NewStart
			oldStart = startFor(firstLine(hunk.NewStart, hunk.NewLines)+delta, oldCount)
			delta += oldCount - newCount
		}

		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n%s", oldStart, oldCount, newStart, newCount, body)
		emitted++
	}

	if emitted == 0 {
		return nil, errors.New("git: no changed lines selected")
	}

	return []byte(b.String()), nil
}

// CoversAll zegt of de keuze alle wijzigingen van de diff omvat; dan kan het hele bestand in één
// keer, wat ook nieuwe en verwijderde bestanden goed afhandelt.
func CoversAll(diff FileDiff, choices []LineSelection) bool {
	chosen, err := validate(diff, choices)
	if err != nil {
		return false
	}

	for i, hunk := range diff.Hunks {
		for j, line := range hunk.Lines {
			if line.Kind != LineContext && !chosen[i][j] {
				return false
			}
		}
	}

	return true
}

func validate(diff FileDiff, choices []LineSelection) (selection, error) {
	chosen := selection{}

	for _, c := range choices {
		if c.Hunk < 0 || c.Hunk >= len(diff.Hunks) || diff.Hunks[c.Hunk].Header != c.Header {
			return nil, ErrStaleDiff
		}

		hunk := diff.Hunks[c.Hunk]
		for _, index := range c.Lines {
			if index < 0 || index >= len(hunk.Lines) {
				return nil, ErrStaleDiff
			}
			if hunk.Lines[index].Kind == LineContext {
				continue
			}
			if chosen[c.Hunk] == nil {
				chosen[c.Hunk] = map[int]bool{}
			}
			chosen[c.Hunk][index] = true
		}
	}

	return chosen, nil
}

// endsWithoutNewlineChange zegt of in deze hunk een toegevoegde of verwijderde regel het einde
// van het bestand zonder regeleinde is.
func endsWithoutNewlineChange(hunk Hunk) bool {
	for _, line := range hunk.Lines {
		if line.NoNewline && line.Kind != LineContext {
			return true
		}
	}

	return false
}

func allChanges(hunk Hunk) map[int]bool {
	all := map[int]bool{}
	for i, line := range hunk.Lines {
		if line.Kind != LineContext {
			all[i] = true
		}
	}

	return all
}

// hunkBody schrijft de regels van een hunk met alleen de gekozen wijzigingen, en telt de regels
// aan oude en nieuwe kant.
//
// git geeft een blok wijzigingen als eerst alle verwijderde en dan alle toegevoegde regels. Bij
// een gedeeltelijke keuze worden die per paar naast elkaar gezet, zoals in de weergave naast
// elkaar: dan komt een gekozen vervanging op de plek van de regel die hij vervangt, ook als
// andere regels van het blok blijven staan.
func hunkBody(hunk Hunk, chosen map[int]bool, direction PatchDirection) (body string, oldCount, newCount int) {
	var b strings.Builder

	emit := func(prefix byte, line DiffLine) {
		b.WriteByte(prefix)
		b.WriteString(line.Content)
		b.WriteByte('\n')
		if line.NoNewline {
			b.WriteString("\\ No newline at end of file\n")
		}
		switch prefix {
		case ' ':
			oldCount++
			newCount++
		case '-':
			oldCount++
		case '+':
			newCount++
		}
	}

	// Een niet-gekozen regel blijft wat de kant waarop toegepast wordt al heeft: bij Forward een
	// verwijderde regel (context), bij Reverse een toegevoegde. De andere soort valt weg.
	keep := func(i int, line DiffLine) {
		switch {
		case chosen[i] && line.Kind == LineDeleted:
			emit('-', line)
		case chosen[i] && line.Kind == LineAdded:
			emit('+', line)
		case line.Kind == LineDeleted && direction == Forward,
			line.Kind == LineAdded && direction == Reverse:
			emit(' ', line)
		}
	}

	lines := hunk.Lines
	for i := 0; i < len(lines); {
		if lines[i].Kind == LineContext {
			emit(' ', lines[i])
			i++

			continue
		}

		// Een blok wijzigingen: verwijderd en toegevoegd apart verzamelen, dan per paar schrijven.
		var deleted, added []int
		for ; i < len(lines) && lines[i].Kind != LineContext; i++ {
			if lines[i].Kind == LineDeleted {
				deleted = append(deleted, i)
			} else {
				added = append(added, i)
			}
		}

		for row := 0; row < max(len(deleted), len(added)); row++ {
			if row < len(deleted) {
				keep(deleted[row], lines[deleted[row]])
			}
			if row < len(added) {
				keep(added[row], lines[added[row]])
			}
		}
	}

	return b.String(), oldCount, newCount
}

// firstLine is de eerste regel die een kant van een hunk beslaat. In een hunk-kop staat bij een
// lege kant (0 regels) de regel ervóór, zodat de eerste regel daar één verder ligt.
func firstLine(start, count int) int {
	if count == 0 {
		return start + 1
	}

	return start
}

// startFor is het omgekeerde van firstLine: wat er in de kop hoort.
func startFor(first, count int) int {
	if count == 0 {
		return first - 1
	}

	return first
}
