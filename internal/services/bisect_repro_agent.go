package services

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"git-client-mx/internal/redact"
)

// Een agent die de reproductie schrijft (docs/nice/geschiedenis.md, 77, tweede stap): de gebruiker
// heeft een symptoom ("de export geeft soms lege regels") maar geen script. De app start dan een agent
// in een wegwerp-worktree, via dezelfde route als de tegenspeler (68): CreateAgents maakt de worktree,
// de frontend start Claude Code erin. De agent levert alleen een script, in een vast bestand.
//
// De agent mag niets anders opleveren dan dat bestand, en wat hij verder aanraakt telt niet. De app
// voert het script nooit uit op eigen gezag: Finish geeft de tekst terug aan de dialoog van de
// bisect met een reproductie, waar de gebruiker hem leest en bevestigt. Daarna controleert
// BisectReproService.Run, zoals bij een script van de gebruiker zelf, dat het faalt op de foute en
// slaagt op de goede commit, voordat er gezocht wordt.
//
// De stand staat alleen in het geheugen. Er is één schrijver per repository tegelijk.

// De fasen van een agent die een reproductie schrijft.
const (
	// ReproWriterIdle: er is geen agent voor deze repository.
	ReproWriterIdle = "idle"
	// ReproWriterRunning: de agent werkt.
	ReproWriterRunning = "running"
	// ReproWriterFinished: het script of een reden dat er geen is, staat er; de worktree is opgeruimd.
	ReproWriterFinished = "finished"
)

const (
	// reproWriterPrefix is het begin van de naam van de worktree van de schrijver.
	reproWriterPrefix = "repro-"
	// ReproScriptFile is het bestand in de worktree van de agent waarin hij het script zet.
	ReproScriptFile = ".mx-repro.sh"
	// maxSymptom is hoe lang de beschrijving van het symptoom mag zijn, in tekens.
	maxSymptom = 2000
)

// reproWriterTask is de vaste opdracht van de agent. %s zijn het symptoom, de foute en de goede commit.
const reproWriterTask = `Write a reproduction script for a problem in this repository. Do not fix the problem.

The symptom, in the words of the user: %s

The problem is present on commit %s (bad) and not yet present on commit %s (good).
Write one POSIX sh script that exits with 0 when the problem is NOT there and with a code from 1 to 124 when it IS there. Exit 125 only when a commit cannot be tested at all, for instance because it does not build for unrelated reasons.
The script runs at the root of a checkout, once for each commit that git bisect tests, so it must build or install what it needs itself, take no input, finish within a few minutes, and leave no state behind that changes its next run.
Write it to the file ` + ReproScriptFile + ` in the root of this worktree, and nowhere else. This worktree is yours to experiment in: you may check out the bad and the good commit here (git checkout --detach <commit>) to try your script on both, but the file ` + ReproScriptFile + ` must be kept outside the checkout's tracked files.
The script must fail on the bad commit and succeed on the good one; run it on both before you report. If you cannot get it to do that, say so honestly and write no file: do not weaken the check until it passes.
Do not commit, push or merge, and do not change any other file that is meant to stay.
When you are done, report your status as done, and put one sentence in the message: what the script checks, or why you could not write one.`

// ReproWriterResult is wat de agent opleverde.
type ReproWriterResult struct {
	// Script is de tekst van het script; leeg als de agent er geen schreef of het niet bruikbaar was.
	Script string `json:"script"`
	// Problem zegt waarom er geen script is; leeg als er een is.
	Problem string `json:"problem"`
	// Report is wat de agent meldde; leeg als hij niets meldde.
	Report   string    `json:"report"`
	Finished time.Time `json:"finished"`
}

// ReproWriterState is waar de schrijver van een repository nu staat.
type ReproWriterState struct {
	// Phase is een van de ReproWriter-constanten.
	Phase string `json:"phase"`
	// Started is wanneer de agent startte; nul bij ReproWriterIdle.
	Started time.Time `json:"started"`
	// Bad en Good zijn de volledige hashes waarvoor hij schrijft.
	Bad  string `json:"bad"`
	Good string `json:"good"`
	// Status is de laatste melding van de agent zolang hij werkt; nil als hij nog niets meldde.
	Status *AgentStatus `json:"status"`
	// Result staat er bij ReproWriterFinished.
	Result *ReproWriterResult `json:"result"`
}

// reproWriterRun is een ronde in het geheugen.
type reproWriterRun struct {
	root      string
	path      string
	branch    string
	phase     string
	started   time.Time
	bad       string
	good      string
	result    *ReproWriterResult
	report    *AgentStatus
	finishing bool
}

// ReproWriterService start een agent die een reproductie schrijft en leest wat hij opleverde.
type ReproWriterService struct {
	workspace *Workspace
	worktrees *WorktreeService
	statuses  *AgentStatuses
	repro     *BisectReproService

	now func() time.Time

	mu     sync.Mutex
	byRoot map[string]*reproWriterRun
	byPath map[string]*reproWriterRun
}

// NewReproWriterService maakt een ReproWriterService. Een done-melding van zijn agent komt niet in de
// merge-wachtrij: er valt niets te mergen, het script is het enige wat telt.
func NewReproWriterService(workspace *Workspace, worktrees *WorktreeService, statuses *AgentStatuses, queue *MergeQueue, repro *BisectReproService) *ReproWriterService {
	s := &ReproWriterService{
		workspace: workspace, worktrees: worktrees, statuses: statuses, repro: repro,
		now: time.Now, byRoot: map[string]*reproWriterRun{}, byPath: map[string]*reproWriterRun{},
	}
	if queue != nil {
		// De tegenspeler (68) zet hier al zijn eigen test; die blijft gelden naast de mijne.
		previous := queue.skip
		queue.skip = func(path string) bool {
			return s.owns(path) || (previous != nil && previous(path))
		}
	}
	if statuses != nil {
		statuses.observe(s.observe)
	}

	return s
}

// owns zegt of path de worktree van een schrijver is.
func (s *ReproWriterService) owns(path string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.byPath[pathKey(path)] != nil
}

// observe onthoudt wat de agent meldt, en leest zijn script als hij done meldt.
func (s *ReproWriterService) observe(path string, status AgentStatus) {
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

func (s *ReproWriterService) autoFinish(run *reproWriterRun) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	if _, err := s.Finish(ctx, run.root); err != nil {
		slog.Warn("reproductie-agent", "root", run.root, "error", err)
	}
}

// Start maakt de wegwerp-worktree van de agent en geeft de opdracht terug, zodat de frontend Claude
// Code erin start. symptom is de beschrijving van de gebruiker; bad (leeg is HEAD) en good zijn
// commits, en good moet een voorouder van bad zijn, zoals bij BisectReproService.Run. Het weigert als
// er voor deze repository al een agent werkt.
func (s *ReproWriterService) Start(ctx context.Context, root, symptom, bad, good string) (StartedTask, error) {
	if err := s.workspace.require(root); err != nil {
		return StartedTask{}, err
	}
	symptom = strings.TrimSpace(strings.ReplaceAll(symptom, "\r\n", "\n"))
	switch {
	case symptom == "":
		return StartedTask{}, invalidArgument("describe the problem first")
	case utf8.RuneCountInString(symptom) > maxSymptom:
		return StartedTask{}, invalidArgument(fmt.Sprintf("the description is longer than %d characters", maxSymptom))
	case strings.ContainsRune(symptom, 0) || !utf8.ValidString(symptom):
		return StartedTask{}, invalidArgument("the description must be text")
	case strings.TrimSpace(good) == "":
		return StartedTask{}, invalidArgument("a good commit is required")
	}
	if strings.TrimSpace(bad) == "" {
		bad = "HEAD"
	}

	badHash, err := s.repro.resolve(ctx, root, strings.TrimSpace(bad))
	if err != nil {
		return StartedTask{}, err
	}
	goodHash, err := s.repro.resolve(ctx, root, strings.TrimSpace(good))
	if err != nil {
		return StartedTask{}, err
	}
	if badHash == goodHash {
		return StartedTask{}, invalidArgument("the good and the bad commit are the same")
	}
	if ok, err := s.workspace.git.IsAncestor(ctx, root, goodHash, badHash); err != nil {
		return StartedTask{}, toError(err)
	} else if !ok {
		return StartedTask{}, invalidArgument("the good commit must be an ancestor of the bad commit")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if current := s.byRoot[root]; current != nil && current.phase == ReproWriterRunning {
		return StartedTask{}, invalidArgument("an agent is already writing a reproduction for this repository")
	}

	task := redact.Secrets(fmt.Sprintf(reproWriterTask, symptom, shortHash(badHash), shortHash(goodHash)))
	name := reproWriterName(s.now())
	paths, err := s.worktrees.CreateAgents(ctx, root, NewAgents{Name: name, Attempts: 1, Task: task, Label: "repro"})
	if err != nil {
		return StartedTask{}, err
	}

	run := &reproWriterRun{
		root: root, path: paths[0], branch: agentBranchPrefix + name,
		phase: ReproWriterRunning, started: s.now().UTC(), bad: badHash, good: goodHash,
	}
	if old := s.byRoot[root]; old != nil {
		delete(s.byPath, pathKey(old.path))
	}
	s.byRoot[root] = run
	s.byPath[pathKey(run.path)] = run

	return StartedTask{Paths: paths, Name: name, Task: task}, nil
}

// reproWriterName is de naam van de worktree van een schrijver: repro-<tijd>.
func reproWriterName(at time.Time) string {
	return reproWriterPrefix + at.UTC().Format("20060102-150405")
}

// State geeft waar de schrijver van de repository nu staat.
func (s *ReproWriterService) State(_ context.Context, root string) (ReproWriterState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.stateLocked(root), nil
}

func (s *ReproWriterService) stateLocked(root string) ReproWriterState {
	run := s.byRoot[root]
	if run == nil {
		return ReproWriterState{Phase: ReproWriterIdle}
	}

	state := ReproWriterState{Phase: run.phase, Started: run.started, Bad: run.bad, Good: run.good, Result: run.result}
	if run.phase == ReproWriterRunning && run.report != nil {
		report := *run.report
		state.Status = &report
	}

	return state
}

// Finish leest het script uit de worktree van de agent en ruimt die op. Het kan vóór zijn
// done-melding, bijvoorbeeld als hij vastzit: wat er dan staat, telt. Een tweede aanroep terwijl de
// eerste loopt, of na afloop, geeft de huidige stand.
func (s *ReproWriterService) Finish(ctx context.Context, root string) (ReproWriterState, error) {
	s.mu.Lock()
	run := s.byRoot[root]
	if run == nil {
		s.mu.Unlock()

		return ReproWriterState{}, &Error{Code: CodeNotFound, Detail: "no reproduction agent for " + root}
	}
	if run.phase != ReproWriterRunning || run.finishing {
		defer s.mu.Unlock()

		return s.stateLocked(root), nil
	}
	run.finishing = true
	s.mu.Unlock()

	result := s.collect(run)
	s.cleanup(run)

	s.mu.Lock()
	defer s.mu.Unlock()
	run.result = &result
	run.phase = ReproWriterFinished
	delete(s.byPath, pathKey(run.path))
	s.statuses.changed(run.path)

	return s.stateLocked(root), nil
}

// Discard stopt de agent en ruimt zijn worktree op, zonder uitkomst.
func (s *ReproWriterService) Discard(_ context.Context, root string) error {
	s.mu.Lock()
	run := s.byRoot[root]
	if run == nil {
		s.mu.Unlock()

		return nil
	}
	if run.finishing {
		s.mu.Unlock()

		return invalidArgument("the script is being read right now")
	}
	wasRunning := run.phase == ReproWriterRunning
	delete(s.byRoot, root)
	delete(s.byPath, pathKey(run.path))
	s.mu.Unlock()

	if wasRunning {
		s.cleanup(run)
	}
	s.statuses.changed(run.path)

	return nil
}

// collect leest het scriptbestand van de agent. Wat de app teruggeeft is alleen tekst: het script
// draait pas als de gebruiker het gelezen en bevestigd heeft.
func (s *ReproWriterService) collect(run *reproWriterRun) ReproWriterResult {
	result := ReproWriterResult{Finished: s.now().UTC()}
	s.mu.Lock()
	if run.report != nil {
		result.Report = run.report.Message
	}
	s.mu.Unlock()

	file := filepath.Join(run.path, ReproScriptFile)
	info, err := os.Lstat(file)
	switch {
	case os.IsNotExist(err):
		result.Problem = "The agent wrote no script."

		return result
	case err != nil:
		result.Problem = "Could not read the script: " + err.Error()

		return result
	case !info.Mode().IsRegular():
		// Een koppeling kan naar een bestand buiten de worktree wijzen.
		result.Problem = "The script is not a regular file."

		return result
	case info.Size() > maxReproScript:
		result.Problem = "The script is longer than 64 kB."

		return result
	}

	data, err := os.ReadFile(file)
	if err != nil {
		result.Problem = "Could not read the script: " + err.Error()

		return result
	}
	script := strings.ReplaceAll(string(data), "\r\n", "\n")
	switch {
	case strings.TrimSpace(script) == "":
		result.Problem = "The script is empty."
	case strings.ContainsRune(script, 0) || !utf8.ValidString(script):
		result.Problem = "The script is not text."
	default:
		result.Script = script
	}

	return result
}

// cleanup stopt de agent en haalt zijn worktree en branch weg. Wat niet lukt, blijft staan voor de
// gebruiker (de cockpit toont hem), met een regel in het log.
func (s *ReproWriterService) cleanup(run *reproWriterRun) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	runner := s.workspace.git
	if s.worktrees.terminals != nil {
		s.worktrees.terminals.closeIn(run.path)
	}
	_ = runner.UnlockWorktree(ctx, run.root, run.path) //nolint:errcheck // Niet gelockt is ook goed.
	removeTrialWorktree(runner, run.root, run.path)
	s.statuses.forget(run.path)

	if err := NewBranchService(s.workspace).Delete(ctx, run.root, run.branch, true); err != nil {
		slog.Warn("reproductie-agent: branch niet weggehaald", "branch", run.branch, "error", err)
	}
}
