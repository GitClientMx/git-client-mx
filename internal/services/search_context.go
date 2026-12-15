package services

import (
	"bufio"
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/textutil"
)

const (
	// searchContextLines is hoeveel regels SearchService.Context voor en na de treffer geeft.
	searchContextLines = 10
	// maxContextLineBytes is hoe lang één regel mag zijn die bufio leest; een langere (een gebundeld bestand) stopt het lezen.
	maxContextLineBytes = 1 << 20
)

// ContextLine is een regel uit een bestand, met zijn nummer (vanaf 1).
type ContextLine struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

// LineChange is de commit die een regel het laatst veranderde.
type LineChange struct {
	Hash    string    `json:"hash"`
	Author  string    `json:"author"`
	When    time.Time `json:"when"`
	Summary string    `json:"summary"`
}

// SearchContext is een treffer in zijn bestand: de regels eromheen, en wie de regel het laatst veranderde.
type SearchContext struct {
	Lines []ContextLine `json:"lines"`
	// Last is de commit die de regel het laatst veranderde; nil als de regel nog niet gecommit is (Uncommitted) of als
	// git het niet kon zeggen.
	Last        *LineChange `json:"last"`
	Uncommitted bool        `json:"uncommitted"`
}

// Context geeft de regels rond regel line van path in de werkmap van repository, met wie die regel het laatst
// veranderde (git blame -L). repository is root zelf of een repository waar Files met All in zoekt: een andere open
// of een recente. Alleen lezen.
func (s *SearchService) Context(ctx context.Context, root, repository, path string, line int) (SearchContext, error) {
	if err := s.workspace.require(root); err != nil {
		return SearchContext{}, err
	}
	if err := validPath(path); err != nil {
		return SearchContext{}, err
	}
	if line < 1 {
		return SearchContext{}, invalidArgument("invalid line")
	}
	if !s.searchable(root, repository) {
		return SearchContext{}, invalidArgument("not a repository to search: " + repository)
	}

	full, err := joinReadable(repository, path)
	if err != nil {
		return SearchContext{}, err
	}
	lines, err := readAround(full, line)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return SearchContext{}, &Error{Code: CodeNotFound, Detail: path}
	case err != nil:
		return SearchContext{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	result := SearchContext{Lines: lines}
	blamed, commits, err := s.workspace.git.BlameWith(ctx, repository, path, "", git.BlameOptions{From: line, To: line})
	if err != nil || len(blamed) == 0 {
		// Zonder blame is de rest nog bruikbaar: de regels staan er.
		return result, nil
	}
	if blamed[0].Commit == git.UncommittedHash {
		result.Uncommitted = true

		return result, nil
	}
	for _, commit := range commits {
		if commit.Hash == blamed[0].Commit {
			result.Last = &LineChange{Hash: commit.Hash, Author: commit.AuthorName, When: commit.AuthorTime, Summary: commit.Summary}
		}
	}

	return result, nil
}

// searchable zegt of repository een repository is waarin Files vanuit root zoekt.
func (s *SearchService) searchable(root, repository string) bool {
	for _, target := range s.targets(root) {
		if pathKey(target.path) == pathKey(repository) {
			return true
		}
	}

	return false
}

// readAround leest searchContextLines regels voor en na line van file; minder aan het begin of eind van het
// bestand. Een regel langer dan maxMatchText wordt ingekort.
func readAround(file string, line int) ([]ContextLine, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), maxContextLineBytes)
	lines := []ContextLine{}
	for n := 1; scanner.Scan(); n++ {
		if n < line-searchContextLines {
			continue
		}
		if n > line+searchContextLines {
			break
		}
		lines = append(lines, ContextLine{Line: n, Text: textutil.Clip(strings.ToValidUTF8(strings.TrimRight(scanner.Text(), "\r"), "�"), maxMatchText)})
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, bufio.ErrTooLong) {
		return nil, err
	}

	return lines, nil
}
