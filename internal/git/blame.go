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
}

// BlameCommit is een commit die in een blame voorkomt.
type BlameCommit struct {
	Hash        string
	AuthorName  string
	AuthorEmail string
	AuthorTime  time.Time
	Summary     string
}

// Blame geeft per regel van path wie hem het laatst veranderde: op commit rev, of met een lege
// rev in de werkmap (met regels die nog niet gecommit zijn).
func (r *Runner) Blame(ctx context.Context, root, path, rev string) ([]BlameLine, []BlameCommit, error) {
	args := []string{"blame", "--porcelain"}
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
func parseBlame(out []byte) ([]BlameLine, []BlameCommit, error) {
	var (
		lines   []BlameLine
		commits []BlameCommit
		seen    = map[string]int{}
		current string
		final   int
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
			lines = append(lines, BlameLine{Commit: current, Line: final, Text: text})

			continue
		}

		key, value, _ := strings.Cut(string(raw), " ")

		if ValidHash(key) && len(key) == 40 {
			fields := strings.Fields(value)
			if len(fields) < 2 {
				return nil, nil, fmt.Errorf("git blame: unexpected header %q", raw)
			}
			n, err := strconv.Atoi(fields[1])
			if err != nil {
				return nil, nil, fmt.Errorf("git blame: unexpected header %q", raw)
			}
			current, final = key, n
			if _, ok := seen[key]; !ok {
				seen[key] = len(commits)
				commits = append(commits, BlameCommit{Hash: key})
			}

			continue
		}

		commit := &commits[seen[current]]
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
		}
	}

	return lines, commits, nil
}

// IsFileAtHead zegt of path in HEAD een bestand is (geen map, en niet afwezig).
func (r *Runner) IsFileAtHead(ctx context.Context, root, path string) bool {
	out, err := r.Read(ctx, root, "cat-file", "-t", "--end-of-options", "HEAD:"+path)

	return err == nil && strings.TrimSpace(string(out)) == "blob"
}
