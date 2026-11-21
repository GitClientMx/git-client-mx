package services

import (
	"cmp"
	"context"
	"errors"
	"sync"

	"git-client-mx/internal/git"
)

// Twee refs vergelijken (ROADMAP 28): voor twee revisies A en B de commits die in B zitten en niet
// in A (A..B) en andersom, het aantal aan beide kanten, de merge-base, en de gewijzigde bestanden
// met per bestand de diff.
//
// De diff is standaard die sinds de merge-base (`git diff A...B`), zoals een pull request op een
// forge hem toont: wat B binnenbrengt als je hem in A merget. Wat er intussen in A veranderde, staat
// er dan niet tussen, en dat is meestal de vraag ("wat zit er in deze branch?"). De directe diff
// (`git diff A B`) is de andere keuze: hoe de bestanden van B verschillen van die van A, met de
// wijzigingen van A sinds de splitsing andersom erin. Hebben A en B geen gemeenschappelijke
// geschiedenis, dan is er geen merge-base en is het altijd de directe diff.
//
// De namen worden één keer opgelost tot commits. De pagina's met commits en de diffs vraagt de
// frontend daarna op met die hashes, zodat alles over dezelfde commits gaat, ook als een branch
// intussen verschuift.

// CompareMode zegt welke diff Compare geeft.
type CompareMode string

// De soorten diff van een vergelijking.
const (
	// CompareMergeBase is de diff van B sinds de merge-base met A (`git diff A...B`).
	CompareMergeBase CompareMode = "mergeBase"
	// CompareDirect is de diff van A naar B (`git diff A B`).
	CompareDirect CompareMode = "direct"
)

const (
	// MaxCompareFiles is hoeveel bestanden Compare hoogstens geeft; MoreFiles telt de rest.
	MaxCompareFiles = 1000
	// comparePage is hoeveel commits per richting Compare meteen geeft; de rest komt via
	// CompareCommits.
	comparePage = 200
)

// CompareSide is één kant van een vergelijking.
type CompareSide struct {
	// Rev is wat de gebruiker koos: een branch, remote branch, tag of hash.
	Rev string `json:"rev"`
	// Hash is de commit waar Rev naar wees.
	Hash string `json:"hash"`
}

// Comparison is het verschil tussen twee revisies A en B.
type Comparison struct {
	A CompareSide `json:"a"`
	B CompareSide `json:"b"`
	// MergeBase is de beste gemeenschappelijke voorouder; leeg als A en B geen gemeenschappelijke
	// geschiedenis hebben.
	MergeBase string `json:"mergeBase"`
	// OnlyB telt de commits in B die niet in A zitten (A..B), OnlyA andersom (B..A).
	OnlyB int `json:"onlyB"`
	OnlyA int `json:"onlyA"`
	// OnlyBCommits en OnlyACommits zijn de eerste pagina's daarvan, de nieuwste eerst, zonder
	// graph. De volgende pagina's geeft CompareCommits.
	OnlyBCommits LogPage `json:"onlyBCommits"`
	OnlyACommits LogPage `json:"onlyACommits"`
	// Mode is de diff van Files. Om de diff sinds de merge-base gevraagd zonder merge-base, dan is
	// het de directe.
	Mode CompareMode `json:"mode"`
	// From is de oude kant van de diff: de merge-base, of A bij de directe diff. De nieuwe kant is
	// altijd B. CompareDiff en CompareImages krijgen From en B.Hash.
	From string `json:"from"`
	// Files zijn de gewijzigde bestanden, hoogstens MaxCompareFiles; MoreFiles telt de rest.
	Files     []CommitFile `json:"files"`
	MoreFiles int          `json:"moreFiles"`
	// Insertions en Deletions tellen de regels van alle bestanden, ook die na MaxCompareFiles.
	Insertions int `json:"insertions"`
	Deletions  int `json:"deletions"`
}

// Compare vergelijkt de revisies a en b: branches, remote branches, tags of (verkorte) hashes.
// Een naam die niet bestaat, of die geen gewone naam van een ref is (zoals "main~3" of een optie),
// geeft unknown_revision met die naam in Detail. Afbreken kan via ctx; dat stopt ook git.
func (s *HistoryService) Compare(ctx context.Context, root, a, b string, mode CompareMode) (Comparison, error) {
	if err := s.workspace.require(root); err != nil {
		return Comparison{}, err
	}
	if mode != CompareMergeBase && mode != CompareDirect {
		return Comparison{}, invalidArgument("unknown compare mode: " + string(mode))
	}

	// Wat niet van elkaar afhangt, loopt tegelijk: op Windows kost elk git-proces merkbaar tijd, en
	// na elkaar zijn het er acht. Gaat er één mis, dan stopt de context de rest.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// De twee namen tegelijk oplossen, zonder elkaar af te breken: kloppen ze allebei niet, dan
	// noemt de fout A, de kant die de gebruiker het eerst ziet.
	var (
		sideA, sideB CompareSide
		errA, errB   error
		resolving    sync.WaitGroup
	)
	resolving.Go(func() { sideA, errA = s.resolveSide(ctx, root, a) })
	resolving.Go(func() { sideB, errB = s.resolveSide(ctx, root, b) })
	resolving.Wait()
	if err := cmp.Or(errA, errB); err != nil {
		return Comparison{}, err
	}

	empty := LogPage{Entries: []LogEntry{}}
	result := Comparison{A: sideA, B: sideB, OnlyBCommits: empty, OnlyACommits: empty, Mode: mode, Files: []CommitFile{}}

	// Dezelfde commit: niets te vergelijken. Hij is zijn eigen merge-base.
	if sideA.Hash == sideB.Hash {
		result.MergeBase, result.From = sideA.Hash, sideA.Hash

		return result, nil
	}

	// Elke functie vult zijn eigen velden van result.
	err := parallel(cancel,
		func() (err error) {
			// Divergence telt wat "head" heeft en "base" niet: B tegenover A.
			result.OnlyB, result.OnlyA, err = s.workspace.git.Divergence(ctx, root, sideA.Hash, sideB.Hash)
			return toError(err)
		},
		func() (err error) {
			result.OnlyBCommits, err = s.rangePage(ctx, root, sideA.Hash, sideB.Hash, 0, comparePage)
			return err
		},
		func() (err error) {
			result.OnlyACommits, err = s.rangePage(ctx, root, sideB.Hash, sideA.Hash, 0, comparePage)
			return err
		},
		func() error { return s.compareFiles(ctx, cancel, root, &result) },
	)
	if err != nil {
		return Comparison{}, err
	}

	return result, nil
}

// compareFiles vult de merge-base, de soort diff en de bestanden van result, voor A en B daarin.
func (s *HistoryService) compareFiles(ctx context.Context, cancel context.CancelFunc, root string, result *Comparison) error {
	base, err := s.workspace.git.MergeBase(ctx, root, result.A.Hash, result.B.Hash)
	switch {
	case errors.Is(err, git.ErrNoMergeBase):
		base = ""
	case err != nil:
		return toError(err)
	}
	result.MergeBase, result.From = base, base
	if result.Mode == CompareDirect || base == "" {
		result.Mode, result.From = CompareDirect, result.A.Hash
	}

	var (
		files []git.CommitFile
		stat  git.DiffStat
	)
	err = parallel(cancel,
		func() (err error) {
			files, err = s.workspace.git.TreeFiles(ctx, root, result.From, result.B.Hash)
			return err
		},
		func() (err error) {
			stat, err = s.workspace.git.TreeStat(ctx, root, result.From, result.B.Hash)
			return err
		},
	)
	if err != nil {
		return toError(err)
	}

	result.Insertions, result.Deletions = stat.Added, stat.Deleted
	if len(files) > MaxCompareFiles {
		result.MoreFiles = len(files) - MaxCompareFiles
		files = files[:MaxCompareFiles]
	}
	for _, f := range files {
		result.Files = append(result.Files, CommitFile{Path: f.Path, OrigPath: f.OrigPath, Change: ChangeKind(f.Change)})
	}

	return nil
}

// parallel voert de functies tegelijk uit en geeft de eerste fout. Daarna roept hij cancel aan,
// zodat de rest niet doorwerkt voor niets; hun fout (afgebroken) is dan niet de oorzaak.
func parallel(cancel context.CancelFunc, funcs ...func() error) error {
	var (
		wg    sync.WaitGroup
		once  sync.Once
		first error
	)
	for _, f := range funcs {
		wg.Go(func() {
			if err := f(); err != nil {
				once.Do(func() {
					first = err
					cancel()
				})
			}
		})
	}
	wg.Wait()

	return first
}

// CompareCommits geeft limit commits vanaf offset van het bereik from..to: wat in to zit en niet in
// from, de nieuwste eerst, zonder graph. from en to zijn hashes uit Compare (A.Hash en B.Hash, of
// andersom voor de andere richting).
func (s *HistoryService) CompareCommits(ctx context.Context, root, from, to string, offset, limit int) (LogPage, error) {
	if err := s.workspace.require(root); err != nil {
		return LogPage{}, err
	}
	if offset < 0 || limit < 1 || limit > MaxLogLimit {
		return LogPage{}, invalidArgument("offset or limit out of range")
	}

	return s.rangePage(ctx, root, from, to, offset, limit)
}

// CompareDiff geeft de diff van één bestand tussen de commits from en to (From en B.Hash uit
// Compare); met ignoreWhitespace zonder verschillen in witruimte.
func (s *HistoryService) CompareDiff(ctx context.Context, root, from, to, path, origPath string, ignoreWhitespace bool) (FileDiff, error) {
	if err := s.workspace.require(root); err != nil {
		return FileDiff{}, err
	}
	if err := validPathPair(path, origPath); err != nil {
		return FileDiff{}, err
	}

	diff, err := s.workspace.git.TreeFileDiff(ctx, root, from, to, path, origPath, git.DiffOptions{IgnoreWhitespace: ignoreWhitespace})
	if err != nil {
		return FileDiff{}, toError(err)
	}

	return toFileDiff(diff), nil
}

// CompareImages geeft een afbeelding in from en in to, zoals CompareDiff dat voor tekst doet.
func (s *HistoryService) CompareImages(ctx context.Context, root, from, to, path, origPath string) (ImagePair, error) {
	if err := s.workspace.require(root); err != nil {
		return ImagePair{}, err
	}
	if err := validPathPair(path, origPath); err != nil {
		return ImagePair{}, err
	}
	if !git.ValidHash(from) || !git.ValidHash(to) {
		return ImagePair{}, toError(git.ErrInvalidRevision)
	}
	mime, ok := imageType(path)
	if !ok {
		return ImagePair{}, invalidArgument("not an image: " + path)
	}

	old := path
	if origPath != "" {
		old = origPath
	}

	var pair imageLoader
	pair.add(s.workspace.git, ctx, root, from+":"+old)
	pair.add(s.workspace.git, ctx, root, to+":"+path)

	return pair.result(mime)
}

// resolveSide lost een revisie van de gebruiker op tot een commit. Alleen een hash of een gewone
// refnaam gaat naar git (git.ValidRevision); al het andere is net zo onbekend als een naam die niet
// bestaat.
func (s *HistoryService) resolveSide(ctx context.Context, root, rev string) (CompareSide, error) {
	if rev == "" {
		return CompareSide{}, invalidArgument("no revision")
	}
	if !git.ValidRevision(rev) {
		return CompareSide{}, &Error{Code: CodeUnknownRevision, Detail: rev}
	}

	hash, err := s.workspace.git.ResolveCommit(ctx, root, rev)
	switch {
	case errors.Is(err, git.ErrInvalidRevision):
		return CompareSide{}, &Error{Code: CodeUnknownRevision, Detail: rev}
	case err != nil:
		return CompareSide{}, toError(err)
	}

	return CompareSide{Rev: rev, Hash: hash}, nil
}

// rangePage is een pagina van from..to, zonder graph.
func (s *HistoryService) rangePage(ctx context.Context, root, from, to string, offset, limit int) (LogPage, error) {
	// Eén extra, om te weten of er meer is.
	commits, err := s.workspace.git.RangeLog(ctx, root, from, to, offset, limit+1)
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

// validPathPair controleert een pad, en het oude pad als dat er is.
func validPathPair(path, origPath string) error {
	if err := validPath(path); err != nil {
		return err
	}
	if origPath != "" {
		return validPath(origPath)
	}

	return nil
}
