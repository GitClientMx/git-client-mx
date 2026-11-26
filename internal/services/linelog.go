package services

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"git-client-mx/internal/git"
)

// MaxLineCommits is het grootste aantal commits dat LineHistory geeft.
const MaxLineCommits = 100

// LineHistoryQuery zegt van welke regels de geschiedenis gevraagd wordt: een bereik, of een
// functie.
type LineHistoryQuery struct {
	Path string `json:"path"`
	// Rev is de commit (hash) of een refnaam waar de regelnummers op slaan en de geschiedenis
	// begint. Leeg is de werkmap: de regels worden omgerekend naar HEAD, en daar begint het.
	Rev string `json:"rev"`
	// Start en End zijn de regels, vanaf 1 en inclusief; niet gebruikt met Function.
	Start int `json:"start"`
	End   int `json:"end"`
	// Function is letterlijke tekst uit de kopregel van een functie: haar naam, of de hele regel.
	// Git volgt dan de functie die bij de eerste kopregel met die tekst begint (`-L :<functie>:`).
	Function string `json:"function"`
}

// LineSpan is een bereik van regels, vanaf 1 en inclusief.
type LineSpan struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// LineCommit is een commit die de regels veranderde.
type LineCommit struct {
	Hash        string    `json:"hash"`
	AuthorName  string    `json:"authorName"`
	AuthorEmail string    `json:"authorEmail"`
	AuthorTime  time.Time `json:"authorTime"`
	Subject     string    `json:"subject"`
	// Intent is de vraag waarop een agent deze commit schreef (record_intent); leeg als er geen is.
	Intent string `json:"intent"`
	// Diff is alleen het stuk van de diff van deze commit over de regels. Na een hernoeming
	// verschillen OldPath en NewPath.
	Diff FileDiff `json:"diff"`
}

// LineProgress is hoe ver een LineHistory is. Git weet vooraf niet hoeveel commits er komen, dus er
// is geen totaal: alleen wat er al gevonden is.
type LineProgress struct {
	// Found is het aantal commits dat git tot nu toe vond.
	Found int `json:"found"`
}

// LineHistory zijn de commits die een stel regels veranderden, de nieuwste eerst.
type LineHistory struct {
	// Start en End zijn de gevolgde regels in de commit waar de geschiedenis begint: bij de
	// werkmap omgerekend naar HEAD. 0 bij een functie.
	Start   int          `json:"start"`
	End     int          `json:"end"`
	Commits []LineCommit `json:"commits"`
	// More betekent dat er oudere commits zijn dan de MaxLineCommits die er staan.
	More bool `json:"more"`
	// Uncommitted betekent dat de regels alleen in de werkmap staan: ze hebben nog geen
	// geschiedenis.
	Uncommitted bool `json:"uncommitted"`
}

// IndexLinesAtHead rekent regels start tot en met end van path zoals ze in de index staan om naar
// de regels in HEAD waar ze vandaan komen. Dat is nodig voor een verwijderde regel in een ongestagede
// diff van een bestand met ook gestagede wijzigingen: haar oude kant is de index, en alleen HEAD heeft
// een geschiedenis. Is niets van het bereik uit HEAD (het is zelf gestaged), dan is de fout not_found.
func (s *HistoryService) IndexLinesAtHead(ctx context.Context, root, path string, start, end int) (LineSpan, error) {
	if err := s.workspace.require(root); err != nil {
		return LineSpan{}, err
	}
	if err := validPath(path); err != nil {
		return LineSpan{}, err
	}
	if start < 1 || end < start {
		return LineSpan{}, invalidArgument("invalid line range")
	}

	headStart, headEnd, ok, err := s.workspace.git.IndexLinesAtHead(ctx, root, path, start, end)
	if err != nil {
		return LineSpan{}, toError(err)
	}
	if !ok {
		return LineSpan{}, &Error{Code: CodeNotFound, Detail: "these lines were staged and have no history yet"}
	}

	return LineSpan{Start: headStart, End: headEnd}, nil
}

// LineHistoryProgress geeft hoeveel commits de laatste LineHistory van root tot nu toe vond. De
// frontend vraagt dit tijdens het zoeken, want git geeft geen totaal; 0 als er niets liep.
func (s *HistoryService) LineHistoryProgress(root string) LineProgress {
	s.searchMu.Lock()
	found := s.lineFound[root]
	s.searchMu.Unlock()

	if found == nil {
		return LineProgress{}
	}

	return LineProgress{Found: int(found.Load())}
}

// LineHistory geeft de commits die precies deze regels veranderden (`git log -L`), met per commit
// alleen dat stuk van de diff; hoogstens MaxLineCommits. Git volgt de regels over hernoemingen
// heen. Dat kan traag zijn: breek het af door de aanroep te annuleren.
//
// Fouten: invalid_argument bij een verkeerd bereik, pad of revisie; git_failed met de melding van
// git als de functie niet te vinden is, het bestand korter is, of het pad niet in de commit staat.
func (s *HistoryService) LineHistory(ctx context.Context, root string, query LineHistoryQuery) (LineHistory, error) {
	if err := s.workspace.require(root); err != nil {
		return LineHistory{}, err
	}
	if err := validPath(query.Path); err != nil {
		return LineHistory{}, err
	}
	if query.Rev != "" && !git.ValidRevision(query.Rev) {
		return LineHistory{}, invalidArgument("invalid revision")
	}

	lines := git.LineRange{Start: query.Start, End: query.End, Function: query.Function}
	if lines.Function != "" {
		lines.Start, lines.End = 0, 0
	} else if lines.Start < 1 || lines.End < lines.Start {
		return LineHistory{}, invalidArgument("invalid line range")
	}

	result := LineHistory{Commits: []LineCommit{}}
	rev := query.Rev
	if rev == "" {
		rev = "HEAD"
		born, err := s.workspace.git.HasHead(ctx, root)
		if err != nil {
			return LineHistory{}, toError(err)
		}
		if !born {
			result.Uncommitted = true

			return result, nil
		}
		if lines.Function == "" {
			start, end, ok, err := s.workspace.git.WorktreeLinesAtHead(ctx, root, query.Path, lines.Start, lines.End)
			if err != nil {
				return LineHistory{}, toError(err)
			}
			if !ok {
				result.Uncommitted = true

				return result, nil
			}
			lines.Start, lines.End = start, end
		}
	}
	result.Start, result.End = lines.Start, lines.End

	// Een nieuwe teller per aanroep: een afgebroken aanroep die nog even doortelt, raakt de nieuwe niet.
	found := &atomic.Int64{}
	s.searchMu.Lock()
	s.lineFound[root] = found
	s.searchMu.Unlock()

	// Eén meer dan de grens: zo is te zien of er meer zijn.
	commits, err := s.workspace.git.LineLogCounting(ctx, root, query.Path, rev, lines, MaxLineCommits+1, func(count int) { found.Store(int64(count)) })
	switch {
	case errors.Is(err, git.ErrInvalidLineRange):
		return LineHistory{}, invalidArgument("invalid line range")
	case err != nil:
		return LineHistory{}, toError(err)
	}
	if len(commits) > MaxLineCommits {
		commits, result.More = commits[:MaxLineCommits], true
	}

	hashes := make([]string, 0, len(commits))
	for _, c := range commits {
		hashes = append(hashes, c.Commit.Hash)
	}
	intents := s.workspace.intents(ctx, root, hashes)
	for _, c := range commits {
		result.Commits = append(result.Commits, LineCommit{
			Hash:        c.Commit.Hash,
			AuthorName:  c.Commit.AuthorName,
			AuthorEmail: c.Commit.AuthorEmail,
			AuthorTime:  c.Commit.AuthorTime,
			Subject:     c.Commit.Subject,
			Intent:      intents[c.Commit.Hash],
			Diff:        toFileDiff(c.Diff),
		})
	}

	return result, nil
}
