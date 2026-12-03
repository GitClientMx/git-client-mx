package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"git-client-mx/internal/git"
)

// Bisect met een reproductie (ROADMAP nice 77, eerste stap): de gebruiker levert een script dat op
// een foute commit faalt en op een goede slaagt, en de app laat `git bisect run` het zoeken doen
// in een wegwerp-worktree. De werkmap van de gebruiker blijft onaangeroerd: een bisect staat per
// worktree, dus ook de bisect van de gebruiker zelf (BisectService) blijft zoals hij was.
//
// Het script draait met de rechten van de gebruiker. De app voert het daarom pas uit nadat de
// gebruiker de tekst gezien en bevestigd heeft (Run met confirmed), en het staat in een tijdelijk
// bestand buiten de repository dat na afloop weggaat, tenzij de gebruiker het wil bewaren.

// ReproPhase is waar de bisect met een reproductie is.
type ReproPhase string

// De fasen.
const (
	// ReproChecking: het script draait eerst op de foute en de goede commit, om te zien of het
	// doet wat de gebruiker denkt.
	ReproChecking ReproPhase = "checking"
	// ReproSearching: `git bisect run` zoekt.
	ReproSearching ReproPhase = "searching"
	// ReproFound: Culprit is de eerste foute commit.
	ReproFound ReproPhase = "found"
	// ReproFailed: de zoektocht stopte met een probleem (Problem).
	ReproFailed ReproPhase = "failed"
	// ReproCancelled: de gebruiker brak de zoektocht af.
	ReproCancelled ReproPhase = "cancelled"
)

// reproTimeout is hoe lang de hele zoektocht hoogstens duurt.
const reproTimeout = 60 * time.Minute

// maxReproScript is hoe groot het script mag zijn, in bytes.
const maxReproScript = 64 << 10

// ReproIntent is een vraag en aanpak uit de intent-notes (ROADMAP 18) van de commit.
type ReproIntent struct {
	Request  string `json:"request"`
	Approach string `json:"approach"`
}

// ReproCulprit is de eerste foute commit, met wat de app over zijn herkomst weet.
type ReproCulprit struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	Author  string `json:"author"`
	// Date is de tijd van de auteur, RFC 3339.
	Date string `json:"date"`
	// Intents zijn de vragen en aanpakken die een agent bij deze commit noteerde; leeg als de
	// commit er geen heeft.
	Intents []ReproIntent `json:"intents"`
}

// BisectRepro is de stand van de bisect met een reproductie in een repository.
type BisectRepro struct {
	Phase   ReproPhase `json:"phase"`
	Running bool       `json:"running"`
	// Bad en Good zijn de volledige hashes waartussen gezocht wordt.
	Bad  string `json:"bad"`
	Good string `json:"good"`
	// Script is de tekst die draaide, zoals de gebruiker hem bevestigde.
	Script string `json:"script"`
	// Tested is hoeveel commits het script tijdens het zoeken al kreeg; StepsLeft is ongeveer hoeveel
	// stappen git daarna nog verwacht (-1 als git dat nog niet zei).
	Tested    int `json:"tested"`
	StepsLeft int `json:"stepsLeft"`
	// Output is het eind van wat het script en git schreven.
	Output string `json:"output"`
	// Problem is waarom de zoektocht stopte zonder uitkomst; leeg anders.
	Problem string        `json:"problem"`
	Culprit *ReproCulprit `json:"culprit"`
	// Snapshot is de hash van de snapshot die vooraf van de werkmap werd gemaakt; leeg als er niets
	// te bewaren was.
	Snapshot string `json:"snapshot"`
	// KeptScript is het pad van het script als de gebruiker koos het te bewaren; leeg als het is
	// opgeruimd.
	KeptScript string `json:"keptScript"`
}

// BisectReproService zoekt met `git bisect run` de commit die een probleem veroorzaakte, met een
// script van de gebruiker, in een wegwerp-worktree.
type BisectReproService struct {
	notifier  Notifier
	workspace *Workspace
	queue     *MergeQueue

	mu   sync.Mutex
	runs map[string]*reproRun
}

// reproRun is een zoektocht van één repository.
type reproRun struct {
	state  BisectRepro
	out    *reproWriter
	cancel context.CancelFunc
	// done gaat dicht als de zoektocht stopte en alles is opgeruimd.
	done chan struct{}
}

// EventBisectRepro meldt dat de stand van de zoektocht met een script veranderde; de data is de root van de repository.
const EventBisectRepro = "bisect:repro"

// changed meldt de frontend dat de stand van de zoektocht van root veranderde.
func (s *BisectReproService) changed(root string) {
	s.notifier.Emit(EventBisectRepro, root)
}

// NewBisectReproService maakt een BisectReproService. queue levert de shell waarin scripts draaien
// (in de desktop-app met een Job object, zodat afbreken ook stopt wat het script startte) en de map
// voor wegwerp-worktrees.
func NewBisectReproService(workspace *Workspace, queue *MergeQueue, notifier Notifier) *BisectReproService {
	return &BisectReproService{notifier: notifierOrSilent(notifier), workspace: workspace, queue: queue, runs: map[string]*reproRun{}}
}

// Status geeft de zoektocht van root die loopt of het laatst liep; nil als er geen is.
func (s *BisectReproService) Status(_ context.Context, root string) (*BisectRepro, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	return s.snapshot(root), nil
}

// Run begint de zoektocht en keert meteen terug; Status geeft de voortgang. bad is de commit met het
// probleem (leeg is HEAD), good een commit zonder (hash, branch of tag). script is de tekst die met
// sh draait: exitcode 0 is goed, 125 is niet te testen, 1 tot en met 127 is fout.
//
// confirmed moet true zijn: de gebruiker heeft de tekst van het script gezien en weet dat het met
// zijn rechten draait. keep laat het scriptbestand na afloop staan.
//
// Eerst maakt Run een snapshot van de werkmap en een wegwerp-worktree op bad. Daar draait het
// script op bad (moet falen) en op good (moet slagen), en pas dan `git bisect run`.
func (s *BisectReproService) Run(ctx context.Context, root, script, bad, good string, confirmed, keep bool) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	if !confirmed {
		return invalidArgument("confirm the script first: it runs with your permissions")
	}
	script = strings.ReplaceAll(script, "\r\n", "\n")
	switch {
	case strings.TrimSpace(script) == "":
		return invalidArgument("a script is required")
	case len(script) > maxReproScript:
		return invalidArgument("the script is longer than 64 kB")
	case strings.ContainsRune(script, 0) || !utf8.ValidString(script):
		return invalidArgument("the script must be text")
	case strings.TrimSpace(good) == "":
		return invalidArgument("a good commit is required")
	}
	if strings.TrimSpace(bad) == "" {
		bad = "HEAD"
	}

	badHash, err := s.resolve(ctx, root, strings.TrimSpace(bad))
	if err != nil {
		return err
	}
	goodHash, err := s.resolve(ctx, root, strings.TrimSpace(good))
	if err != nil {
		return err
	}
	if badHash == goodHash {
		return invalidArgument("the good and the bad commit are the same")
	}
	if ok, err := s.workspace.git.IsAncestor(ctx, root, goodHash, badHash); err != nil {
		return toError(err)
	} else if !ok {
		return invalidArgument("the good commit must be an ancestor of the bad commit")
	}

	s.mu.Lock()
	if r := s.runs[root]; r != nil && r.state.Running {
		s.mu.Unlock()

		return &Error{Code: CodeBusy, Detail: "a search with a script is already running"}
	}
	runCtx, cancel := context.WithTimeout(context.Background(), reproTimeout)
	r := &reproRun{
		state:  BisectRepro{Phase: ReproChecking, Running: true, Bad: badHash, Good: goodHash, Script: script, StepsLeft: -1},
		out:    newReproWriter(),
		cancel: cancel,
		done:   make(chan struct{}),
	}
	s.runs[root] = r
	s.mu.Unlock()

	// Het vangnet vooraf: de zoektocht raakt de werkmap niet, maar het script draait met de rechten
	// van de gebruiker, en een snapshot kost weinig.
	snapshot, _ := s.workspace.takeSnapshot(ctx, root, SnapshotBisectRepro) //nolint:errcheck // Een hulp, geen voorwaarde.
	s.mu.Lock()
	r.state.Snapshot = snapshot
	s.mu.Unlock()
	s.changed(root)

	go s.search(runCtx, root, r, keep)

	return nil
}

// Cancel breekt de zoektocht af, ook het script dat loopt, en wacht tot alles is opgeruimd.
func (s *BisectReproService) Cancel(ctx context.Context, root string) error {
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

// Dismiss vergeet de uitkomst van de laatste zoektocht; een zoektocht die nog loopt blijft staan.
func (s *BisectReproService) Dismiss(_ context.Context, root string) error {
	s.mu.Lock()
	r := s.runs[root]
	finished := r != nil && !r.state.Running
	if finished {
		delete(s.runs, root)
	}
	s.mu.Unlock()
	if finished {
		s.changed(root)
	}

	return nil
}

// search draait de zoektocht en ruimt daarna de worktree en het script op.
func (s *BisectReproService) search(ctx context.Context, root string, r *reproRun, keep bool) {
	defer close(r.done)
	defer r.cancel()

	runner := s.workspace.git
	var worktree, scriptDir string
	// Opruimen gebeurt vóór de eindstand: wie ziet dat de zoektocht klaar is, mag erop rekenen dat de
	// worktree weg is.
	cleanup := func() {
		if worktree != "" {
			removeTrialWorktree(runner, root, worktree)
			worktree = ""
		}
		if scriptDir != "" && !keep {
			_ = os.RemoveAll(scriptDir) //nolint:errcheck // Een tijdelijke map; wat blijft, ruimt het systeem op.
		}
	}
	defer cleanup()

	var script string
	var problem string
	var culprit string
	var err error

	scriptDir, script, err = writeReproScript(r.state.Script)
	if err == nil {
		worktree, err = trialPath(s.queue.worktrees.trials)
	}
	if err == nil {
		err = runner.AddDetachedWorktree(ctx, root, worktree, r.state.Bad)
	}
	if err != nil {
		problem = "Could not prepare the search: " + err.Error()
	} else {
		problem, culprit = s.runSteps(ctx, root, worktree, script, r)
	}

	// Het eindoordeel, voordat het script weggaat: de intent-gegevens komen uit de echte repository.
	var found *ReproCulprit
	if problem == "" && culprit != "" && ctx.Err() == nil {
		found = s.culprit(context.Background(), root, culprit)
	}

	cleanup()

	// Na het slot, en vóór done sluit: wie op Cancel wacht, krijgt de melding niet na zijn antwoord.
	defer s.changed(root)
	s.mu.Lock()
	defer s.mu.Unlock()
	r.state.Running = false
	r.state.Output = r.out.String()
	r.state.Tested, r.state.StepsLeft = r.out.progress()
	if keep && scriptDir != "" {
		r.state.KeptScript = script
	}
	switch {
	case ctx.Err() != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded):
		r.state.Phase = ReproCancelled
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		r.state.Phase, r.state.Problem = ReproFailed, fmt.Sprintf("The search took longer than %s.", reproTimeout)
	case problem != "":
		r.state.Phase, r.state.Problem = ReproFailed, problem
	case found != nil:
		r.state.Phase, r.state.Culprit = ReproFound, found
	default:
		r.state.Phase, r.state.Problem = ReproFailed, "git bisect run ended without naming a commit."
	}
}

// runSteps controleert het script op de foute en de goede commit en laat dan `git bisect run`
// zoeken. Het geeft een probleem, of de hash van de eerste foute commit.
func (s *BisectReproService) runSteps(ctx context.Context, root, worktree, script string, r *reproRun) (problem, culprit string) {
	runner := s.workspace.git
	command, err := scriptCommand(runner, script)
	if err != nil {
		return err.Error(), ""
	}

	stop := s.reportOutput(root, r)
	defer stop()

	// Eerst de foute en dan de goede kant: een reproductie die niet doet wat de gebruiker denkt,
	// zou anders een willekeurige commit aanwijzen.
	for _, side := range []struct {
		hash    string
		good    bool
		heading string
	}{{r.state.Bad, false, "bad"}, {r.state.Good, true, "good"}} {
		if err := runner.CheckoutDetached(ctx, worktree, side.hash); err != nil {
			return "Could not check out the " + side.heading + " commit: " + toError(err).Error(), ""
		}
		fmt.Fprintf(r.out, "== Checking the script on the %s commit %s ==\n", side.heading, git.ShortHash(side.hash))
		code, err := s.queue.run(ctx, worktree, command, r.out)
		if ctx.Err() != nil {
			return "", ""
		}
		if err != nil {
			return "The script could not run: " + err.Error(), ""
		}
		if side.good && code != 0 {
			return fmt.Sprintf("The script fails on the good commit %s (exit code %d). Pick a commit where the problem isn't there yet, or fix the script.", git.ShortHash(side.hash), code), ""
		}
		if !side.good && (code == 0 || code == bisectSkipCode || code >= 128) {
			return reproBadSideProblem(side.hash, code), ""
		}
		// Het script mag bestanden gemaakt hebben; de worktree is van de app, dus schoonmaken mag.
		if err := runner.CleanWorktree(ctx, worktree); err != nil {
			return "Could not clean the temporary worktree: " + toError(err).Error(), ""
		}
	}

	s.mu.Lock()
	r.state.Phase = ReproSearching
	s.mu.Unlock()
	s.changed(root)

	if err := runner.BisectStart(ctx, worktree, r.state.Bad, r.state.Good); err != nil {
		return "Could not start the bisect: " + toError(err).Error(), ""
	}
	fmt.Fprint(r.out, "\n== git bisect run ==\n")

	run, err := bisectRunCommand(runner, script)
	if err != nil {
		return err.Error(), ""
	}
	code, err := s.queue.run(ctx, worktree, run, r.out)
	switch {
	case ctx.Err() != nil:
		return "", ""
	case err != nil:
		return "git bisect run could not run: " + err.Error(), ""
	case code != 0:
		return fmt.Sprintf("git bisect run stopped with exit code %d. See the output below.", code), ""
	}

	if hash := r.out.culprit(); hash != "" {
		return "", hash
	}

	return "", ""
}

// reproBadSideProblem zegt waarom het script op de foute commit geen fout gaf.
func reproBadSideProblem(hash string, code int) string {
	switch code {
	case 0:
		return fmt.Sprintf("The script succeeds on the bad commit %s, so it doesn't reproduce the problem there. Fix the script, or pick another bad commit.", git.ShortHash(hash))
	case bisectSkipCode:
		return fmt.Sprintf("The script exits with 125 on the bad commit %s, which means: can't test this commit.", git.ShortHash(hash))
	default:
		return fmt.Sprintf("The script ended with exit code %d on the bad commit %s. Like git bisect run, codes from 128 up mean the script itself failed.", code, git.ShortHash(hash))
	}
}

// scriptCommand is de opdracht die het script met sh draait, via een alias van git: git zoekt de sh
// van Git for Windows zelf op, die niet in het zoekpad van een app hoeft te staan. Het pad staat als
// los argument, zodat er geen aanhalingstekens in aanhalingstekens nodig zijn.
func scriptCommand(runner *git.Runner, path string) (string, error) {
	binary, err := runner.Binary()
	if err != nil {
		return "", toError(err)
	}

	return shellQuote(binary) + " -c " + shellQuote("alias.mxrepro=!sh") + " mxrepro " + shellQuote(filepath.ToSlash(path)), nil
}

// bisectRunCommand is de opdracht die `git bisect run` het script laat draaien, met de git van de app.
func bisectRunCommand(runner *git.Runner, path string) (string, error) {
	binary, err := runner.Binary()
	if err != nil {
		return "", toError(err)
	}

	return shellQuote(binary) + " bisect run sh " + shellQuote(filepath.ToSlash(path)), nil
}

// shellQuote zet s tussen aanhalingstekens voor de shell van dit besturingssysteem: dubbele in
// cmd.exe, enkele in sh.
func shellQuote(s string) string {
	if runtime.GOOS == "windows" {
		return `"` + s + `"`
	}

	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// writeReproScript zet de tekst in een nieuw bestand in een nieuwe, eigen tijdelijke map buiten de
// repository; de map is voor de gebruiker alleen.
func writeReproScript(text string) (dir, path string, err error) {
	dir, err = os.MkdirTemp("", "git-client-mx-repro-")
	if err != nil {
		return "", "", err
	}
	path = filepath.Join(dir, "repro.sh")
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
		_ = os.RemoveAll(dir) //nolint:errcheck // Zonder script is er niets om te bewaren.

		return "", "", err
	}

	return dir, path, nil
}

// culprit leest de eerste foute commit uit de repository, met zijn intent-notes.
func (s *BisectReproService) culprit(ctx context.Context, root, hash string) *ReproCulprit {
	culprit := &ReproCulprit{Hash: hash, Intents: []ReproIntent{}}
	if details, err := s.workspace.git.CommitDetails(ctx, root, hash); err == nil {
		culprit.Subject = details.Subject
		culprit.Author = details.AuthorName
		culprit.Date = details.AuthorTime.Format(time.RFC3339)
	}
	for _, in := range parseIntents(s.workspace.intents(ctx, root, []string{hash})[hash]) {
		culprit.Intents = append(culprit.Intents, ReproIntent{Request: in.request, Approach: in.approach})
	}

	return culprit
}

// resolve is de volledige hash bij rev.
func (s *BisectReproService) resolve(ctx context.Context, root, rev string) (string, error) {
	hash, err := s.workspace.git.ResolveCommit(ctx, root, rev)
	if errors.Is(err, git.ErrInvalidRevision) {
		return "", &Error{Code: CodeUnknownRevision, Detail: rev}
	}

	return hash, toError(err)
}

// reportOutput houdt de zichtbare stand bij zolang de zoektocht loopt, en meldt het als die veranderde; stop het met de
// teruggegeven functie.
func (s *BisectReproService) reportOutput(root string, r *reproRun) func() {
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		ticker := time.NewTicker(300 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				s.mu.Lock()
				output := r.out.String()
				tested, left := r.out.progress()
				grew := output != r.state.Output || tested != r.state.Tested || left != r.state.StepsLeft
				r.state.Output, r.state.Tested, r.state.StepsLeft = output, tested, left
				s.mu.Unlock()
				if grew {
					s.changed(root)
				}
			}
		}
	})

	return func() {
		close(done)
		wg.Wait()
	}
}

// snapshot is een kopie van de stand van root; nil als er geen zoektocht is.
func (s *BisectReproService) snapshot(root string) *BisectRepro {
	s.mu.Lock()
	defer s.mu.Unlock()

	r := s.runs[root]
	if r == nil {
		return nil
	}
	state := r.state

	return &state
}

var (
	// Oudere git schrijft "is the first bad commit", nieuwere "is the first 'bad' commit" (met aanhalingstekens
	// rond de term). Beide moeten werken; de CI draait een nieuwere git dan Git for Windows hier.
	reproFirstBad = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64}) is the first '?bad'? commit`)
	reproRunning  = regexp.MustCompile(`^running\b`)
	reproLeft     = regexp.MustCompile(`^Bisecting: .*\(roughly (\d+) steps?\)`)
)

// reproWriter bewaart het eind van de uitvoer en leest er onderweg uit wat git over de voortgang
// zegt: hoeveel keer het script startte, hoeveel stappen er ongeveer nog zijn en welke commit de
// eerste foute is.
type reproWriter struct {
	tail *tailWriter

	mu      sync.Mutex
	partial string
	tested  int
	left    int
	culp    string
}

func newReproWriter() *reproWriter {
	return &reproWriter{tail: &tailWriter{limit: maxBisectOutput}, left: -1}
}

func (w *reproWriter) Write(p []byte) (int, error) {
	_, _ = w.tail.Write(p) //nolint:errcheck // tailWriter geeft nooit een fout.

	w.mu.Lock()
	defer w.mu.Unlock()

	w.partial += string(p)
	for {
		line, rest, ok := strings.Cut(w.partial, "\n")
		if !ok {
			break
		}
		w.partial = rest
		w.read(strings.TrimRight(line, "\r"))
	}
	// Een regel zonder einde die te lang wordt, is geen regel van git.
	if len(w.partial) > 4096 {
		w.partial = ""
	}

	return len(p), nil
}

func (w *reproWriter) read(line string) {
	switch {
	case reproRunning.MatchString(line):
		w.tested++
	case reproFirstBad.MatchString(line):
		w.culp = reproFirstBad.FindStringSubmatch(line)[1]
	default:
		if m := reproLeft.FindStringSubmatch(line); m != nil {
			w.left, _ = strconv.Atoi(m[1]) //nolint:errcheck // Het patroon geeft alleen cijfers.
		}
	}
}

func (w *reproWriter) String() string { return w.tail.String() }

// progress geeft hoeveel keer git het script startte en hoeveel stappen er nog verwacht worden.
func (w *reproWriter) progress() (tested, left int) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.tested, w.left
}

// culprit is de hash die git als eerste foute commit noemde; leeg zolang hij dat niet deed.
func (w *reproWriter) culprit() string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.culp
}
