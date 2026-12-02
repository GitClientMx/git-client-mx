package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
)

// Een tegenspeler-reviewer (docs/ONTWIKKELEN.md, 68): bij een agent-branch start de app een tweede
// agent in een wegwerp-worktree van die branch, met de vaste opdracht een test te schrijven die op
// deze wijziging faalt, of eerlijk te zeggen dat hij niets vond. De tegenspeler werkt nooit op de
// branch zelf en mag alleen testbestanden toevoegen; wat hij verder aanraakt, telt niet mee.
//
// De start loopt via dezelfde route als een routine (80) en de taakrij: CreateAgents maakt de
// worktree (op een eigen branch vanaf de agent-branch), de frontend start Claude Code erin. Meldt
// de tegenspeler done, of drukt de gebruiker op "Check now", dan controleert de app zelf wat hij
// bracht: de nieuwe tests draaien op de branch (moeten falen) en op de basis (moeten slagen), in
// wegwerp-worktrees. Alleen zo'n test telt als "found"; elk ander geval is "nothing found" of
// "unverified". Daarna ruimt de app de worktree en zijn branch op. Er landt nooit iets: de uitkomst
// is een tekst in het dossier, met de inhoud van de toegevoegde tests, zodat ze niet verloren zijn.
//
// De uitkomst wordt bewaard (adversary_saved.go) en overleeft een herstart; de gevonden test kan op verzoek als commit op een
// voorstel-branch (Propose), nooit op de branch van de agent. Of de uitkomst een poort in de wachtrij is, staat in
// queue_adversary_gate.go.

// De uitkomsten van een tegenspeler-ronde.
const (
	// VerdictFound: een nieuwe test faalt op de branch en slaagt op de basis.
	VerdictFound = "found"
	// VerdictNothing: de tegenspeler vond niets, of zijn tests slagen op de branch.
	VerdictNothing = "nothing_found"
	// VerdictUnverified: er zijn tests, maar de app kon niet aantonen dat ze de wijziging breken.
	VerdictUnverified = "unverified"
)

// De fasen van een tegenspeler-ronde.
const (
	// AdversaryIdle: er is nog geen ronde voor deze branch.
	AdversaryIdle = "idle"
	// AdversaryRunning: de tegenspeler werkt.
	AdversaryRunning = "running"
	// AdversaryChecking: de app draait zijn tests op de branch en de basis.
	AdversaryChecking = "checking"
	// AdversaryFinished: de uitkomst staat er; de worktree is opgeruimd.
	AdversaryFinished = "finished"
)

const (
	// adversaryPrefix is het begin van de naam van de worktree van een tegenspeler.
	adversaryPrefix = "break-"
	// maxAdversaryFiles is hoeveel toegevoegde bestanden de uitkomst bewaart.
	maxAdversaryFiles = 20
	// maxAdversaryFile en maxAdversaryTotal begrenzen de inhoud die de uitkomst meeneemt, in bytes.
	maxAdversaryFile  = 64 << 10
	maxAdversaryTotal = 256 << 10
	// maxAdversaryOutput is hoeveel van het eind van de uitvoer van een controle bewaard blijft.
	maxAdversaryOutput = 16 << 10
	// maxAdversaryNames is hoeveel testnamen de controle hoogstens draait.
	maxAdversaryNames = 50
	// maxAdversaryFileList is hoeveel bestanden de opdracht opsomt.
	maxAdversaryFileList = 40
)

// adversaryTask is de vaste opdracht van de tegenspeler. Het is tekst voor Claude Code; %s zijn de
// branch en het begin van de basis-commit.
const adversaryTask = `You are the adversary of the change on this branch (%s). Your job is to break it.
Read what the branch changed (git diff %s...HEAD), then look for a case where the change is wrong: a bug, an unhandled edge case or a regression.
Write a test that FAILS on this change and would PASS on the code before it (%s). Add new test files only, in the style of this repository's existing tests.
If you cannot find such a test, say so honestly: report that you found nothing. Do not invent a failing test, and do not weaken, skip or delete anything.
Do not change any production code or any existing file. Do not commit, push or merge.
When you are done, report your status as done, and put one or two sentences in the message: what your test checks, or that you found nothing.`

// goTestFunc vindt de testfuncties in een Go-testbestand.
var goTestFunc = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]*)\(\w+ \*testing\.T\)`)

// goBuildFailed herkent een test die niet eens draaide: een compileerfout of een mislukte opzet.
var goBuildFailed = regexp.MustCompile(`\[(?:build|setup) failed\]`)

// AdversaryFile is een testbestand dat de tegenspeler toevoegde.
type AdversaryFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	// Truncated zegt dat Content niet het hele bestand is.
	Truncated bool `json:"truncated"`
}

// AdversaryRunResult is de uitslag van de nieuwe tests op één van beide kanten.
type AdversaryRunResult struct {
	Passed bool `json:"passed"`
	// BuildFailed: de tests compileerden of startten niet; dan zegt een mislukking niets.
	BuildFailed bool   `json:"buildFailed"`
	TimedOut    bool   `json:"timedOut"`
	ExitCode    int    `json:"exitCode"`
	Output      string `json:"output"`
}

// AdversaryCheck is wat de app zelf controleerde: dezelfde tests op de branch en op de basis.
type AdversaryCheck struct {
	Command string `json:"command"`
	// Branch is de uitslag op de branch; Base die op de basis, nil als die niet gedraaid is.
	Branch AdversaryRunResult  `json:"branch"`
	Base   *AdversaryRunResult `json:"base"`
}

// AdversaryResult is de uitkomst van een ronde, voor het dossier.
type AdversaryResult struct {
	// Verdict is VerdictFound, VerdictNothing of VerdictUnverified.
	Verdict string `json:"verdict"`
	// Note legt in één of twee zinnen uit waarom.
	Note string `json:"note"`
	// Report is wat de tegenspeler meldde; leeg als hij niets meldde.
	Report string `json:"report"`
	// Files zijn de toegevoegde testbestanden, met inhoud.
	Files []AdversaryFile `json:"files"`
	// Modified zijn bestaande testbestanden die hij aanpaste: die controleert de app niet.
	Modified []string `json:"modified"`
	// Ignored zijn andere bestanden die hij aanraakte: buiten zijn grenzen, ze tellen niet mee.
	Ignored []string `json:"ignored"`
	// Check is de controle op de branch en de basis; nil als er niets te draaien viel.
	Check    *AdversaryCheck `json:"check"`
	Finished time.Time       `json:"finished"`
}

// AdversaryState is waar de tegenspeler van een branch nu staat.
type AdversaryState struct {
	// Phase is een van de Adversary-constanten.
	Phase string `json:"phase"`
	// Started is wanneer de ronde begon; nul bij AdversaryIdle.
	Started time.Time `json:"started"`
	// Status is de laatste melding van de tegenspeler zolang hij werkt; nil als hij nog niets meldde.
	Status *AgentStatus `json:"status"`
	// Result staat er bij AdversaryFinished.
	Result *AdversaryResult `json:"result"`
	// Restored zegt dat de uitkomst uit een eerdere sessie komt: de ronde zelf loopt niet meer.
	Restored bool `json:"restored"`
	// Head is de tip van de agent-branch toen de ronde begon; Current zegt dat de branch er nog op staat. Anders gaat de uitkomst
	// over een eerdere stand. Alleen bij AdversaryFinished.
	Head    string `json:"head"`
	Current bool   `json:"current"`
	// Proposal is de voorstel-branch die de gebruiker van de gevonden test maakte; leeg als er geen is.
	Proposal string `json:"proposal"`
}

// adversaryRun is een ronde in het geheugen.
type adversaryRun struct {
	root    string
	target  string
	path    string
	branch  string
	phase   string
	started time.Time
	// targetBranch is de agent-branch die aangevallen wordt; proposal de voorstel-branch als de gebruiker er een maakte.
	targetBranch, proposal string
	// head en base zijn de commits waartussen de tegenspeler werkt: de branch zoals hij was, en
	// waar hij van de basis afsplitste.
	head, base string
	result     *AdversaryResult
	// report is het laatste wat de tegenspeler meldde, ook als hij nog niet done was.
	report *AgentStatus
}

// AdversaryService start en controleert tegenspelers. Zie de uitleg bovenaan.
type AdversaryService struct {
	workspace  *Workspace
	worktrees  *WorktreeService
	statuses   *AgentStatuses
	boundaries BoundaryStore
	run        CommandRunner
	notifier   Notifier

	now func() time.Time

	mu sync.Mutex
	// byTarget: de ronde per worktree van de branch; byPath: dezelfde, op de worktree van de tegenspeler.
	byTarget map[string]*adversaryRun
	byPath   map[string]*adversaryRun
}

// NewAdversaryService maakt een AdversaryService. boundaries mag nil zijn: dan noemt de opdracht geen
// grenzen. run draait de tests; zonder run kan de app niets controleren en blijft elke uitkomst
// "unverified". De tegenspeler komt nooit in de merge-wachtrij, ook niet als hij done meldt.
func NewAdversaryService(workspace *Workspace, worktrees *WorktreeService, statuses *AgentStatuses, boundaries BoundaryStore, queue *MergeQueue, run CommandRunner, notifier Notifier) *AdversaryService {
	s := &AdversaryService{
		workspace: workspace, worktrees: worktrees, statuses: statuses, boundaries: boundaries, run: run, notifier: notifier,
		now: time.Now, byTarget: map[string]*adversaryRun{}, byPath: map[string]*adversaryRun{},
	}
	if queue != nil {
		queue.skip = s.owns
		queue.adversary = s.gate
	}
	if statuses != nil {
		statuses.observe(s.observe)
	}

	return s
}

// owns zegt of path de worktree van een tegenspeler is.
func (s *AdversaryService) owns(path string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.byPath[pathKey(path)] != nil
}

// observe onthoudt wat de tegenspeler meldt, en controleert hem als hij done meldt.
func (s *AdversaryService) observe(path string, status AgentStatus) {
	s.mu.Lock()
	run := s.byPath[pathKey(path)]
	if run != nil {
		status.Message = redact.Secrets(status.Message)
		run.report = &status
	}
	s.mu.Unlock()

	if run != nil && status.State == AgentDone {
		go s.autoFinish(run)
	}
}

// autoFinish controleert een tegenspeler die done meldde, op de achtergrond.
func (s *AdversaryService) autoFinish(run *adversaryRun) {
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout+time.Minute)
	defer cancel()

	if _, err := s.Finish(ctx, run.root, run.target); err != nil {
		slog.Warn("tegenspeler", "target", run.target, "error", err)
	}
}

// Start maakt de wegwerp-worktree van de tegenspeler voor de branch van de worktree op path, en
// geeft de opdracht terug, zodat de frontend Claude Code erin start (zoals bij een routine). Het
// weigert als er voor deze branch al een tegenspeler werkt.
func (s *AdversaryService) Start(ctx context.Context, root, path string) (StartedTask, error) {
	wt, err := s.worktrees.find(ctx, root, path)
	if err != nil {
		return StartedTask{}, err
	}
	switch {
	case wt.Prunable:
		return StartedTask{}, &Error{Code: CodeNotFound, Detail: wt.Path}
	case wt.Branch == "" || !strings.HasPrefix(wt.Branch, agentBranchPrefix):
		return StartedTask{}, invalidArgument("only the branch of an agent worktree can be attacked")
	case samePath(wt.Path, root):
		return StartedTask{}, invalidArgument("the worktree of the base branch cannot be attacked")
	}

	runner := s.workspace.git
	head, err := runner.Head(ctx, root)
	if err != nil {
		return StartedTask{}, toError(err)
	}
	base, err := runner.MergeBase(ctx, root, head.Commit, wt.Head)
	if err != nil {
		return StartedTask{}, invalidArgument("the branch has no common history with the base")
	}
	if base == wt.Head {
		return StartedTask{}, invalidArgument("the branch has no commits of its own yet")
	}
	files, err := runner.RangeFiles(ctx, root, base, wt.Head)
	if err != nil {
		return StartedTask{}, toError(err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if current := s.byTarget[pathKey(wt.Path)]; current != nil && (current.phase == AdversaryRunning || current.phase == AdversaryChecking) {
		return StartedTask{}, invalidArgument("an adversary is already working on this branch")
	}

	main, err := s.mainOf(ctx, root)
	if err != nil {
		return StartedTask{}, err
	}
	task, err := s.prompt(main, wt.Branch, base, files)
	if err != nil {
		return StartedTask{}, err
	}

	name := adversaryName(filepath.Base(wt.Path), s.now())
	paths, err := s.worktrees.CreateAgents(ctx, root, NewAgents{Name: name, Base: wt.Branch, Attempts: 1, Task: task})
	if err != nil {
		return StartedTask{}, err
	}

	run := &adversaryRun{
		root: root, target: wt.Path, path: paths[0], branch: agentBranchPrefix + name, targetBranch: wt.Branch,
		phase: AdversaryRunning, started: s.now().UTC(), head: wt.Head, base: base,
	}
	if old := s.byTarget[pathKey(wt.Path)]; old != nil {
		delete(s.byPath, pathKey(old.path))
	}
	s.byTarget[pathKey(wt.Path)] = run
	s.byPath[pathKey(run.path)] = run

	return StartedTask{Paths: paths, Name: name, Task: task}, nil
}

// adversaryName is de naam van de worktree van een tegenspeler: break-<naam>-<tijd>, hoogstens 64 tekens.
func adversaryName(target string, at time.Time) string {
	suffix := "-" + at.UTC().Format("150405")
	name := adversaryPrefix + target
	if limit := 64 - len(suffix); len(name) > limit {
		name = name[:limit]
	}

	return name + suffix
}

// prompt maakt de opdracht: de vaste tekst, de bestanden van de branch, de testbestanden-regel en
// de grenzen voor agents (25), zodat de tegenspeler ze kent voordat hij begint.
func (s *AdversaryService) prompt(main, branch, base string, files []git.CommitFile) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, adversaryTask, branch, shortHash(base), shortHash(base))

	b.WriteString("\n\nThe branch changed these files: ")
	for i, file := range files[:min(len(files), maxAdversaryFileList)] {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(file.Path)
	}
	if len(files) > maxAdversaryFileList {
		fmt.Fprintf(&b, " and %d more", len(files)-maxAdversaryFileList)
	}
	b.WriteString(".\nYou may only add new test files (and test data next to them); everything else is off limits, and the app ignores any other file you touch.")

	if s.boundaries != nil {
		boundaries, err := s.boundaries.AgentBoundaries(main)
		if err != nil {
			return "", toError(err)
		}
		if len(boundaries) > 0 {
			b.WriteString("\nThese paths are off limits as well: ")
			for i, boundary := range boundaries[:min(len(boundaries), maxBoundaryLines)] {
				if i > 0 {
					b.WriteString("; ")
				}
				b.WriteString(boundary.Pattern)
				if boundary.Reason != "" {
					b.WriteString(" (" + boundary.Reason + ")")
				}
			}
			b.WriteString(".")
		}
	}

	// Alles wat naar Claude gaat, gaat eerst door redact.
	return redact.Secrets(b.String()), nil
}

// State geeft waar de tegenspeler van de branch van de worktree op path nu staat.
func (s *AdversaryService) State(ctx context.Context, root, path string) (AdversaryState, error) {
	s.mu.Lock()
	run := s.byTarget[pathKey(path)]
	if run == nil {
		s.mu.Unlock()

		// Geen ronde in het geheugen: misschien een uitkomst uit een eerdere sessie.
		return s.restored(ctx, root, path), nil
	}

	state := AdversaryState{Phase: run.phase, Started: run.started, Result: run.result, Head: run.head, Proposal: run.proposal}
	if run.phase == AdversaryRunning && run.report != nil {
		report := *run.report
		state.Status = &report
	}
	s.mu.Unlock()

	// Alleen bij een klare uitkomst: tijdens het werk wordt dit vaak gevraagd, en het kost een git-aanroep.
	if state.Phase == AdversaryFinished {
		state.Current = s.currentOf(ctx, root, path, state.Head)
	}

	return state, nil
}

// Finish controleert wat de tegenspeler bracht, ruimt zijn worktree op en bewaart de uitkomst. Het
// kan vóór zijn done-melding, bijvoorbeeld als hij vastzit: wat er dan staat, telt. Een tweede
// aanroep terwijl de eerste loopt, of na afloop, geeft de huidige stand.
func (s *AdversaryService) Finish(ctx context.Context, root, path string) (AdversaryState, error) {
	s.mu.Lock()
	run := s.byTarget[pathKey(path)]
	if run == nil {
		s.mu.Unlock()

		return AdversaryState{}, &Error{Code: CodeNotFound, Detail: "no adversary for " + path}
	}
	if run.phase != AdversaryRunning {
		s.mu.Unlock()

		return s.State(ctx, root, path)
	}
	run.phase = AdversaryChecking
	s.mu.Unlock()
	s.statuses.changed(run.path)

	result := s.check(ctx, run)
	s.cleanup(run)

	s.mu.Lock()
	run.result = &result
	run.phase = AdversaryFinished
	delete(s.byPath, pathKey(run.path))
	s.mu.Unlock()
	s.saveRun(ctx, run)
	s.statuses.changed(run.path)

	return s.State(ctx, root, path)
}

// Discard stopt de tegenspeler van de branch en ruimt zijn worktree op, zonder uitkomst.
func (s *AdversaryService) Discard(ctx context.Context, root, path string) error {
	s.mu.Lock()
	run := s.byTarget[pathKey(path)]
	if run == nil {
		s.mu.Unlock()

		// Ook een uitkomst uit een eerdere sessie gaat weg: anders komt hij bij de volgende State terug.
		s.forgetSaved(ctx, root, path)

		return nil
	}
	if run.phase == AdversaryChecking {
		s.mu.Unlock()

		return invalidArgument("the adversary is being checked right now")
	}
	wasRunning := run.phase == AdversaryRunning
	delete(s.byTarget, pathKey(path))
	delete(s.byPath, pathKey(run.path))
	s.mu.Unlock()

	s.forgetSaved(ctx, root, path)

	if wasRunning {
		s.cleanup(run)
	}
	s.statuses.changed(run.path)

	return nil
}

// check bepaalt de uitkomst uit wat er in de worktree van de tegenspeler staat.
func (s *AdversaryService) check(ctx context.Context, run *adversaryRun) AdversaryResult {
	result := AdversaryResult{Files: []AdversaryFile{}, Modified: []string{}, Ignored: []string{}, Finished: s.now().UTC()}
	s.mu.Lock()
	if run.report != nil {
		result.Report = run.report.Message
	}
	s.mu.Unlock()

	found, err := s.collect(ctx, run, &result)
	if err != nil {
		result.Verdict = VerdictUnverified
		result.Note = "Could not read what the adversary left behind: " + err.Error()

		return result
	}
	if len(result.Files) == 0 {
		result.Verdict = VerdictNothing
		result.Note = "The adversary added no test files."
		if len(result.Modified)+len(result.Ignored) > 0 {
			result.Note += " What else it touched is not used."
		}

		return result
	}

	s.verify(ctx, run, found, &result)

	return result
}

// addedFile is een toegevoegd testbestand, met zijn plaats in de worktree van de tegenspeler.
type addedFile struct {
	path string
	data []byte
}

// collect sorteert wat de tegenspeler veranderde: toegevoegde testbestanden (met inhoud),
// aangepaste bestaande tests, en al het andere. Wat hij deed telt alleen mee voor zover het een
// regulier bestand binnen zijn worktree is.
func (s *AdversaryService) collect(ctx context.Context, run *adversaryRun, result *AdversaryResult) ([]addedFile, error) {
	runner := s.workspace.git

	status, err := runner.Status(ctx, run.path)
	if err != nil {
		return nil, err
	}
	touched := map[string]git.ChangeKind{}
	for _, file := range status.Files {
		change := file.Unstaged
		if change == "" {
			change = file.Staged
		}
		touched[file.Path] = change
	}
	// Heeft hij toch gecommit, dan telt dat net zo goed.
	if tip, err := runner.Head(ctx, run.path); err == nil && tip.Commit != "" && tip.Commit != run.head {
		committed, err := runner.TreeFiles(ctx, run.path, run.head, tip.Commit)
		if err != nil {
			return nil, err
		}
		for _, file := range committed {
			if _, ok := touched[file.Path]; !ok {
				touched[file.Path] = file.Change
			}
		}
	}

	listing, err := runner.Read(ctx, run.root, "ls-tree", "-r", "--name-only", "-z", run.head)
	if err != nil {
		return nil, err
	}
	existing := map[string]bool{}
	for _, name := range strings.Split(strings.TrimRight(string(listing), "\x00"), "\x00") {
		existing[name] = true
	}

	paths := make([]string, 0, len(touched))
	for p := range touched {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	var added []addedFile
	total := 0
	for _, p := range paths {
		switch {
		case !isTestSupport(p):
			result.Ignored = append(result.Ignored, p)
		case existing[p]:
			result.Modified = append(result.Modified, p)
		case touched[p] == git.ChangeDeleted:
			result.Ignored = append(result.Ignored, p)
		default:
			data, ok := readRegular(run.path, p)
			if !ok || len(added) >= maxAdversaryFiles || total+len(data) > maxAdversaryTotal {
				result.Ignored = append(result.Ignored, p)

				continue
			}
			total += len(data)
			added = append(added, addedFile{path: p, data: data})

			file := AdversaryFile{Path: p, Content: strings.ToValidUTF8(string(data), "�")}
			if len(data) > maxAdversaryFile {
				file.Content, file.Truncated = strings.ToValidUTF8(string(data[:maxAdversaryFile]), "�"), true
			}
			result.Files = append(result.Files, file)
		}
	}

	return added, nil
}

// isTestSupport zegt of een pad een test is of testdata ernaast: wat de tegenspeler mag toevoegen.
func isTestSupport(file string) bool {
	return isTestFile(file) || inDir(file, "testdata") || inDir(file, "__fixtures__") || inDir(file, "__mocks__")
}

// readRegular leest het bestand file in dir, alleen als het een gewoon bestand is dat binnen dir
// blijft: geen symlink, geen pad omhoog.
func readRegular(dir, file string) ([]byte, bool) {
	if !filepath.IsLocal(filepath.FromSlash(file)) {
		return nil, false
	}
	full := filepath.Join(dir, filepath.FromSlash(file))
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, false
	}

	return data, true
}

// verify draait de nieuwe tests op de branch en op de basis en vult de uitkomst: Go, en JavaScript, TypeScript en PHP als het project
// een testscript of PHPUnit heeft (adversary_langs.go). Voor andere talen, of als de afhankelijkheden ontbreken, blijft het "unverified".
func (s *AdversaryService) verify(ctx context.Context, run *adversaryRun, added []addedFile, result *AdversaryResult) {
	result.Verdict = VerdictUnverified

	plan, note := s.plan(ctx, run, added)
	if plan.command != "" && s.run == nil {
		plan.command, note = "", "The tests could not be run from here, so this was not checked."
	}
	if plan.command == "" {
		result.Note = note

		return
	}
	// Testbestanden in een taal die de app niet kan draaien, zeggen niets mee; de gebruiker leest dat erbij.
	defer func() {
		if plan.skipped > 0 {
			result.Note += fmt.Sprintf(" %d added test file(s) could not be run here and were not checked.", plan.skipped)
		}
	}()

	check := &AdversaryCheck{Command: plan.command}
	result.Check = check

	check.Branch = s.runOn(ctx, run, run.head, added, plan)
	switch {
	case check.Branch.BuildFailed:
		result.Note = "The new tests do not compile or start on the branch, so they show nothing."

		return
	case check.Branch.TimedOut:
		result.Note = "The new tests timed out on the branch."

		return
	case check.Branch.Passed:
		result.Verdict = VerdictNothing
		result.Note = "The new tests pass on the branch, so they do not break it."

		return
	}

	base := s.runOn(ctx, run, run.base, added, plan)
	check.Base = &base
	switch {
	case base.Passed:
		result.Verdict = VerdictFound
		result.Note = "The new tests fail on the branch and pass on the base: the change breaks something that worked."
	case base.BuildFailed:
		result.Note = "The new tests fail on the branch, but they do not compile on the base, so it is not shown that the change caused it."
	default:
		result.Note = "The new tests fail on the branch and on the base, so the change is not shown to cause it."
	}
}

// goTestsOf geeft de namen van de testfuncties in de toegevoegde Go-tests, en hun pakketten als
// argument van `go test`. Leeg als er geen Go-tests zijn of de root geen go.mod heeft.
func goTestsOf(ctx context.Context, runner *git.Runner, run *adversaryRun, added []addedFile) (names, dirs []string) {
	listing, err := runner.Read(ctx, run.root, "ls-tree", "-r", "--name-only", "-z", run.head)
	if err != nil {
		return nil, nil
	}
	tree := map[string]bool{}
	for _, name := range strings.Split(strings.TrimRight(string(listing), "\x00"), "\x00") {
		tree[name] = true
	}

	for _, file := range added {
		if !isGoTest(file.path) {
			continue
		}
		for _, match := range goTestFunc.FindAllSubmatch(file.data, -1) {
			if name := string(match[1]); !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		if dir := goTestDir(file.path, tree); dir != "" && !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	sort.Strings(names)
	sort.Strings(dirs)
	if len(names) > maxAdversaryNames {
		names = names[:maxAdversaryNames]
	}

	return names, dirs
}

// runOn zet de testbestanden in een wegwerp-worktree van commit en draait het commando van plan erin, met de mappen van plan.links
// geleend van de worktree van de agent. De koppelingen gaan er altijd eerst weer uit, en pas dan de worktree; lukt dat niet, dan blijft de
// worktree staan.
func (s *AdversaryService) runOn(ctx context.Context, run *adversaryRun, commit string, added []addedFile, plan adversaryPlan) AdversaryRunResult {
	out := &tailWriter{limit: maxAdversaryOutput}
	res := AdversaryRunResult{ExitCode: -1}
	fail := func(text string) AdversaryRunResult {
		res.Output = text

		return res
	}

	dir, err := trialPath(s.worktrees.trials)
	if err == nil {
		err = s.workspace.git.AddDetachedWorktree(ctx, run.root, dir, commit)
	}
	if err != nil {
		return fail("Could not check out " + shortHash(commit) + ": " + err.Error())
	}
	var links []string
	defer func() {
		if unlinkAll(links) {
			removeTrialWorktree(s.workspace.git, run.root, dir)
		}
	}()

	for _, file := range added {
		target := filepath.Join(dir, filepath.FromSlash(file.path))
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return fail("Could not place " + file.path + ": " + err.Error())
		}
		if err := os.WriteFile(target, file.data, 0o600); err != nil {
			return fail("Could not place " + file.path + ": " + err.Error())
		}
	}

	links, err = linkDependencies(run.target, dir, plan.links)
	if err != nil {
		return fail("Could not lend the dependencies of the agent's worktree: " + err.Error())
	}
	before := entriesOf(links)

	runCtx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()

	code, err := s.run(runCtx, dir, plan.command, out)
	// Vite en Vitest schrijven een cache in node_modules; die hoort niet in de map van de agent terecht te komen.
	defer removeNewCaches(links, before)

	res.ExitCode = code
	res.TimedOut = errors.Is(runCtx.Err(), context.DeadlineExceeded)
	res.Passed = err == nil && code == 0
	if err != nil && !res.TimedOut {
		fmt.Fprintf(out, "\n%s\n", err)
	}
	res.Output = redact.Secrets(out.String())
	res.BuildFailed = !res.Passed && plan.buildFailed.MatchString(res.Output)

	return res
}

// cleanup stopt de tegenspeler en haalt zijn worktree en branch weg. Wat niet lukt, blijft staan
// voor de gebruiker (de cockpit toont hem), met een regel in het log.
func (s *AdversaryService) cleanup(run *adversaryRun) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	runner := s.workspace.git
	if s.worktrees.terminals != nil {
		s.worktrees.terminals.closeIn(run.path)
	}
	// De lock van de app staat erop zolang Claude Code liep; zonder weigert git de verwijdering.
	_ = runner.UnlockWorktree(ctx, run.root, run.path) //nolint:errcheck // Niet gelockt is ook goed.
	removeTrialWorktree(runner, run.root, run.path)
	s.statuses.forget(run.path)

	if err := NewBranchService(s.workspace).Delete(ctx, run.root, run.branch, true); err != nil {
		slog.Warn("tegenspeler: branch niet weggehaald", "branch", run.branch, "error", err)
	}
}

// mainOf geeft de hoofdwerkmap van de repository van root.
func (s *AdversaryService) mainOf(ctx context.Context, root string) (string, error) {
	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return "", toError(err)
	}
	if len(worktrees) == 0 {
		return "", &Error{Code: CodeInternal, Detail: "git listed no worktrees"}
	}

	return worktrees[0].Path, nil
}
