package services

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"git-client-mx/internal/git"
)

// IgnoreRevsFile is het bestand met commits die Blame kan overslaan, zoals een commit die alleen
// de opmaak veranderde. Alleen dit bestand in de werkmap telt, nooit een pad van elders.
const IgnoreRevsFile = ".git-blame-ignore-revs"

// maxIgnoreRevsBytes is het grootste bestand met over te slaan commits dat Blame leest.
const maxIgnoreRevsBytes = 1 << 20

// BlameLine is één regel van een bestand met de commit die hem het laatst veranderde. Commit is
// git.UncommittedHash voor een regel die nog niet gecommit is.
type BlameLine struct {
	Commit string `json:"commit"`
	Line   int    `json:"line"`
	Text   string `json:"text"`
	// OrigLine is het regelnummer in Commit: waar de regel stond toen die commit hem schreef.
	OrigLine int `json:"origLine"`
	// OrigPath is het pad in Commit, als dat een ander is dan Path van de blame: na een
	// hernoeming, of met -C bij een regel uit een ander bestand. Leeg betekent Path.
	OrigPath string `json:"origPath,omitempty"`
	// PreviousPath is het pad in de ouder van Commit (BlameCommit.Previous), als dat een ander is
	// dan Path. Leeg betekent Path.
	PreviousPath string `json:"previousPath,omitempty"`
}

// BlameCommit is een commit die in een blame voorkomt.
type BlameCommit struct {
	Hash        string    `json:"hash"`
	AuthorName  string    `json:"authorName"`
	AuthorEmail string    `json:"authorEmail"`
	AuthorTime  time.Time `json:"authorTime"`
	Summary     string    `json:"summary"`
	// Intent is de vraag waarop een agent deze commit schreef (record_intent); leeg als er geen is.
	Intent string `json:"intent"`
	// Origin is de herkomst van de commit (nice 71): welke agent hem schreef. Nil als er geen is. Een
	// regel die een mens later herschreef, hoort bij een commit zonder herkomst en toont dus niets.
	Origin *Origin `json:"origin"`
	// Previous is de ouder met de versie van vóór deze commit, voor "Blame before this change";
	// leeg als de commit het bestand toevoegde of de eerste commit is.
	Previous string `json:"previous"`
}

// Blame is een bestand per regel, met de commits die erin voorkomen.
type Blame struct {
	Path string `json:"path"`
	// Rev is de commit waarop gekeken is; leeg voor de werkmap.
	Rev     string        `json:"rev"`
	Lines   []BlameLine   `json:"lines"`
	Commits []BlameCommit `json:"commits"`
	// IgnoreRevsFile betekent dat de repository .git-blame-ignore-revs heeft (alleen BlameWith).
	IgnoreRevsFile bool `json:"ignoreRevsFile"`
	// IgnoredRevs betekent dat Blame de commits uit dat bestand oversloeg.
	IgnoredRevs bool `json:"ignoredRevs"`
	// IgnoreRevsProblem zegt waarom het bestand niet te gebruiken was; leeg als dat wel kon.
	IgnoreRevsProblem string `json:"ignoreRevsProblem"`
}

// BlameMoves zegt of Blame regels volgt die verplaatst of gekopieerd zijn.
type BlameMoves string

// De keuzes voor BlameMoves.
const (
	BlameMovesOff BlameMoves = "off"
	// BlameMovesFile volgt regels die binnen het bestand verplaatst of gekopieerd zijn (-M).
	BlameMovesFile BlameMoves = "file"
	// BlameMovesFiles volgt ook regels uit andere bestanden die in dezelfde commit veranderden (-C).
	BlameMovesFiles BlameMoves = "files"
)

// BlameOptions zijn de keuzes in de toolbar van Blame.
type BlameOptions struct {
	// IgnoreRevs slaat de commits uit .git-blame-ignore-revs over, als de repository dat bestand
	// heeft. Uit slaat Blame niets over, ook niet wat blame.ignoreRevsFile in de config noemt.
	IgnoreRevs bool       `json:"ignoreRevs"`
	Moves      BlameMoves `json:"moves"`
}

// Blame geeft per regel van path wie hem het laatst veranderde: op commit rev, of met een lege
// rev in de werkmap. Een binair of heel groot bestand geeft unsupported (detail binary of
// too_large).
func (s *HistoryService) Blame(ctx context.Context, root, path, rev string) (Blame, error) {
	return s.blame(ctx, root, path, rev, nil)
}

// BlameWith is Blame met de keuzes uit de toolbar: commits uit .git-blame-ignore-revs overslaan,
// en verplaatste of gekopieerde regels volgen. Is dat bestand niet te gebruiken (geen gewoon
// bestand, geen volledige hashes, of git weigert het), dan komt de blame zonder, met de reden in
// IgnoreRevsProblem.
func (s *HistoryService) BlameWith(ctx context.Context, root, path, rev string, options BlameOptions) (Blame, error) {
	return s.blame(ctx, root, path, rev, &options)
}

func (s *HistoryService) blame(ctx context.Context, root, path, rev string, options *BlameOptions) (Blame, error) {
	if err := s.workspace.require(root); err != nil {
		return Blame{}, err
	}
	if err := validPath(path); err != nil {
		return Blame{}, err
	}
	if rev != "" && !git.ValidHash(rev) {
		return Blame{}, invalidArgument("invalid revision")
	}

	result := Blame{Path: path, Rev: rev}
	var opts git.BlameOptions
	if options != nil {
		switch options.Moves {
		case BlameMovesOff, "":
		case BlameMovesFile:
			opts.Moves = git.BlameMovesFile
		case BlameMovesFiles:
			opts.Moves = git.BlameMovesFiles
		default:
			return Blame{}, invalidArgument("invalid moves option")
		}

		file, exists, problem := ignoreRevs(root)
		result.IgnoreRevsFile, result.IgnoreRevsProblem = exists, problem
		switch {
		case !exists:
			// Zonder bestand blijft de config van de gebruiker gelden.
		case !options.IgnoreRevs:
			opts.ClearIgnoreRevs = true
		case file != "":
			opts.IgnoreRevsFile = file
		}
	}

	lines, commits, err := s.workspace.git.BlameWith(ctx, root, path, rev, opts)
	var gitErr *git.Error
	if opts.IgnoreRevsFile != "" && errors.As(err, &gitErr) {
		// Git weigerde het bestand (of iets anders ging mis): zonder proberen. Faalt dat ook,
		// dan lag het niet aan het bestand.
		opts.IgnoreRevsFile = ""
		lines, commits, err = s.workspace.git.BlameWith(ctx, root, path, rev, opts)
		if err == nil {
			result.IgnoreRevsProblem = "git could not use it: " + firstLine(gitErr.Stderr)
		}
	}
	switch {
	case errors.Is(err, git.ErrBlameBinary):
		return Blame{}, &Error{Code: CodeUnsupported, Detail: "binary"}
	case errors.Is(err, git.ErrBlameTooLarge):
		return Blame{}, &Error{Code: CodeUnsupported, Detail: "too_large"}
	case err != nil:
		return Blame{}, toError(err)
	}
	result.IgnoredRevs = opts.IgnoreRevsFile != ""

	result.Lines = make([]BlameLine, 0, len(lines))
	for _, line := range lines {
		result.Lines = append(result.Lines, BlameLine{
			Commit:       line.Commit,
			Line:         line.Line,
			Text:         line.Text,
			OrigLine:     line.OrigLine,
			OrigPath:     unlessSame(line.OrigPath, path),
			PreviousPath: unlessSame(line.PreviousPath, path),
		})
	}
	hashes := make([]string, 0, len(commits))
	for _, c := range commits {
		hashes = append(hashes, c.Hash)
	}
	intents := s.workspace.intents(ctx, root, hashes)
	origins := s.workspace.originsOf(ctx, root, hashes)
	result.Commits = make([]BlameCommit, 0, len(commits))
	for _, c := range commits {
		var origin *Origin
		if found, ok := origins[c.Hash]; ok {
			origin = &found
		}
		result.Commits = append(result.Commits, BlameCommit{
			Origin:      origin,
			Hash:        c.Hash,
			AuthorName:  c.AuthorName,
			AuthorEmail: c.AuthorEmail,
			AuthorTime:  c.AuthorTime,
			Summary:     c.Summary,
			Intent:      intents[c.Hash],
			Previous:    c.Previous,
		})
	}

	return result, nil
}

// ignoreRevs zoekt .git-blame-ignore-revs in de werkmap van root. exists zegt of het er is; file
// is het pad om aan git te geven, of leeg met in problem waarom het niet bruikbaar is. Alleen een
// gewoon bestand telt: een link kan naar een bestand buiten de repository wijzen.
//
// Git zelf weigert een regel die geen volledige hash is ("invalid object name") en stopt dan; een
// volledige hash die de repository niet kent, slaat het stil over (gemeten op 2.40, 2.43 en 2.54).
// Een fout vangen we hier al, met het regelnummer erbij.
func ignoreRevs(root string) (file string, exists bool, problem string) {
	path := filepath.Join(root, IgnoreRevsFile)
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "", false, ""
	case err != nil:
		return "", true, err.Error()
	case !info.Mode().IsRegular():
		return "", true, IgnoreRevsFile + " is not a regular file"
	case info.Size() > maxIgnoreRevsBytes:
		return "", true, IgnoreRevsFile + " is larger than 1 MB"
	}

	f, err := os.Open(path)
	if err != nil {
		return "", true, err.Error()
	}
	defer f.Close()

	if problem := checkIgnoreRevs(io.LimitReader(f, maxIgnoreRevsBytes)); problem != "" {
		return "", true, problem
	}

	return path, true, ""
}

// checkIgnoreRevs leest een bestand met over te slaan commits zoals git dat doet: alles na een
// '#' is commentaar, witruimte eromheen telt niet, en elke andere regel is een volledige hash
// (40 tekens, of 64 bij SHA-256). Het geeft de eerste regel die dat niet is, of "".
func checkIgnoreRevs(r io.Reader) string {
	scanner := bufio.NewScanner(r)
	for n := 1; scanner.Scan(); n++ {
		line, _, _ := strings.Cut(scanner.Text(), "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if (len(line) != 40 && len(line) != 64) || !git.ValidHash(strings.ToLower(line)) {
			if runes := []rune(line); len(runes) > 80 {
				line = string(runes[:80]) + "…"
			}

			return fmt.Sprintf("line %d is not a full commit hash: %s", n, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return err.Error()
	}

	return ""
}

// unlessSame geeft path, of "" als het gelijk is aan same.
func unlessSame(path, same string) string {
	if path == same {
		return ""
	}

	return path
}

// firstLine is de eerste regel van een melding van git.
func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")

	return strings.TrimSpace(line)
}
