package git

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// MaxDiffBytes is de grootste diff die we parsen. Een grotere diff is in een GUI toch niet te
// lezen, en zou de frontend vastzetten.
const MaxDiffBytes = 4 << 20

// LineKind is het soort regel in een hunk.
type LineKind string

// De soorten regels.
const (
	LineContext LineKind = "context"
	LineAdded   LineKind = "added"
	LineDeleted LineKind = "deleted"
)

// DiffLine is één regel van een hunk.
type DiffLine struct {
	Kind LineKind
	// Content is de regel zonder het teken ervoor en zonder "\n". Een "\r" van een CRLF-bestand
	// blijft staan: voor hunk-staging moet de regel byte voor byte kloppen.
	Content string
	// OldNumber en NewNumber zijn de regelnummers aan beide kanten; 0 waar de regel niet bestaat.
	OldNumber int
	NewNumber int
	// NoNewline betekent dat het bestand na deze regel eindigt zonder "\n".
	NoNewline bool
}

// Hunk is een blok wijzigingen met wat context eromheen.
type Hunk struct {
	// Header is de regel "@@ -1,3 +1,4 @@ ..." zoals git hem geeft.
	Header   string
	OldStart int
	OldLines int
	NewStart int
	NewLines int
	Lines    []DiffLine
}

// FileDiff is de diff van één bestand.
type FileDiff struct {
	// OldPath is leeg bij een nieuw bestand, NewPath bij een verwijderd bestand.
	OldPath string
	NewPath string
	Binary  bool
	// TooLarge betekent dat de diff groter was dan MaxDiffBytes; Hunks is dan leeg.
	TooLarge bool
	OldMode  string
	NewMode  string
	Hunks    []Hunk
	// Submodule is gezet bij een submodule (modus 160000): de commit ervoor en erna, uit de
	// regels "Subproject commit <hash>".
	Submodule *SubmoduleChange
	// LFS is gezet als elke kant die er is een Git LFS-pointer is (zie ParseLFSPointer).
	LFS *LFSChange
}

// diffHeader is wat ParseDiff uit de kop van een diff onthoudt om een submodule te herkennen.
type diffHeader struct {
	// gitlink: git noemde modus 160000 (een submodule) in de kop.
	gitlink bool
	// hasIndex: er stond een regel "index …" in de kop; bij een gewoon bestand met een
	// inhoudelijke wijziging staat die er altijd.
	hasIndex bool
}

// diffArgs maakt de uitvoer onafhankelijk van de configuratie van de gebruiker: geen kleur, geen
// externe diff-tool of textconv, en altijd de prefixen a/ en b/.
var diffArgs = []string{"--no-color", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", "--find-renames"}

// DiffOptions zijn keuzes voor een diff om te bekijken.
type DiffOptions struct {
	// IgnoreWhitespace laat verschillen in witruimte weg (-w). Zo'n diff is alleen om te lezen:
	// als patch past hij niet meer op het bestand.
	IgnoreWhitespace bool
}

func (o DiffOptions) args() []string {
	args := append([]string(nil), diffArgs...)
	if o.IgnoreWhitespace {
		args = append(args, "--ignore-all-space")
	}

	return args
}

// DiffWorktree geeft de ongestagede wijzigingen in path: werkmap tegenover index.
func (r *Runner) DiffWorktree(ctx context.Context, root, path string) (FileDiff, error) {
	return r.DiffWorktreeWith(ctx, root, path, DiffOptions{})
}

// DiffWorktreeWith is DiffWorktree met opties.
func (r *Runner) DiffWorktreeWith(ctx context.Context, root, path string, opts DiffOptions) (FileDiff, error) {
	args := append([]string{"diff"}, opts.args()...)

	return r.diffOne(ctx, root, append(args, "--", path), false)
}

// DiffIndex geeft de gestagede wijzigingen in path: index tegenover HEAD. Bij een hernoemd
// bestand hoort origPath erbij, anders ziet git een verwijdering en een nieuw bestand.
func (r *Runner) DiffIndex(ctx context.Context, root, path, origPath string) (FileDiff, error) {
	return r.DiffIndexWith(ctx, root, path, origPath, DiffOptions{})
}

// DiffIndexWith is DiffIndex met opties.
func (r *Runner) DiffIndexWith(ctx context.Context, root, path, origPath string, opts DiffOptions) (FileDiff, error) {
	args := append([]string{"diff", "--cached"}, opts.args()...)
	args = append(args, "--", path)
	if origPath != "" {
		args = append(args, origPath)
	}

	return r.diffOne(ctx, root, args, false)
}

// DiffUntracked toont een niet-gevolgd bestand als volledig nieuw.
func (r *Runner) DiffUntracked(ctx context.Context, root, path string) (FileDiff, error) {
	args := append([]string{"diff", "--no-index"}, diffArgs...)

	// --no-index eindigt met exitcode 1 als er verschillen zijn, en dat is hier altijd zo.
	return r.diffOne(ctx, root, append(args, "--", "/dev/null", path), true)
}

func (r *Runner) diffOne(ctx context.Context, root string, args []string, exitOneIsOK bool) (FileDiff, error) {
	out, err := r.Read(ctx, root, args...)
	expected := exitOneIsOK && isExit(err, 1)
	if err != nil && !expected {
		return FileDiff{}, err
	}

	if len(out) > MaxDiffBytes {
		return FileDiff{TooLarge: true}, nil
	}

	diffs, err := ParseDiff(out)
	if err != nil {
		return FileDiff{}, err
	}
	if len(diffs) == 0 {
		// Geen verschillen (meer), bijvoorbeeld omdat het bestand intussen is teruggezet.
		return FileDiff{}, nil
	}

	return diffs[0], nil
}

// ParseDiff leest de uitvoer van `git diff` met de opties uit diffArgs.
func ParseDiff(out []byte) ([]FileDiff, error) {
	var (
		diffs []FileDiff
		// headers hoort bij diffs, op dezelfde plek.
		headers []diffHeader
		file    *FileDiff
		hunk    *Hunk
		// Hoeveel regels de huidige hunk nog heeft aan oude en nieuwe kant. Zolang dat er meer
		// dan 0 zijn, hoort een regel bij de hunk, ook als hij met "+++" of "diff" begint.
		oldLeft, newLeft int
		oldNo, newNo     int
	)

	lines := strings.Split(string(out), "\n")
	for i, line := range lines {
		// Na de laatste "\n" volgt een lege string die niets betekent.
		if i == len(lines)-1 && line == "" {
			break
		}

		if hunk != nil && (oldLeft > 0 || newLeft > 0) {
			kind, content, err := hunkLine(line)
			if err != nil {
				return nil, err
			}

			switch kind {
			case LineContext:
				hunk.Lines = append(hunk.Lines, DiffLine{Kind: kind, Content: content, OldNumber: oldNo, NewNumber: newNo})
				oldNo, newNo = oldNo+1, newNo+1
				oldLeft, newLeft = oldLeft-1, newLeft-1
			case LineDeleted:
				hunk.Lines = append(hunk.Lines, DiffLine{Kind: kind, Content: content, OldNumber: oldNo})
				oldNo++
				oldLeft--
			case LineAdded:
				hunk.Lines = append(hunk.Lines, DiffLine{Kind: kind, Content: content, NewNumber: newNo})
				newNo++
				newLeft--
			case "":
				markNoNewline(hunk)
			}

			continue
		}

		switch {
		case strings.HasPrefix(line, "diff --git "):
			diffs = append(diffs, FileDiff{})
			headers = append(headers, diffHeader{})
			file = &diffs[len(diffs)-1]
			hunk = nil
		case file == nil:
			// Voor de eerste "diff --git" staat niets wat we nodig hebben.
		case strings.HasPrefix(line, "@@ "):
			h, err := parseHunkHeader(line)
			if err != nil {
				return nil, err
			}
			file.Hunks = append(file.Hunks, h)
			hunk = &file.Hunks[len(file.Hunks)-1]
			oldLeft, newLeft = h.OldLines, h.NewLines
			oldNo, newNo = h.OldStart, h.NewStart
		case strings.HasPrefix(line, `\ `) && hunk != nil:
			// "\ No newline at end of file" direct na de laatste regel van een hunk.
			markNoNewline(hunk)
		case strings.HasPrefix(line, "--- "):
			file.OldPath = diffPath(strings.TrimPrefix(line, "--- "), "a/")
		case strings.HasPrefix(line, "+++ "):
			file.NewPath = diffPath(strings.TrimPrefix(line, "+++ "), "b/")
		case strings.HasPrefix(line, "rename from "):
			file.OldPath = unquote(strings.TrimPrefix(line, "rename from "))
		case strings.HasPrefix(line, "rename to "):
			file.NewPath = unquote(strings.TrimPrefix(line, "rename to "))
		case strings.HasPrefix(line, "copy from "):
			file.OldPath = unquote(strings.TrimPrefix(line, "copy from "))
		case strings.HasPrefix(line, "copy to "):
			file.NewPath = unquote(strings.TrimPrefix(line, "copy to "))
		case strings.HasPrefix(line, "old mode "):
			file.OldMode = strings.TrimPrefix(line, "old mode ")
		case strings.HasPrefix(line, "new mode "):
			file.NewMode = strings.TrimPrefix(line, "new mode ")
		case strings.HasPrefix(line, "new file mode "):
			file.NewMode = strings.TrimPrefix(line, "new file mode ")
		case strings.HasPrefix(line, "deleted file mode "):
			file.OldMode = strings.TrimPrefix(line, "deleted file mode ")
		case strings.HasPrefix(line, "Binary files ") || line == "GIT binary patch":
			file.Binary = true
		case strings.HasPrefix(line, "index "):
			headers[len(headers)-1] = diffHeader{hasIndex: true, gitlink: strings.HasSuffix(line, " "+gitlinkMode)}
		}
	}

	for i := range diffs {
		// Een nieuwe of verwijderde submodule heeft geen regel "index … 160000", maar een modus.
		if diffs[i].OldMode == gitlinkMode || diffs[i].NewMode == gitlinkMode {
			headers[i].gitlink = true
		}
		diffs[i].Submodule = submoduleChangeOf(diffs[i], headers[i])
		diffs[i].LFS = lfsChangeOf(diffs[i])
	}

	return diffs, nil
}

// gitlinkMode is de modus van een submodule in de index en in een tree.
const gitlinkMode = "160000"

func hunkLine(line string) (LineKind, string, error) {
	if line == "" {
		// Sommige editors en tools halen de spatie van een lege contextregel weg.
		return LineContext, "", nil
	}

	switch line[0] {
	case ' ':
		return LineContext, line[1:], nil
	case '-':
		return LineDeleted, line[1:], nil
	case '+':
		return LineAdded, line[1:], nil
	case '\\':
		return "", "", nil
	default:
		return "", "", fmt.Errorf("git diff: unexpected line in hunk %q", line)
	}
}

func markNoNewline(hunk *Hunk) {
	if n := len(hunk.Lines); n > 0 {
		hunk.Lines[n-1].NoNewline = true
	}
}

// parseHunkHeader leest "@@ -oldStart[,oldLines] +newStart[,newLines] @@ context".
func parseHunkHeader(line string) (Hunk, error) {
	fields := strings.Fields(line)
	if len(fields) < 4 || fields[3] != "@@" || !strings.HasPrefix(fields[1], "-") || !strings.HasPrefix(fields[2], "+") {
		return Hunk{}, fmt.Errorf("git diff: unexpected hunk header %q", line)
	}

	oldStart, oldLines, err := hunkRange(fields[1][1:])
	if err != nil {
		return Hunk{}, fmt.Errorf("git diff: unexpected hunk header %q", line)
	}
	newStart, newLines, err := hunkRange(fields[2][1:])
	if err != nil {
		return Hunk{}, fmt.Errorf("git diff: unexpected hunk header %q", line)
	}

	return Hunk{Header: line, OldStart: oldStart, OldLines: oldLines, NewStart: newStart, NewLines: newLines}, nil
}

// hunkRange leest "start,count" of "start"; zonder count is dat 1.
func hunkRange(s string) (start, count int, err error) {
	startText, countText, found := strings.Cut(s, ",")
	if start, err = strconv.Atoi(startText); err != nil {
		return 0, 0, err
	}
	if !found {
		return start, 1, nil
	}
	count, err = strconv.Atoi(countText)

	return start, count, err
}

// diffPath haalt het pad uit een regel "--- a/pad" of "+++ b/pad"; "/dev/null" wordt leeg.
func diffPath(s, prefix string) string {
	s = unquote(strings.TrimRight(s, "\t"))
	if s == "/dev/null" {
		return ""
	}

	return strings.TrimPrefix(s, prefix)
}

// unquote haalt de C-achtige aanhalingstekens weg die git om een pad met bijzondere tekens zet.
func unquote(s string) string {
	if len(s) < 2 || s[0] != '"' {
		return s
	}
	if unquoted, err := strconv.Unquote(s); err == nil {
		return unquoted
	}

	return s
}
