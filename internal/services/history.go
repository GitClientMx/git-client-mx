package services

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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
	// Content zoekt in de wijzigingen zelf, zonder onderscheid in hoofdletters: commits waarin
	// de tekst erbij kwam of verdween (git log -S). Met ContentRegex is het een reguliere expressie
	// en telt elke commit die een regel toevoegde of weghaalde die erop past (git log -G).
	Content      string `json:"content"`
	ContentRegex bool   `json:"contentRegex"`
	// HiddenRefs zijn volledige namen van branches ("refs/heads/x" of "refs/remotes/origin/x") die niet als
	// startpunt van git log meegaan, bij All. Een commit die ook op een zichtbare branch zit, blijft staan. De
	// branch waar HEAD op staat gaat altijd mee.
	HiddenRefs []string `json:"hiddenRefs"`
	// PinnedRefs zijn volledige namen van branches die hun baan links in de graph houden, de eerste het meest links.
	PinnedRefs []string `json:"pinnedRefs"`
	// OnlyRefs zijn volledige namen van branches die samen met HEAD en de tags als enige startpunt dienen, bij All; leeg: alle
	// branches (min HiddenRefs). Dit is "Show only this", dat bij veel branches niet als lijst van verborgen refs past.
	OnlyRefs []string `json:"onlyRefs"`
}

// maxViewRefs is hoeveel verborgen of vastgepinde refs een zoekopdracht hoogstens heeft, en maxOnlyRefs hoeveel branches "alleen".
const (
	maxViewRefs = 500
	maxOnlyRefs = 20
)

// options zijn de opties voor git log bij deze zoekopdracht.
func (q HistoryQuery) options() git.LogOptions {
	return git.LogOptions{All: q.All, Grep: q.Text, Author: q.Author, Path: q.Path, Content: q.Content, ContentRegex: q.ContentRegex, Hidden: q.HiddenRefs, Only: q.OnlyRefs}
}

// same zegt of q en other dezelfde commits en dezelfde graph geven. Een struct met lijsten is niet met == te vergelijken.
func (q HistoryQuery) same(other HistoryQuery) bool {
	return q.All == other.All && q.Text == other.Text && q.Author == other.Author && q.Path == other.Path &&
		q.Content == other.Content && q.ContentRegex == other.ContentRegex &&
		slices.Equal(q.HiddenRefs, other.HiddenRefs) && slices.Equal(q.PinnedRefs, other.PinnedRefs) && slices.Equal(q.OnlyRefs, other.OnlyRefs)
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
	// Origin is de herkomst als de commit in een agent-worktree ontstond (zie provenance.go); nil als er geen is.
	Origin *Origin `json:"origin"`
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
	// Lines zijn de regels erbij en eraf, voor de staafjes in de bestandenlijst; nil bij een
	// binair bestand, of als git ze niet kon tellen.
	Lines *LineCount `json:"lines"`
}

// LineCount is hoeveel regels er in een bestand bij kwamen en af gingen.
type LineCount struct {
	Added   int `json:"added"`
	Deleted int `json:"deleted"`
}

// linesOf zoekt de regels van een bestand op in de telling van git; nil als die er niet is of
// het bestand binair is.
func linesOf(stats map[string]git.LineStat, path string) *LineCount {
	stat, ok := stats[path]
	if !ok || stat.Binary {
		return nil
	}

	return &LineCount{Added: stat.Added, Deleted: stat.Deleted}
}

// toCommitFile zet een bestand van git om, met zijn regels uit stats (mag nil zijn).
func toCommitFile(f git.CommitFile, stats map[string]git.LineStat) CommitFile {
	return CommitFile{Path: f.Path, OrigPath: f.OrigPath, Change: ChangeKind(f.Change), Lines: linesOf(stats, f.Path)}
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
	// Origin is de herkomst als de commit in een agent-worktree ontstond (zie provenance.go); nil als er geen is.
	Origin *Origin `json:"origin"`
}

// HistoryService toont de geschiedenis van een repository.
type HistoryService struct {
	workspace *Workspace

	// mu houdt de aanroepen van Log op volgorde: een pagina bouwt voort op de graph van de vorige.
	mu       sync.Mutex
	sessions map[string]*logSession

	// searchMu beschermt searches; een zoekopdracht in de wijzigingen houdt hem niet vast terwijl
	// git zoekt (dat doet de eigen mutex van de zoeksessie).
	searchMu sync.Mutex
	searches map[string]*searchSession
	// lineFound telt per repository de commits die de laatste LineHistory al vond; onder searchMu.
	lineFound map[string]*atomic.Int64
	// scanChunk is het aantal commits per stap; alleen de tests kiezen een ander getal.
	scanChunk int

	// views bewaart de verborgen en vastgepinde branches (zie KeepGraphViewIn); viewMu houdt de keuze ervan bij elkaar.
	views  GraphViews
	viewMu sync.Mutex
}

// logSession onthoudt waar de vorige pagina ophield, met de graph-toestand van dat moment.
type logSession struct {
	query HistoryQuery
	next  int
	graph git.Graph
}

// NewHistoryService maakt een HistoryService.
func NewHistoryService(workspace *Workspace) *HistoryService {
	return &HistoryService{workspace: workspace, sessions: map[string]*logSession{}, searches: map[string]*searchSession{}, lineFound: map[string]*atomic.Int64{}, scanChunk: defaultScanChunk, views: &memoryGraphViews{}}
}

// Log geeft limit commits vanaf offset. Pagina's na elkaar opvragen (offset 0, dan waar de vorige
// ophield) is snel; een andere offset rekent de graph vanaf het begin opnieuw uit. Afbreken kan
// via ctx (in de frontend: de promise annuleren); dat stopt ook git.
func (s *HistoryService) Log(ctx context.Context, root string, query HistoryQuery, offset, limit int) (LogPage, error) {
	if err := checkLog(s.workspace, root, query, offset, limit); err != nil {
		return LogPage{}, err
	}

	opt := query.options()

	// Een gefilterde historie heeft geen graph, dus niets om op voort te bouwen: geen sessie, en
	// niet wachten op een andere aanroep. Zoeken in de wijzigingen kan minuten duren, en Historie
	// van een andere repository moet intussen gewoon laden.
	if opt.Filtered() {
		// Zoeken in de wijzigingen gaat in stappen, zodat een volgende pagina verder zoekt waar de
		// vorige ophield. Alleen de historie van één bestand over hernoemingen heen (--follow) kan
		// dat niet: die gaat met --skip, vanaf het begin.
		if opt.Content != "" && !s.workspace.git.FollowsRenames(ctx, root, opt) {
			return s.scanPage(ctx, root, query, offset, limit)
		}

		// Zonder stappen is er geen voortgang; wat er van een eerdere zoekopdracht was, klopt niet meer.
		if opt.Content != "" {
			s.searchMu.Lock()
			delete(s.searches, root)
			s.searchMu.Unlock()
		}

		return s.commits(ctx, root, opt, offset, limit)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	session := s.sessions[root]
	if session == nil || !session.query.same(query) || session.next != offset {
		session = &logSession{query: query}
		session.graph.Pin(s.pinnedTips(ctx, root, query))
		s.sessions[root] = session

		// Midden in de historie beginnen: de graph moet eerst door alles ervoor.
		if offset > 0 {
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

	page := LogPage{HasMore: len(commits) > limit, Graph: true, Entries: make([]LogEntry, 0, min(len(commits), limit))}
	for _, c := range commits[:min(len(commits), limit)] {
		entry := toLogEntry(c)
		entry.Graph = toGraphRow(session.graph.Next(c.Hash, c.Parents))
		page.Entries = append(page.Entries, entry)
	}
	session.next = offset + len(page.Entries)
	s.workspace.tagOrigins(ctx, root, &page)

	return page, nil
}

// pinnedTips zijn de commits waar de vastgepinde branches van query nu op staan, in dezelfde volgorde. Een branch die
// niet meer bestaat, slaat hij over.
func (s *HistoryService) pinnedTips(ctx context.Context, root string, query HistoryQuery) []string {
	tips := make([]string, 0, len(query.PinnedRefs))
	for _, ref := range query.PinnedRefs {
		// Een verborgen branch hoeft geen baan vrij te houden.
		if slices.Contains(query.HiddenRefs, ref) {
			continue
		}
		if hash, err := s.workspace.git.ResolveCommit(ctx, root, ref); err == nil {
			tips = append(tips, hash)
		}
	}

	return tips
}

// Commits geeft limit commits vanaf offset, zonder graph. Voor de MCP-server: anders dan Log raakt
// het de sessie van de GUI niet, zodat de volgende pagina daar niet opnieuw hoeft te rekenen.
func (s *HistoryService) Commits(ctx context.Context, root string, query HistoryQuery, offset, limit int) (LogPage, error) {
	if err := checkLog(s.workspace, root, query, offset, limit); err != nil {
		return LogPage{}, err
	}

	return s.commits(ctx, root, query.options(), offset, limit)
}

// ContentMatches geeft de paden van de bestanden in commit hash waarvan de wijziging past bij
// content, zoals Log zoekt met HistoryQuery.Content en ContentRegex. Voor de details van een
// gevonden commit: welke bestanden de treffer hebben.
func (s *HistoryService) ContentMatches(ctx context.Context, root, hash, content string, regex bool) ([]string, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}
	if content == "" {
		return []string{}, nil
	}
	if err := validSearchText(content); err != nil {
		return nil, err
	}

	parents, err := s.workspace.git.Parents(ctx, root, hash)
	if err != nil {
		return nil, toError(err)
	}

	paths, err := s.workspace.git.ContentFiles(ctx, root, hash, parents, content, regex)
	if err != nil {
		return nil, toError(err)
	}

	return nonNil(paths), nil
}

// commits is een pagina zonder graph, zonder sessie.
func (s *HistoryService) commits(ctx context.Context, root string, opt git.LogOptions, offset, limit int) (LogPage, error) {
	// Eén extra, om te weten of er meer is.
	opt.Skip, opt.Limit = offset, limit+1
	commits, err := s.workspace.git.Log(ctx, root, opt)
	if err != nil {
		return LogPage{}, toError(err)
	}

	page := LogPage{HasMore: len(commits) > limit, Entries: make([]LogEntry, 0, min(len(commits), limit))}
	for _, c := range commits[:min(len(commits), limit)] {
		page.Entries = append(page.Entries, toLogEntry(c))
	}
	s.workspace.tagOrigins(ctx, root, &page)

	return page, nil
}

// checkLog controleert de argumenten van Log en Commits.
func checkLog(workspace *Workspace, root string, query HistoryQuery, offset, limit int) error {
	if err := workspace.require(root); err != nil {
		return err
	}
	if err := validQuery(query); err != nil {
		return err
	}
	if offset < 0 || limit < 1 || limit > MaxLogLimit {
		return invalidArgument("offset or limit out of range")
	}

	return nil
}

// toLogEntry is een commit uit de log, nog zonder graph.
func toLogEntry(c git.Commit) LogEntry {
	return LogEntry{
		Hash:        c.Hash,
		Parents:     nonNil(c.Parents),
		AuthorName:  c.AuthorName,
		AuthorEmail: c.AuthorEmail,
		AuthorTime:  c.AuthorTime,
		Subject:     c.Subject,
		Refs:        toRefs(c.Refs),
		Graph:       GraphRow{Edges: []GraphEdge{}},
	}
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

	// De regels per bestand tellen naast de lijst; lukt dat niet, dan zijn er alleen geen staafjes.
	counted := make(chan map[string]git.LineStat, 1)
	go func() {
		stats, _ := s.workspace.git.CommitFileStats(ctx, root, c.Hash, c.Parents)
		counted <- stats
	}()

	files, err := s.workspace.git.CommitFiles(ctx, root, c.Hash, c.Parents)
	if err != nil {
		return CommitDetails{}, toError(err)
	}
	stats := <-counted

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
		result.Files = append(result.Files, toCommitFile(f, stats))
	}
	result.Intent = s.workspace.intents(ctx, root, []string{c.Hash})[c.Hash]
	if origin, ok := s.workspace.originsOf(ctx, root, []string{c.Hash})[c.Hash]; ok {
		result.Origin = &origin
	}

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

// validQuery controleert de zoektermen. Ze gaan als één argument naar git ("--grep=...",
// "-S..."), dus een optie kunnen ze niet worden; een NUL zou het argument wel afkappen.
func validQuery(q HistoryQuery) error {
	for _, text := range []string{q.Text, q.Author, q.Content} {
		if err := validSearchText(text); err != nil {
			return err
		}
	}
	if err := validViewRefs(q.HiddenRefs, q.PinnedRefs, q.OnlyRefs); err != nil {
		return err
	}
	if q.Path != "" {
		return validPath(q.Path)
	}

	return nil
}

// validViewRefs controleert de verborgen, vastgepinde en enige branches: volledige namen van branches, in beperkte aantallen.
func validViewRefs(hidden, pinned, only []string) error {
	if len(hidden) > maxViewRefs || len(pinned) > maxViewRefs || len(only) > maxOnlyRefs {
		return invalidArgument("too many hidden, pinned or shown branches")
	}
	for _, refs := range [][]string{hidden, pinned, only} {
		for _, ref := range refs {
			if !git.ValidBranchRef(ref) {
				return invalidArgument("invalid branch name")
			}
		}
	}

	return nil
}

func validSearchText(text string) error {
	if strings.ContainsRune(text, 0) || len(text) > 500 {
		return invalidArgument("invalid search text")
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
