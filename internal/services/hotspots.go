package services

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"git-client-mx/internal/git"
)

// Hotspots: welke bestanden veranderen vaak, door veel mensen en vaak in een fix of revert. De
// telling komt uit git.FileChurns; het label is een risico-aanwijzing ("risk hint") uit vaste
// regels, geen oordeel van Claude en geen kans op fouten. Elk getal komt met zijn reden mee.

// Grenzen en standaardwaarden van de hotspots.
const (
	// DefaultHotspotMonths is het tijdvenster als de aanroeper niets kiest.
	DefaultHotspotMonths = 12
	// MaxHotspotMonths is het grootste venster; 0 maanden in een zoekopdracht betekent het standaardvenster.
	MaxHotspotMonths = 240
	// MaxHotspotCommits is het grootste aantal commits dat de telling bekijkt.
	MaxHotspotCommits = 50_000
	// MaxHotspotFiles is hoeveel bestanden een rapport hoogstens noemt (de hoogste eerst);
	// Total zegt hoeveel het er waren.
	MaxHotspotFiles = 500
	// hotspotTimeout is hoe lang een telling hoogstens duurt.
	hotspotTimeout = 2 * time.Minute
)

// De regels van de risico-aanwijzing. Elke regel geeft punten; de som bepaalt het niveau.
const (
	churnHigh, churnMedium     = 20, 8
	authorsHigh, authorsMedium = 5, 3
	// Een fix of revert telt vanaf drie keer, of als een derde van de commits zo'n titel heeft.
	fixesHigh, fixesMedium = 5, 2
	fixShare               = 3 // een derde
	sizeLarge              = 100 << 10
	// riskHighScore en riskMediumScore zijn de grenzen van de niveaus.
	riskHighScore, riskMediumScore = 4, 2
)

// HotspotThresholds zijn de drempels van de risico-aanwijzing. Een veld op 0 (of lager) is de
// standaardwaarde; een middelhoge drempel boven de hoge wordt naar de hoge teruggebracht.
type HotspotThresholds struct {
	// CommitsMedium en CommitsHigh zijn het aantal commits dat een bestand middelhoog en hoog maakt.
	CommitsMedium int `json:"commitsMedium"`
	CommitsHigh   int `json:"commitsHigh"`
	// AuthorsMedium en AuthorsHigh zijn hetzelfde voor het aantal verschillende auteurs.
	AuthorsMedium int `json:"authorsMedium"`
	AuthorsHigh   int `json:"authorsHigh"`
	// FixesMedium en FixesHigh zijn hetzelfde voor het aantal fix- en revert-commits.
	FixesMedium int `json:"fixesMedium"`
	FixesHigh   int `json:"fixesHigh"`
	// LargeKB is vanaf hoeveel kilobyte een bestand groot heet.
	LargeKB int `json:"largeKb"`
}

// resolved vult de standaardwaarden in en houdt elke middelhoge drempel onder de hoge.
func (t HotspotThresholds) resolved() HotspotThresholds {
	pick := func(value, fallback int) int {
		if value <= 0 {
			return fallback
		}

		return value
	}

	t.CommitsHigh = pick(t.CommitsHigh, churnHigh)
	t.CommitsMedium = min(pick(t.CommitsMedium, churnMedium), t.CommitsHigh)
	t.AuthorsHigh = pick(t.AuthorsHigh, authorsHigh)
	t.AuthorsMedium = min(pick(t.AuthorsMedium, authorsMedium), t.AuthorsHigh)
	t.FixesHigh = pick(t.FixesHigh, fixesHigh)
	t.FixesMedium = min(pick(t.FixesMedium, fixesMedium), t.FixesHigh)
	t.LargeKB = pick(t.LargeKB, sizeLarge>>10)

	return t
}

// RiskLevel is de risico-aanwijzing van een bestand.
type RiskLevel string

// De niveaus van de risico-aanwijzing.
const (
	RiskLow    RiskLevel = "low"
	RiskMedium RiskLevel = "medium"
	RiskHigh   RiskLevel = "high"
)

// HotspotQuery kiest welk deel van de geschiedenis meetelt.
type HotspotQuery struct {
	// Months is het tijdvenster in maanden; 0 is DefaultHotspotMonths.
	Months int `json:"months"`
	// MaxCommits is het grootste aantal commits dat meetelt, de nieuwste eerst; 0 is
	// git.DefaultHotspotCommits.
	MaxCommits int `json:"maxCommits"`
	// FollowRenames telt de geschiedenis van een hernoemd bestand onder zijn nieuwe naam mee.
	FollowRenames bool `json:"followRenames"`
	// AllBranches telt de commits van alle lokale branches, niet alleen die van HEAD.
	AllBranches bool `json:"allBranches"`
	// Thresholds zijn de drempels van de risico-aanwijzing; leeg is de standaard.
	Thresholds HotspotThresholds `json:"thresholds"`
}

// Hotspot is een bestand met zijn tellingen en risico-aanwijzing.
type Hotspot struct {
	Path    string `json:"path"`
	Commits int    `json:"commits"`
	Authors int    `json:"authors"`
	Fixes   int    `json:"fixes"`
	Reverts int    `json:"reverts"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	// Size is de grootte in bytes op HEAD.
	Size       int64     `json:"size"`
	LastChange time.Time `json:"lastChange"`
	Risk       RiskLevel `json:"risk"`
	Score      int       `json:"score"`
	// Reasons zijn de regels die punten gaven, in woorden ("14 commits").
	Reasons []string `json:"reasons"`
}

// HotspotReport is de lijst met hotspots van een repository.
type HotspotReport struct {
	// Files zijn de bestanden met het hoogste risico eerst, hoogstens MaxHotspotFiles; Total is hun
	// werkelijke aantal.
	Files []Hotspot `json:"files"`
	Total int       `json:"total"`
	// Commits is het aantal commits dat meetelde.
	Commits int `json:"commits"`
	// Bulk is het aantal commits dat te groot was om mee te tellen (een import of herformattering).
	Bulk int `json:"bulk"`
	// Truncated betekent: de telling stopte bij de commit-limiet, er was meer geschiedenis in het venster.
	Truncated bool `json:"truncated"`
	// Months is het venster dat gold.
	Months int `json:"months"`
}

// DiffHotspots zijn de hotspots onder de bestanden van een diff.
type DiffHotspots struct {
	// Files zijn de bestanden uit de diff met risico medium of hoog, het hoogste eerst.
	Files []Hotspot `json:"files"`
	// High is het aantal daarvan met risico hoog.
	High int `json:"high"`
}

// HotspotService telt de hotspots van een repository.
type HotspotService struct {
	workspace *Workspace

	mu    sync.Mutex
	cache map[string]hotspotCache
}

// hotspotCache is het laatste rapport van een repository, geldig zolang HEAD en de vraag gelijk blijven.
type hotspotCache struct {
	head   string
	query  HotspotQuery
	day    string
	report HotspotReport
	// churn is de telling zelf; andere drempels rekenen er opnieuw mee, zonder git te vragen.
	churn git.ChurnReport
}

// NewHotspotService maakt een HotspotService.
func NewHotspotService(workspace *Workspace) *HotspotService {
	return &HotspotService{workspace: workspace, cache: map[string]hotspotCache{}}
}

// Hotspots telt de bestanden van de geschiedenis van HEAD binnen het venster van query. Het leest
// `git log --numstat` als stroom, is afbreekbaar en verandert niets in de repository.
func (s *HotspotService) Hotspots(ctx context.Context, root string, query HotspotQuery) (HotspotReport, error) {
	if err := s.workspace.require(root); err != nil {
		return HotspotReport{}, err
	}

	report, err := s.report(ctx, root, normalizeHotspotQuery(query))
	if err != nil {
		return HotspotReport{}, err
	}
	report.Files = report.Files[:min(len(report.Files), MaxHotspotFiles)]

	return report, nil
}

// DiffHotspots geeft van paths de bestanden die hoog of middelhoog staan in de hotspots van de
// standaardtelling (de laatste twaalf maanden). Voor het label in de diff.
func (s *HotspotService) DiffHotspots(ctx context.Context, root string, paths []string) (DiffHotspots, error) {
	if err := s.workspace.require(root); err != nil {
		return DiffHotspots{}, err
	}

	// Het volledige rapport, niet de bovenste MaxHotspotFiles: een bestand uit de diff kan lager staan.
	report, err := s.report(ctx, root, normalizeHotspotQuery(HotspotQuery{}))
	if err != nil {
		return DiffHotspots{}, err
	}

	wanted := make(map[string]bool, len(paths))
	for _, path := range paths {
		wanted[path] = true
	}

	result := DiffHotspots{Files: []Hotspot{}}
	for _, file := range report.Files {
		if wanted[file.Path] && file.Risk != RiskLow {
			result.Files = append(result.Files, file)
			if file.Risk == RiskHigh {
				result.High++
			}
		}
	}

	return result, nil
}

func normalizeHotspotQuery(query HotspotQuery) HotspotQuery {
	if query.Months <= 0 {
		query.Months = DefaultHotspotMonths
	}
	query.Months = min(query.Months, MaxHotspotMonths)
	if query.MaxCommits <= 0 {
		query.MaxCommits = git.DefaultHotspotCommits
	}
	query.MaxCommits = min(query.MaxCommits, MaxHotspotCommits)
	query.Thresholds = query.Thresholds.resolved()

	return query
}

// report geeft het rapport uit de cache, of telt het. Files bevat alle bestanden die er zijn, op
// volgorde van risico; Hotspots kapt het af voor de aanroeper. Het rapport uit de cache wordt nooit
// veranderd.
func (s *HotspotService) report(ctx context.Context, root string, query HotspotQuery) (HotspotReport, error) {
	runner := s.workspace.git

	head, err := runner.Head(ctx, root)
	if err != nil {
		return HotspotReport{}, toError(err)
	}
	// Het venster loopt mee met de dag: morgen zijn er andere commits uit het venster.
	today := time.Now().Format(time.DateOnly)

	s.mu.Lock()
	cached, ok := s.cache[root]
	s.mu.Unlock()
	if ok && cached.head == head.Commit && cached.day == today {
		if cached.query == query {
			return cached.report, nil
		}
		// Alleen de drempels verschillen: de telling blijft gelden, het label wordt opnieuw berekend.
		if countKey(cached.query) == countKey(query) {
			report := buildHotspotReport(cached.churn, query.Months, query.Thresholds)
			s.mu.Lock()
			s.cache[root] = hotspotCache{head: head.Commit, query: query, day: today, report: report, churn: cached.churn}
			s.mu.Unlock()

			return report, nil
		}
	}

	ctx, cancel := context.WithTimeout(ctx, hotspotTimeout)
	defer cancel()

	now := time.Now()
	churn, err := runner.FileChurns(ctx, root, git.HotspotOptions{
		Since: now.AddDate(0, -query.Months, 0), MaxCommits: query.MaxCommits,
		FollowRenames: query.FollowRenames, AllBranches: query.AllBranches,
	})
	if err != nil {
		return HotspotReport{}, toError(err)
	}

	report := buildHotspotReport(churn, query.Months, query.Thresholds)

	s.mu.Lock()
	s.cache[root] = hotspotCache{head: head.Commit, query: query, day: today, report: report, churn: churn}
	s.mu.Unlock()

	return report, nil
}

// countKey is de vraag zonder de drempels: wat git moet tellen. De drempels veranderen alleen het label.
func countKey(query HotspotQuery) HotspotQuery {
	query.Thresholds = HotspotThresholds{}

	return query
}

// buildHotspotReport past de regels toe op de tellingen en sorteert op risico.
func buildHotspotReport(churn git.ChurnReport, months int, thresholds HotspotThresholds) HotspotReport {
	report := HotspotReport{
		Files:     make([]Hotspot, 0, len(churn.Files)),
		Total:     len(churn.Files),
		Commits:   churn.Commits,
		Bulk:      churn.Bulk,
		Truncated: churn.Truncated,
		Months:    months,
	}
	for _, file := range churn.Files {
		report.Files = append(report.Files, scoreHotspot(file, thresholds.resolved()))
	}

	slices.SortFunc(report.Files, func(a, b Hotspot) int {
		return cmp.Or(
			cmp.Compare(b.Score, a.Score),
			cmp.Compare(b.Commits, a.Commits),
			cmp.Compare(a.Path, b.Path),
		)
	})

	return report
}

// scoreHotspot geeft een bestand zijn risico-aanwijzing uit de regels en drempels th (resolved): veel commits, veel
// auteurs, veel fixes en reverts, en een groot bestand. Het niveau volgt uit de som van de punten.
func scoreHotspot(file git.FileChurn, th HotspotThresholds) Hotspot {
	hotspot := Hotspot{
		Path: file.Path, Commits: file.Commits, Authors: file.Authors, Fixes: file.Fixes, Reverts: file.Reverts,
		Added: file.Added, Deleted: file.Deleted, Size: file.Size, LastChange: file.LastChange, Reasons: []string{},
	}

	switch {
	case file.Commits >= th.CommitsHigh:
		hotspot.Score += 2
		hotspot.Reasons = append(hotspot.Reasons, fmt.Sprintf("changed in %d commits", file.Commits))
	case file.Commits >= th.CommitsMedium:
		hotspot.Score++
		hotspot.Reasons = append(hotspot.Reasons, fmt.Sprintf("changed in %d commits", file.Commits))
	}

	switch {
	case file.Authors >= th.AuthorsHigh:
		hotspot.Score += 2
		hotspot.Reasons = append(hotspot.Reasons, fmt.Sprintf("%d different authors", file.Authors))
	case file.Authors >= th.AuthorsMedium:
		hotspot.Score++
		hotspot.Reasons = append(hotspot.Reasons, fmt.Sprintf("%d different authors", file.Authors))
	}

	corrections := file.Fixes + file.Reverts
	switch {
	case corrections >= th.FixesHigh || (corrections >= 3 && corrections*fixShare >= file.Commits):
		hotspot.Score += 2
		hotspot.Reasons = append(hotspot.Reasons, fmt.Sprintf("%d fix or revert commits", corrections))
	case corrections >= th.FixesMedium:
		hotspot.Score++
		hotspot.Reasons = append(hotspot.Reasons, fmt.Sprintf("%d fix or revert commits", corrections))
	}

	if file.Size >= int64(th.LargeKB)<<10 {
		hotspot.Score++
		hotspot.Reasons = append(hotspot.Reasons, fmt.Sprintf("large file (%d kB)", file.Size>>10))
	}

	switch {
	case hotspot.Score >= riskHighScore:
		hotspot.Risk = RiskHigh
	case hotspot.Score >= riskMediumScore:
		hotspot.Risk = RiskMedium
	default:
		hotspot.Risk = RiskLow
	}

	return hotspot
}

// SetHotspots zet de telling waarmee het dossier de hotspots onder de bestanden van de merge toont.
// Zonder blijft die lijst leeg.
//
//wails:ignore
func (s *DossierService) SetHotspots(hotspots *HotspotService) {
	s.hotspots = hotspots
}

// collectHotspots vult dossier.Hotspots met de bestanden van de merge (BaseCommit..Head) die hoog of
// middelhoog staan. Wat niet te lezen of te tellen is, laat het leeg: een label hoort het dossier
// niet stuk te maken.
func (s *DossierService) collectHotspots(ctx context.Context, root string, dossier *MergeDossier) {
	dossier.Hotspots = DiffHotspots{Files: []Hotspot{}}
	if s.hotspots == nil {
		return
	}

	files, err := s.workspace.git.RangeFiles(ctx, root, dossier.BaseCommit, dossier.Head)
	if err != nil || len(files) == 0 {
		return
	}
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.Path)
	}

	if found, err := s.hotspots.DiffHotspots(ctx, root, paths); err == nil {
		dossier.Hotspots = found
	}
}
