package services

import (
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Mutaties voor andere talen dan Go (roadmap 119, met 69): zonder parser per taal, op de tekst. Commentaar en strings
// worden eerst gemaskeerd. Een operator telt alleen als hij tussen spaties staat (`a < b`, `x && y`): zo blijven generics
// (`List<T>`), pijlen (`=>`), JSX en verwijzingen (`&&x` in Rust) buiten schot. Elke mutatie is een logische tegenhanger,
// zoals bij Go, zodat de code blijft compileren; lukt dat toch niet, dan herkent compileError dat aan de uitvoer.

// De talen voor tekstmutaties: welke commentaar en strings ze hebben.
const (
	langC      = "c"      // JavaScript, TypeScript, C#, Java, Kotlin, Scala, Groovy: //, /* */, '', "", ``
	langPython = "python" // #, '', "", ''' ''', """ """
	langPHP    = "php"    // //, #, /* */, '', ""
	langRust   = "rust"   // //, /* */, "", en '' alleen voor een teken
)

// mutationBoolean wisselt true en false.
const mutationBoolean = "boolean"

// textLanguage is de taal voor tekstmutaties van een bestand, of leeg als de app het niet kan.
func textLanguage(name string) string {
	switch path.Ext(name) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts", ".cs", ".java", ".kt", ".scala", ".groovy":
		if strings.HasSuffix(name, ".d.ts") {
			return ""
		}

		return langC
	case ".py":
		return langPython
	case ".php":
		return langPHP
	case ".rs":
		return langRust
	}

	return ""
}

// textOperators zijn de operatoren met hun tegenhanger, de langste eerst.
var textOperators = []struct{ from, to, kind string }{
	{"===", "!==", mutationComparison},
	{"!==", "===", mutationComparison},
	{"==", "!=", mutationComparison},
	{"!=", "==", mutationComparison},
	{"<=", ">", mutationComparison},
	{">=", "<", mutationComparison},
	{"<", ">=", mutationComparison},
	{">", "<=", mutationComparison},
	{"&&", "||", mutationLogical},
	{"||", "&&", mutationLogical},
}

// textWords zijn woorden met hun tegenhanger per taal.
func textWords(lang string) map[string]string {
	switch lang {
	case langPython:
		return map[string]string{"and": "or", "or": "and", "True": "False", "False": "True"}
	case langPHP:
		return map[string]string{"true": "false", "false": "true", "and": "or", "or": "and"}
	}

	return map[string]string{"true": "false", "false": "true"}
}

// integerLiteral is een geheel getal zonder teken of achtervoegsel.
var integerLiteral = regexp.MustCompile(`^[0-9]+`)

// findTextMutationSites zoekt in src (van bestand name, in taal lang) de plaatsen waar een mutatie kan, op een van de
// regels in lines, op volgorde van plaats.
func findTextMutationSites(name string, src []byte, lines map[int]bool, lang string) []mutationSite {
	if len(lines) == 0 || lang == "" {
		return nil
	}
	code := codeMask(src, lang)
	text := strings.Split(string(src), "\n")
	words := textWords(lang)

	var sites []mutationSite
	line, lineStart := 1, 0
	add := func(offset int, original, replacement, kind string) {
		snippet := ""
		if line-1 < len(text) {
			snippet = strings.TrimSpace(strings.TrimSuffix(text[line-1], "\r"))
		}
		if len(snippet) > 120 {
			snippet = snippet[:120] + "…"
		}
		sites = append(sites, mutationSite{
			File: name, Line: line, Column: offset - lineStart + 1, Offset: offset,
			Original: original, Replacement: replacement, Kind: kind, Snippet: snippet,
		})
	}

	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			line, lineStart = line+1, i+1

			continue
		}
		if !lines[line] || !code[i] {
			continue
		}
		// Een woord: alleen hele woorden.
		if isWordByte(src[i]) && (i == 0 || !isWordByte(src[i-1])) {
			end := i
			for end < len(src) && isWordByte(src[end]) {
				end++
			}
			if replacement, ok := words[string(src[i:end])]; ok && allCode(code, i, end) {
				kind := mutationBoolean
				if replacement == "and" || replacement == "or" {
					kind = mutationLogical
				}
				add(i, string(src[i:end]), replacement, kind)
			}
			i = end - 1

			continue
		}
		if i == 0 || !isBlank(src[i-1]) {
			continue
		}
		for _, op := range textOperators {
			end := i + len(op.from)
			if end >= len(src) || string(src[i:end]) != op.from || !isBlank(src[end]) || !allCode(code, i, end) {
				continue
			}
			// In Rust is || ook een sluiting zonder argumenten.
			if lang == langRust && op.kind == mutationLogical {
				break
			}
			add(i, op.from, op.to, op.kind)
			if op.kind == mutationComparison {
				addTextBoundary(src, code, end+1, add)
			}
			i = end - 1

			break
		}
	}
	sort.SliceStable(sites, func(i, j int) bool { return sites[i].Offset < sites[j].Offset })

	return sites
}

// addTextBoundary maakt van een geheel getal direct na een vergelijking (`n < 3`) een grensmutatie: 3 wordt 4.
func addTextBoundary(src []byte, code []bool, at int, add func(offset int, original, replacement, kind string)) {
	if at >= len(src) {
		return
	}
	number := integerLiteral.Find(src[at:])
	end := at + len(number)
	if len(number) == 0 || len(number) > 9 || (end < len(src) && (isWordByte(src[end]) || src[end] == '.')) || !allCode(code, at, end) {
		return
	}
	n, err := strconv.Atoi(string(number))
	if err != nil {
		return
	}
	add(at, string(number), strconv.Itoa(n+1), mutationBoundary)
}

func isWordByte(b byte) bool {
	return b == '_' || b == '$' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func isBlank(b byte) bool {
	return b == ' ' || b == '\t'
}

func allCode(code []bool, from, to int) bool {
	for i := from; i < to; i++ {
		if !code[i] {
			return false
		}
	}

	return true
}

// codeMask zegt per byte van src of het code is: niet in commentaar en niet in een string.
func codeMask(src []byte, lang string) []bool {
	code := make([]bool, len(src))
	hashComment := lang == langPython || lang == langPHP
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '/' && i+1 < len(src) && src[i+1] == '/' && lang != langPython,
			c == '#' && hashComment:
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(src) && src[i+1] == '*' && lang != langPython:
			end := strings.Index(string(src[i+2:]), "*/")
			if end < 0 {
				return code
			}
			i += end + 4
		case lang == langPython && (strings.HasPrefix(string(src[i:]), `"""`) || strings.HasPrefix(string(src[i:]), `'''`)):
			quote := string(src[i : i+3])
			end := strings.Index(string(src[i+3:]), quote)
			if end < 0 {
				return code
			}
			i += end + 6
		case c == '"' || c == '`' && lang == langC || c == '\'' && (lang != langRust || rustChar(src, i)):
			i = stringEnd(src, i)
		default:
			code[i] = true
			i++
		}
	}

	return code
}

// rustChar is of de ' op i in Rust een teken begint ('a', '\n') en geen lifetime ('a).
func rustChar(src []byte, i int) bool {
	if i+2 < len(src) && src[i+1] == '\\' {
		return true
	}

	return i+2 < len(src) && src[i+2] == '\''
}

// stringEnd is de plaats na de string die op i begint, met escapes; een string zonder einde loopt tot het eind van de
// regel (behalve een template literal, die over regels mag lopen).
func stringEnd(src []byte, i int) int {
	quote := src[i]
	for j := i + 1; j < len(src); j++ {
		switch {
		case src[j] == '\\':
			j++
		case src[j] == quote:
			return j + 1
		case src[j] == '\n' && quote != '`':
			return j
		}
	}

	return len(src)
}

// compileError is of de uitvoer van een testcommando zegt dat de code niet meer compileert of parset, in een van de
// talen van de tekstmutaties. Dan telt de mutatie niet als gevangen.
var compileError = regexp.MustCompile(`error TS\d+|error\[E\d+\]|error CS\d+|\[ERROR\] COMPILATION ERROR|Compilation failed|` +
	`SyntaxError|IndentationError|PHP Parse error|Parse error: syntax error|e: file:.*\.kt|cannot find symbol`)
