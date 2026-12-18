package mcp

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"git-client-mx/internal/services"
	"git-client-mx/internal/textutil"
)

// De tekst van de bevestiging bij het stagen of unstagen van regels (docs/ONTWIKKELEN.md, "De bevestiging"): welke regels, met de
// context eromheen, en hoeveel er blijft liggen. Een zuivere functie: een diff en een keuze erin, de tekst en de gecontroleerde keuze eruit.
// Ze bouwt de tekst zelf uit de diff van de app, nooit uit tekst die het model meegeeft, zodat een model niets kan verbergen of verfraaien.

const (
	// maxStageHunks, maxStageLines en maxPreviewChars begrenzen wat één bevestiging toont: de gebruiker moet alles kunnen lezen, en
	// afkappen kan niet (zie errTooLong). Wat groter is, gaat in kleinere stappen.
	maxStageHunks   = 40
	maxStageLines   = 200
	maxPreviewChars = 20_000
	// maxPreviewLine is de langste gekozen regel die de dialoog toont; een contextregel wordt bij maxContextText ingekort, want die wordt
	// niet gestaged.
	maxPreviewLine = 1000
	maxContextText = 200
)

// errStaleSelection: de keuze hoort niet bij de diff zoals hij nu is.
var errStaleSelection = toolError("The changes of this file are not what get_hunks showed (a hunk is missing or its header differs); call get_hunks again and choose again.")

// hunkChoice is wat het model koos in één hunk: de regels (de i van get_hunks), of alle wijzigingen ervan. De tags zijn die van de argumenten
// van stage_lines en unstage_lines, die deze vorm rechtstreeks inlezen.
type hunkChoice struct {
	Hunk   int    `json:"hunk"`
	Header string `json:"header"`
	Lines  []int  `json:"lines"`
	All    bool   `json:"all"`
}

// stagePreview is de bevestiging en de gecontroleerde keuze.
type stagePreview struct {
	Title   string
	Details []string
	// Selection is de keuze zoals de service hem wil: per hunk de indexen van toegevoegde en verwijderde regels, in de volgorde van de diff.
	Selection []services.LineSelection
	// Selected is het aantal gekozen wijzigingsregels; Remaining en RemainingHunks wat er in dit bestand niet gekozen is, en in hoeveel hunks.
	Selected, Remaining, RemainingHunks int
}

// buildStagePreview controleert de keuze tegen de diff en maakt de tekst voor de bevestiging. unstage zegt of het om uit de index halen
// gaat (diff is dan die van de index tegen HEAD) in plaats van erin zetten. Een fout is een toolError met wat het model moet doen.
func buildStagePreview(unstage bool, path string, diff services.FileDiff, choices []hunkChoice) (stagePreview, error) {
	return buildStagePreviewOf(unstage, false, path, diff, choices)
}

// newFileNote staat boven de regels als het bestand nog niet gevolgd wordt: wat er in de index komt, is meer dan de regels alleen.
const newFileNote = "This file is new: git does not track it yet. Staging these lines adds it to the index with only them; the rest of it stays in the working tree."

// buildStagePreviewOf is buildStagePreview, met newFile voor een bestand dat git nog niet volgt (alleen bij stagen).
func buildStagePreviewOf(unstage, newFile bool, path string, diff services.FileDiff, choices []hunkChoice) (stagePreview, error) {
	selection, err := resolveChoices(diff, choices)
	if err != nil {
		return stagePreview{}, err
	}

	preview := stagePreview{Selection: selection}
	chosen := map[int]map[int]bool{}
	for _, item := range selection {
		lines := make(map[int]bool, len(item.Lines))
		for _, index := range item.Lines {
			lines[index] = true
		}
		chosen[item.Hunk] = lines
		preview.Selected += len(item.Lines)
	}
	if preview.Selected > maxStageLines {
		return stagePreview{}, toolError(fmt.Sprintf("That is %d changed lines in one go; the user can only read %d in the confirmation. Choose fewer lines, or ask the user to stage this in the app.", preview.Selected, maxStageLines))
	}

	for index, hunk := range diff.Hunks {
		left := 0
		for i, line := range hunk.Lines {
			if line.Kind != services.LineContext && !chosen[index][i] {
				left++
			}
		}
		preview.Remaining += left
		if left > 0 {
			preview.RemainingHunks++
		}
	}

	details, err := previewLines(diff, selection, chosen)
	if err != nil {
		return stagePreview{}, err
	}
	details = append(details, "", remainingText(unstage, preview))
	if newFile && !unstage {
		details = append([]string{newFileNote, ""}, details...)
	}
	if size := len(strings.Join(details, "\n")); size > maxPreviewChars {
		return stagePreview{}, toolError(fmt.Sprintf("The confirmation would be %d characters; the user can only read %d. Choose fewer lines, or ask the user to stage this in the app.", size, maxPreviewChars))
	}

	verb := "Stage"
	if unstage {
		verb = "Unstage"
	}
	preview.Title = fmt.Sprintf("%s %d changed %s in %s", verb, preview.Selected, textutil.Plural(preview.Selected, "line", "lines"), safeText(path))
	preview.Details = details

	return preview, nil
}

// resolveChoices zet de keuze van het model om in wat de service wil, en weigert wat niet klopt: een hunk die er niet is of een andere kop
// heeft, een hunk dubbel, een contextregel, een regel buiten de hunk, een lege keuze. De tekst van elke weigering zegt wat het model doet.
func resolveChoices(diff services.FileDiff, choices []hunkChoice) ([]services.LineSelection, error) {
	switch {
	case len(choices) == 0:
		return nil, toolError("Choose at least one hunk: give hunks, each with its lines or all: true (see get_hunks).")
	case len(choices) > maxStageHunks:
		return nil, toolError(fmt.Sprintf("That is %d hunks in one go, at most %d. Choose fewer, or ask the user to stage this in the app.", len(choices), maxStageHunks))
	}

	seen := map[int]bool{}
	selection := make([]services.LineSelection, 0, len(choices))
	for _, choice := range choices {
		if choice.Hunk < 0 || choice.Hunk >= len(diff.Hunks) || diff.Hunks[choice.Hunk].Header != choice.Header {
			return nil, errStaleSelection
		}
		if seen[choice.Hunk] {
			return nil, toolError(fmt.Sprintf("Hunk %d is given twice; give each hunk once, with all its lines.", choice.Hunk))
		}
		seen[choice.Hunk] = true

		hunk := diff.Hunks[choice.Hunk]
		var indexes []int
		switch {
		case choice.All && len(choice.Lines) > 0:
			return nil, toolError(fmt.Sprintf("Hunk %d: give either lines or all: true, not both.", choice.Hunk))
		case choice.All:
			for i, line := range hunk.Lines {
				if line.Kind != services.LineContext {
					indexes = append(indexes, i)
				}
			}
		default:
			for _, i := range choice.Lines {
				switch {
				case i < 0 || i >= len(hunk.Lines):
					return nil, toolError(fmt.Sprintf("Hunk %d has no line %d (it has %d lines, numbered from 0); see get_hunks.", choice.Hunk, i, len(hunk.Lines)))
				case hunk.Lines[i].Kind == services.LineContext:
					return nil, toolError(fmt.Sprintf("Line %d of hunk %d is a context line, which cannot be staged; choose added or deleted lines.", i, choice.Hunk))
				}
				indexes = append(indexes, i)
			}
			slices.Sort(indexes)
			indexes = slices.Compact(indexes)
		}
		if len(indexes) == 0 {
			return nil, toolError(fmt.Sprintf("Hunk %d: no changed lines chosen.", choice.Hunk))
		}

		selection = append(selection, services.LineSelection{Hunk: choice.Hunk, Header: choice.Header, Lines: indexes})
	}

	slices.SortFunc(selection, func(a, b services.LineSelection) int { return a.Hunk - b.Hunk })

	return selection, nil
}

// previewLines zijn de regels van de bevestiging: per gekozen hunk zijn kop, de gekozen regels en de contextregels die er direct naast
// staan. Wat daartussen overgeslagen is, staat als een regel met puntjes, zodat de gebruiker ziet dat er meer in de hunk zit.
func previewLines(diff services.FileDiff, selection []services.LineSelection, chosen map[int]map[int]bool) ([]string, error) {
	type shownLine struct {
		prefix string
		number int
		text   string
	}
	type shownHunk struct {
		header string
		lines  []*shownLine // nil is een gat in de hunk
	}

	var hunks []shownHunk
	width := 1
	for _, item := range selection {
		hunk := diff.Hunks[item.Hunk]
		shown := shownHunk{header: safeText(hunk.Header)}
		last := -2

		for i, line := range hunk.Lines {
			isChosen := chosen[item.Hunk][i]
			// Een contextregel direct naast een gekozen regel hoort erbij, voor de leesbaarheid.
			nextToChosen := line.Kind == services.LineContext && (chosen[item.Hunk][i-1] || chosen[item.Hunk][i+1])
			if !isChosen && !nextToChosen {
				continue
			}
			if last >= 0 && i != last+1 {
				shown.lines = append(shown.lines, nil)
			}
			last = i

			entry := &shownLine{prefix: " ", number: line.NewNumber}
			switch line.Kind {
			case services.LineAdded:
				entry.prefix = "+"
			case services.LineDeleted:
				entry.prefix, entry.number = "-", line.OldNumber
			}

			text := line.Content
			switch {
			case isChosen && utf8.RuneCountInString(text) > maxPreviewLine:
				return nil, toolError(fmt.Sprintf("Line %d of hunk %d is longer than %d characters: the user could not read all of it in the confirmation. Ask the user to stage it in the app.", i, item.Hunk, maxPreviewLine))
			case !isChosen && utf8.RuneCountInString(text) > maxContextText:
				text = string([]rune(text)[:maxContextText]) + "…"
			}
			entry.text = safeText(text)
			if line.NoNewline {
				entry.text += "  ⟦no newline at end of file⟧"
			}

			if digits := len(fmt.Sprint(entry.number)); digits > width {
				width = digits
			}
			shown.lines = append(shown.lines, entry)
		}

		hunks = append(hunks, shown)
	}

	var out []string
	for index, hunk := range hunks {
		if index > 0 {
			out = append(out, "")
		}
		out = append(out, hunk.header)
		for _, line := range hunk.lines {
			if line == nil {
				out = append(out, "  "+strings.Repeat(" ", width)+"  ⋯")

				continue
			}
			out = append(out, fmt.Sprintf("%s %*d  %s", line.prefix, width, line.number, line.text))
		}
	}

	return out, nil
}

// remainingText is de slotregel: wat er in dit bestand niet bij is, zodat de gebruiker ziet dat het een deel is.
func remainingText(unstage bool, preview stagePreview) string {
	switch {
	case unstage && preview.Remaining == 0:
		return "No other staged changes are left in this file."
	case unstage:
		return fmt.Sprintf("Not unstaged: %d other staged %s in %d %s of this file stay staged.",
			preview.Remaining, textutil.Plural(preview.Remaining, "line", "lines"), preview.RemainingHunks, textutil.Plural(preview.RemainingHunks, "hunk", "hunks"))
	case preview.Remaining == 0:
		return "No other changes are left in this file: this stages all of it."
	default:
		return fmt.Sprintf("Not staged: %d other changed %s in %d %s of this file stay unstaged.",
			preview.Remaining, textutil.Plural(preview.Remaining, "line", "lines"), preview.RemainingHunks, textutil.Plural(preview.RemainingHunks, "hunk", "hunks"))
	}
}

// safeText maakt van tekst uit een bestand tekst die niets kan verbergen: stuurtekens, tekens die de richting of de breedte veranderen
// (U+202E en de zero-width tekens, "trojan source"), regelscheiders en bytes die geen UTF-8 zijn komen als ⟦U+202E⟧ of ⟦0xFF⟧ in de tekst,
// en een \r als ␍. Een tab blijft staan. Een rij tagtekens wordt de tekst die erin verborgen staat (zie textutil.Reveal).
func safeText(text string) string {
	var out strings.Builder
	for index := 0; index < len(text); {
		char, size := utf8.DecodeRuneInString(text[index:])
		switch {
		case char == utf8.RuneError && size == 1:
			fmt.Fprintf(&out, "⟦0x%02X⟧", text[index])
		case char == '\t':
			out.WriteRune(char)
		case char == '\r':
			out.WriteString("␍")
		case unicode.IsControl(char) || char == utf8.RuneError:
			fmt.Fprintf(&out, "⟦U+%04X⟧", char)
		default:
			out.WriteRune(char)
		}
		index += size
	}

	return textutil.Reveal(out.String())
}
