package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/git"
)

// EventBisectRun meldt voortgang van de automatische bisect: een stap begon, schreef uitvoer of
// eindigde, of de lus stopte. De data is een BisectRunEvent.
const EventBisectRun = "bisect:run"

// BisectVerdict is het oordeel over een commit in een bisect.
type BisectVerdict string

// De oordelen. Heeft de bisect eigen termen (`--term-new`, `--term-old`), dan zet de app good en
// bad om naar die termen.
const (
	BisectGood BisectVerdict = "good"
	BisectBad  BisectVerdict = "bad"
	BisectSkip BisectVerdict = "skip"
)

// BisectPhase is waar een bisect is.
type BisectPhase string

// De fasen.
const (
	// BisectNone: er loopt geen bisect.
	BisectNone BisectPhase = ""
	// BisectNeedsBad: begonnen met een goede commit; er moet nog een foute bij.
	BisectNeedsBad BisectPhase = "needs-bad"
	// BisectNeedsGood: er is een foute commit; er moet nog een goede bij.
	BisectNeedsGood BisectPhase = "needs-good"
	// BisectTesting: Current wacht op een oordeel.
	BisectTesting BisectPhase = "testing"
	// BisectFound: FirstBad is de eerste foute commit.
	BisectFound BisectPhase = "found"
	// BisectOnlySkipped: alleen overgeslagen commits zijn over; één van Candidates is de eerste
	// foute.
	BisectOnlySkipped BisectPhase = "only-skipped"
)

// BisectCommit is een commit met zijn onderwerp.
type BisectCommit struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
}

// BisectState is de stand van de bisect in een repository.
type BisectState struct {
	Phase BisectPhase `json:"phase"`
	// Start is waar Stop naar teruggaat: een branch, of de korte hash als de bisect op een losse
	// HEAD begon.
	Start string `json:"start"`
	// TermBad en TermGood zijn de woorden die git voor fout en goed gebruikt: bad en good, tenzij
	// de bisect in de terminal met eigen termen begon.
	TermBad  string `json:"termBad"`
	TermGood string `json:"termGood"`
	// Current is de commit die getest moet worden (BisectTesting).
	Current BisectCommit `json:"current"`
	// Bad, Good en Skipped zijn de gemarkeerde commits (volledige hashes).
	Bad     string   `json:"bad"`
	Good    []string `json:"good"`
	Skipped []string `json:"skipped"`
	// Left is hoeveel commits nog de eerste foute kunnen zijn, de foute zelf meegeteld.
	Left int `json:"left"`
	// StepsLeft is ongeveer hoeveel commits er nog getest moeten worden, Current meegeteld.
	StepsLeft int `json:"stepsLeft"`
	// FirstBad is de eerste foute commit (BisectFound); anders is Hash leeg.
	FirstBad BisectCommit `json:"firstBad"`
	// Candidates zijn bij BisectOnlySkipped de commits waarvan er één de eerste foute is.
	Candidates []BisectCommit `json:"candidates"`
	// TestCommand is het testcommando van de repository, dat de merge-wachtrij ook gebruikt; leeg
	// als er geen is.
	TestCommand string `json:"testCommand"`
	// NoCheckout betekent een bisect uit de terminal met `--no-checkout`: de werkmap verandert niet
	// mee. De automatische bisect test dan elke commit in een tijdelijke kopie (zonder .git).
	NoCheckout bool `json:"noCheckout"`
	// Run is de automatische bisect die loopt of het laatst liep; nil als er geen was.
	Run *BisectRun `json:"run"`
	// SavedLog: de app bewaarde het logboek van de laatste bisect die je stopte; Replay speelt het af.
	SavedLog bool `json:"savedLog"`
}

// BisectRun is de automatische bisect: per stap het testcommando, en daarna good, bad of skip.
type BisectRun struct {
	Command string          `json:"command"`
	Running bool            `json:"running"`
	Steps   []BisectRunStep `json:"steps"`
	// Problem is waarom de lus stopte voordat de bisect klaar was; leeg als hij nog loopt, klaar is
	// of afgebroken werd (Cancelled).
	Problem   string `json:"problem"`
	Cancelled bool   `json:"cancelled"`
}

// BisectRunStep is één stap van de automatische bisect.
type BisectRunStep struct {
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
	// Verdict is wat de app op grond van de exitcode markeerde; leeg zolang het commando loopt, of
	// als de lus bij deze stap stopte.
	Verdict  BisectVerdict `json:"verdict"`
	ExitCode int           `json:"exitCode"`
	// Output is het eind van wat het commando schreef; tijdens de stap wat er tot nu toe is.
	Output     string `json:"output"`
	DurationMs int64  `json:"durationMs"`
}

// BisectRunEvent is de data van EventBisectRun.
type BisectRunEvent struct {
	Root string    `json:"root"`
	Run  BisectRun `json:"run"`
}

const (
	// maxBisectOutput: zoveel van het eind van de uitvoer bewaart een stap.
	maxBisectOutput = 32 << 10
	// bisectOutputInterval: zo vaak meldt de lus nieuwe uitvoer van een stap die loopt.
	bisectOutputInterval = time.Second
	// bisectSkipCode is de exitcode waarmee een testcommando zegt dat de commit niet te testen is,
	// zoals bij `git bisect run`.
	bisectSkipCode = 125
)

// BisectService zoekt met `git bisect` de commit die een probleem veroorzaakte: per stap good, bad
// of skip, met de hand of met het testcommando dat de merge-wachtrij per repository kent.
//
// De automatische lus draait in de app zelf, niet via `git bisect run`: het commando gaat zo niet
// via git door een shell, de uitvoer per stap is te zien, en afbreken stopt ook wat het commando
// startte (in de desktop-app een Job object, zie desktop.RunShell). De regels zijn die van
// `git bisect run`: exitcode 0 is good, 125 skip, 1 tot en met 127 bad; vanaf 128 (of als het
// commando niet kon starten) stopt de lus, want dan faalde het commando zelf.
type BisectService struct {
	workspace *Workspace
	// queue kent het testcommando en hoe het draait; nil betekent geen testcommando.
	queue    *MergeQueue
	notifier Notifier

	mu   sync.Mutex
	runs map[string]*bisectRun
}

// bisectRun is een automatische bisect van één repository.
type bisectRun struct {
	run BisectRun
	// out is de uitvoer van de stap die loopt.
	out    *tailWriter
	cancel context.CancelFunc
	// done gaat dicht als de lus stopte en de repository weer vrij is.
	done chan struct{}
}

// NewBisectService maakt een BisectService. queue levert het testcommando; notifier mag nil zijn,
// dan zijn er geen events.
func NewBisectService(workspace *Workspace, queue *MergeQueue, notifier Notifier) *BisectService {
	return &BisectService{workspace: workspace, queue: queue, notifier: notifierOrSilent(notifier), runs: map[string]*bisectRun{}}
}

// State geeft de stand van de bisect in root; zonder bisect is Phase leeg.
func (s *BisectService) State(ctx context.Context, root string) (BisectState, error) {
	if err := s.workspace.require(root); err != nil {
		return BisectState{}, err
	}

	runner := s.workspace.git
	state := BisectState{Good: []string{}, Skipped: []string{}, Candidates: []BisectCommit{}, Run: s.snapshot(root)}
	// Zonder testcommando kan de automatische bisect niet; de rest werkt.
	state.TestCommand, _ = s.testCommand(ctx, root) //nolint:errcheck // Zie hierboven.
	_, state.SavedLog = runner.SavedBisectLog(ctx, root)

	b, ok, err := runner.Bisect(ctx, root)
	if err != nil || !ok {
		return state, toError(err)
	}
	rng, err := runner.BisectRange(ctx, root, b)
	if err != nil {
		return BisectState{}, toError(err)
	}

	state.Start = b.Start
	if git.BisectBranch(b.Start) == "" {
		state.Start = git.ShortHash(b.Start)
	}
	state.TermBad, state.TermGood = b.TermBad, b.TermGood
	state.Bad = b.Bad
	state.Good = append(state.Good, b.Good...)
	state.Skipped = append(state.Skipped, b.Skipped...)
	state.Left = rng.Left
	state.NoCheckout = b.NoCheckout

	switch {
	case b.Bad == "":
		state.Phase = BisectNeedsBad
	case len(b.Good) == 0:
		state.Phase = BisectNeedsGood
	case len(rng.Candidates) > 0:
		state.Phase = BisectOnlySkipped
		for _, hash := range rng.Candidates {
			state.Candidates = append(state.Candidates, s.commit(ctx, root, hash))
		}
	case rng.Left == 1:
		state.Phase = BisectFound
		state.FirstBad = s.commit(ctx, root, b.Bad)
	default:
		state.Phase = BisectTesting
		state.Current = s.commit(ctx, root, b.Current)
		state.StepsLeft = rng.Steps + 1
	}

	return state, nil
}

// Start begint een bisect: bad is een commit met het probleem, good een zonder. Beide zijn een
// hash of de naam van een branch, remote branch of tag; één mag leeg zijn, dan markeert de
// gebruiker de andere later (Mark). Met beide zet git meteen de eerste commit klaar om te testen.
//
// Een bisect wisselt van commit. Ongecommitte wijzigingen in gevolgde bestanden zouden dan
// meeverhuizen naar elke commit die getest wordt, of de wissel tegenhouden: daarom weigert Start
// dan met local_changes. Niet-gevolgde bestanden beschermt git zelf.
func (s *BisectService) Start(ctx context.Context, root, bad, good string) error {
	bad, good = strings.TrimSpace(bad), strings.TrimSpace(good)
	if bad == "" && good == "" {
		return invalidArgument("a bad or a good commit is needed")
	}

	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	if err := s.requireIdle(ctx, root); err != nil {
		return err
	}
	badHash, err := s.resolve(ctx, root, bad)
	if err != nil {
		return err
	}
	goodHash, err := s.resolve(ctx, root, good)
	if err != nil {
		return err
	}
	if err := s.requireClean(ctx, root); err != nil {
		return err
	}

	runner := s.workspace.git
	if badHash != "" {
		var goods []string
		if goodHash != "" {
			goods = append(goods, goodHash)
		}
		err = runner.BisectStart(ctx, root, badHash, goods...)
	} else {
		// git kent bij start alleen eerst de foute; de goede komt er met een eigen stap bij.
		err = runner.BisectStart(ctx, root, "")
		if err == nil {
			err = runner.BisectMark(ctx, root, string(BisectGood), goodHash)
		}
	}
	if err != nil {
		// Niets halverwege laten staan: terug naar waar het was.
		if op, opErr := s.workspace.operation(ctx, root); opErr == nil && op.Kind == git.OperationBisect {
			_ = runner.BisectReset(ctx, root, false) //nolint:errcheck // De fout van de start telt.
		}

		return toError(err)
	}

	return nil
}

// Mark geeft commit een oordeel: good, bad of skip. Meestal is dat de commit die getest wordt
// (BisectState.Current), maar elke commit kan. Daarna zet git de volgende klaar, of is de eerste
// foute gevonden. Net als Start weigert Mark met ongecommitte wijzigingen in gevolgde bestanden.
func (s *BisectService) Mark(ctx context.Context, root string, verdict BisectVerdict, commit string) error {
	if !git.ValidHash(commit) {
		return invalidArgument("not a commit hash: " + commit)
	}

	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	runner := s.workspace.git
	b, ok, err := runner.Bisect(ctx, root)
	if err != nil {
		return toError(err)
	}
	if !ok {
		return &Error{Code: CodeNoOperation}
	}
	term, err := bisectTerm(b, verdict)
	if err != nil {
		return err
	}
	if !runner.CommitExists(ctx, root, commit) {
		return invalidArgument("unknown commit: " + commit)
	}
	if err := s.requireClean(ctx, root); err != nil {
		return err
	}

	return toError(runner.BisectMark(ctx, root, term, commit))
}

// Run start de automatische bisect: het testcommando op de commit die getest wordt, het oordeel
// uit de exitcode, en zo verder tot de eerste foute commit gevonden is. Run keert meteen terug;
// de voortgang komt als EventBisectRun, en State geeft hem ook. Zolang de lus loopt, is de
// repository bezig (busy). CancelRun of Stop breekt hem af.
func (s *BisectService) Run(ctx context.Context, root string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	command, err := s.testCommand(ctx, root)
	if err != nil {
		return toError(err)
	}
	if command == "" {
		return invalidArgument("no test command: set one for this repository first")
	}

	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	b, ok, err := s.workspace.git.Bisect(ctx, root)
	switch {
	case err != nil:
		err = toError(err)
	case !ok:
		err = &Error{Code: CodeNoOperation}
	case b.Bad == "" || len(b.Good) == 0:
		err = invalidArgument("mark a bad and a good commit first")
	case b.NoCheckout:
		// De werkmap blijft zoals ze is: de commits worden in een tijdelijke kopie getest, dus
		// ongecommitte wijzigingen zijn geen probleem.
	default:
		err = s.requireClean(ctx, root)
	}
	if err != nil {
		release()

		return err
	}

	runCtx, cancel := context.WithCancel(context.Background())
	r := &bisectRun{run: BisectRun{Command: command, Running: true, Steps: []BisectRunStep{}}, cancel: cancel, done: make(chan struct{})}
	s.mu.Lock()
	s.runs[root] = r
	s.mu.Unlock()

	go s.loop(runCtx, root, r, release)
	s.emit(root)

	return nil
}

// CancelRun breekt de automatische bisect af, ook het testcommando dat loopt, en wacht tot hij
// gestopt is. De bisect zelf blijft lopen: verder met de hand, of later weer met Run.
func (s *BisectService) CancelRun(ctx context.Context, root string) error {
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

// Stop beëindigt de bisect (`git bisect reset`): eerst de automatische lus als die loopt, en dan
// terug naar de branch of commit waar de bisect begon. Bestaat die branch niet meer, dan blijft
// HEAD waar hij is; zo kan Stop altijd. Wat het tegenhoudt, zijn alleen ongecommitte wijzigingen
// die de terugweg zou overschrijven (local_changes).
func (s *BisectService) Stop(ctx context.Context, root string) error {
	if err := s.CancelRun(ctx, root); err != nil {
		return err
	}

	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	runner := s.workspace.git
	b, ok, err := runner.Bisect(ctx, root)
	if err != nil {
		return toError(err)
	}
	if !ok {
		return &Error{Code: CodeNoOperation}
	}

	// Het logboek blijft bewaard: na Stop is er anders niets meer van de oordelen, en Replay speelt ze
	// opnieuw af. Lukt het bewaren niet, dan stopt de bisect toch.
	_ = runner.SaveBisectLog(ctx, root) //nolint:errcheck // Een gunst, geen voorwaarde.

	branch := git.BisectBranch(b.Start)
	stay := branch != "" && !runner.BranchExists(ctx, root, branch)
	if err := runner.BisectReset(ctx, root, stay); err != nil {
		return toError(err)
	}

	s.mu.Lock()
	delete(s.runs, root)
	s.mu.Unlock()

	return nil
}

// loop is de automatische bisect. release geeft de repository vrij als hij stopt.
func (s *BisectService) loop(ctx context.Context, root string, r *bisectRun, release func()) {
	defer close(r.done)
	defer release()

	problem := s.steps(ctx, root, r)

	s.mu.Lock()
	r.run.Running = false
	r.run.Problem = problem
	r.run.Cancelled = ctx.Err() != nil
	r.out = nil
	s.mu.Unlock()
	r.cancel()
	s.emit(root)
}

// steps draait de stappen tot de bisect klaar is, en geeft anders waarom hij stopte. Afbreken is
// geen probleem: dan is het resultaat leeg.
func (s *BisectService) steps(ctx context.Context, root string, r *bisectRun) string {
	runner := s.workspace.git

	for {
		b, ok, err := runner.Bisect(ctx, root)
		if ctx.Err() != nil {
			return ""
		}
		if err != nil {
			return err.Error()
		}
		if !ok {
			return "The bisect was stopped."
		}
		rng, err := runner.BisectRange(ctx, root, b)
		if err != nil {
			return err.Error()
		}
		if rng.Left == 1 || len(rng.Candidates) > 0 {
			return ""
		}
		if b.Current == "" || slices.Contains(b.Good, b.Current) || slices.Contains(b.Skipped, b.Current) || b.Current == b.Bad {
			// Na een oordeel zet git een nieuwe commit klaar; lukte dat niet, dan zou de lus dezelfde
			// commit steeds opnieuw testen.
			return fmt.Sprintf("Git did not check out a next commit to test; HEAD is still at %s.", git.ShortHash(b.Current))
		}

		dir, cleanup, err := s.testDir(ctx, root, b)
		if err != nil {
			if ctx.Err() != nil {
				return ""
			}

			return "Could not make a copy of " + git.ShortHash(b.Current) + " to test: " + err.Error()
		}
		verdict, problem := s.step(ctx, root, dir, r, s.commit(ctx, root, b.Current))
		cleanup()
		if ctx.Err() != nil || problem != "" {
			return problem
		}
		// Een testcommando dat gevolgde bestanden verandert, zou die wijzigingen meenemen naar de
		// volgende commit; dan stoppen, met het oordeel nog niet gemarkeerd. In een kopie (--no-checkout)
		// raakt het de werkmap niet.
		if err := s.requireCleanUnlessCopy(ctx, root, b); err != nil {
			return fmt.Sprintf("The test command changed tracked files at %s, so the next commit can't be checked out cleanly. Discard or stash the changes, then mark %s as %s or run again.", git.ShortHash(b.Current), git.ShortHash(b.Current), verdict)
		}

		term, err := bisectTerm(b, verdict)
		if err == nil {
			err = runner.BisectMark(ctx, root, term, b.Current)
		}
		if err != nil {
			if ctx.Err() != nil {
				return ""
			}

			return toError(err).Error()
		}
		s.setVerdict(r, verdict)
		s.emit(root)
	}
}

// testDir geeft de map waarin het testcommando voor b.Current draait: de werkmap zelf, want daar heeft
// git de commit uitgecheckt. Bij een bisect met --no-checkout staat de werkmap er niet op: dan is het een
// tijdelijke kopie van de commit, zonder .git, die cleanup weer weghaalt. Een testcommando dat de
// repository zelf nodig heeft (git describe, versie uit een tag) werkt in zo'n kopie niet.
func (s *BisectService) testDir(ctx context.Context, root string, b git.Bisect) (dir string, cleanup func(), err error) {
	if !b.NoCheckout {
		return root, func() {}, nil
	}

	temp, err := os.MkdirTemp("", "git-client-mx-bisect-")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { _ = os.RemoveAll(temp) } //nolint:errcheck // Een tijdelijke map; wat blijft, ruimt het systeem op.

	copyDir := filepath.Join(temp, git.ShortHash(b.Current))
	if err := s.workspace.git.ExportCommit(ctx, root, b.Current, copyDir); err != nil {
		cleanup()

		return "", nil, err
	}

	return copyDir, cleanup, nil
}

// requireCleanUnlessCopy is requireClean, behalve bij een bisect met --no-checkout: daar draait het
// testcommando in een kopie en blijft de werkmap zoals ze was.
func (s *BisectService) requireCleanUnlessCopy(ctx context.Context, root string, b git.Bisect) error {
	if b.NoCheckout {
		return nil
	}

	return s.requireClean(ctx, root)
}

// step draait het testcommando op commit in dir en geeft het oordeel, of waarom er geen is.
func (s *BisectService) step(ctx context.Context, root, dir string, r *bisectRun, commit BisectCommit) (BisectVerdict, string) {
	out := &tailWriter{limit: maxBisectOutput}
	if dir != root {
		fmt.Fprintf(out, "Testing %s in a temporary copy: this bisect does not check commits out.\n\n", git.ShortHash(commit.Hash))
	}
	s.mu.Lock()
	r.run.Steps = append(r.run.Steps, BisectRunStep{Commit: commit.Hash, Subject: commit.Subject, ExitCode: -1})
	r.out = out
	command := r.run.Command
	s.mu.Unlock()
	s.emit(root)

	stopReporting := s.reportOutput(root, out)
	testCtx, cancel := context.WithTimeout(ctx, testTimeout)
	start := time.Now()
	code, err := s.queue.runConfigured(testCtx, root, dir, command, out)
	duration := time.Since(start)
	timedOut := errors.Is(testCtx.Err(), context.DeadlineExceeded)
	cancel()
	stopReporting()

	verdict, problem := bisectVerdict(code, err, timedOut)
	switch {
	case ctx.Err() != nil:
		fmt.Fprint(out, "\nCancelled.\n")
		verdict, problem = "", ""
	case timedOut:
		fmt.Fprintf(out, "\nStopped after %s.\n", testTimeout)
	case err != nil:
		fmt.Fprintf(out, "\n%s\n", err)
	}

	s.mu.Lock()
	last := &r.run.Steps[len(r.run.Steps)-1]
	last.ExitCode = code
	last.Output = out.String()
	last.DurationMs = duration.Milliseconds()
	r.out = nil
	s.mu.Unlock()

	return verdict, problem
}

// bisectVerdict is het oordeel bij een exitcode, zoals `git bisect run` het geeft. Een commando
// dat niet kon starten, te lang liep of eindigde met een code vanaf 128 (zoals 9009, "niet
// gevonden" in cmd.exe) is geen oordeel over de commit: dan is er een probleem.
func bisectVerdict(code int, err error, timedOut bool) (BisectVerdict, string) {
	switch {
	case timedOut:
		return "", fmt.Sprintf("The test command took longer than %s.", testTimeout)
	case err != nil:
		return "", "The test command could not run: " + err.Error()
	case code == 0:
		return BisectGood, ""
	case code == bisectSkipCode:
		return BisectSkip, ""
	case code > 0 && code < 128:
		return BisectBad, ""
	default:
		return "", fmt.Sprintf("The test command ended with exit code %d. Like git bisect run, the app stops at codes from 128 up: the command itself failed, so it says nothing about this commit.", code)
	}
}

// bisectTerm is het subcommando van git voor verdict: de term van de bisect voor goed of fout, of
// skip.
func bisectTerm(b git.Bisect, verdict BisectVerdict) (string, error) {
	switch verdict {
	case BisectGood:
		return b.TermGood, nil
	case BisectBad:
		return b.TermBad, nil
	case BisectSkip:
		return string(BisectSkip), nil
	default:
		return "", invalidArgument("unknown verdict: " + string(verdict))
	}
}

// setVerdict zet het oordeel bij de laatste stap.
func (s *BisectService) setVerdict(r *bisectRun, verdict BisectVerdict) {
	s.mu.Lock()
	defer s.mu.Unlock()

	r.run.Steps[len(r.run.Steps)-1].Verdict = verdict
}

// reportOutput meldt elke bisectOutputInterval de uitvoer van de stap die loopt, als die groeide.
// Stop het melden met de teruggegeven functie.
func (s *BisectService) reportOutput(root string, out *tailWriter) func() {
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		ticker := time.NewTicker(bisectOutputInterval)
		defer ticker.Stop()

		last := ""
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if text := out.String(); text != last {
					last = text
					s.emit(root)
				}
			}
		}
	})

	return func() {
		close(done)
		wg.Wait()
	}
}

// snapshot is een kopie van de automatische bisect van root, met de uitvoer van de stap die
// loopt; nil als er geen is.
func (s *BisectService) snapshot(root string) *BisectRun {
	s.mu.Lock()
	defer s.mu.Unlock()

	r := s.runs[root]
	if r == nil {
		return nil
	}
	run := r.run
	run.Steps = slices.Clone(r.run.Steps)
	if r.out != nil && len(run.Steps) > 0 {
		run.Steps[len(run.Steps)-1].Output = r.out.String()
	}

	return &run
}

// emit meldt de frontend de stand van de automatische bisect van root.
func (s *BisectService) emit(root string) {
	if run := s.snapshot(root); run != nil {
		s.notifier.Emit(EventBisectRun, BisectRunEvent{Root: root, Run: *run})
	}
}

// testCommand is het testcommando van de repository in root, zoals de merge-wachtrij het kent.
func (s *BisectService) testCommand(ctx context.Context, root string) (string, error) {
	if s.queue == nil {
		return "", nil
	}

	return s.queue.TestCommand(ctx, root)
}

// commit is hash met zijn onderwerp; zonder onderwerp als dat niet te lezen is.
func (s *BisectService) commit(ctx context.Context, root, hash string) BisectCommit {
	subject, _ := s.workspace.git.CommitSubject(ctx, root, hash) //nolint:errcheck // Het onderwerp is een hulp bij het lezen.

	return BisectCommit{Hash: hash, Subject: subject}
}

// resolve is de volledige hash bij rev (een hash of een naam), of leeg als rev leeg is.
func (s *BisectService) resolve(ctx context.Context, root, rev string) (string, error) {
	if rev == "" {
		return "", nil
	}

	hash, err := s.workspace.git.ResolveCommit(ctx, root, rev)
	if errors.Is(err, git.ErrInvalidRevision) {
		return "", &Error{Code: CodeUnknownRevision, Detail: rev}
	}

	return hash, toError(err)
}

// Resolve geeft de commit die rev aanduidt, met zijn onderwerp: een (verkorte) hash, of de naam van een branch, remote branch of tag. Voor wie laat zien
// wat een bisect gaat doen voordat hij begint. Een naam die niet bestaat of geen gewone naam is, geeft unknown_revision.
func (s *BisectService) Resolve(ctx context.Context, root, rev string) (BisectCommit, error) {
	if err := s.workspace.require(root); err != nil {
		return BisectCommit{}, err
	}

	rev = strings.TrimSpace(rev)
	if rev == "" {
		return BisectCommit{}, invalidArgument("a commit is needed")
	}

	hash, err := s.resolve(ctx, root, rev)
	if err != nil {
		return BisectCommit{}, err
	}

	return s.commit(ctx, root, hash), nil
}

// requireIdle weigert als er al een bewerking loopt, ook een bisect.
func (s *BisectService) requireIdle(ctx context.Context, root string) error {
	op, err := s.workspace.operation(ctx, root)
	if err != nil {
		return toError(err)
	}
	if op.Kind != git.OperationNone {
		return &Error{Code: CodeOperationInProgress, Detail: string(op.Kind)}
	}

	return nil
}

// requireClean weigert als gevolgde bestanden ongecommitte wijzigingen hebben: die zouden bij het
// wisselen van commit meeverhuizen, of de wissel tegenhouden.
func (s *BisectService) requireClean(ctx context.Context, root string) error {
	dirty, err := s.workspace.hasTrackedChanges(ctx, root)
	if err != nil {
		return toError(err)
	}
	if dirty {
		return &Error{Code: CodeLocalChanges, Detail: "bisect checks out other commits: commit or stash your changes first"}
	}

	return nil
}

// Log geeft het logboek van de bisect (`git bisect log`), om te bewaren of te delen: de lopende
// bisect, of anders het logboek dat Stop bewaarde. not_found als er geen van beide is.
func (s *BisectService) Log(ctx context.Context, root string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}

	runner := s.workspace.git
	if _, ok, err := runner.Bisect(ctx, root); err != nil {
		return "", toError(err)
	} else if ok {
		log, err := runner.BisectLog(ctx, root)

		return log, toError(err)
	}
	if log, ok := runner.SavedBisectLog(ctx, root); ok {
		return log, nil
	}

	return "", &Error{Code: CodeNotFound, Detail: "no bisect log"}
}

// Replay speelt het logboek van de laatste gestopte bisect opnieuw af: dezelfde start en dezelfde
// oordelen, zodat je verder gaat waar je stopte. Zoals Start weigert het met een bewerking onderweg
// en met ongecommitte wijzigingen in gevolgde bestanden; not_found als er niets bewaard is.
func (s *BisectService) Replay(ctx context.Context, root string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	if err := s.requireIdle(ctx, root); err != nil {
		return err
	}
	runner := s.workspace.git
	if _, ok := runner.SavedBisectLog(ctx, root); !ok {
		return &Error{Code: CodeNotFound, Detail: "no saved bisect log"}
	}
	if err := s.requireClean(ctx, root); err != nil {
		return err
	}

	if err := runner.BisectReplay(ctx, root); err != nil {
		// Niets halverwege laten staan, zoals bij Start.
		if op, opErr := s.workspace.operation(ctx, root); opErr == nil && op.Kind == git.OperationBisect {
			_ = runner.BisectReset(ctx, root, false) //nolint:errcheck // De fout van het afspelen telt.
		}

		return toError(err)
	}

	return nil
}
