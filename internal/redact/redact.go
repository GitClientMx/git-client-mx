// Package redact haalt geheimen weg uit tekst van git, voordat die naar Claude gaat of in een log staat.
package redact

import (
	"regexp"
	"strings"
)

// Marker staat op de plek van een weggepoetst geheim; de preview van wat naar Claude gaat markeert hem.
const Marker = "<redacted>"

const redacted = Marker

// secretWords zijn de namen waaraan een sleutel als geheim te herkennen is.
const secretWords = `(?:extraheader|password|passwd|token|secret|apikey|api-key)`

var (
	// Een wachtwoord of token in een URL: "https://jan:ghp_…@github.com". Het deel na de dubbele
	// punt gaat weg; de gebruikersnaam blijft, die helpt bij het zoeken naar de oorzaak.
	// Het wachtwoord loopt tot de laatste @ voor de host: een niet-geëscapete @ ("p@ss") hoort er nog bij.
	urlPassword = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://[^\s/:@'"]*):[^\s/'"]+@`)
	// Een token als gebruikersnaam: "https://ghp_…@github.com" of "https://glpat-…@gitlab.com".
	urlTokenUser = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)([^\s/:@'"]+)@`)
	// Een Authorization-header, zoals in http.extraHeader: "AUTHORIZATION: bearer …".
	authorization = regexp.MustCompile(`(?i)(authorization\s*:\s*(?:basic|bearer|token|negotiate|digest)?\s*)\S+`)
	// Een regel uit `git config --list` of `--get-regexp` met een sleutel die naar een geheim
	// klinkt: "http.https://x.extraheader=…", "remote.origin.password …".
	// Een los token met een bekend voorvoegsel, ook buiten een URL: in een opdracht, een log of een
	// foutmelding. Alleen vormen die niet met een gewoon woord te verwarren zijn.
	bareToken = regexp.MustCompile(`\b(?:(?:gh[pousr]_|glpat-|gldt-|xox[abprs]-|sk-ant-)[A-Za-z0-9_-]{16,}|github_pat_[A-Za-z0-9_]{20,}|(?:AKIA|ASIA)[0-9A-Z]{16}\b|sk-(?:proj-)?[A-Za-z0-9_-]{32,}|AIza[0-9A-Za-z_-]{35}|[sr]k_live_[0-9A-Za-z]{16,}|npm_[A-Za-z0-9]{36}\b)`)
	// Een PEM-privésleutel: van de BEGIN-regel tot en met de END-regel, of tot het eind van de tekst als
	// die ontbreekt (een diff of een afgekapte uitvoer).
	privateKey = regexp.MustCompile(`(?s)-----BEGIN (?:[A-Z]+ )*PRIVATE KEY(?: BLOCK)?-----.*?(?:-----END (?:[A-Z]+ )*PRIVATE KEY(?: BLOCK)?-----|\z)`)
	// Een toewijzing van een letterlijke tekst aan een naam die naar een geheim klinkt, ook midden in een
	// regel: password = "…", "api_key": "…". Alleen de waarde gaat weg.
	assignment = regexp.MustCompile(`(?i)((?:password|passwd|secret|api[_-]?key|access[_-]?key|auth[_-]?token|token)["']?\s*[:=]\s*["'])[^"'\s]{12,}(["'])`)
	// Witruimte en een diff-teken (+ of -) voor de sleutel horen erbij: "+    password = …".
	secretKey = regexp.MustCompile(`(?im)^([ \t]*[+-]?[ \t]*\S*` + secretWords + `\S*?)([=\s])\S.*$`)
	// Hetzelfde achter een woord dat een variabele zet, in een script, Dockerfile of compose-lijst: "export DB_PASSWORD=…",
	// "ENV API_TOKEN=…". Alleen met "=", zodat een zin als "set password for …" blijft staan.
	setVariable = regexp.MustCompile(`(?im)^([ \t]*[+-]?[ \t]*(?:-[ \t]+)?(?:(?:export|set|env|arg|declare|typeset|local|readonly)[ \t]+(?:-[a-z]+[ \t]+)*)?\S*` + secretWords + `\S*?)(=)\S.*$`)
	// Wat achter zo'n sleutel code is en geen waarde. Bewust smal, want te weinig weghalen is een lek:
	// een aanroep zonder argumenten ("s.currentSecret()"), na ":=" een veld ("env.token", zonder cijfers,
	// zodat een JWT in een Makefile niet meetelt), en na een spatie een Go-type, met hooguit een struct-tag.
	emptyCall = regexp.MustCompile(`^(?::?=\s*)?[A-Za-z_][A-Za-z0-9_.]*\(\)$`)
	fieldRead = regexp.MustCompile(`^:=\s*[a-z][A-Za-z]{0,30}\.[A-Za-z]{1,30}$`)
	goType    = regexp.MustCompile("^(?:string|\\[\\]byte|bool|int|error)(?:[ \t]+`[^`]*`)?$")
	// Een zin tussen aanhalingstekens die met het woord begint, zoals de naam van een testgeval: `"token kapot": {…`.
	// quotedKey is het begin tot en met dat woord, phrase de rest van de zin: alleen kleine woorden, dan het sluitende
	// aanhalingsteken met ":" of ",".
	quotedKey = regexp.MustCompile(`^[ \t]*[+-]?[ \t]*"[A-Za-z]+$`)
	phrase    = regexp.MustCompile(`^(?:[a-z]{1,15} ){0,5}[a-z]{1,15}"[:,](?:\s|$)`)
)

// tokenPrefixes zijn de voorvoegsels van tokens die als gebruikersnaam in een URL kunnen staan.
var tokenPrefixes = []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_", "glpat-", "gldt-", "ATBB", "x-token-auth"}

// Secrets haalt wachtwoorden en tokens weg uit uitvoer van git, voordat die naar Claude gaat of in het commandolog komt
// of in het gesprek staat: uit URL's (`git remote -v`, `git config --list`) en uit waarden in de
// config die naar een geheim klinken (http.extraHeader). Een gewone gebruikersnaam als "git" in
// ssh://git@github.com blijft staan.
func Secrets(text string) string {
	return hideValues(setVariable, hideValues(secretKey, recognised(text)))
}

// hideValues vervangt wat na de sleutel van pattern staat, tenzij dat code of een zin is.
func hideValues(pattern *regexp.Regexp, text string) string {
	return pattern.ReplaceAllStringFunc(text, func(match string) string {
		parts := pattern.FindStringSubmatch(match)
		rest := match[len(parts[1])+len(parts[2]):]
		if isCode(parts[2], rest) || (parts[2] == " " && quotedKey.MatchString(parts[1]) && phrase.MatchString(rest)) {
			return match
		}

		return parts[1] + parts[2] + redacted
	})
}

// recognised haalt weg wat overal een geheim is: in config, uitvoer en broncode.
func recognised(text string) string {
	text = urlPassword.ReplaceAllString(text, "$1:"+redacted+"@")
	text = urlTokenUser.ReplaceAllStringFunc(text, func(match string) string {
		parts := urlTokenUser.FindStringSubmatch(match)
		if !looksLikeToken(parts[2]) {
			return match
		}

		return parts[1] + redacted + "@"
	})
	text = authorization.ReplaceAllString(text, "${1}"+redacted)

	text = privateKey.ReplaceAllString(text, redacted)
	text = bareToken.ReplaceAllString(text, redacted)

	return assignment.ReplaceAllString(text, "${1}"+redacted+"${2}")
}

// isCode zegt of rest, wat na de sleutel en separator staat, code is in plaats van een waarde.
func isCode(separator, rest string) bool {
	rest = strings.TrimSpace(rest)
	// Bij "secret:=x" zonder spaties zit de dubbele punt bij de sleutel; de rest is dan alleen de aanroep.
	return emptyCall.MatchString(rest) || fieldRead.MatchString(rest) || (separator != "=" && goType.MatchString(rest))
}

// looksLikeToken zegt of een gebruikersnaam in een URL eigenlijk een token is: een bekend
// voorvoegsel, of een lange reeks letters en cijfers zoals geen mens als naam kiest.
func looksLikeToken(user string) bool {
	for _, prefix := range tokenPrefixes {
		if strings.HasPrefix(user, prefix) {
			return true
		}
	}

	if len(user) < 32 {
		return false
	}

	letters, digits := false, false
	for _, r := range user {
		switch {
		case r >= '0' && r <= '9':
			digits = true
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			letters = true
		case r == '-' || r == '_' || r == '.' || r == '%':
		default:
			return false
		}
	}

	return letters && digits
}
