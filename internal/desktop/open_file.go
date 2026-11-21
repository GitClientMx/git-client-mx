package desktop

import (
	"errors"
	"strings"
)

// ErrEditorCommand is de fout als het editorcommando leeg is na het splitsen, of een aanhalingsteken niet sluit.
var ErrEditorCommand = errors.New("the editor command is not valid")

// SplitCommand splitst een commandoregel zoals de gebruiker hem in de instellingen typte, in een programma en argumenten.
// Spaties scheiden, dubbele aanhalingstekens houden een deel bij elkaar (`"C:\Program Files\Code\Code.exe" --reuse-window`).
// Er is geen shell: een `&` of `|` is gewoon tekst, zodat een instelling niets extra's kan starten.
func SplitCommand(line string) ([]string, error) {
	var parts []string
	var current strings.Builder
	quoted, started := false, false

	for _, r := range line {
		switch {
		case r == '"':
			quoted = !quoted
			started = true
		case (r == ' ' || r == '\t') && !quoted:
			if started {
				parts = append(parts, current.String())
				current.Reset()
				started = false
			}
		default:
			current.WriteRune(r)
			started = true
		}
	}

	if quoted {
		return nil, ErrEditorCommand
	}
	if started {
		parts = append(parts, current.String())
	}
	if len(parts) == 0 {
		return nil, ErrEditorCommand
	}

	return parts, nil
}
