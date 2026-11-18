package services

import (
	"context"
	"errors"
	"time"

	"git-client-mx/internal/git"
)

// BlameLine is één regel van een bestand met de commit die hem het laatst veranderde. Commit is
// git.UncommittedHash voor een regel die nog niet gecommit is.
type BlameLine struct {
	Commit string `json:"commit"`
	Line   int    `json:"line"`
	Text   string `json:"text"`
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
}

// Blame is een bestand per regel, met de commits die erin voorkomen.
type Blame struct {
	Path string `json:"path"`
	// Rev is de commit waarop gekeken is; leeg voor de werkmap.
	Rev     string        `json:"rev"`
	Lines   []BlameLine   `json:"lines"`
	Commits []BlameCommit `json:"commits"`
}

// Blame geeft per regel van path wie hem het laatst veranderde: op commit rev, of met een lege
// rev in de werkmap. Een binair of heel groot bestand geeft unsupported (detail binary of
// too_large).
func (s *HistoryService) Blame(ctx context.Context, root, path, rev string) (Blame, error) {
	if err := s.workspace.require(root); err != nil {
		return Blame{}, err
	}
	if err := validPath(path); err != nil {
		return Blame{}, err
	}
	if rev != "" && !git.ValidHash(rev) {
		return Blame{}, invalidArgument("invalid revision")
	}

	lines, commits, err := s.workspace.git.Blame(ctx, root, path, rev)
	switch {
	case errors.Is(err, git.ErrBlameBinary):
		return Blame{}, &Error{Code: CodeUnsupported, Detail: "binary"}
	case errors.Is(err, git.ErrBlameTooLarge):
		return Blame{}, &Error{Code: CodeUnsupported, Detail: "too_large"}
	case err != nil:
		return Blame{}, toError(err)
	}

	result := Blame{Path: path, Rev: rev, Lines: make([]BlameLine, 0, len(lines)), Commits: make([]BlameCommit, 0, len(commits))}
	for _, line := range lines {
		result.Lines = append(result.Lines, BlameLine{Commit: line.Commit, Line: line.Line, Text: line.Text})
	}
	hashes := make([]string, 0, len(commits))
	for _, c := range commits {
		hashes = append(hashes, c.Hash)
	}
	intents := s.workspace.intents(ctx, root, hashes)
	for _, c := range commits {
		result.Commits = append(result.Commits, BlameCommit{
			Hash:        c.Hash,
			AuthorName:  c.AuthorName,
			AuthorEmail: c.AuthorEmail,
			AuthorTime:  c.AuthorTime,
			Summary:     c.Summary,
			Intent:      intents[c.Hash],
		})
	}

	return result, nil
}
