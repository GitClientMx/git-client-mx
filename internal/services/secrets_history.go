package services

import (
	"bytes"
	"context"
	"regexp"
	"strconv"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/secretscan"
)

// Een geheim dat de ene commit toevoegt en een latere weghaalt, staat niet in het verschil tussen begin en eind, maar
// gaat bij een push wel mee. Daarom kijkt de scan van commits ook per commit.

// maxSecretCommits is hoeveel commits (de nieuwste) apart gescand worden. Zijn het er meer, dan zegt de uitkomst dat.
const maxSecretCommits = 200

// commitMarker begint de kop van een commit in de uitvoer van git log. Een regel van een diff begint er nooit mee.
const commitMarker = "\x01"

// rangeMatches geeft de vondsten in wat de commits van from..to samen brengen: eerst die in het verschil tussen from en
// to, en daarna wat alleen onderweg in een commit stond, met die commit erbij. Per commit gaat het om hoogstens de
// nieuwste limit; partial zegt dat er oudere zijn die zo niet nagekeken zijn.
func rangeMatches(ctx context.Context, runner *git.Runner, root, from, to string, limit int) (found []secretscan.Match, partial bool, err error) {
	seen := map[string]bool{}
	// from...to: vanaf het afsplitspunt, niet wat from intussen zelf kreeg.
	matches, err := scanDiffOf(ctx, runner, root, "-c", "core.quotepath=false", "diff", "-U0",
		"--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/",
		"--end-of-options", from+"..."+to)
	if err != nil {
		return nil, false, err
	}
	for _, m := range matches {
		seen[sameSecret(m)] = true
	}

	count, err := runner.Read(ctx, root, "rev-list", "--count", "--end-of-options", from+".."+to)
	if err != nil {
		return nil, false, toError(err)
	}
	commits, err := strconv.Atoi(strings.TrimSpace(string(count)))
	if err != nil {
		return nil, false, toError(err)
	}

	// Oudste eerst, zodat een vondst de commit noemt die hem binnenbracht. Een merge telt met wat het oplossen zelf
	// toevoegde (remerge): de commits van de andere kant staan zelf in de reeks, of waren er al.
	perCommit, err := scanDiffOf(ctx, runner, root, "-c", "core.quotepath=false", "log", "-p", "-U0", "--reverse",
		"--max-count="+strconv.Itoa(limit), "--diff-merges=remerge", "--format=%x01%H", "--no-show-signature",
		"--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/",
		"--end-of-options", from+".."+to)
	if err != nil {
		return nil, false, err
	}
	for _, m := range perCommit {
		if seen[sameSecret(m)] {
			continue
		}
		seen[sameSecret(m)] = true
		matches = append(matches, m)
	}

	return matches, commits > limit, nil
}

// scanDiffOf voert een git-commando uit dat een diff geeft en zoekt er geheimen in terwijl hij binnenkomt. Een vondst
// onder een kop van commitMarker krijgt die commit.
func scanDiffOf(ctx context.Context, runner *git.Runner, root string, args ...string) ([]secretscan.Match, error) {
	scanner := &diffScanner{}
	if err := runner.ReadInto(ctx, root, scanner, args...); err != nil {
		return nil, toError(err)
	}

	return scanner.finish(), nil
}

const (
	// scanChunk is hoeveel van een diff in het geheugen verzameld wordt voordat hij nagekeken wordt.
	scanChunk = 256 << 10
	// maxScanLine is hoeveel van een regel bewaard wordt; secretscan kijkt naar minder.
	maxScanLine = 16 << 10
)

// hunkStart is het eerste regelnummer van de nieuwe kant in de kop van een hunk.
var hunkStart = regexp.MustCompile(`^@@ -\S+ \+(\d+)`)

// diffScanner is een io.Writer die een diff in stukken aan secretscan geeft: per bestand, en binnen een groot bestand
// per scanChunk. Zo'n volgend stuk krijgt de kop van het bestand opnieuw, met het regelnummer waar het verder gaat.
type diffScanner struct {
	// line is de regel die nog niet af is.
	line  []byte
	chunk strings.Builder
	// header zijn de regels van de kop van het huidige bestand; inHeader zegt dat die nog loopt.
	header   strings.Builder
	inHeader bool
	// next is het regelnummer van de volgende regel aan de nieuwe kant.
	next   int
	commit string
	// whole zegt dat het bestand als geheel al gemeld is (.env): dat gebeurt anders per stuk.
	whole bool
	found []secretscan.Match
}

// Write neemt een stuk uitvoer van git aan; het faalt niet.
func (s *diffScanner) Write(data []byte) (int, error) {
	written := len(data)
	for len(data) > 0 {
		part, rest, complete := bytes.Cut(data, []byte("\n"))
		if room := maxScanLine - len(s.line); room > 0 {
			s.line = append(s.line, part[:min(len(part), room)]...)
		}
		if complete {
			s.add(string(s.line))
			s.line = s.line[:0]
		}
		data = rest
	}

	return written, nil
}

func (s *diffScanner) add(line string) {
	if hash, ok := strings.CutPrefix(line, commitMarker); ok {
		s.newFile()
		s.commit = strings.TrimSpace(hash)

		return
	}

	switch {
	case strings.HasPrefix(line, "diff "):
		s.newFile()
		s.inHeader = true
	case strings.HasPrefix(line, "@@"):
		s.inHeader = false
		if match := hunkStart.FindStringSubmatch(line); match != nil {
			// Past het getal niet, dan telt de volgende regel gewoon door.
			if start, err := strconv.Atoi(match[1]); err == nil {
				s.next = start
			}
		}
	case !s.inHeader && (strings.HasPrefix(line, "+") || strings.HasPrefix(line, " ")):
		s.next++
	}
	if s.inHeader {
		s.header.WriteString(line + "\n")
	}
	s.chunk.WriteString(line + "\n")

	if !s.inHeader && s.chunk.Len() >= scanChunk {
		s.scan()
		s.chunk.WriteString(s.header.String() + "@@ -0,0 +" + strconv.Itoa(s.next) + " @@\n")
	}
}

// newFile kijkt na wat er van het vorige bestand nog staat.
func (s *diffScanner) newFile() {
	s.scan()
	s.header.Reset()
	s.inHeader, s.whole = false, false
}

func (s *diffScanner) scan() {
	for _, m := range secretscan.ScanDiff(s.chunk.String()) {
		if m.Value == "" {
			if s.whole {
				continue
			}
			s.whole = true
		}
		m.Commit = s.commit
		s.found = append(s.found, m)
	}
	s.chunk.Reset()
}

// finish kijkt het laatste stuk na en geeft alle vondsten.
func (s *diffScanner) finish() []secretscan.Match {
	if len(s.line) > 0 {
		s.add(string(s.line))
	}
	s.scan()

	return s.found
}

// sameSecret kenmerkt een waarde op een plek: het regelnummer en de rest van de regel doen er niet toe.
func sameSecret(m secretscan.Match) string {
	return m.Path + "\x00" + m.Kind + "\x00" + m.Value
}
