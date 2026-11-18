// Package pathglob vergelijkt paden in een repository met patronen zoals in .gitignore. De app
// gebruikt het voor de grenzen voor agents (zie services.BoundaryService): paden waar een agent
// niet zonder akkoord van de gebruiker aan komt.
//
// Zoals in .gitignore:
//   - * past op alles behalve /, ? op één teken behalve /, [a-z] op één teken uit de klasse (met
//     [!a-z] of [^a-z] voor alles behalve);
//   - ** als heel deel van het pad: **/x in elke map, x/** alles in x, a/**/b met nul of meer
//     mappen ertussen;
//   - een patroon zonder / (behalve aan het eind) past op elk niveau: composer.lock ook op
//     sub/composer.lock. Met een / aan het begin of in het midden geldt het vanaf de root;
//   - past een patroon op een map, dan valt alles in die map erbinnen. Met een / aan het eind past
//     het alleen op een map, niet op een bestand met die naam.
//
// Anders dan in .gitignore:
//   - geen ! om uit te zonderen en geen # voor commentaar: een grens is een waarschuwing, die moet
//     niet ongemerkt op te heffen zijn, en de reden staat er al naast;
//   - \ is geen escape maar een scheidingsteken, zodat een pad uit Windows Verkenner ook werkt;
//   - hoofdletters tellen niet mee, op elk platform. Een grens meldt liever een keer te veel dan
//     een keer te weinig, en op Windows en macOS is Sync.go hetzelfde bestand als sync.go.
package pathglob

import (
	"errors"
	"path"
	"strings"
	"unicode"
)

// MaxLength is hoe lang een patroon mag zijn.
const MaxLength = 300

var (
	// ErrEmpty zegt dat het patroon leeg is, of alleen / en spaties.
	ErrEmpty = errors.New("the pattern is empty")
	// ErrTooLong zegt dat het patroon langer is dan MaxLength.
	ErrTooLong = errors.New("the pattern is too long")
	// ErrNegation zegt dat het patroon met ! begint: uitzonderen kent pathglob niet.
	ErrNegation = errors.New("patterns that start with ! are not supported")
	// ErrBadPattern zegt dat er een [ zonder ] in staat, een .., of een ander teken dat niet mag.
	ErrBadPattern = errors.New("the pattern is malformed")
)

// Pattern is een gecompileerd patroon; de nulwaarde past nergens op.
type Pattern struct {
	// segments zijn de delen tussen de /, in kleine letters; "**" is nul of meer mappen. Een patroon
	// dat op elk niveau geldt, begint met "**".
	segments []string
	// dirOnly: het patroon eindigde op /, en past alleen op een map.
	dirOnly bool
}

// Compile maakt een Pattern van glob. Spaties aan begin en eind tellen niet mee; ./ aan het begin
// is hetzelfde als /.
func Compile(glob string) (Pattern, error) {
	glob = strings.TrimSpace(glob)
	switch {
	case len(glob) > MaxLength:
		return Pattern{}, ErrTooLong
	case strings.HasPrefix(glob, "!"):
		return Pattern{}, ErrNegation
	case strings.ContainsFunc(glob, unicode.IsControl):
		return Pattern{}, ErrBadPattern
	}

	glob = strings.ToLower(strings.ReplaceAll(glob, `\`, "/"))
	// ./x bedoelt x in de root, net als /x.
	anchored := strings.HasPrefix(glob, "./")
	for strings.HasPrefix(glob, "./") {
		glob = glob[2:]
	}
	dirOnly := strings.HasSuffix(glob, "/")
	glob = strings.TrimRight(glob, "/")
	// Zoals in .gitignore: met een / aan het begin of in het midden geldt het vanaf de root.
	anchored = anchored || strings.Contains(glob, "/")
	glob = strings.TrimLeft(glob, "/")
	if glob == "" {
		return Pattern{}, ErrEmpty
	}

	var segments []string
	if !anchored {
		segments = append(segments, "**")
	}
	for segment := range strings.SplitSeq(glob, "/") {
		switch {
		case segment == "" || segment == ".":
			// a//b en a/./b zijn a/b.
			continue
		case segment == "..":
			return Pattern{}, ErrBadPattern
		case segment == "**" && len(segments) > 0 && segments[len(segments)-1] == "**":
			// **/** is hetzelfde als **.
			continue
		}
		segment = strings.ReplaceAll(segment, "[!", "[^")
		if _, err := path.Match(segment, ""); err != nil {
			return Pattern{}, ErrBadPattern
		}
		segments = append(segments, segment)
	}
	if len(segments) == 0 {
		return Pattern{}, ErrEmpty
	}

	return Pattern{segments: segments, dirOnly: dirOnly}, nil
}

// Match zegt of file binnen het patroon valt: file zelf, of een map waar hij in staat. file is
// een pad vanaf de root van de repository, met / of \.
func (p Pattern) Match(file string) bool {
	if len(p.segments) == 0 {
		return false
	}

	file = path.Clean(strings.ToLower(strings.ReplaceAll(file, `\`, "/")))
	file = strings.TrimLeft(file, "/")
	if file == "" || file == "." || file == ".." || strings.HasPrefix(file, "../") {
		return false
	}

	parts := strings.Split(file, "/")
	// Eerst het bestand zelf, dan de mappen erboven: past het patroon op een map, dan valt alles
	// erin binnen de grens.
	for n := len(parts); n >= 1; n-- {
		if n == len(parts) && p.dirOnly {
			continue
		}
		if matchSegments(p.segments, parts[:n]) {
			return true
		}
	}

	return false
}

// Match is Compile en Match in één; een ongeldig patroon past nergens op.
func Match(glob, file string) bool {
	pattern, err := Compile(glob)
	if err != nil {
		return false
	}

	return pattern.Match(file)
}

// matchSegments vergelijkt de delen van een patroon met de delen van een pad.
func matchSegments(pattern, parts []string) bool {
	if len(pattern) == 0 {
		return len(parts) == 0
	}

	if pattern[0] == "**" {
		// Aan het eind is ** alles in de map, en dus minstens één deel: x/** past niet op x zelf.
		if len(pattern) == 1 {
			return len(parts) > 0
		}
		for i := 0; i <= len(parts); i++ {
			if matchSegments(pattern[1:], parts[i:]) {
				return true
			}
		}

		return false
	}

	if len(parts) == 0 {
		return false
	}
	if ok, _ := path.Match(pattern[0], parts[0]); !ok { //nolint:errcheck // Compile controleerde het patroon al.
		return false
	}

	return matchSegments(pattern[1:], parts[1:])
}
