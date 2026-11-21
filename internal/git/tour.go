package git

import (
	"context"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Repository tour: per map wat de geschiedenis zegt (commits, auteurs, laatste aanraking) en welke
// mappen samen veranderen. Alles komt uit één `git log --name-only`, als stroom gelezen en met
// dezelfde commit-limiet en bulkgrens als de hotspots.

// Grenzen van de tour-telling.
const (
	// maxPairDirs is hoeveel verschillende mappen één commit hoogstens aan paren bijdraagt; een commit
	// die er meer raakt is geen aanwijzing voor "hoort bij elkaar" en zou het aantal paren opblazen.
	maxPairDirs = 20
	// tourSamples is hoeveel recente commits per map en per paar bewaard blijven voor de klik.
	tourSamples = 3
	// RootDir is de naam van de "map" voor bestanden direct in de root.
	RootDir = "."
)

// TourOptions bepalen welk deel van de geschiedenis meetelt; zoals HotspotOptions.
type TourOptions struct {
	// Since laat alleen commits vanaf dit moment meetellen; nul betekent: de hele geschiedenis.
	Since time.Time
	// MaxCommits is het grootste aantal commits dat meetelt, de nieuwste eerst; 0 is DefaultHotspotCommits.
	MaxCommits int
}

// TourAuthor is een auteur met zijn aantal commits in een map.
type TourAuthor struct {
	Name    string
	Email   string
	Commits int
}

// DirActivity is wat de geschiedenis van één map zegt.
type DirActivity struct {
	// Path is de map ("." voor de bestanden in de root), Depth 1 voor het bovenste niveau en 2 voor een niveau dieper.
	Path  string
	Depth int
	// Commits is het aantal commits dat iets in de map raakte, Authors het aantal verschillende auteurs.
	Commits int
	Authors int
	// Top is de auteur met de meeste commits in de map (bij gelijkstand de meest recente), Last de laatste.
	Top  TourAuthor
	Last TourAuthor
	// LastChange is de nieuwste commit die iets in de map raakte.
	LastChange time.Time
	// Samples zijn de nieuwste commits (volledige hashes), voor de klik naar de commits erachter.
	Samples []string
}

// DirPair is een paar mappen (op hetzelfde niveau) dat in dezelfde commits veranderde.
type DirPair struct {
	A, B    string
	Depth   int
	Commits int
	Samples []string
}

// TourScan is de uitkomst van DirActivities.
type TourScan struct {
	Dirs  []DirActivity
	Pairs []DirPair
	// Commits is het aantal commits dat meetelde, Bulk het aantal dat te groot was om mee te tellen.
	Commits int
	Bulk    int
	// Truncated betekent: de telling stopte bij MaxCommits, er was dus meer geschiedenis.
	Truncated bool
}

type dirAcc struct {
	DirActivity
	authors map[string]*TourAuthor
}

type pairKey struct{ a, b string }

// tourDirs geeft de mappen van een bestandspad op niveau 1 en 2: "a/b/c.go" geeft "a" en "a/b", "a/c.go"
// alleen "a" en "c.go" geeft ".". Niveau 2 bestaat dus alleen voor een bestand dat minstens twee mappen diep ligt.
func tourDirs(file string) (top, second string) {
	parts := strings.Split(file, "/")
	if len(parts) == 1 {
		return RootDir, ""
	}
	if len(parts) == 2 {
		return parts[0], ""
	}

	return parts[0], path.Join(parts[0], parts[1])
}

// DirActivities telt per map (twee niveaus) en per paar mappen de commits van de geschiedenis van HEAD
// (zonder merge-commits en hernoemingen). Het leest `git log --name-only` als stroom en stopt bij ctx. Een
// repository zonder commits geeft een leeg resultaat.
func (r *Runner) DirActivities(ctx context.Context, root string, opt TourOptions) (TourScan, error) {
	born, err := r.hasHead(ctx, root)
	if err != nil || !born {
		return TourScan{}, err
	}

	limit := opt.MaxCommits
	if limit <= 0 {
		limit = DefaultHotspotCommits
	}

	args := []string{
		"log", "--no-merges", "--no-renames", "--name-only", "--date-order",
		"--max-count=" + strconv.Itoa(limit+1),
		"--format=" + hotspotRecord + "%H" + hotspotSep + "%aN" + hotspotSep + "%aE" + hotspotSep + "%at",
	}
	if !opt.Since.IsZero() {
		args = append(args, "--since="+opt.Since.UTC().Format(time.RFC3339))
	}
	args = append(args, "HEAD", "--")

	dirs := map[string]*dirAcc{}
	var order []string
	pairs := map[pairKey]*DirPair{}
	var scan TourScan
	var files []string
	var hash, name, email string
	var when time.Time
	open := false

	touch := func(dir string, depth int) {
		acc := dirs[dir]
		if acc == nil {
			acc = &dirAcc{
				DirActivity: DirActivity{Path: dir, Depth: depth, LastChange: when, Last: TourAuthor{Name: name, Email: email}},
				authors:     map[string]*TourAuthor{},
			}
			dirs[dir] = acc
			order = append(order, dir)
		}
		acc.Commits++
		author := acc.authors[email]
		if author == nil {
			author = &TourAuthor{Name: name, Email: email}
			acc.authors[email] = author
		}
		author.Commits++
		if len(acc.Samples) < tourSamples {
			acc.Samples = append(acc.Samples, hash)
		}
		if when.After(acc.LastChange) {
			acc.LastChange = when
			acc.Last = TourAuthor{Name: name, Email: email}
		}
	}

	flush := func() {
		if !open {
			return
		}
		open = false

		if scan.Commits >= limit {
			scan.Truncated = true

			return
		}
		scan.Commits++

		if len(files) >= BulkCommitFiles {
			scan.Bulk++

			return
		}

		level1, level2 := map[string]bool{}, map[string]bool{}
		for _, file := range files {
			top, second := tourDirs(file)
			level1[top] = true
			if second != "" {
				level2[second] = true
			}
		}
		for dir := range level1 {
			touch(dir, 1)
		}
		for dir := range level2 {
			touch(dir, 2)
		}
		addPairs(pairs, level1, 1, hash)
		addPairs(pairs, level2, 2, hash)
	}

	err = r.streamLines(ctx, root, args, func(line string) {
		if rest, ok := strings.CutPrefix(line, hotspotRecord); ok {
			flush()
			files = files[:0]
			fields := strings.SplitN(rest, hotspotSep, 4)
			if len(fields) != 4 {
				return
			}
			open = true
			hash, name, email = fields[0], fields[1], strings.ToLower(fields[2])
			secs, _ := strconv.ParseInt(fields[3], 10, 64)
			when = time.Unix(secs, 0)

			return
		}
		if !open || line == "" {
			return
		}
		if strings.HasPrefix(line, `"`) {
			if unquoted, err := strconv.Unquote(line); err == nil {
				line = unquoted
			}
		}
		files = append(files, line)
	})
	if err != nil {
		return TourScan{}, err
	}
	flush()

	for _, dir := range order {
		acc := dirs[dir]
		acc.Authors = len(acc.authors)
		// Bij gelijkstand beslist het e-mailadres, zodat de uitkomst vast ligt (een map heeft geen volgorde).
		for _, author := range acc.authors {
			if author.Commits > acc.Top.Commits || (author.Commits == acc.Top.Commits && author.Email < acc.Top.Email) {
				acc.Top = *author
			}
		}
		scan.Dirs = append(scan.Dirs, acc.DirActivity)
	}
	for _, pair := range pairs {
		scan.Pairs = append(scan.Pairs, *pair)
	}

	return scan, nil
}

// addPairs telt elk paar mappen in set als samen veranderd in deze commit. Raakt de commit meer dan
// maxPairDirs mappen, dan telt hij niet mee voor paren.
func addPairs(pairs map[pairKey]*DirPair, set map[string]bool, depth int, hash string) {
	if len(set) < 2 || len(set) > maxPairDirs {
		return
	}

	names := make([]string, 0, len(set))
	for dir := range set {
		names = append(names, dir)
	}
	slices.Sort(names)

	for i, a := range names {
		for _, b := range names[i+1:] {
			key := pairKey{a, b}
			pair := pairs[key]
			if pair == nil {
				pair = &DirPair{A: a, B: b, Depth: depth}
				pairs[key] = pair
			}
			pair.Commits++
			if len(pair.Samples) < tourSamples {
				pair.Samples = append(pair.Samples, hash)
			}
		}
	}
}
