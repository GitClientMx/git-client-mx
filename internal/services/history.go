package services

import (
	"context"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/git"
)

// MaxLogLimit is de grootste pagina die Log geeft.
const MaxLogLimit = 1000

// HistoryQuery bepaalt welke commits de historie toont.
type HistoryQuery struct {
	// All toont alle branches, remotes en tags in plaats van alleen HEAD.
	All bool `json:"all"`
	// Text zoekt letterlijk in het commitbericht, Author in naam en e-mail van de auteur.
	Text   string `json:"text"`
	Author string `json:"author"`
	// Path beperkt de historie tot commits die dit bestand of deze map raken.
	Path string `json:"path"`
}

// RefKind is het soort ref dat naar een commit wijst.
type RefKind string

// De soorten refs.
const (
	RefHead   RefKind = "head"
	RefBranch RefKind = "branch"
	RefRemote RefKind = "remote"
	RefTag    RefKind = "tag"
)

// Ref is een branch, tag of losgekoppelde HEAD.
type Ref struct {
	Name string  `json:"name"`
	Kind RefKind `json:"kind"`
	// Current betekent dat HEAD naar deze branch wijst.
	Current bool `json:"current"`
}

// EdgeKind zegt welk deel van een rij een lijn in de graph beslaat.
type EdgeKind string

// De soorten lijnen.
const (
	// EdgeThrough loopt over de hele rij rechtdoor.
	EdgeThrough EdgeKind = "through"
	// EdgeTop loopt van de bovenkant van baan From naar de commit in baan To.
	EdgeTop EdgeKind = "top"
	// EdgeBottom loopt van de commit in baan From naar de onderkant van baan To.
	EdgeBottom EdgeKind = "bottom"
)

// GraphEdge is één lijn in een rij van de graph.
type GraphEdge struct {
	From  int      `json:"from"`
	To    int      `json:"to"`
	Kind  EdgeKind `json:"kind"`
	Color int      `json:"color"`
}

// GraphRow is het deel van de graph bij één commit.
type GraphRow struct {
	Column int         `json:"column"`
	Color  int         `json:"color"`
	Width  int         `json:"width"`
	Edges  []GraphEdge `json:"edges"`
}

// LogEntry is één commit in de historie.
type LogEntry struct {
	Hash        string    `json:"hash"`
	Parents     []string  `json:"parents"`
	AuthorName  string    `json:"authorName"`
	AuthorEmail string    `json:"authorEmail"`
	AuthorTime  time.Time `json:"authorTime"`
	Subject     string    `json:"subject"`
	Refs        []Ref     `json:"refs"`
	// Graph is leeg als de pagina geen graph heeft (zie LogPage.Graph).
	Graph GraphRow `json:"graph"`
}

// LogPage is een stuk van de historie.
type LogPage struct {
	Entries []LogEntry `json:"entries"`
	HasMore bool       `json:"hasMore"`
	// Graph is onwaar bij een gefilterde historie: daar ontbreken commits, en een graph zou
	// lijnen trekken die niet kloppen.
	Graph bool `json:"graph"`
}

// CommitFile is een bestand dat een commit wijzigt.
type CommitFile struct {
	Path     string     `json:"path"`
	OrigPath string     `json:"origPath"`
	Change   ChangeKind `json:"change"`
}

// CommitDetails is één commit met volledig bericht en gewijzigde bestanden.
type CommitDetails struct {
	Hash           string       `json:"hash"`
	Parents        []string     `json:"parents"`
	AuthorName     string       `json:"authorName"`
	AuthorEmail    string       `json:"authorEmail"`
	AuthorTime     time.Time    `json:"authorTime"`
	CommitterName  string       `json:"committerName"`
	CommitterEmail string       `json:"committerEmail"`
	CommitTime     time.Time    `json:"commitTime"`
	Subject        string       `json:"subject"`
	Body           string       `json:"body"`
	Refs           []Ref        `json:"refs"`
	Files          []CommitFile `json:"files"`
	// Intent is de vraag waarop een agent deze commit schreef (record_intent); leeg als er geen is.
	Intent string `json:"intent"`
}

// HistoryService toont de geschiedenis van een repository.
type HistoryService struct {
	workspace *Workspace

	// mu houdt de aanroepen van Log op volgorde: een pagina bouwt voort op de graph van de vorige.
	mu       sync.Mutex
	sessions map[string]*logSession
}

// logSession onthoudt waar de vorige pagina ophield, met de graph-toestand van dat moment.
type logSession struct {
	query HistoryQuery
	next  int
	graph git.Graph
}

// NewHistoryService maakt een HistoryService.
func NewHistoryService(workspace *Workspace) *HistoryService {
	return &HistoryService{workspace: workspace, sessions: map[string]*logSession{}}
}

// Log geeft limit commits vanaf offset. Pagina's na elkaar opvragen (offset 0, dan waar de vorige
// ophield) is snel; een andere offset rekent de graph vanaf het begin opnieuw uit.
func (s *HistoryService) Log(ctx context.Context, root string, query HistoryQuery, offset, limit int) (LogPage, error) {
	if err := s.workspace.require(root); err != nil {
		return LogPage{}, err
	}
	if err := validQuery(query); err != nil {
		return LogPage{}, err
	}
	if offset < 0 || limit < 1 || limit > MaxLogLimit {
		return LogPage{}, invalidArgument("offset or limit out of range")
	}

	opt := git.LogOptions{All: query.All, Grep: query.Text, Author: query.Author, Path: query.Path}
	withGraph := !opt.Filtered()

	s.mu.Lock()
	defer s.mu.Unlock()

	session := s.sessions[root]
	if session == nil || session.query != query || session.next != offset {
		session = &logSession{query: query}
		s.sessions[root] = session

		// Midden in de historie beginnen: de graph moet eerst door alles ervoor.
		if offset > 0 && withGraph {
			opt.Limit = offset
			earlier, err := s.workspace.git.Log(ctx, root, opt)
			if err != nil {
				return LogPage{}, s.fail(root, err)
			}
			for _, c := range earlier {
				session.graph.Next(c.Hash, c.Parents)
			}
		}
		session.next = offset
	}

	// Eén extra, om te weten of er meer is.
	opt.Skip, opt.Limit = offset, limit+1
	commits, err := s.workspace.git.Log(ctx, root, opt)
	if err != nil {
		return LogPage{}, s.fail(root, err)
	}

	page := LogPage{HasMore: len(commits) > limit, Graph: withGraph, Entries: make([]LogEntry, 0, min(len(commits), limit))}
	for _, c := range commits[:min(len(commits), limit)] {
		entry := LogEntry{
			Hash:        c.Hash,
			Parents:     nonNil(c.Parents),
			AuthorName:  c.AuthorName,
			AuthorEmail: c.AuthorEmail,
			AuthorTime:  c.AuthorTime,
			Subject:     c.Subject,
			Refs:        toRefs(c.Refs),
			Graph:       GraphRow{Edges: []GraphEdge{}},
		}
		if withGraph {
			entry.Graph = toGraphRow(session.graph.Next(c.Hash, c.Parents))
		}
		page.Entries = append(page.Entries, entry)
	}
	session.next = offset + len(page.Entries)

	return page, nil
}

// Commits geeft limit commits vanaf offset, zonder graph. Voor de MCP-server: anders dan Log raakt
// het de sessie van de GUI niet, zodat de volgende pagina daar niet opnieuw hoeft te rekenen.
func (s *HistoryService) Commits(ctx context.Context, root string, query HistoryQuery, offset, limit int) (LogPage, error) {
	if err := s.workspace.require(root); err != nil {
		return LogPage{}, err
	}
	if err := validQuery(query); err != nil {
		return LogPage{}, err
	}
	if offset < 0 || limit < 1 || limit > MaxLogLimit {
		return LogPage{}, invalidArgument("offset or limit out of range")
	}

	opt := git.LogOptions{All: query.All, Grep: query.Text, Author: query.Author, Path: query.Path, Skip: offset, Limit: limit + 1}
	commits, err := s.workspace.git.Log(ctx, root, opt)
	if err != nil {
		return LogPage{}, toError(err)
	}

	page := LogPage{HasMore: len(commits) > limit, Entries: make([]LogEntry, 0, min(len(commits), limit))}
	for _, c := range commits[:min(len(commits), limit)] {
		page.Entries = append(page.Entries, LogEntry{
			Hash:        c.Hash,
			Parents:     nonNil(c.Parents),
			AuthorName:  c.AuthorName,
			AuthorEmail: c.AuthorEmail,
			AuthorTime:  c.AuthorTime,
			Subject:     c.Subject,
			Refs:        toRefs(c.Refs),
			Graph:       GraphRow{Edges: []GraphEdge{}},
		})
	}

	return page, nil
}

// fail vergeet de sessie, zodat een volgende aanroep niet voortbouwt op een halve graph.
func (s *HistoryService) fail(root string, err error) error {
	delete(s.sessions, root)

	return toError(err)
}

// Commit geeft een commit met volledig bericht en de bestanden die hij wijzigt.
func (s *HistoryService) Commit(ctx context.Context, root, hash string) (CommitDetails, error) {
	if err := s.workspace.require(root); err != nil {
		return CommitDetails{}, err
	}

	c, err := s.workspace.git.CommitDetails(ctx, root, hash)
	if err != nil {
		return CommitDetails{}, toError(err)
	}

	files, err := s.workspace.git.CommitFiles(ctx, root, c.Hash, c.Parents)
	if err != nil {
		return CommitDetails{}, toError(err)
	}

	result := CommitDetails{
		Hash:           c.Hash,
		Parents:        nonNil(c.Parents),
		AuthorName:     c.AuthorName,
		AuthorEmail:    c.AuthorEmail,
		AuthorTime:     c.AuthorTime,
		CommitterName:  c.CommitterName,
		CommitterEmail: c.CommitterEmail,
		CommitTime:     c.CommitTime,
		Subject:        c.Subject,
		Body:           c.Body,
		Refs:           toRefs(c.Refs),
		Files:          make([]CommitFile, 0, len(files)),
	}
	for _, f := range files {
		result.Files = append(result.Files, CommitFile{Path: f.Path, OrigPath: f.OrigPath, Change: ChangeKind(f.Change)})
	}
	result.Intent = s.workspace.intents(ctx, root, []string{c.Hash})[c.Hash]

	return result, nil
}

// CommitDiff geeft de diff van één bestand in een commit, ten opzichte van de eerste ouder; met
// ignoreWhitespace zonder verschillen in witruimte.
func (s *HistoryService) CommitDiff(ctx context.Context, root, hash, path, origPath string, ignoreWhitespace bool) (FileDiff, error) {
	if err := s.workspace.require(root); err != nil {
		return FileDiff{}, err
	}
	if err := validPath(path); err != nil {
		return FileDiff{}, err
	}
	if origPath != "" {
		if err := validPath(origPath); err != nil {
			return FileDiff{}, err
		}
	}

	parents, err := s.workspace.git.Parents(ctx, root, hash)
	if err != nil {
		return FileDiff{}, toError(err)
	}

	diff, err := s.workspace.git.CommitDiffWith(ctx, root, hash, parents, path, origPath, git.DiffOptions{IgnoreWhitespace: ignoreWhitespace})
	if err != nil {
		return FileDiff{}, toError(err)
	}

	return toFileDiff(diff), nil
}

// validQuery controleert de zoektermen. Ze gaan als één argument naar git ("--grep=..."), dus een
// optie kunnen ze niet worden; een NUL zou het argument wel afkappen.
func validQuery(q HistoryQuery) error {
	for _, text := range []string{q.Text, q.Author} {
		if strings.ContainsRune(text, 0) || len(text) > 500 {
			return invalidArgument("invalid search text")
		}
	}
	if q.Path != "" {
		return validPath(q.Path)
	}

	return nil
}

func toRefs(refs []git.Ref) []Ref {
	result := make([]Ref, 0, len(refs))
	for _, r := range refs {
		result = append(result, Ref{Name: r.Name, Kind: RefKind(r.Kind), Current: r.Current})
	}

	return result
}

func toGraphRow(row git.GraphRow) GraphRow {
	edges := make([]GraphEdge, 0, len(row.Edges))
	for _, e := range row.Edges {
		edges = append(edges, GraphEdge{From: e.From, To: e.To, Kind: EdgeKind(e.Kind), Color: e.Color})
	}

	return GraphRow{Column: row.Column, Color: row.Color, Width: row.Width, Edges: edges}
}

func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}

	return list
}
