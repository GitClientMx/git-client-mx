package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// Een run van de herhaalset. Per taak maakt de app een wegwerp-worktree vanaf de commit waarop de oorspronkelijke agent begon, en geeft
// de opdracht terug zodat de frontend Claude Code erin start (zoals bij de tegenspeler en de routines). Meldt een agent done, dan oordeelt
// de app zelf over wat hij bracht:
//
//   - de tests van de repository slagen op wat hij bracht (zoals de merge-wachtrij ze draait);
//   - de wachtrij zou geen smell vinden (overgeslagen tests, onderdrukte waarschuwingen, ...);
//   - hij raakte minstens MinGoldenOverlap procent van de bestanden die destijds landden;
//   - en als dat allemaal klopt, zegt Claude of hij hetzelfde doet als de oude diff. Alleen "different" laat de taak alsnog falen: een
//     oordeel van Claude dat niet kwam (geen sleutel, een fout), telt niet mee en staat erbij als "unknown".
//
// Zo kost Claude alleen een aanroep voor wat mechanisch slaagde, en blijft het oordeel te verklaren: elke fail noemt zijn redenen. Zijn alle
// taken beoordeeld, dan ruimt de app de worktrees en branches op en bewaart de uitslag. Er landt nooit iets, en niets komt in de merge-wachtrij.
//
// De agents zelf mogen tegelijk werken; het zijn de testruns die de machine zwaar belasten. Daarom draait er van de herhaalset hoogstens één
// testrun tegelijk, en geen zolang de merge-wachtrij van de repository zelf test: wat de gebruiker wil mergen gaat voor. Een herhaling die
// wacht, staat als "waiting for tests" in de stand.

// De fasen van een run.
const (
	// GoldenIdle: er loopt geen run.
	GoldenIdle = "idle"
	// GoldenRunning: de agents werken.
	GoldenRunning = "running"
	// GoldenFinished: de uitslag staat in Result en is bewaard; de worktrees zijn opgeruimd.
	GoldenFinished = "finished"
)

// De oordelen over één taak.
const (
	// GoldenPass: alle controles klopten.
	GoldenPass = "pass"
	// GoldenFail: minstens een controle klopte niet; Reasons zegt welke.
	GoldenFail = "fail"
	// GoldenError: de app kon niet tot een oordeel komen, bijvoorbeeld omdat git faalde.
	GoldenError = "error"
)

// De oordelen van Claude over een herhaling naast de referentie.
const (
	// GoldenSame: dezelfde wijziging in andere woorden.
	GoldenSame = "same"
	// GoldenPartly: een deel van wat de referentie deed.
	GoldenPartly = "partly"
	// GoldenDifferent: iets anders dan de referentie.
	GoldenDifferent = "different"
	// GoldenUnknown: Claude kon niet gevraagd worden, of het antwoord was onbruikbaar.
	GoldenUnknown = "unknown"
)

const (
	// goldenSuffix gaat achter elke opdracht: een herhaling moet committen, anders ziet de app alleen wat er toevallig in de map staat.
	goldenSuffix = "\n\nWork on this branch and commit your work when you are done. Do not push or merge. When you are done, report your status as done."
	// maxGoldenDiff is hoeveel van de diff van een herhaling naar Claude gaat.
	maxGoldenDiff = maxGoldenRefDiff
	// maxGoldenNote is hoe lang een toelichting van Claude in de uitslag mag zijn.
	maxGoldenNote = 400
	// goldenJudgeTimeout is hoe lang het oordeel over één herhaling duurt, zonder het wachten op en het draaien van de tests.
	goldenJudgeTimeout = 10 * time.Minute
	// goldenMaxWait is hoe lang een herhaling op een vrij testslot wacht; daarna kan hij niet getest worden en staat dat in de uitslag.
	goldenMaxWait = time.Hour
	// goldenTestPoll is hoe vaak een wachtende herhaling kijkt of de merge-wachtrij nog test.
	goldenTestPoll = 2 * time.Second
)

// GoldenCompareInput is wat Claude te lezen krijgt om een herhaling naast de referentie te leggen. De diffs zijn al door redact.
type GoldenCompareInput struct {
	Task        string
	RefFiles    []string
	RefDiff     string
	ReplayFiles []string
	ReplayDiff  string
}

// GoldenComparer laat Claude een herhaling naast de referentie leggen; in de desktop-app internal/assistant. Een fout (geen sleutel) is
// geen reden om de taak te laten falen.
type GoldenComparer interface {
	CompareGolden(ctx context.Context, root string, input GoldenCompareInput) (settings.GoldenCompare, error)
}

// GoldenReplayState is waar één herhaling nu staat.
type GoldenReplayState struct {
	TaskID string `json:"taskId"`
	Task   string `json:"task"`
	// Message is het laatste wat de agent meldde; leeg als hij nog niets meldde.
	Message string `json:"message"`
	// Judged zegt dat de app over deze herhaling heeft geoordeeld; Verdict is dan het oordeel.
	Judged  bool   `json:"judged"`
	Verdict string `json:"verdict"`
	// Judging zegt dat de agent klaar is en de app er mee bezig is; Waiting dat hij daarbij op een vrij testslot wacht.
	Judging bool `json:"judging"`
	Waiting bool `json:"waiting"`
}

// GoldenRunState is waar de run van de repository nu staat.
type GoldenRunState struct {
	// Phase is een van de Golden-constanten.
	Phase   string    `json:"phase"`
	Cause   string    `json:"cause"`
	Started time.Time `json:"started"`
	// Replays staan op volgorde van de set.
	Replays []GoldenReplayState `json:"replays"`
	// Result staat er bij GoldenFinished.
	Result *settings.GoldenRun `json:"result"`
}

// goldenReplay is een herhaling in het geheugen.
type goldenReplay struct {
	disposableAgent
	task   settings.GoldenTask
	judged bool
	// waiting zegt dat de herhaling wacht op een vrij testslot.
	waiting bool
	result  *settings.GoldenResult
}

// goldenRun is een run in het geheugen.
type goldenRun struct {
	id, root, main, cause string
	started               time.Time
	phase                 string
	replays               []*goldenReplay
	saved                 *settings.GoldenRun
}

// GoldenService beheert de herhaalset en laat hem draaien. Zie de uitleg bovenaan.
type GoldenService struct {
	workspace *Workspace
	worktrees *WorktreeService
	statuses  *AgentStatuses
	queue     *MergeQueue
	prompts   *PromptService
	store     GoldenStore
	comparer  GoldenComparer

	now func() time.Time
	// testGate laat hoogstens één testrun van de herhaalset tegelijk toe; testPoll is hoe vaak een wachtende kijkt of de wachtrij nog test.
	testGate chan struct{}
	testPoll time.Duration

	mu sync.Mutex
	// byRoot: de run per hoofdwerkmap; agents: dezelfde herhalingen, op hun worktree.
	byRoot map[string]*goldenRun
	agents disposableAgents
}

// NewGoldenService maakt een GoldenService. queue draait de tests en vindt de smells; zonder queue blijft elke herhaling mechanisch
// ongetoetst en faalt hij. prompts mag nil zijn: dan blijven de opdrachten van de herhalingen in de promptbibliotheek staan. comparer
// mag nil zijn: dan blijft het oordeel van elke geslaagde herhaling "unknown". Een done-melding van een herhaling komt nooit in de
// merge-wachtrij.
func NewGoldenService(workspace *Workspace, worktrees *WorktreeService, statuses *AgentStatuses, queue *MergeQueue, prompts *PromptService, store GoldenStore, comparer GoldenComparer) *GoldenService {
	s := &GoldenService{
		workspace: workspace, worktrees: worktrees, statuses: statuses, queue: queue, prompts: prompts, store: store, comparer: comparer,
		now: time.Now, byRoot: map[string]*goldenRun{}, testGate: make(chan struct{}, 1), testPoll: goldenTestPoll,
	}
	s.agents.mu = &s.mu
	if queue != nil {
		// De tegenspeler en de schrijver van een reproductie zetten hier al hun eigen test; die blijven gelden naast de mijne.
		previous := queue.skip
		queue.skip = func(path string) bool {
			return s.agents.owns(path) || (previous != nil && previous(path))
		}
	}
	if statuses != nil {
		statuses.observe(s.agents.observe)
	}

	return s
}

// Start maakt voor elke taak van de set een wegwerp-worktree vanaf zijn beginstand, en geeft de opdrachten terug, zodat de frontend Claude
// Code in elk ervan start. cause is waarom de gebruiker de set draait (mag leeg zijn). Het weigert als er al een run loopt, bij een lege
// set, en als een beginstand niet meer in de repository staat; dan haalt het wat het al maakte weer weg.
func (s *GoldenService) Start(ctx context.Context, root, cause string) ([]StartedTask, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return nil, err
	}
	tasks, err := s.store.GoldenTasks(main)
	if err != nil {
		return nil, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if len(tasks) == 0 {
		return nil, invalidArgument("mark at least one finished task for the set first")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if current := s.byRoot[pathKey(main)]; current != nil && current.phase == GoldenRunning {
		return nil, invalidArgument("a run of the set is already going")
	}

	run := &goldenRun{
		id: lessonID()[:6], root: root, main: main, started: s.now().UTC(), phase: GoldenRunning,
		cause: textutil.Cut(strings.TrimSpace(redact.Secrets(cause)), 200),
	}
	started := make([]StartedTask, 0, len(tasks))

	for i, task := range tasks {
		replay, begun, err := s.begin(ctx, run, i, task)
		if err != nil {
			s.undo(run)

			return nil, err
		}

		replay.finish = func() { s.replayDone(run, replay) }
		run.replays = append(run.replays, replay)
		s.agents.add(&replay.disposableAgent)
		started = append(started, begun)
	}
	s.byRoot[pathKey(main)] = run

	return started, nil
}

// begin maakt de worktree van één herhaling: een tijdelijke branch op de beginstand, een agent-branch daarvan af, en dan de tijdelijke
// branch weer weg. De aanroeper houdt mu vast.
func (s *GoldenService) begin(ctx context.Context, run *goldenRun, index int, task settings.GoldenTask) (*goldenReplay, StartedTask, error) {
	runner := s.workspace.git
	name := fmt.Sprintf("golden-%s-%d", run.id, index+1)
	temp := "golden-base-" + run.id + "-" + fmt.Sprint(index+1)

	if err := runner.CreateBranch(ctx, run.root, temp, task.Base, false); err != nil {
		return nil, StartedTask{}, invalidArgument("the commit this task started from is no longer in the repository: " + git.ShortHash(task.Base))
	}
	defer func() {
		if err := runner.DeleteBranch(ctx, run.root, temp, true); err != nil {
			slog.Warn("herhaalset: tijdelijke branch niet weggehaald", "branch", temp, "error", err)
		}
	}()

	text := task.Task + goldenSuffix
	paths, err := s.worktrees.CreateAgents(ctx, run.root, NewAgents{Name: name, Base: temp, Attempts: 1, Task: text})
	if err != nil {
		return nil, StartedTask{}, err
	}

	replay := &goldenReplay{
		disposableAgent: disposableAgent{root: run.root, path: paths[0], branch: agentBranchPrefix + name},
		task:            task,
	}

	return replay, StartedTask{Paths: paths, Name: name, Task: text}, nil
}

// undo haalt de herhalingen van een run weg die niet van de grond kwam. De aanroeper houdt mu vast.
func (s *GoldenService) undo(run *goldenRun) {
	for _, replay := range run.replays {
		s.agents.drop(&replay.disposableAgent)
		s.agents.discard(s.worktrees, s.statuses, &replay.disposableAgent, "herhaalset")
	}
	s.forgetPrompts(run)
}

// forgetPrompts haalt de opdrachten van de herhalingen uit de promptbibliotheek: ze horen er niet in.
func (s *GoldenService) forgetPrompts(run *goldenRun) {
	branches := make([]string, 0, len(run.replays))
	for _, replay := range run.replays {
		branches = append(branches, replay.branch)
	}
	s.prompts.forget(run.main, branches)
}

// State geeft waar de run van de repository nu staat.
func (s *GoldenService) State(ctx context.Context, root string) (GoldenRunState, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return GoldenRunState{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	run := s.byRoot[pathKey(main)]
	if run == nil {
		return GoldenRunState{Phase: GoldenIdle, Replays: []GoldenReplayState{}}, nil
	}

	state := GoldenRunState{Phase: run.phase, Cause: run.cause, Started: run.started, Result: run.saved, Replays: make([]GoldenReplayState, 0, len(run.replays))}
	for _, replay := range run.replays {
		item := GoldenReplayState{
			TaskID: replay.task.ID, Task: goldenTaskLabel(replay.task.Task), Judged: replay.result != nil,
			Judging: replay.judged && replay.result == nil, Waiting: replay.waiting,
		}
		if replay.report != nil {
			item.Message = replay.report.Message
		}
		if replay.result != nil {
			item.Verdict = replay.result.Verdict
		}
		state.Replays = append(state.Replays, item)
	}

	return state, nil
}

// replayDone oordeelt over een herhaling, en rondt de run af als dit de laatste was. Het draait op de achtergrond als de agent done meldt,
// en in Finish voor een agent die vastzit.
func (s *GoldenService) replayDone(run *goldenRun, replay *goldenReplay) {
	s.mu.Lock()
	if replay.judged || run.phase != GoldenRunning {
		s.mu.Unlock()

		return
	}
	replay.judged = true
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), goldenJudgeTimeout)
	result := s.judge(ctx, run, replay)
	cancel()

	s.mu.Lock()
	replay.result = &result
	last := !slices.ContainsFunc(run.replays, func(r *goldenReplay) bool { return r.result == nil })
	s.mu.Unlock()
	s.statuses.changed(replay.path)

	if last {
		s.complete(run)
	}
}

// Finish oordeelt nu over de herhalingen die nog geen done meldden, bijvoorbeeld omdat een agent vastzit: wat er dan in zijn worktree
// staat, telt. Daarna staat de uitslag er. Zonder run geeft het een fout.
func (s *GoldenService) Finish(ctx context.Context, root string) (GoldenRunState, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return GoldenRunState{}, err
	}

	s.mu.Lock()
	run := s.byRoot[pathKey(main)]
	if run == nil {
		s.mu.Unlock()

		return GoldenRunState{}, &Error{Code: CodeNotFound, Detail: "no run of the set"}
	}
	pending := slices.DeleteFunc(slices.Clone(run.replays), func(r *goldenReplay) bool { return r.judged })
	s.mu.Unlock()

	var wg sync.WaitGroup
	for _, replay := range pending {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.replayDone(run, replay)
		}()
	}
	wg.Wait()

	return s.State(ctx, root)
}

// Discard stopt de run van de repository en ruimt alles op, zonder uitslag.
func (s *GoldenService) Discard(ctx context.Context, root string) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}

	s.mu.Lock()
	run := s.byRoot[pathKey(main)]
	if run == nil {
		s.mu.Unlock()

		return nil
	}
	run.phase = GoldenFinished
	delete(s.byRoot, pathKey(main))
	s.undo(run)
	s.mu.Unlock()

	return nil
}

// complete bewaart de uitslag van een run waarover alles beoordeeld is, en ruimt de worktrees op.
func (s *GoldenService) complete(run *goldenRun) {
	s.mu.Lock()
	if run.phase != GoldenRunning {
		s.mu.Unlock()

		return
	}
	run.phase = GoldenFinished

	bar, err := s.goldenBar(run.main)
	if err != nil {
		bar = DefaultGoldenBar
	}
	saved := settings.GoldenRun{ID: run.id, At: run.started, Cause: run.cause, Bar: bar, Results: make([]settings.GoldenResult, 0, len(run.replays))}
	for _, replay := range run.replays {
		saved.Results = append(saved.Results, *replay.result)
		if replay.result.Verdict == GoldenPass {
			saved.Passed++
		}
		s.agents.drop(&replay.disposableAgent)
	}
	run.saved = &saved
	s.mu.Unlock()

	for _, replay := range run.replays {
		s.agents.discard(s.worktrees, s.statuses, &replay.disposableAgent, "herhaalset")
	}
	s.forgetPrompts(run)

	if err := s.saveRun(run.main, saved); err != nil {
		slog.Warn("herhaalset: uitslag niet bewaard", "run", run.id, "error", err)
	}
}

// saveRun voegt de uitslag toe aan wat de repository bewaart, en houdt hoogstens MaxGoldenRuns over.
func (s *GoldenService) saveRun(main string, run settings.GoldenRun) error {
	runs, err := s.store.GoldenRuns(main)
	if err != nil {
		return err
	}
	runs = append(runs, run)
	if len(runs) > MaxGoldenRuns {
		runs = runs[len(runs)-MaxGoldenRuns:]
	}

	return s.store.SetGoldenRuns(main, runs)
}

// judge bepaalt de uitslag van één herhaling uit wat er in zijn worktree staat. Wat de agent niet committe, commit de app: de worktree is
// van de herhaling en gaat zo weg.
func (s *GoldenService) judge(ctx context.Context, run *goldenRun, replay *goldenReplay) settings.GoldenResult {
	result := settings.GoldenResult{
		TaskID: replay.task.ID, Task: goldenTaskLabel(replay.task.Task), Reasons: []string{}, Smells: []string{}, Files: []string{}, Tests: "none",
	}
	failed := func(reason string) settings.GoldenResult {
		result.Verdict = GoldenError
		result.Reasons = append(result.Reasons, reason)

		return result
	}

	runner := s.workspace.git
	status, err := runner.Status(ctx, replay.path)
	if err != nil {
		return failed("Could not read the worktree of the repeat: " + err.Error())
	}
	if len(status.Files) > 0 {
		if _, err := runner.Run(ctx, replay.path, "add", "-A"); err != nil {
			return failed("Could not save what the agent left uncommitted: " + err.Error())
		}
		if err := runner.Commit(ctx, replay.path, "Repeat of a task from the set", false); err != nil {
			return failed("Could not save what the agent left uncommitted: " + err.Error())
		}
	}

	tip, err := runner.Head(ctx, replay.path)
	if err != nil || tip.Commit == "" {
		return failed("Could not read the commit of the repeat.")
	}
	base := replay.task.Base
	if tip.Commit == base {
		result.Verdict = GoldenFail
		result.Reasons = append(result.Reasons, "The agent changed nothing.")

		return result
	}

	files, err := runner.RangeFiles(ctx, run.root, base, tip.Commit)
	if err != nil {
		return failed("Could not read what the repeat changed: " + err.Error())
	}
	for _, file := range files {
		if len(result.Files) < maxGoldenFiles {
			result.Files = append(result.Files, file.Path)
		}
	}

	s.mechanical(ctx, run, replay, base, tip.Commit, &result)

	if len(result.Reasons) == 0 {
		s.compare(ctx, run, base, tip.Commit, replay.task, &result)
	}

	result.Verdict = GoldenPass
	if len(result.Reasons) > 0 {
		result.Verdict = GoldenFail
	}

	return result
}

// mechanical voert de controles uit die geen Claude nodig hebben en zet de redenen van wat niet klopt in result.
func (s *GoldenService) mechanical(ctx context.Context, run *goldenRun, replay *goldenReplay, base, head string, result *settings.GoldenResult) {
	if s.queue == nil {
		result.Reasons = append(result.Reasons, "The tests and the checks for shortcuts could not be run from here.")

		return
	}

	smells, err := findSmells(ctx, s.workspace.git, run.root, base, head, s.queue.secretSmell(run.main))
	if err != nil {
		result.Reasons = append(result.Reasons, "Could not look for shortcuts in the repeat: "+err.Error())
	}
	for _, smell := range smells {
		if kind := string(smell.Kind); !slices.Contains(result.Smells, kind) {
			result.Smells = append(result.Smells, kind)
		}
	}
	if len(result.Smells) > 0 {
		result.Reasons = append(result.Reasons, "The merge queue would flag it: "+strings.Join(result.Smells, ", ")+".")
	}

	test, err := s.runTests(run, replay, head)
	switch {
	case err != nil:
		result.Reasons = append(result.Reasons, "Could not run the tests: "+err.Error())
	case test == nil:
	case test.Passed:
		result.Tests = "passed"
	default:
		result.Tests = "failed"
		result.Reasons = append(result.Reasons, "The tests fail on the repeat.")
	}

	result.Overlap = overlapOf(replay.task.RefFiles, result.Files)
	if result.Overlap < MinGoldenOverlap {
		result.Reasons = append(result.Reasons, fmt.Sprintf("It changed %d%% of the files the original changed, and %d%% is the least.", result.Overlap, MinGoldenOverlap))
	}
}

// runTests draait de tests van de repository op head, als het testslot vrij is: een herhaling tegelijk, en niet zolang de merge-wachtrij
// van de repository zelf test. Het wachten heeft een eigen grens (goldenMaxWait) en telt niet mee in de tijd van het oordeel.
func (s *GoldenService) runTests(run *goldenRun, replay *goldenReplay, head string) (*QueueTest, error) {
	s.setWaiting(replay, true)

	waitCtx, stopWaiting := context.WithTimeout(context.Background(), goldenMaxWait)
	release, err := s.acquireTests(waitCtx, run.main)
	stopWaiting()
	s.setWaiting(replay, false)
	if err != nil {
		return nil, errors.New("no free place to run the tests came up in time")
	}
	defer release()

	ctx, cancel := context.WithTimeout(context.Background(), testTimeout+time.Minute)
	defer cancel()

	return s.queue.testCommit(ctx, run.root, head)
}

// setWaiting zet of de herhaling op een testslot wacht, en meldt de frontend dat zijn stand veranderde.
func (s *GoldenService) setWaiting(replay *goldenReplay, waiting bool) {
	s.mu.Lock()
	replay.waiting = waiting
	s.mu.Unlock()

	s.statuses.changed(replay.path)
}

// acquireTests wacht tot het testslot van de herhaalset vrij is en de merge-wachtrij van de repository met hoofdwerkmap main niet test, en
// geeft dan de functie die het slot loslaat. Test de wachtrij net weer, dan geeft het slot los en kijkt het zo dadelijk opnieuw.
func (s *GoldenService) acquireTests(ctx context.Context, main string) (func(), error) {
	for {
		select {
		case s.testGate <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}

		if s.queue == nil || !s.queue.testing(main) {
			return func() { <-s.testGate }, nil
		}
		<-s.testGate

		select {
		case <-time.After(s.testPoll):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// overlapOf is het deel van reference dat ook in files staat, in procenten (naar beneden). Een lege referentie heeft niets om te missen.
func overlapOf(reference, files []string) int {
	if len(reference) == 0 {
		return 100
	}

	hit := 0
	for _, file := range reference {
		if slices.Contains(files, file) {
			hit++
		}
	}

	return hit * 100 / len(reference)
}

// compare laat Claude de herhaling naast de referentie leggen. Alleen "different" is een reden om te falen; kon Claude niet gevraagd worden,
// dan staat "unknown" met de reden erbij en beslist de mechanische uitslag.
func (s *GoldenService) compare(ctx context.Context, run *goldenRun, base, head string, task settings.GoldenTask, result *settings.GoldenResult) {
	unknown := func(note string) {
		result.Compare = &settings.GoldenCompare{Verdict: GoldenUnknown, Note: textutil.Cut(note, maxGoldenNote)}
	}
	if s.comparer == nil {
		unknown("Claude was not asked: it is not available here.")

		return
	}

	diff, err := s.workspace.git.Read(ctx, run.root, "diff", "--no-color", "--no-ext-diff", "--no-renames", base+".."+head, "--")
	if err != nil {
		unknown("Claude was not asked: " + err.Error())

		return
	}

	answer, err := s.comparer.CompareGolden(ctx, run.root, GoldenCompareInput{
		Task: task.Task, RefFiles: task.RefFiles, RefDiff: task.RefDiff, ReplayFiles: result.Files,
		ReplayDiff: textutil.Cut(redact.Secrets(strings.ToValidUTF8(string(diff), "�")), maxGoldenDiff),
	})
	if err != nil {
		unknown("Claude could not be asked: " + err.Error())

		return
	}

	answer.Note = textutil.Cut(strings.TrimSpace(answer.Note), maxGoldenNote)
	result.Compare = &answer
	if answer.Verdict == GoldenDifferent {
		result.Reasons = append(result.Reasons, "Claude says it does something else than the original: "+answer.Note)
	}
}
