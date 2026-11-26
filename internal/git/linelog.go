package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrInvalidLineRange betekent dat de regels of de functie voor LineLog niet kloppen: geen
// regelnummers vanaf 1, of een functie met een regeleinde of veel te lang.
var ErrInvalidLineRange = errors.New("git: invalid line range")

// maxLineNumber is het hoogste regelnummer dat LineLog aanneemt; geen bestand is zo lang.
const maxLineNumber = 10_000_000

// maxFunctionText is de langste tekst voor een functie die LineLog aanneemt. De kopregel van
// een functie is er meestal ruim onder.
const maxFunctionText = 500

// LineRange zegt welke regels LineLog volgt: Start tot en met End (vanaf 1), of de functie
// waarvan de kopregel Function bevat.
type LineRange struct {
	Start int
	End   int
	// Function is letterlijke tekst uit de kopregel van een functie, zoals haar naam of de hele
	// regel; geen reguliere expressie. Gezet gaat hij voor Start en End.
	Function string
}

// LineCommit is een commit die de gevolgde regels veranderde, met alleen het stuk van de diff
// over die regels.
type LineCommit struct {
	Commit Commit
	Diff   FileDiff
}

// ValidRevision zegt of s een (verkorte) hash is, of een veilige refnaam zoals "HEAD", "main" of
// "feature/x": een naam die safeRefName (van bisect) goedkeurt, dus geen optie en niets van de
// revisie-syntax van git (^, ~, :, @{, ..), en ook geen deel dat met een punt begint.
func ValidRevision(s string) bool {
	return ValidHash(s) || (len(s) <= 255 && safeRefName(s) && !strings.Contains(s, "/."))
}

// lineLogFormat begint elke commit met RS (0x1e) en eindigt de velden met NUL; daarna volgt de
// diff van de regels. Een bericht kan elk ander teken bevatten.
const lineLogFormat = "%x1e%H%x00%P%x00%an%x00%ae%x00%at%x00%s%x00"

// lineLogFields is het aantal velden in lineLogFormat.
const lineLogFields = 6

// LineLog geeft de commits die de regels van path veranderden (`git log -L`), de nieuwste eerst
// en hoogstens limit (0 is geen grens), vanaf revisie rev. Elke commit heeft alleen het stuk
// diff over die regels. Git volgt de regels zelf over hernoemingen heen.
//
// Dat kan traag zijn: git leest daarvoor de diff van elke commit van het bestand. Breek af met
// ctx.
func (r *Runner) LineLog(ctx context.Context, root, path, rev string, lines LineRange, limit int) ([]LineCommit, error) {
	return r.LineLogCounting(ctx, root, path, rev, lines, limit, nil)
}

// LineLogCounting is LineLog, en roept found aan met het aantal commits dat git tot nu toe vond,
// elke keer dat dat getal groeit. Git weet vooraf niet hoeveel het er worden; een teller van wat
// er al is, is de enige voortgang die er te geven is. found draait op de goroutine die de
// uitvoer van git leest en mag dus niet blokkeren.
func (r *Runner) LineLogCounting(ctx context.Context, root, path, rev string, lines LineRange, limit int, found func(count int)) ([]LineCommit, error) {
	if !ValidRevision(rev) {
		return nil, ErrInvalidRevision
	}
	spec, err := lineSpec(path, lines)
	if err != nil {
		return nil, err
	}

	// Alles als losse argumenten, en de revisie na --end-of-options: zo is geen enkel deel een
	// optie. Een pathspec mag niet bij -L; het pad zit in het argument van -L zelf.
	args := []string{
		"log", "--no-color", "--no-ext-diff", "--no-textconv", "--no-show-signature",
		"--src-prefix=a/", "--dst-prefix=b/", "--format=" + lineLogFormat, "-L" + spec,
	}
	if limit > 0 {
		args = append(args, "--max-count="+strconv.Itoa(limit))
	}
	args = append(args, "--end-of-options", rev)

	var out []byte
	if found == nil {
		out, err = r.Read(ctx, root, args...)
	} else {
		out, err = r.ReadTee(ctx, root, &commitCounter{found: found}, args...)
	}
	if err != nil {
		return nil, err
	}

	return parseLineLog(out)
}

// commitCounter telt de commits in de uitvoer van LineLog terwijl die binnenkomt: elke commit
// begint met een RS (0x1e), dat verder nergens in de uitvoer voorkomt.
type commitCounter struct {
	count int
	found func(count int)
}

func (c *commitCounter) Write(p []byte) (int, error) {
	if added := bytes.Count(p, []byte{0x1e}); added > 0 {
		c.count += added
		c.found(c.count)
	}

	return len(p), nil
}

// lineSpec is het argument van -L: "<start>,<eind>:<pad>" of ":<functie>:<pad>". Het pad mag een
// ':' bevatten: git neemt alles na de eerste ':' achter het bereik.
func lineSpec(path string, lines LineRange) (string, error) {
	if path == "" || strings.ContainsAny(path, "\x00\n") {
		return "", ErrInvalidLineRange
	}

	if lines.Function != "" {
		if len(lines.Function) > maxFunctionText || strings.ContainsAny(lines.Function, "\x00\r\n") {
			return "", ErrInvalidLineRange
		}

		return ":" + functionPattern(lines.Function) + ":" + path, nil
	}

	if lines.Start < 1 || lines.End < lines.Start || lines.End > maxLineNumber {
		return "", ErrInvalidLineRange
	}

	return strconv.Itoa(lines.Start) + "," + strconv.Itoa(lines.End) + ":" + path, nil
}

// functionPattern maakt van tekst een reguliere expressie die die tekst letterlijk zoekt. Git
// leest de functie van -L als basic regular expression (BRE): daarin zijn alleen . [ \ * ^ $
// bijzonder. Een backslash voor een ander teken kan er juist een operator van maken (\+, \?,
// \( en \| bij GNU), dus die krijgen er geen. Een ':' zou de naam afsluiten; git slaat een ':'
// met een backslash ervoor over, en de regex leest "\:" als een gewone ':'.
func functionPattern(text string) string {
	var b strings.Builder
	for _, c := range text {
		switch c {
		case '.', '[', '\\', '*', '^', '$', ':':
			b.WriteByte('\\')
		}
		b.WriteRune(c)
	}

	return b.String()
}

// parseLineLog leest de uitvoer van LineLog: per commit de velden van lineLogFormat en dan de
// diff. Git 2.40 en 2.43 zetten er geen "index"- en "new file mode"-regel bij, nieuwere wel;
// ParseDiff heeft die niet nodig.
func parseLineLog(out []byte) ([]LineCommit, error) {
	var commits []LineCommit

	for _, record := range strings.Split(string(out), "\x1e") {
		if strings.TrimSpace(record) == "" {
			continue
		}

		fields := strings.SplitN(record, "\x00", lineLogFields+1)
		if len(fields) != lineLogFields+1 || !ValidHash(fields[0]) {
			return nil, fmt.Errorf("git log -L: unexpected record %q", record)
		}
		authorTime, err := unixTime(fields[4])
		if err != nil {
			return nil, fmt.Errorf("git log -L: unexpected record %q: %w", record, err)
		}

		var parents []string
		if fields[1] != "" {
			parents = strings.Split(fields[1], " ")
		}

		commit := LineCommit{Commit: Commit{
			Hash:        fields[0],
			Parents:     parents,
			AuthorName:  fields[2],
			AuthorEmail: fields[3],
			AuthorTime:  authorTime,
			Subject:     fields[5],
		}}

		diff := fields[lineLogFields]
		if len(diff) > MaxDiffBytes {
			commit.Diff = FileDiff{TooLarge: true}
		} else {
			diffs, err := ParseDiff([]byte(diff))
			if err != nil {
				return nil, err
			}
			if len(diffs) > 0 {
				commit.Diff = diffs[0]
			}
		}

		commits = append(commits, commit)
	}

	return commits, nil
}

// WorktreeLinesAtHead rekent regels start tot en met end van path in de werkmap om naar de regels
// in HEAD waar ze vandaan komen: `git log -L` begint bij een commit, niet bij de werkmap. ok is
// false als geen van de regels in HEAD staat (ze zijn nog niet gecommit), of als er nog geen HEAD
// is.
func (r *Runner) WorktreeLinesAtHead(ctx context.Context, root, path string, start, end int) (headStart, headEnd int, ok bool, err error) {
	return r.linesAtHead(ctx, root, path, start, end, false)
}

// IndexLinesAtHead doet hetzelfde voor regels zoals ze in de index staan: de oude kant van een
// ongestagede diff. Een verwijderde regel staat daar nog, in de index maar niet meer in de werkmap,
// en heeft HEAD-regelnummers nodig om haar geschiedenis te volgen als er ook iets gestaged is. ok is
// false als geen van de regels in HEAD staat (ze zijn zelf gestaged), of als er nog geen HEAD is.
func (r *Runner) IndexLinesAtHead(ctx context.Context, root, path string, start, end int) (headStart, headEnd int, ok bool, err error) {
	return r.linesAtHead(ctx, root, path, start, end, true)
}

// linesAtHead rekent regels van de werkmap, of met cached van de index, om naar HEAD.
func (r *Runner) linesAtHead(ctx context.Context, root, path string, start, end int, cached bool) (headStart, headEnd int, ok bool, err error) {
	born, err := r.hasHead(ctx, root)
	if err != nil || !born {
		return 0, 0, false, err
	}

	args := append([]string{"diff"}, diffArgs...)
	if cached {
		args = append(args, "--cached")
	}
	args = append(args, "--unified=0", "HEAD", "--", path)
	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return 0, 0, false, err
	}

	diffs, err := ParseDiff(out)
	if err != nil {
		return 0, 0, false, err
	}
	if len(diffs) == 0 {
		return start, end, true, nil
	}

	headStart, headEnd, ok = linesBefore(diffs[0].Hunks, start, end)

	return headStart, headEnd, ok, nil
}

// HasHead zegt of de branch al een commit heeft.
func (r *Runner) HasHead(ctx context.Context, root string) (bool, error) {
	return r.hasHead(ctx, root)
}

// linesBefore rekent regels aan de nieuwe kant van een diff zonder context (-U0) om naar de oude
// kant. Buiten de hunks schuift een regel op met wat de hunks ervoor erbij deden of weghaalden.
// Valt start of end in een hunk, dan telt de oude kant van die hunk mee: veranderde regels komen
// uit de regels die ze vervingen, en nieuwe regels zonder oude kant vallen weg. ok is false als
// er van het bereik aan de oude kant niets overblijft.
func linesBefore(hunks []Hunk, start, end int) (oldStart, oldEnd int, ok bool) {
	oldStart = mapLine(hunks, start, true)
	oldEnd = mapLine(hunks, end, false)

	return oldStart, oldEnd, oldStart <= oldEnd
}

// mapLine rekent één regel aan de nieuwe kant om naar de oude kant. In een hunk is dat het begin
// (first) of het eind van de oude kant van die hunk; heeft die hunk aan de oude kant niets, dan
// de regel erna (first) of erop.
func mapLine(hunks []Hunk, line int, first bool) int {
	delta := 0

	for _, h := range hunks {
		if h.NewLines > 0 && line >= h.NewStart && line < h.NewStart+h.NewLines {
			switch {
			case h.OldLines == 0 && first:
				// Alleen toegevoegd: OldStart is de regel waarna dat gebeurde.
				return h.OldStart + 1
			case h.OldLines == 0:
				return h.OldStart
			case first:
				return h.OldStart
			default:
				return h.OldStart + h.OldLines - 1
			}
		}

		// Een hunk zonder nieuwe kant (alleen weggehaald) staat na regel NewStart.
		before := h.NewStart+h.NewLines-1 < line
		if h.NewLines == 0 {
			before = h.NewStart < line
		}
		if !before {
			break
		}
		delta += h.OldLines - h.NewLines
	}

	return line + delta
}
