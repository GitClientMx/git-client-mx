package redact

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// Broncode is geen config. In een config-regel is alles na "password " de waarde; in code is `secrets := load()` gewone
// code, en een review die "secrets <redacted>" leest, meldt dat het bestand niet compileert. Voor broncode vervalt daarom
// die ene regel, en gaat in plaats daarvan elke letterlijke tekst achter zo'n naam weg, hoe kort ook. Alleen wat tussen de
// aanhalingstekens staat verdwijnt, zodat de code heel blijft.
//
// Wat dit niet ziet, en de config-regel wel zag: een waarde zonder aanhalingstekens, en een letterlijke tekst die alleen als
// argument volgt op een naam (`connect(password, "…")`). Bekende tokens, sleutels, URL's en headers gaan altijd weg.

// codeExtensions zijn de bestanden die als broncode gelden. Alles wat hier niet staat (config, shell, documentatie, zonder
// extensie) houdt de strenge regel: te veel weghalen is hinder, te weinig is een lek.
var codeExtensions = []string{
	".c", ".cc", ".cpp", ".cs", ".css", ".go", ".h", ".hpp", ".html", ".java", ".js", ".jsx", ".kt", ".mjs", ".cjs", ".php",
	".py", ".rb", ".rs", ".scala", ".scss", ".svelte", ".swift", ".ts", ".tsx", ".vue",
}

const (
	secretWord = `(?:extraheader|password|passwd|token|secret|apikey|api[_-]?key)`
	// literal is een letterlijke tekst tussen aanhalingstekens die niet met een spatie begint: `"token: " + name` is geen waarde.
	literal = "(?:\"(?:\\\\.|[^\"\\\\\\s])(?:\\\\.|[^\"\\\\\\n])*\"|'(?:\\\\.|[^'\\\\\\s])(?:\\\\.|[^'\\\\\\n])*'|`[^`\\s][^`\\n]*`)"
)

var (
	// Een letterlijke tekst die aan zo'n naam wordt toegekend of ermee vergeleken: password = "…", token: '…',
	// "api_key": "…", env["TOKEN"] == "…".
	assignedLiteral = regexp.MustCompile("(?i)(" + secretWord + "[A-Za-z0-9_]*[\"'`]?\\]?[ \\t]*(?::?[ \\t]*string[ \\t]*)?(?:===?|!==?|:=|=>|=|:)[ \\t]*)(" + literal + ")")
	// Een naam tussen aanhalingstekens met de waarde ernaast: os.Setenv("API_TOKEN", "…"), define('DB_PASSWORD', '…').
	namedLiteral = regexp.MustCompile("(?i)([\"'`][A-Za-z0-9_.-]*" + secretWord + "[A-Za-z0-9_.-]*[\"'`][ \\t]*,[ \\t]*)(" + literal + ")")
	// Een instelling binnen een tekst, zoals een verbindingsreeks: "Server=a;Password=…;".
	embeddedValue = regexp.MustCompile("(?i)((?:password|passwd|pwd|secret|token|api[_-]?key)=)[^\\s\"'`;&%$<>{}(),]{4,}([;&\"'`])")
)

// File is Secrets voor de inhoud of de diff van een bestand. paths zijn de namen van dat bestand (bij een hernoeming de oude
// en de nieuwe); alleen als ze allemaal broncode zijn, geldt de regel voor code.
func File(text string, paths ...string) string {
	if len(paths) == 0 || slices.ContainsFunc(paths, func(name string) bool { return !isSource(name) }) {
		return Secrets(text)
	}

	text = recognised(text)
	for _, pattern := range []*regexp.Regexp{assignedLiteral, namedLiteral} {
		text = pattern.ReplaceAllStringFunc(text, func(match string) string {
			parts := pattern.FindStringSubmatch(match)
			quote := parts[2][:1]

			return parts[1] + quote + redacted + quote
		})
	}

	return embeddedValue.ReplaceAllString(text, "${1}"+redacted+"${2}")
}

// isSource zegt of name een bestand met broncode is.
func isSource(name string) bool {
	return slices.Contains(codeExtensions, strings.ToLower(path.Ext(name)))
}
