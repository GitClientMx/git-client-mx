package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/events"
	"git-client-mx/internal/git"
	"git-client-mx/internal/textutil"
	"git-client-mx/internal/toolchain"
)

// Mutatiecheck op nieuwe tests (nice 69): draait de tests van een agent-branch opnieuw op een kopie
// van de code waarin op de regels die de branch veranderde iets is omgedraaid: een vergelijking
// (`<` wordt `>=`), `&&` wordt `||`, een grens schuift met 1, of een `return` geeft de nulwaarde.
// Bij meer plaatsen dan de limiet gaan de plaatsen met de grootste kans te overleven voor. Een
// mutatie die de tests niet laat falen, overleeft: op die regel controleert geen test iets.
//
// Het is een hulp en geen oordeel. Een overlevende mutatie bewijst niet altijd een slechte test: de
// omgedraaide regel kan dode code zijn, of de uitkomst kan aantoonbaar gelijk blijven (een
// gelijkwaardige mutant, zoals `i < n` waar `i != n` hetzelfde doet). De check is geen poort en geen
// onderdeel van de wachtrij, kost rekentijd en draait daarom alleen op verzoek, met een limiet.
//
// Alles gebeurt in een wegwerp-worktree onder de trials-map; de werkmap van de gebruiker en de branch
// van de agent blijven onaangeroerd. Go gaat met de AST en go test per pakket; JavaScript, TypeScript, C#, de
// JVM-talen, PHP, Python en Rust gaan met tekstmutaties en het testcommando van de wachtrij (mutation_text.go,
// mutation_runner.go). Bij een testvangnet (119) verandert de branch alleen tests: dan komen de mutaties op de
// app-regels die de dekkingsrapporten als uitgevoerd noemen.

// De uitkomsten van één mutatie.
const (
	// MutationKilled is: de tests faalden, dus de test merkt de verandering op.
	MutationKilled = "killed"
	// MutationSurvived is: alle tests slaagden ondanks de omgedraaide operator.
	MutationSurvived = "survived"
	// MutationNotCompiling is: de mutant compileerde niet; hij telt niet mee.
	MutationNotCompiling = "not-compiling"
	// MutationTimedOut is: de tests haalden de tijdslimiet van één mutatie; hij telt niet mee.
	MutationTimedOut = "timed-out"
	// MutationUntested is: het pakket heeft geen tests, of het pad is niet te draaien; hij telt niet mee.
	MutationUntested = "untested"
	// MutationFailing is: de tests van het pakket falen al zonder mutatie; hij telt niet mee.
	MutationFailing = "failing"
)

// De fasen van een run.
const (
	// MutationRunning is: de check loopt.
	MutationRunning = "running"
	// MutationDone is: alle gekozen mutaties zijn gedraaid.
	MutationDone = "done"
	// MutationFailed is: de check stopte met een probleem (Problem).
	MutationFailed = "failed"
	// MutationCancelled is: de gebruiker brak de check af.
	MutationCancelled = "cancelled"
)

const (
	// DefaultMaxMutations is het standaardaantal mutaties per run.
	DefaultMaxMutations = 10
	// HardMaxMutations is het meeste dat een run mag vragen.
	HardMaxMutations = 50
	// mutationTimeout is hoe lang de tests van één mutatie hoogstens lopen.
	mutationTimeout = 2 * time.Minute
	// mutationTotalTimeout is hoe lang een hele run hoogstens duurt.
	mutationTotalTimeout = 20 * time.Minute
	// mutationOutputLimit is hoeveel van de uitvoer van een test we bekijken om de reden te vinden.
	mutationOutputLimit = 32 << 10
)

// MutationResult is wat er met één mutatie gebeurde.
type MutationResult struct {
	File string `json:"file"`
	Line int    `json:"line"`
	// Original en Replacement zijn de tekst voor en na ("<" en ">=", of "n" en "0"), ingekort.
	Original    string `json:"original"`
	Replacement string `json:"replacement"`
	// Snippet is de regel waar de mutatie stond.
	Snippet string `json:"snippet"`
	// Outcome is een van de Mutation-uitkomsten.
	Outcome    string `json:"outcome"`
	DurationMs int64  `json:"durationMs"`
	// Detail is een korte reden: de eerste falende test, of de eerste compilerfout.
	Detail string `json:"detail"`
}

// MutationRun is de stand van de mutatiecheck van een repository.
type MutationRun struct {
	// Phase is een van de Mutation-fasen.
	Phase   string `json:"phase"`
	Running bool   `json:"running"`
	// Worktree en Branch zeggen voor welke agent-branch de check liep.
	Worktree string `json:"worktree"`
	Branch   string `json:"branch"`
	// Max is het gevraagde aantal; Candidates is hoeveel plaatsen er in de gewijzigde regels waren, en
	// Skipped hoeveel daarvan door Max niet zijn gedraaid.
	Max        int `json:"max"`
	Candidates int `json:"candidates"`
	Skipped    int `json:"skipped"`
	// Planned is hoeveel mutaties er gedraaid worden; Results is wat al klaar is.
	Planned int              `json:"planned"`
	Results []MutationResult `json:"results"`
	// Killed, Survived en de rest tellen Results per uitkomst. Survived van Killed+Survived is de
	// uitslag "N van M mutaties overleefden"; de andere tellen niet mee.
	Killed       int `json:"killed"`
	Survived     int `json:"survived"`
	NotCompiling int `json:"notCompiling"`
	TimedOut     int `json:"timedOut"`
	Untested     int `json:"untested"`
	Failing      int `json:"failing"`
	// TestFiles is hoeveel testbestanden de branch toevoegde of veranderde.
	TestFiles int `json:"testFiles"`
	// OtherFiles is hoeveel veranderde code in een taal zonder mutaties niet gemuteerd kon worden.
	OtherFiles int `json:"otherFiles"`
	// SafetyNet: een testvangnet-branch; de mutaties staan op app-regels die een test uitvoert, niet op de diff.
	SafetyNet bool `json:"safetyNet"`
	// NoReport: bij een testvangnet schreven de tests geen leesbaar dekkingsrapport, dus kwamen de mutaties uit alle
	// app-code.
	NoReport bool `json:"noReport"`
	// Problem is waarom de check stopte zonder volledige uitslag; leeg anders.
	Problem    string `json:"problem"`
	DurationMs int64  `json:"durationMs"`
}

// MutationService draait de mutatiecheck, één run tegelijk per repository.
type MutationService struct {
	notifier  Notifier
	workspace *Workspace
	dossiers  *DossierService
	queue     *MergeQueue

	mu   sync.Mutex
	runs map[string]*mutationRun
}

type mutationRun struct {
	state  MutationRun
	start  time.Time
	cancel context.CancelFunc
	// done gaat dicht als de run stopte en de worktree weg is.
	done chan struct{}
}

// changed meldt de frontend dat de stand van de mutatiecheck van root veranderde.
func (s *MutationService) changed(root string) {
	events.MutationCheckChangedEvent.Emit(s.notifier, events.Root(root))
}

// NewMutationService maakt een MutationService. dossiers levert de basis en de kop van de branch,
// queue de shell voor de tests en de map met wegwerp-worktrees.
func NewMutationService(workspace *Workspace, dossiers *DossierService, queue *MergeQueue, notifier Notifier) *MutationService {
	return &MutationService{notifier: notifierOrSilent(notifier), workspace: workspace, dossiers: dossiers, queue: queue, runs: map[string]*mutationRun{}}
}

// Status geeft de run van root die loopt of het laatst liep; nil als er geen is.
func (s *MutationService) Status(_ context.Context, root string) (*MutationRun, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	r := s.runs[root]
	if r == nil {
		return nil, nil //nolint:nilnil // Geen run is een geldige uitkomst, geen fout.
	}

	return r.snapshot(), nil
}

// Start begint de check voor de agent-branch in de worktree op worktree en keert meteen terug;
// Status geeft de voortgang. limit is het hoogste aantal mutaties (0 is DefaultMaxMutations, het
// meeste is HardMaxMutations). Er loopt hooguit één check per repository.
func (s *MutationService) Start(ctx context.Context, root, worktree string, limit int) error {
	if s.queue == nil || s.queue.run == nil {
		return &Error{Code: CodeUnsupported, Detail: "running tests is not available here"}
	}
	if limit < 0 || limit > HardMaxMutations {
		return invalidArgument(fmt.Sprintf("the number of mutations is between 1 and %d", HardMaxMutations))
	}
	if limit == 0 {
		limit = DefaultMaxMutations
	}
	dossier, err := s.dossiers.Dossier(ctx, root, worktree)
	if err != nil {
		return err
	}

	s.mu.Lock()
	if r := s.runs[root]; r != nil && r.state.Running {
		s.mu.Unlock()

		return &Error{Code: CodeBusy, Detail: "a mutation check is already running for this repository"}
	}
	runCtx, cancel := context.WithTimeout(context.Background(), mutationTotalTimeout)
	r := &mutationRun{
		state:  MutationRun{Phase: MutationRunning, Running: true, Worktree: dossier.Path, Branch: dossier.Branch, Max: limit, Results: []MutationResult{}},
		start:  time.Now(),
		cancel: cancel,
		done:   make(chan struct{}),
	}
	s.runs[root] = r
	s.mu.Unlock()
	s.changed(root)

	go s.execute(runCtx, root, dossier, r)

	return nil
}

// Cancel breekt de check af, ook de tests die lopen, en wacht tot de worktree is opgeruimd.
func (s *MutationService) Cancel(ctx context.Context, root string) error {
	s.mu.Lock()
	r := s.runs[root]
	s.mu.Unlock()
	if r == nil {
		return nil
	}

	r.cancel()
	select {
	case <-r.done:
		return nil
	case <-ctx.Done():
		return toError(ctx.Err())
	}
}

// snapshot is een kopie van de stand met de tellers ingevuld; de aanroeper houdt s.mu vast.
func (r *mutationRun) snapshot() *MutationRun {
	state := r.state
	state.Results = append([]MutationResult{}, r.state.Results...)
	state.Killed, state.Survived, state.NotCompiling, state.TimedOut, state.Untested, state.Failing = 0, 0, 0, 0, 0, 0
	for _, result := range state.Results {
		switch result.Outcome {
		case MutationKilled:
			state.Killed++
		case MutationSurvived:
			state.Survived++
		case MutationNotCompiling:
			state.NotCompiling++
		case MutationTimedOut:
			state.TimedOut++
		case MutationUntested:
			state.Untested++
		case MutationFailing:
			state.Failing++
		}
	}
	if state.Running {
		state.DurationMs = time.Since(r.start).Milliseconds()
	}

	return &state
}

// execute draait de check en ruimt daarna de worktree op.
func (s *MutationService) execute(ctx context.Context, root string, dossier MergeDossier, r *mutationRun) {
	defer close(r.done)
	defer r.cancel()

	problem := s.mutate(ctx, root, dossier, r)

	// Na het slot, en vóór done sluit: wie op Cancel wacht, krijgt de melding niet na zijn antwoord.
	defer s.changed(root)
	s.mu.Lock()
	defer s.mu.Unlock()
	r.state.Running = false
	r.state.DurationMs = time.Since(r.start).Milliseconds()
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		r.state.Phase = MutationFailed
		r.state.Problem = fmt.Sprintf("The check took longer than %s and was stopped.", mutationTotalTimeout)
	case ctx.Err() != nil:
		r.state.Phase = MutationCancelled
	case problem != "":
		r.state.Phase, r.state.Problem = MutationFailed, problem
	default:
		r.state.Phase = MutationDone
	}
}

// maxFallbackFiles is hoeveel bestanden een testvangnet zonder dekkingsrapport hoogstens doorzoekt.
const maxFallbackFiles = 500

// mutate zoekt de mutaties en draait ze in een wegwerp-worktree; het geeft een probleem, of leeg.
func (s *MutationService) mutate(ctx context.Context, root string, dossier MergeDossier, r *mutationRun) string {
	runner := s.workspace.git

	files, err := runner.RangeFiles(ctx, root, dossier.BaseCommit, dossier.Head)
	if err != nil {
		return "Could not list the changed files: " + toError(err).Error()
	}
	var tests, other int
	for _, file := range files {
		switch {
		case file.Change == git.ChangeDeleted:
		case isGoTest(file.Path) || isTestFile(file.Path):
			tests++
		case isGo(file.Path) || textLanguage(file.Path) != "":
		case hasTestLanguage(file.Path):
			other++
		}
	}
	whole := s.workspace.safetyNetOf(ctx, root, dossier.Branch) != ""

	var text *textRunner
	defer func() { text.release() }()
	var target map[string]map[int]bool
	noReport := false
	if whole {
		if text, err = s.openText(ctx, root, dossier.Head); err != nil {
			return "Could not prepare the tests: " + toError(err).Error()
		}
		coverage := &coverageRun{reports: s.netReports(ctx, root, text.lease.dir)}
		text.baseline(ctx, coverage)
		if ctx.Err() != nil {
			return ""
		}
		covered, ok, err := s.queue.coveredLines(ctx, root, dossier.Head, coverage)
		if err != nil {
			return "Could not read the coverage: " + toError(err).Error()
		}
		target, noReport = covered, !ok
		if noReport {
			if target, err = s.fallbackFiles(ctx, root, dossier.Head); err != nil {
				return "Could not list the app code: " + toError(err).Error()
			}
		}
	} else {
		// Zonder pathspec: de runner zet GIT_LITERAL_PATHSPECS=1, dus "*.go" zou niets vinden. De
		// bestanden filtert de lus hieronder op naam.
		diff, err := runner.Read(ctx, root, "diff", "--unified=0", "--no-color", "--no-ext-diff", "--no-renames", "--diff-filter=AM",
			"--src-prefix=a/", "--dst-prefix=b/", dossier.BaseCommit+"..."+dossier.Head)
		if err != nil {
			return "Could not read the diff: " + toError(err).Error()
		}
		target = branchChangedLines(string(diff))
	}

	var goNames, textNames []string
	for name := range target {
		switch {
		case strings.HasPrefix(name, "vendor/") || strings.Contains(name, "node_modules/"):
		case isGo(name) && !isGoTest(name):
			goNames = append(goNames, name)
		case textLanguage(name) != "" && isCoverable(name):
			textNames = append(textNames, name)
		}
	}
	sort.Strings(goNames)
	sort.Strings(textNames)

	if len(textNames) > 0 && text == nil {
		if text, err = s.openText(ctx, root, dossier.Head); err != nil {
			return "Could not prepare the tests: " + toError(err).Error()
		}
	}
	// Go draait in de proef-worktree van de andere talen als die er is, anders in een eigen.
	goDir := ""
	if len(goNames) > 0 {
		if text != nil && text.lease.dir != "" {
			goDir = text.lease.dir
		} else {
			dir, err := trialPath(s.queue.worktrees.trials)
			if err == nil {
				err = runner.AddDetachedWorktree(ctx, root, dir, dossier.Head)
			}
			if err != nil {
				return "Could not prepare a temporary worktree: " + toError(err).Error()
			}
			defer removeTrialWorktree(runner, root, dir)
			goDir = dir
		}
	}

	linesOf := func(name string, src []byte) map[int]bool {
		if noReport {
			return allLines(bytes.Count(src, []byte("\n")) + 1)
		}

		return target[name]
	}
	var candidates []mutationSite
	for _, name := range goNames {
		if src, ok := readSource(goDir, name); ok {
			candidates = append(candidates, findMutationSites(name, src, linesOf(name, src))...)
		}
	}
	textDir := ""
	if text != nil {
		textDir = text.lease.dir
	}
	for _, name := range textNames {
		if src, ok := readSource(textDir, name); ok {
			candidates = append(candidates, findTextMutationSites(name, src, linesOf(name, src), textLanguage(name))...)
		}
	}

	planned := pickMutations(candidates, r.state.Max)
	s.mu.Lock()
	r.state.TestFiles, r.state.OtherFiles = tests, other
	r.state.SafetyNet, r.state.NoReport = whole, noReport
	r.state.Candidates, r.state.Planned = len(candidates), len(planned)
	r.state.Skipped = len(candidates) - len(planned)
	s.mu.Unlock()
	s.changed(root)

	baselines := map[string]string{}
	for _, site := range planned {
		if ctx.Err() != nil {
			return ""
		}
		var result MutationResult
		if isGo(site.File) {
			result = s.try(ctx, goDir, site, baselines)
		} else {
			text.baseline(ctx, nil)
			result = text.try(ctx, site)
		}
		if ctx.Err() != nil {
			return ""
		}
		s.mu.Lock()
		r.state.Results = append(r.state.Results, result)
		s.mu.Unlock()
		s.changed(root)
	}

	return ""
}

// readSource leest name in de worktree dir; een symlink naar buiten of een fout geeft niets.
func readSource(dir, name string) ([]byte, bool) {
	if dir == "" {
		return nil, false
	}
	full, err := joinReadable(dir, name)
	if err != nil {
		return nil, false
	}
	src, err := os.ReadFile(full)

	return src, err == nil
}

// netReports zijn de dekkingsrapporten voor een testvangnet: die de gebruiker voor de wachtrij opgaf, en die de opdracht
// van het testvangnet per ecosysteem vroeg.
func (s *MutationService) netReports(ctx context.Context, root, dir string) []string {
	var reports []string
	if main, err := s.workspace.mainWorktree(ctx, root); err == nil {
		reports = append(reports, s.queue.coverageReports(main)...)
	}
	if dir != "" {
		for _, project := range toolchain.Detect(dir, runtime.GOOS == "windows") {
			if c := safetyNetCoverage(project.Ecosystem); c.report != "" && !slices.Contains(reports, c.report) {
				reports = append(reports, c.report)
			}
		}
	}

	return reports
}

// fallbackFiles is de app-code van commit als er geen dekkingsrapport is: elk bestand met alle regels (nil), hoogstens
// maxFallbackFiles.
func (s *MutationService) fallbackFiles(ctx context.Context, root, commit string) (map[string]map[int]bool, error) {
	names, err := s.queue.trackedCoverable(ctx, root, commit)
	if err != nil {
		return nil, err
	}
	target := map[string]map[int]bool{}
	for _, name := range names {
		if (isGo(name) || textLanguage(name) != "") && len(target) < maxFallbackFiles {
			target[name] = nil
		}
	}

	return target, nil
}

// try draait de tests van het pakket van site met de operator omgedraaid. De eerste keer per pakket
// draaien ze eerst zonder mutatie: falen ze dan al, of zijn er geen, dan zegt een mutatie niets.
func (s *MutationService) try(ctx context.Context, worktree string, site mutationSite, baselines map[string]string) MutationResult {
	result := MutationResult{File: site.File, Line: site.Line, Original: textutil.ClipBytes(site.Original, 60), Replacement: textutil.ClipBytes(site.Replacement, 60), Snippet: site.Snippet}

	// Een symlink naar een bestand buiten de worktree wordt niet gemuteerd: de mutatie schrijft naar dat bestand.
	file, err := joinReadable(worktree, site.File)
	if err != nil {
		result.Outcome, result.Detail = MutationUntested, err.Error()

		return result
	}
	module, pkg, ok := goPackageOf(worktree, site.File)
	if !ok {
		result.Outcome, result.Detail = MutationUntested, "no go.mod found, or the package path is not supported"

		return result
	}

	key := module + "\x00" + pkg
	verdict, seen := baselines[key]
	if !seen {
		code, out, timedOut := s.goTest(ctx, module, pkg)
		switch {
		case ctx.Err() != nil:
			return result
		case timedOut:
			verdict = MutationTimedOut
		case code != 0:
			verdict = MutationFailing
		case strings.Contains(out, "[no test files]"):
			verdict = MutationUntested
		}
		baselines[key] = verdict
	}
	switch verdict {
	case MutationTimedOut:
		result.Outcome, result.Detail = MutationTimedOut, "the tests of the package are too slow without any mutation"

		return result
	case MutationFailing:
		result.Outcome, result.Detail = MutationFailing, "the tests of the package already fail without a mutation"

		return result
	case MutationUntested:
		result.Outcome, result.Detail = MutationUntested, "the package has no tests"

		return result
	}

	original, err := os.ReadFile(file)
	if err != nil {
		result.Outcome, result.Detail = MutationUntested, "could not read the file"

		return result
	}
	mutated, err := applyMutation(original, site)
	if err != nil {
		result.Outcome, result.Detail = MutationUntested, err.Error()

		return result
	}
	if err := os.WriteFile(file, mutated, 0o600); err != nil {
		result.Outcome, result.Detail = MutationUntested, "could not write the mutation"

		return result
	}
	// Terugzetten ook bij afbreken: de worktree is van de app, maar de volgende mutatie moet van het
	// origineel uitgaan.
	defer func() { _ = os.WriteFile(file, original, 0o600) }() //nolint:errcheck // Een wegwerp-worktree.

	start := time.Now()
	code, out, timedOut := s.goTest(ctx, module, pkg)
	result.DurationMs = time.Since(start).Milliseconds()

	switch {
	case ctx.Err() != nil:
	case timedOut:
		result.Outcome, result.Detail = MutationTimedOut, fmt.Sprintf("the tests did not finish in %s", mutationTimeout)
	case code == 0:
		result.Outcome = MutationSurvived
	case strings.Contains(out, "[build failed]") || strings.Contains(out, "[setup failed]"):
		result.Outcome, result.Detail = MutationNotCompiling, lineWith(out, ".go:")
	default:
		result.Outcome, result.Detail = MutationKilled, lineWith(out, "--- FAIL")
	}

	return result
}

// goTest draait `go test` voor pkg in de module in module, met de tijdslimiet van één mutatie.
func (s *MutationService) goTest(ctx context.Context, module, pkg string) (code int, output string, timedOut bool) {
	out := &tailWriter{limit: mutationOutputLimit}
	testCtx, cancel := context.WithTimeout(ctx, mutationTimeout)
	defer cancel()

	code, err := s.queue.run(testCtx, module, "go test -count=1 -failfast "+pkg, out)
	timedOut = errors.Is(testCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil
	if err != nil && code == 0 {
		code = -1
	}

	return code, out.String(), timedOut
}

// goPackageOf geeft de map van de module (de dichtstbijzijnde go.mod boven file) en het pakket van
// file als argument van `go test` ("./internal/x", of "." in de root van de module). ok is false
// als er geen go.mod is, of het pad tekens heeft die niet zonder aanhalingstekens door een shell gaan.
func goPackageOf(worktree, file string) (module, pkg string, ok bool) {
	dir := path.Dir(file)
	for {
		candidate := filepath.Join(worktree, filepath.FromSlash(dir))
		if info, err := os.Stat(filepath.Join(candidate, "go.mod")); err == nil && !info.IsDir() {
			module = candidate

			break
		}
		if dir == "." || dir == "/" {
			return "", "", false
		}
		dir = path.Dir(dir)
	}

	rel := strings.TrimPrefix(strings.TrimPrefix(path.Dir(file), dir), "/")
	if rel == "" {
		return module, ".", true
	}
	if !safeGoDir.MatchString(rel) || strings.Contains(rel, "..") {
		return "", "", false
	}

	return module, "./" + rel, true
}

// lineWith is de eerste regel van text die needle bevat, ingekort; leeg als er geen is.
func lineWith(text, needle string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); strings.Contains(line, needle) {
			if len(line) > 200 {
				line = line[:200] + "…"
			}

			return line
		}
	}

	return ""
}
