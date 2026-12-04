// Package secretscan zoekt herkenbare geheimen in een diff, voordat ze in een commit komen (docs/ONTWIKKELEN.md, 73).
//
// De scan kijkt alleen naar toegevoegde regels. Een vondst heeft een soort, een plek en een gemaskeerd
// begin; de waarde zelf verlaat dit pakket alleen via Match.Value, voor wie de historie doorzoekt. Het zijn vaste
// patronen en geen oordeel: de bekende voorvoegsels van tokens, privésleutel-koppen, de patronen van internal/redact
// (wachtwoorden in URL's, Authorization-headers, config-sleutels), een .env-bestand als geheel, en een toewijzing
// als password = "..." met een waarde die er niet uitziet als een plaatsvervanger.
package secretscan

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"

	"git-client-mx/internal/redact"
)

// Confidence is hoe zeker een vondst is.
type Confidence string

// De zekerheden.
const (
	// ConfidenceHigh: een herkenbare vorm op een gewone plek.
	ConfidenceHigh Confidence = "high"
	// ConfidenceLow: dezelfde vorm in documentatie, een testbestand of voorbeeldmap; waarschijnlijk een voorbeeld.
	ConfidenceLow Confidence = "low"
)

// Soorten vondsten, zoals de gebruiker ze leest.
const (
	kindPrivateKey = "Private key"
	kindGitHub     = "GitHub token"
	kindGitLab     = "GitLab token"
	kindSlack      = "Slack token"
	kindAnthropic  = "Anthropic API key"
	kindOpenAI     = "API key (sk-)"
	kindAWS        = "AWS access key ID"
	kindGoogle     = "Google API key"
	kindStripe     = "Stripe key"
	kindNPM        = "npm token"
	kindRedact     = "Password or token in a URL, header or setting"
	kindAssign     = "Password or key in an assignment"
	kindEnvFile    = ".env file with values"
)

// maxLine is hoeveel van een regel gescand wordt: een geminificeerd bestand is geen plek voor een geheim.
const maxLine = 4000

// Finding is een vondst in de diff.
type Finding struct {
	// Path en Line zijn de plek in het nieuwe bestand; Line is 0 bij een .env-bestand als geheel.
	Path string `json:"path"`
	Line int    `json:"line"`
	// Kind zegt wat het lijkt, Masked het begin van de waarde zonder de rest ("ghp_••••").
	Kind       string     `json:"kind"`
	Masked     string     `json:"masked"`
	Confidence Confidence `json:"confidence"`
	// Key kenmerkt de regel, voor het afzetten van een melding: een hash van pad en inhoud, niet het nummer, dat
	// verschuift. Hij bevat het geheim niet.
	Key string `json:"key"`
	// Commit is de commit die de regel toevoegde, als de waarde in het eindresultaat niet meer staat. ScanDiff laat hem
	// leeg; wie commit voor commit scant, vult hem.
	Commit string `json:"commit,omitempty"`
}

// Match is een vondst met de waarde erbij, voor de zoekopdracht in de historie. Die waarde mag nergens getoond worden.
type Match struct {
	Finding
	Value string
}

type prefixPattern struct {
	kind string
	re   *regexp.Regexp
}

// prefixPatterns zijn tokens met een voorvoegsel waar een gewoon woord niet mee te verwarren is.
var prefixPatterns = []prefixPattern{
	{kindPrivateKey, regexp.MustCompile(`-----BEGIN (?:[A-Z]+ )*PRIVATE KEY(?: BLOCK)?-----`)},
	{kindGitHub, regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9_]{20,}|github_pat_[A-Za-z0-9_]{20,})`)},
	{kindGitLab, regexp.MustCompile(`\b(?:glpat|gldt)-[A-Za-z0-9_-]{16,}`)},
	{kindSlack, regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{16,}`)},
	{kindAnthropic, regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{16,}`)},
	{kindOpenAI, regexp.MustCompile(`\bsk-(?:proj-)?[A-Za-z0-9_-]{32,}`)},
	{kindAWS, regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{kindGoogle, regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}`)},
	{kindStripe, regexp.MustCompile(`\b[sr]k_live_[0-9A-Za-z]{16,}`)},
	{kindNPM, regexp.MustCompile(`\bnpm_[A-Za-z0-9]{36}\b`)},
}

// assignment is een toewijzing van een letterlijke tekst aan een naam die naar een geheim klinkt:
// password = "...", "api_key": "...", secret: '...'. Alleen met aanhalingstekens: zonder zijn het te vaak code.
var assignment = regexp.MustCompile(`(?i)(?:password|passwd|secret|api[_-]?key|access[_-]?key|auth[_-]?token|token)["']?\s*[:=]\s*["']([^"'\s]{12,})["']`)

// envLine is een regel van een .env-bestand met een waarde.
var envLine = regexp.MustCompile(`^\s*(?:export\s+)?[A-Za-z_][A-Za-z0-9_]*=\s*\S`)

// placeholderWords maken van een waarde een plaatsvervanger of voorbeeld.
var placeholderWords = []string{"example", "changeme", "change_me", "placeholder", "your", "dummy", "fake", "sample", "redacted", "xxxx", "todo", "insert", "secret_here", "token_here"}

// ScanDiff zoekt geheimen in de toegevoegde regels van diff (de uitvoer van `git diff --cached -U0`, zonder
// kleuren). Een bestand dat een voorbeeld of een test is, krijgt lagere zekerheid of wordt, bij een los
// raadbare toewijzing, overgeslagen.
func ScanDiff(diff string) []Match {
	var (
		out      []Match
		file     string
		line     int
		inHeader bool
		envSeen  = map[string]bool{}
	)

	for _, raw := range strings.Split(diff, "\n") {
		raw = strings.TrimSuffix(raw, "\r")

		switch {
		case strings.HasPrefix(raw, "diff "):
			inHeader = true
			file = ""

			continue
		case inHeader && strings.HasPrefix(raw, "+++ "):
			file = diffPath(strings.TrimPrefix(raw, "+++ "))
			line = 0

			continue
		case strings.HasPrefix(raw, "@@"):
			inHeader = false
			line = newStart(raw) - 1

			continue
		case strings.HasPrefix(raw, "+"):
			line++
		case strings.HasPrefix(raw, " "):
			line++

			continue
		default:
			continue
		}

		if file == "" || inHeader {
			continue
		}
		text := raw[1:]

		if isEnvFile(file) && !envSeen[file] && envLine.MatchString(text) {
			envSeen[file] = true
			out = append(out, Match{Finding: Finding{
				Path: file, Line: 0, Kind: kindEnvFile, Masked: "", Confidence: ConfidenceHigh, Key: key(file, ""),
			}})
		}

		out = append(out, scanLine(file, line, text)...)
	}

	return out
}

// scanLine zoekt in één toegevoegde regel.
func scanLine(file string, line int, text string) []Match {
	if len(text) > maxLine {
		text = text[:maxLine]
	}

	var out []Match
	seen := map[string]bool{}
	add := func(kind, value string, assignmentOnly bool) {
		if value == "" || seen[value] || placeholder(value) {
			return
		}
		confidence := ConfidenceHigh
		if exampleFile(file) {
			// Een los geraden toewijzing in documentatie of tests is bijna altijd een voorbeeld.
			if assignmentOnly {
				return
			}
			confidence = ConfidenceLow
		}
		seen[value] = true
		out = append(out, Match{
			Finding: Finding{Path: file, Line: line, Kind: kind, Masked: mask(value), Confidence: confidence, Key: key(file, text)},
			Value:   value,
		})
	}

	for _, p := range prefixPatterns {
		for _, value := range p.re.FindAllString(text, -1) {
			add(p.kind, value, false)
		}
	}

	for _, m := range assignment.FindAllStringSubmatch(text, -1) {
		if entropy(m[1]) >= 3.0 && mixed(m[1]) {
			add(kindAssign, m[1], true)
		}
	}

	// De patronen van redact: wat daar weggepoetst wordt, is een wachtwoord in een URL, een header of een
	// config-waarde; in broncode (redact.File) een letterlijke tekst achter zo'n naam, niet de rest van de regel. De waarde is
	// elk stuk dat verdwijnt. Wat al gevonden is, telt niet dubbel.
	for _, removed := range removedParts(text, redact.File(text, file)) {
		value := strings.Trim(removed, `"'= `)
		generic := !strings.Contains(text, "://") && !strings.Contains(strings.ToLower(text), "authorization")

		switch {
		case len(value) < 8 || strings.Contains(value, redact.Marker):
		case generic && (entropy(value) < 3.0 || !mixed(value) || strings.ContainsAny(value, "()")):
			// Een config-regel waarvan de waarde een woord, een aanroep of een getal is.
		case containsSeen(value, seen):
		default:
			add(kindRedact, value, generic || exampleFile(file))
		}
	}

	return out
}

// containsSeen zegt of een eerder gevonden waarde in value zit.
func containsSeen(value string, seen map[string]bool) bool {
	for found := range seen {
		if strings.Contains(value, found) {
			return true
		}
	}

	return false
}

// removedParts geeft de stukken van text die de redactie door de markering verving, van links naar rechts: wat tussen de
// stukken van cleaned die bleven staan overblijft. Broncode kan er meer op een regel hebben.
func removedParts(text, cleaned string) []string {
	kept := strings.Split(cleaned, redact.Marker)
	rest, ok := strings.CutPrefix(text, kept[0])
	if !ok {
		return nil
	}

	var parts []string
	for i, next := range kept[1:] {
		end := strings.Index(rest, next)
		if i == len(kept)-2 { // Het laatste stuk dat bleef is het eind van de regel.
			end = -1
			if strings.HasSuffix(rest, next) {
				end = len(rest) - len(next)
			}
		}
		if end < 0 {
			break
		}
		parts = append(parts, strings.TrimSpace(rest[:end]))
		rest = rest[end+len(next):]
	}

	return parts
}

// placeholder zegt of een waarde een plaatsvervanger of voorbeeld is: een bekend voorbeeldwoord, een reeks van
// hetzelfde teken, of een verwijzing naar een omgevingsvariabele of sjabloon.
func placeholder(value string) bool {
	lower := strings.ToLower(value)
	for _, word := range placeholderWords {
		if strings.Contains(lower, word) {
			return true
		}
	}
	if strings.ContainsAny(value, "<>{}$") || strings.HasPrefix(lower, "env.") || strings.Contains(lower, "process.env") {
		return true
	}

	// Een voorbeeld als "abcdefghijklmnopqrstuvwxyz0123456789" of "xxxxxxxxxxxx": weinig verschillende tekens
	// of een reeks die doorloopt.
	distinct := map[rune]bool{}
	for _, r := range lower {
		distinct[r] = true
	}

	return len(distinct) <= 4 || strings.Contains(lower, "abcdefghijklmnop") || strings.Contains(lower, "0123456789")
}

// exampleFile zegt of een pad documentatie, een test, een fixture of een voorbeeld is.
func exampleFile(file string) bool {
	lower := strings.ToLower(file)
	base := path.Base(lower)

	switch strings.ToLower(path.Ext(base)) {
	case ".md", ".mdx", ".txt", ".rst", ".adoc":
		return true
	}

	for _, part := range strings.Split(path.Dir(lower), "/") {
		switch part {
		case "docs", "doc", "test", "tests", "testdata", "fixtures", "fixture", "examples", "example", "samples", "__tests__", "spec", "e2e":
			return true
		}
	}

	return strings.Contains(base, "_test.") || strings.Contains(base, ".spec.") || strings.Contains(base, ".test.") ||
		strings.Contains(base, "example") || strings.Contains(base, "sample") || strings.Contains(base, "mock") || strings.Contains(base, "fake")
}

// isEnvFile zegt of het een .env-bestand is, en geen voorbeeld of sjabloon.
func isEnvFile(file string) bool {
	base := strings.ToLower(path.Base(file))
	if base != ".env" && !strings.HasPrefix(base, ".env.") {
		return false
	}

	for _, suffix := range []string{".example", ".sample", ".template", ".dist", ".defaults", ".tpl"} {
		if strings.HasSuffix(base, suffix) {
			return false
		}
	}

	return true
}

// mask laat het begin van een waarde zien en verbergt de rest.
func mask(value string) string {
	if strings.HasPrefix(value, "-----BEGIN") {
		return "-----BEGIN ••••"
	}
	shown := min(4, len(value)/4)

	return value[:shown] + "••••"
}

// key is de sleutel voor het afzetten van een melding: pad en inhoud, gehasht. De inhoud bevat het geheim; de
// hash niet, en hij is kort genoeg om te bewaren.
func key(file, text string) string {
	sum := sha256.Sum256([]byte(file + "\x00" + strings.TrimSpace(text)))

	return hex.EncodeToString(sum[:8])
}

// entropy is de Shannon-entropie van s in bits per teken.
func entropy(s string) float64 {
	if s == "" {
		return 0
	}
	counts := map[rune]float64{}
	total := 0.0
	for _, r := range s {
		counts[r]++
		total++
	}
	bits := 0.0
	for _, n := range counts {
		p := n / total
		bits -= p * math.Log2(p)
	}

	return bits
}

// mixed zegt of s letters en cijfers (of leestekens) heeft: een gewoon woord of een getal is geen geheim.
func mixed(s string) bool {
	var letters, other bool
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			letters = true
		} else {
			other = true
		}
	}

	return letters && other
}

// diffPath haalt het pad uit een regel "+++ b/pad" (zonder het "+++ "), ook als git het tussen aanhalingstekens zet.
func diffPath(rest string) string {
	if rest == "/dev/null" {
		return ""
	}
	if strings.HasPrefix(rest, `"`) {
		if unquoted, err := strconv.Unquote(rest); err == nil {
			rest = unquoted
		}
	}

	return strings.TrimPrefix(rest, "b/")
}

// newStart geeft het eerste regelnummer van de nieuwe kant uit een regel "@@ -a,b +c,d @@".
func newStart(header string) int {
	_, after, ok := strings.Cut(header, " +")
	if !ok {
		return 1
	}
	digits := after
	if i := strings.IndexAny(after, ", "); i >= 0 {
		digits = after[:i]
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return 1
	}

	return n
}
