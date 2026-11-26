package services

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/git"
)

// Repository tour (ROADMAP 79, eerste stap): een kaart van de repository uit wat de geschiedenis zegt,
// zonder Claude. Per map commits, auteurs, laatste aanraking en hotspots (die komen uit de telling van
// 75, hier niet opnieuw gebouwd), en welke mappen samen veranderen. Het is een "map from history": het
// kan afwijken van hoe de code echt is opgebouwd.

// Grenzen van de tour.
const (
	// maxTourTopDirs en maxTourSubDirs begrenzen het aantal mappen in het rapport (de drukste eerst).
	maxTourTopDirs = 200
	maxTourSubDirs = 400
	// maxTourPairs is hoeveel paren per niveau in het rapport komen.
	maxTourPairs = 30
	// minPairCommits is vanaf hoeveel gezamenlijke commits een paar telt (zoals coChangeMin bij 76).
	minPairCommits = 3
	// tourHotspots is hoeveel hotspots per map worden genoemd.
	tourHotspots = 3
	// tourTimeout is hoe lang een telling hoogstens duurt.
	tourTimeout = 2 * time.Minute
)

// TourQuery kiest welk deel van de geschiedenis meetelt; zoals HotspotQuery.
type TourQuery struct {
	// Months is het tijdvenster in maanden; 0 is DefaultHotspotMonths.
	Months int `json:"months"`
	// MaxCommits is het grootste aantal commits dat meetelt, de nieuwste eerst; 0 is git.DefaultHotspotCommits.
	MaxCommits int `json:"maxCommits"`
}

// TourPerson is een auteur met zijn aantal commits.
type TourPerson struct {
	Name    string `json:"name"`
	Commits int    `json:"commits"`
}

// TourDir is wat de geschiedenis van één map zegt.
type TourDir struct {
	// Path is de map ("." voor bestanden direct in de root), Parent de map een niveau hoger ("" op het bovenste niveau).
	Path   string `json:"path"`
	Parent string `json:"parent"`
	Depth  int    `json:"depth"`
	// Commits is het aantal commits in het venster dat iets in de map raakte.
	Commits int `json:"commits"`
	Authors int `json:"authors"`
	// Top is wie de meeste commits had, Last wie de map het laatst aanraakte.
	Top        TourPerson `json:"top"`
	Last       TourPerson `json:"last"`
	LastChange time.Time  `json:"lastChange"`
	// Hotspots zijn de hoogste bestanden van 75 in deze map (alleen risico middel of hoog).
	Hotspots []Hotspot `json:"hotspots"`
	// Samples zijn de nieuwste commits (volledige hashes) voor de klik naar de commits erachter.
	Samples []string `json:"samples"`
}

// TourPair is een paar mappen op hetzelfde niveau dat vaak in dezelfde commits veranderde.
type TourPair struct {
	A       string   `json:"a"`
	B       string   `json:"b"`
	Depth   int      `json:"depth"`
	Commits int      `json:"commits"`
	Samples []string `json:"samples"`
}

// Tour is de kaart van een repository uit zijn geschiedenis.
type Tour struct {
	// Dirs zijn de mappen van niveau 1 en 2, per niveau de drukste eerst.
	Dirs  []TourDir  `json:"dirs"`
	Pairs []TourPair `json:"pairs"`
	// Commits is het aantal commits dat meetelde, Bulk het aantal dat te groot was.
	Commits int `json:"commits"`
	Bulk    int `json:"bulk"`
	// Truncated betekent: de telling stopte bij de commit-limiet.
	Truncated bool `json:"truncated"`
	Months    int  `json:"months"`
	// Head is de commit waarop de kaart is gemaakt (volledig en kort, met de titel), GeneratedAt het moment.
	Head        string    `json:"head"`
	HeadShort   string    `json:"headShort"`
	HeadSubject string    `json:"headSubject"`
	GeneratedAt time.Time `json:"generatedAt"`
	// Markdown is de kaart als tekst voor een ARCHITECTURE.md of CLAUDE.md.
	Markdown string `json:"markdown"`
}

// TourService maakt de kaart van een repository uit zijn geschiedenis.
type TourService struct {
	workspace *Workspace
	hotspots  *HotspotService

	mu    sync.Mutex
	cache map[string]tourCache
}

// tourCache is de laatste kaart van een repository, geldig zolang HEAD en de vraag gelijk blijven.
type tourCache struct {
	head  string
	query TourQuery
	day   string
	tour  Tour
}

// NewTourService maakt een TourService; de hotspots komen uit hotspots.
func NewTourService(workspace *Workspace, hotspots *HotspotService) *TourService {
	return &TourService{workspace: workspace, hotspots: hotspots, cache: map[string]tourCache{}}
}

// Tour maakt de kaart van de geschiedenis van HEAD binnen het venster van query. Het leest `git log
// --name-only` als stroom, is afbreekbaar, onthoudt het resultaat per HEAD en verandert niets.
func (s *TourService) Tour(ctx context.Context, root string, query TourQuery) (Tour, error) {
	if err := s.workspace.require(root); err != nil {
		return Tour{}, err
	}

	hq := normalizeHotspotQuery(HotspotQuery{Months: query.Months, MaxCommits: query.MaxCommits})
	query = TourQuery{Months: hq.Months, MaxCommits: hq.MaxCommits}

	runner := s.workspace.git
	head, err := runner.Head(ctx, root)
	if err != nil {
		return Tour{}, toError(err)
	}
	today := time.Now().Format(time.DateOnly)

	s.mu.Lock()
	cached, ok := s.cache[root]
	s.mu.Unlock()
	if ok && cached.head == head.Commit && cached.query == query && cached.day == today {
		return cached.tour, nil
	}

	ctx, cancel := context.WithTimeout(ctx, tourTimeout)
	defer cancel()

	scan, err := runner.DirActivities(ctx, root, git.TourOptions{Since: time.Now().AddDate(0, -query.Months, 0), MaxCommits: query.MaxCommits})
	if err != nil {
		return Tour{}, toError(err)
	}
	// Hergebruik van 75: dezelfde telling, per HEAD onthouden.
	report, err := s.hotspots.report(ctx, root, hq)
	if err != nil {
		return Tour{}, err
	}

	tour := buildTour(scan, report, query.Months)
	tour.Head = head.Commit
	if subject, err := runner.Read(ctx, root, "log", "-1", "--format=%h%x1f%s", "HEAD"); err == nil {
		tour.HeadShort, tour.HeadSubject, _ = strings.Cut(strings.TrimSpace(string(subject)), "\x1f")
	}
	tour.GeneratedAt = time.Now()
	tour.Markdown = tourMarkdown(tour)

	s.mu.Lock()
	s.cache[root] = tourCache{head: head.Commit, query: query, day: today, tour: tour}
	s.mu.Unlock()

	return tour, nil
}

// buildTour maakt van de telling en de hotspots het rapport: per niveau de drukste mappen, met de
// hotspots erbij, en de paren die vaak genoeg samen veranderden.
func buildTour(scan git.TourScan, report HotspotReport, months int) Tour {
	tour := Tour{Dirs: []TourDir{}, Pairs: []TourPair{}, Commits: scan.Commits, Bulk: scan.Bulk, Truncated: scan.Truncated, Months: months}

	// De hotspots staan al op volgorde van risico; per map de eerste tourHotspots van middel of hoog.
	byDir := map[string][]Hotspot{}
	for _, file := range report.Files {
		if file.Risk == RiskLow {
			continue
		}
		top, second := dirsOf(file.Path)
		for _, dir := range []string{top, second} {
			if dir != "" && len(byDir[dir]) < tourHotspots {
				byDir[dir] = append(byDir[dir], file)
			}
		}
	}

	var top, sub []TourDir
	for _, dir := range scan.Dirs {
		entry := TourDir{
			Path: dir.Path, Depth: dir.Depth, Commits: dir.Commits, Authors: dir.Authors,
			Top:        TourPerson{Name: dir.Top.Name, Commits: dir.Top.Commits},
			Last:       TourPerson{Name: dir.Last.Name, Commits: 0},
			LastChange: dir.LastChange, Samples: dir.Samples, Hotspots: byDir[dir.Path],
		}
		if entry.Hotspots == nil {
			entry.Hotspots = []Hotspot{}
		}
		if dir.Depth == 1 {
			top = append(top, entry)
		} else {
			entry.Parent, _, _ = strings.Cut(dir.Path, "/")
			sub = append(sub, entry)
		}
	}

	byBusy := func(a, b TourDir) int {
		return cmp.Or(cmp.Compare(b.Commits, a.Commits), cmp.Compare(a.Path, b.Path))
	}
	slices.SortFunc(top, byBusy)
	slices.SortFunc(sub, byBusy)
	tour.Dirs = append(tour.Dirs, top[:min(len(top), maxTourTopDirs)]...)
	tour.Dirs = append(tour.Dirs, sub[:min(len(sub), maxTourSubDirs)]...)

	for depth := 1; depth <= 2; depth++ {
		var pairs []TourPair
		for _, pair := range scan.Pairs {
			if pair.Depth == depth && pair.Commits >= minPairCommits {
				pairs = append(pairs, TourPair{A: pair.A, B: pair.B, Depth: depth, Commits: pair.Commits, Samples: pair.Samples})
			}
		}
		slices.SortFunc(pairs, func(a, b TourPair) int {
			return cmp.Or(cmp.Compare(b.Commits, a.Commits), cmp.Compare(a.A, b.A), cmp.Compare(a.B, b.B))
		})
		tour.Pairs = append(tour.Pairs, pairs[:min(len(pairs), maxTourPairs)]...)
	}

	return tour
}

// dirsOf geeft de mappen van een bestandspad op niveau 1 en 2 (zoals git.tourDirs).
func dirsOf(file string) (top, second string) {
	parts := strings.Split(file, "/")
	switch {
	case len(parts) == 1:
		return git.RootDir, ""
	case len(parts) == 2:
		return parts[0], ""
	}

	return parts[0], parts[0] + "/" + parts[1]
}

// tourMarkdown schrijft de kaart als tekst: de bovenste mappen met hun cijfers, de hotspots en de paren.
// Het zegt er zelf bij dat het uit de geschiedenis komt.
func tourMarkdown(tour Tour) string {
	var out strings.Builder

	out.WriteString("# Map from history\n\n")
	fmt.Fprintf(&out, "> Made from the git history on %s, at commit %s (%s). It shows where the changes happened, not how the code is built: it can differ from the real structure.\n\n",
		tour.GeneratedAt.Format(time.DateOnly), tour.HeadShort, tour.HeadSubject)
	fmt.Fprintf(&out, "Counted: %d commits in the last %d months", tour.Commits, tour.Months)
	if tour.Truncated {
		out.WriteString(" (older commits in this window were left out)")
	}
	if tour.Bulk > 0 {
		fmt.Fprintf(&out, "; %d bulk commits ignored", tour.Bulk)
	}
	out.WriteString(".\n\n## Folders\n\n")

	for _, dir := range tour.Dirs {
		if dir.Depth != 1 {
			continue
		}
		fmt.Fprintf(&out, "### `%s`\n\n", displayDir(dir.Path))
		fmt.Fprintf(&out, "- %d commits by %d authors; last change %s by %s\n", dir.Commits, dir.Authors, dir.LastChange.Format(time.DateOnly), dir.Last.Name)
		fmt.Fprintf(&out, "- most commits: %s (%d)\n", dir.Top.Name, dir.Top.Commits)
		if len(dir.Hotspots) > 0 {
			out.WriteString("- hotspots:")
			for i, file := range dir.Hotspots {
				if i > 0 {
					out.WriteString(",")
				}
				fmt.Fprintf(&out, " `%s` (%s risk hint, %d commits)", file.Path, file.Risk, file.Commits)
			}
			out.WriteString("\n")
		}
		for _, child := range tour.Dirs {
			if child.Parent == dir.Path {
				fmt.Fprintf(&out, "- inside `%s`: %d commits, %d authors\n", child.Path, child.Commits, child.Authors)
			}
		}
		out.WriteString("\n")
	}

	wrote := false
	for _, pair := range tour.Pairs {
		if pair.Depth != 1 {
			continue
		}
		if !wrote {
			out.WriteString("## Folders that often change together\n\n")
			wrote = true
		}
		fmt.Fprintf(&out, "- `%s` and `%s`: %d commits\n", displayDir(pair.A), displayDir(pair.B), pair.Commits)
	}

	return out.String()
}

// displayDir noemt de root zoals een lezer hem verwacht.
func displayDir(dir string) string {
	if dir == git.RootDir {
		return "(root files)"
	}

	return dir + "/"
}
