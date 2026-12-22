package toolchain

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"sync"

	"git-client-mx/internal/textutil"
)

// De namen van falende tests uit de uitvoer van een testrun, in de vorm waarin de testrunner ze zelf noemt: go test,
// Vitest, Jest, Karma, PHPUnit, dotnet test, Maven, Gradle, pytest en Cargo (ook nextest). Zoals Faults kijkt het naar de
// tekst en niet naar het project. Een runner die het niet kent, geeft geen namen; het raadt niet.

const (
	// maxFailed is hoeveel namen FailedTests bewaart.
	maxFailed = 200
	// maxFailedName is hoeveel tekens van een naam blijven.
	maxFailedName = 200
	// maxFailedLine is hoeveel bytes van een regel meetellen.
	maxFailedLine = 4096
)

// FailedTests verzamelt de namen van falende tests uit de uitvoer die ernaartoe geschreven wordt. Het bewaart de uitvoer
// zelf niet, zodat ook een lange testrun al zijn namen geeft.
type FailedTests struct {
	mu    sync.Mutex
	line  []byte
	names []string
	cut   bool

	// golang zijn de tests van het Go-pakket dat nu loopt: go noemt het pakket pas na zijn tests.
	golang []string
	// jest is het bestand waar de volgende koppen van Jest bij horen.
	jest string
	// phpunit zegt of de genummerde regels nu fouten zijn, en geen overgeslagen of riskante tests.
	phpunit bool
}

// Write leest een stuk uitvoer. Het geeft nooit een fout.
func (f *FailedTests) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	rest := p
	for {
		line, after, ended := bytes.Cut(rest, []byte("\n"))
		f.line = append(f.line, line[:min(len(line), maxFailedLine-len(f.line))]...)
		if !ended {
			return len(p), nil
		}
		f.read(string(f.line))
		f.line = f.line[:0]
		rest = after
	}
}

// Names geeft de namen, in de volgorde van de uitvoer. cut zegt dat er meer waren dan er bewaard blijven.
func (f *FailedTests) Names() (names []string, cut bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if len(f.line) > 0 {
		f.read(string(f.line))
		f.line = f.line[:0]
	}
	// Tests zonder pakket erachter: de run stopte halverwege.
	f.endGo("")

	return slices.Clone(f.names), f.cut
}

func (f *FailedTests) add(name string) {
	name = textutil.Clip(strings.TrimSpace(name), maxFailedName)
	switch {
	case name == "" || slices.Contains(f.names, name):
	case len(f.names) >= maxFailed:
		f.cut = true
	default:
		f.names = append(f.names, name)
	}
}

var (
	goFailed     = regexp.MustCompile(`^\s*--- FAIL: (\S+) \(`)
	goPackage    = regexp.MustCompile(`^FAIL\t(\S+)(?:\t| (\[[a-z ]+\]))`)
	goPassed     = regexp.MustCompile(`^ok  \t`)
	scriptFailed = regexp.MustCompile(`^\s*FAIL\s+(?:\|[^|]+\|\s+)?(\S+\.[cm]?[jt]sx?)(?:\s+(.*))?$`)
	jestTest     = regexp.MustCompile(`^  ● (.+)$`)
	karmaFailed  = regexp.MustCompile(`^[A-Z][\w ]* [\d.]+ \([^)]*\) (.+) FAILED$`)
	phpSection   = regexp.MustCompile(`^(?:There (?:was|were) \d+ (.+):|\d+ tests? triggered .*)$`)
	phpFailed    = regexp.MustCompile(`^\d+\) (\S+::\S.*)$`)
	dotnetFailed = regexp.MustCompile(`^\s*(?:Failed (.+) \[[^\]]*\d+ (?:ms|s|m|h)\]|failed (.+) \(\d[\dhms. ]*\))$`)
	mavenFailed  = regexp.MustCompile(`^(?:\[ERROR\]\s+)?(\S.*?)\s+(?:--\s+)?Time elapsed: .*<<< (?:FAILURE|ERROR)!`)
	gradleFailed = regexp.MustCompile(`^([^>\s][^>]* > .+) FAILED$`)
	pytestFailed = regexp.MustCompile(`^(?:FAILED|ERROR) (\S+\.py(?:::.+?)?)(?: - .*)?$`)
	cargoFailed  = regexp.MustCompile(`^test (.+) \.\.\. FAILED$`)
	nextFailed   = regexp.MustCompile(`^\s*FAIL \[\s*[\d.]+s\] (?:\([^)]*\) )?(.+)$`)
)

// read leest één regel.
func (f *FailedTests) read(line string) {
	line = strings.TrimRight(ansi.ReplaceAllString(line, ""), "\r\n\t ")
	if line == "" {
		return
	}
	if f.readGo(line) || f.readScript(line) || f.readPHP(line) {
		return
	}
	if m := mavenFailed.FindStringSubmatch(line); m != nil {
		// De regel van de klasse telt alleen op; de tests staan eronder.
		if !strings.HasPrefix(m[1], "Tests run:") {
			f.add(m[1])
		}

		return
	}
	for _, pattern := range []*regexp.Regexp{dotnetFailed, karmaFailed, gradleFailed, pytestFailed, cargoFailed, nextFailed} {
		if m := pattern.FindStringSubmatch(line); m != nil {
			f.add(strings.Join(m[1:], ""))

			return
		}
	}
}

func (f *FailedTests) readGo(line string) bool {
	if m := goFailed.FindStringSubmatch(line); m != nil {
		f.golang = append(f.golang, m[1])

		return true
	}
	// De tab achter het pakket valt weg bij een lege kolom; die regel hoort er wel bij.
	if m := goPackage.FindStringSubmatch(line + "\t"); m != nil {
		if len(f.golang) == 0 {
			// Een pakket dat niet bouwt of buiten een test om faalt.
			f.add(strings.TrimSpace(m[1] + " " + m[2]))
		}
		f.endGo(m[1])

		return true
	}
	if goPassed.MatchString(line) {
		f.golang = nil

		return true
	}

	return false
}

// endGo voegt de tests van het Go-pakket pkg toe. Een test met falende subtests staat er alleen met die subtests.
func (f *FailedTests) endGo(pkg string) {
	for _, name := range f.golang {
		if slices.ContainsFunc(f.golang, func(other string) bool { return strings.HasPrefix(other, name+"/") }) {
			continue
		}
		if pkg != "" {
			name = pkg + " " + name
		}
		f.add(name)
	}
	f.golang = nil
}

func (f *FailedTests) readScript(line string) bool {
	if m := scriptFailed.FindStringSubmatch(line); m != nil {
		f.jest = ""
		switch {
		case strings.HasPrefix(m[2], "> "):
			// Vitest noemt de test op dezelfde regel.
			f.add(m[1] + " " + m[2])
		case strings.HasPrefix(m[2], "["):
			// Vitest: het bestand zelf laadt niet.
			f.add(m[1])
		default:
			f.jest = m[1]
		}

		return true
	}
	if m := jestTest.FindStringSubmatch(line); m != nil && f.jest != "" {
		switch m[1] {
		case "Console":
		case "Test suite failed to run":
			f.add(f.jest)
		default:
			f.add(f.jest + " › " + m[1])
		}

		return true
	}

	return false
}

func (f *FailedTests) readPHP(line string) bool {
	if m := phpSection.FindStringSubmatch(line); m != nil {
		f.phpunit = strings.Contains(m[1], "error") || strings.Contains(m[1], "failure")

		return true
	}
	if m := phpFailed.FindStringSubmatch(line); m != nil && f.phpunit {
		f.add(m[1])

		return true
	}

	return false
}
