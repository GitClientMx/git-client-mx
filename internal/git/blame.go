package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrBlameBinary betekent dat het bestand binair is: per regel is daar niets te tonen.
var ErrBlameBinary = errors.New("git: blame of a binary file")

// ErrBlameTooLarge betekent dat het bestand te veel regels heeft om hier te tonen.
var ErrBlameTooLarge = errors.New("git: file too large for blame")

// maxBlameLines is het grootste aantal regels dat Blame geeft.
const maxBlameLines = 50_000

// UncommittedHash is de hash die blame geeft voor regels die nog niet gecommit zijn.
const UncommittedHash = "0000000000000000000000000000000000000000"

// BlameLine is één regel van een bestand met de commit die hem het laatst veranderde.
type BlameLine struct {
	Commit string
	// Line is het regelnummer in het bestand, vanaf 1.
	Line int
	Text string
	// OrigLine en OrigPath zeggen waar de regel stond in Commit: het regelnummer en het pad daar.
	// Het pad verschilt van het bekeken bestand na een hernoeming, of met -C bij een regel uit
	// een ander bestand.
	OrigLine int
	OrigPath string
	// PreviousPath is het pad van het bestand in de ouder van Commit (BlameCommit.Previous).
	PreviousPath string
}

// BlameCommit is een commit die in een blame voorkomt.
type BlameCommit struct {
	Hash        string
	AuthorName  string
	AuthorEmail string
	AuthorTime  time.Time
	Summary     string
	// Previous is de ouder waarin git de regels van deze commit verder zocht: daar staat de versie
	// van vóór de commit. Leeg als de commit het bestand toevoegde of de eerste commit is.
	Previous string
}

// BlameMoves zegt of blame regels volgt die verplaatst of gekopieerd zijn.
type BlameMoves string

// De keuzes voor BlameMoves.
const (
	BlameMovesOff BlameMoves = ""
	// BlameMovesFile volgt regels die binnen het bestand verplaatst of gekopieerd zijn (-M).
	BlameMovesFile BlameMoves = "file"
	// BlameMovesFiles volgt daarbij regels uit andere bestanden die in dezelfde commit
	// veranderden (-C).
	BlameMovesFiles BlameMoves = "files"
)

// BlameOptions zijn keuzes voor BlameWith. De nulwaarde is blame zoals git hem standaard doet.
type BlameOptions struct {
	// IgnoreRevsFile is een bestand met commits die blame overslaat (--ignore-revs-file): hun
	// regels krijgen de commit ervoor. De aanroeper zorgt dat het pad in de repository ligt.
	IgnoreRevsFile string
	// ClearIgnoreRevs slaat niets over, ook niet de commits uit blame.ignoreRevsFile in de
	// config van de gebruiker. Alleen als IgnoreRevsFile leeg is.
	ClearIgnoreRevs bool
	Moves           BlameMoves
	// From en To beperken blame tot deze regels (-L From,To), vanaf 1. Nul is het hele bestand.
	From, To int
}

// Blame geeft per regel van path wie hem het laatst veranderde: op commit rev, of met een lege
// rev in de werkmap (met regels die nog niet gecommit zijn).
func (r *Runner) Blame(ctx context.Context, root, path, rev string) ([]BlameLine, []BlameCommit, error) {
	return r.BlameWith(ctx, root, path, rev, BlameOptions{})
}

// BlameWith is Blame met keuzes: commits overslaan en verplaatste regels volgen.
func (r *Runner) BlameWith(ctx context.Context, root, path, rev string, opts BlameOptions) ([]BlameLine, []BlameCommit, error) {
	// --no-textconv: zonder start git een diff.<driver>.textconv uit de config van de repository.
	args := []string{"blame", "--porcelain", "--no-textconv"}
	switch opts.Moves {
	case BlameMovesOff:
	case BlameMovesFile:
		args = append(args, "-M")
	case BlameMovesFiles:
		args = append(args, "-C")
	default:
		return nil, nil, fmt.Errorf("git blame: unknown moves option %q", opts.Moves)
	}
	switch {
	case opts.IgnoreRevsFile != "":
		args = append(args, "--ignore-revs-file="+opts.IgnoreRevsFile)
	case opts.ClearIgnoreRevs:
		// Een lege naam leegt de lijst, ook wat blame.ignoreRevsFile erin zette.
		args = append(args, "--ignore-revs-file=")
	}
	if opts.From > 0 && opts.To >= opts.From {
		args = append(args, "-L", strconv.Itoa(opts.From)+","+strconv.Itoa(opts.To))
	}
	if rev != "" {
		if !ValidHash(rev) {
			return nil, nil, ErrInvalidRevision
		}
		args = append(args, rev)
	}
	args = append(args, "--", path)

	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return nil, nil, err
	}

	return parseBlame(out)
}

// parseBlame leest `git blame --porcelain`: per regel een kop "<hash> <oud> <nieuw> [<aantal>]",
// bij de eerste keer dat een commit voorkomt de gegevens ervan, en dan de regel zelf na een tab.
//
// Het pad in de commit ("filename") staat bij de eerste reeks regels van een commit, en bij elke
// reeks als de commit regels uit meer dan één pad heeft (met -C). "previous <hash> <pad>" staat
// alleen bij de eerste keer, vóór "filename": dat pad in de ouder hoort bij dát pad.
func parseBlame(out []byte) ([]BlameLine, []BlameCommit, error) {
	var (
		lines   []BlameLine
		commits []BlameCommit
		seen    = map[string]int{}
		current string
		orig    int
		final   int
		// filename is het pad van de huidige reeks in zijn commit; paths het laatste per commit.
		filename string
		paths    = map[string]string{}
		// previousPaths is het pad in de ouder, per commit en pad in die commit; pending is het
		// pad uit "previous" tot "filename" zegt bij welk pad het hoort.
		previousPaths = map[[2]string]string{}
		pending       string
	)

	for _, raw := range bytes.Split(out, []byte{'\n'}) {
		if len(raw) == 0 {
			continue
		}

		if raw[0] == '\t' {
			if bytes.IndexByte(raw, 0) >= 0 {
				return nil, nil, ErrBlameBinary
			}
			if len(lines) >= maxBlameLines {
				return nil, nil, ErrBlameTooLarge
			}
			text := strings.TrimSuffix(string(raw[1:]), "\r")
			previousPath, ok := previousPaths[[2]string{current, filename}]
			if !ok {
				// Een tweede pad van dezelfde commit (met -C): in de ouder heet het vast net zo.
				previousPath = filename
			}
			lines = append(lines, BlameLine{
				Commit: current, Line: final, Text: text, OrigLine: orig, OrigPath: filename, PreviousPath: previousPath,
			})

			continue
		}

		key, value, _ := strings.Cut(string(raw), " ")

		if ValidHash(key) && (len(key) == 40 || len(key) == 64) {
			fields := strings.Fields(value)
			if len(fields) < 2 {
				return nil, nil, fmt.Errorf("git blame: unexpected header %q", raw)
			}
			o, err1 := strconv.Atoi(fields[0])
			n, err2 := strconv.Atoi(fields[1])
			if err1 != nil || err2 != nil {
				return nil, nil, fmt.Errorf("git blame: unexpected header %q", raw)
			}
			current, orig, final = key, o, n
			filename, pending = paths[key], ""
			if _, ok := seen[key]; !ok {
				seen[key] = len(commits)
				commits = append(commits, BlameCommit{Hash: key})
			}

			continue
		}

		// Een eigenschap hoort bij de commit van de kop erboven; zonder kop is de uitvoer niet van git blame.
		index, known := seen[current]
		if !known {
			return nil, nil, fmt.Errorf("git blame: a line before the first header: %q", raw)
		}
		commit := &commits[index]
		switch key {
		case "author":
			commit.AuthorName = value
		case "author-mail":
			commit.AuthorEmail = strings.Trim(value, "<>")
		case "author-time":
			if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
				commit.AuthorTime = time.Unix(seconds, 0)
			}
		case "summary":
			commit.Summary = value
		case "previous":
			hash, path, _ := strings.Cut(value, " ")
			commit.Previous, pending = hash, unquote(path)
		case "filename":
			filename = unquote(value)
			paths[current] = filename
			if pending != "" {
				previousPaths[[2]string{current, filename}] = pending
				pending = ""
			}
		}
	}

	return lines, commits, nil
}

// IsFileAtHead zegt of path in HEAD een bestand is (geen map, en niet afwezig).
func (r *Runner) IsFileAtHead(ctx context.Context, root, path string) bool {
	out, err := r.Read(ctx, root, "cat-file", "-t", "--end-of-options", "HEAD:"+path)

	return err == nil && strings.TrimSpace(string(out)) == "blob"
}
