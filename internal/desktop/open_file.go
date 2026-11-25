package desktop

import (
	"errors"
	"strings"
)

// ErrEditorCommand is de fout als het editorcommando leeg is na het splitsen, of een aanhalingsteken niet sluit.
var ErrEditorCommand = errors.New("the editor command is not valid")

// ErrUnsafeFile is de fout als er geen editor is ingesteld en het bestand geen bekend tekstbestand is: het systeem zou het
// kunnen uitvoeren (`.bat`, `.lnk`, `.js`) in plaats van tonen.
var ErrUnsafeFile = errors.New("this file type is not opened without an editor")

// textExtensions zijn de extensies die het systeem als tekst toont. Een allowlist: wat hier niet in staat, wordt zonder
// ingestelde editor niet geopend, omdat een onbetrouwbare repository het bestand kan bevatten. Bewust niet opgenomen:
// scripts die de standaardapp uitvoert (.py, .rb, .php, .mjs, .cjs), bestanden die in de browser draaien (.html, .htm,
// .svg) en bestanden die in een spreadsheet formules uitvoeren (.csv, .tsv); ook .sql en .vue ontbreken.
var textExtensions = map[string]bool{
	".txt": true, ".md": true, ".markdown": true, ".rst": true, ".log": true,
	".json": true, ".jsonc": true, ".yaml": true, ".yml": true, ".toml": true, ".ini": true, ".cfg": true, ".conf": true,
	".xml": true, ".css": true, ".scss": true, ".less": true,
	".go": true, ".mod": true, ".sum": true, ".ts": true, ".tsx": true, ".jsx": true,
	".rs": true, ".java": true, ".kt": true, ".c": true, ".h": true, ".cc": true, ".cpp": true,
	".hpp": true, ".cs": true, ".svelte": true, ".gradle": true,
	".gitignore": true, ".gitattributes": true, ".editorconfig": true, ".env": true, ".lock": true, ".patch": true, ".diff": true,
}

// SafeToOpenWithSystem zegt of file zonder ingestelde editor door het systeem geopend mag worden: alleen bekende
// tekstextensies, of een naam zonder extensie (README, Makefile; het systeem vraagt dan zelf met welk programma).
func SafeToOpenWithSystem(file string) bool {
	base := file
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}

	// Windows laat afsluitende punten en spaties weg: `x.bat.` is `x.bat`. Zo'n naam is nooit tekst.
	if strings.HasSuffix(base, ".") || strings.HasSuffix(base, " ") {
		return false
	}

	i := strings.LastIndex(base, ".")
	if i < 0 {
		return !strings.ContainsAny(base, ":")
	}

	return textExtensions[strings.ToLower(base[i:])]
}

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
