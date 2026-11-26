package services

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

// Semantische conflicten vooraf (roadmap 81). Twee agent-branches kunnen textueel schoon mergen en
// toch niet samen bouwen: de een hernoemt Foo, de ander roept Foo aan. Voorspellen (46) en de
// bewaking van ongecommit werk (19) kijken naar tekst, de merge-wachtrij ziet het pas bij het
// mergen. Daarom maakt de app op de achtergrond van elk paar open agent-branches een proef-merge
// (merge-tree, zoals 46) en draait daarop het snelle controlecommando van de repository in een
// wegwerp-worktree. Slaagt de merge maar faalt het commando, dan is dat een waarschuwing aan beide
// agents.
//
// Het blijft een waarschuwing: er wordt niets geblokkeerd, gemerged of aan een branch veranderd.
// De controle is bewust licht:
//   - alleen een bouw- of type-check, geen tests (te traag voor de achtergrond);
//   - zonder ingesteld controlecommando gebeurt er niets;
//   - hoogstens maxSemanticPairs paren, en een paar wordt alleen opnieuw gecontroleerd als een van
//     beide branches een nieuwe commit kreeg, niet bij elke bestandswijziging;
//   - één controle tegelijk per repository, en afbreekbaar (Stop).

const (
	// EventSemanticConflicts meldt dat de uitslagen van de semantische controle van een repository
	// veranderden. De data is het pad van de hoofdwerkmap.
	EventSemanticConflicts = "semantic:changed"

	// maxSemanticPairs is het grootste aantal paren dat de app per repository controleert; de rest
	// telt Skipped. Elk paar is een build in een eigen worktree.
	maxSemanticPairs = 10
	// semanticTimeout is hoe lang één bouwcommando hoogstens loopt; daarna telt het niet als
	// waarschuwing, want dan is niet te zeggen of het aan de merge ligt.
	semanticTimeout = 5 * time.Minute
	// maxSemanticOutput: zoveel van het eind van de uitvoer bewaart de app per waarschuwing.
	maxSemanticOutput = 32 << 10
	// maxSolo is hoeveel uitslagen van losse branches de app onthoudt.
	maxSolo = 64
	// semanticFeedbackLines en semanticFeedbackBytes: zoveel van de uitvoer komt in de opdracht.
	semanticFeedbackLines = 60
	semanticFeedbackBytes = 6 << 10
)

// BuildCommands bewaart per repository het controlecommando; in de desktop-app de instellingen.
type BuildCommands interface {
	BuildCommand(repository string) (string, error)
	SetBuildCommand(repository, command string) error
}

// BuildTestOptions is de keuze om ook de tests te draaien; de instellingen van de desktop-app
// hebben hem naast BuildCommands. Zonder hem blijft de controle bij het controlecommando.
type BuildTestOptions interface {
	BuildWithTests(repository string) (bool, error)
	SetBuildWithTests(repository string, enabled bool) error
}

// SemanticSide is één kant van een paar: een agent-worktree.
type SemanticSide struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Branch string `json:"branch"`
}

// SemanticWarning is een paar agent-branches dat schoon mergt maar samen niet bouwt.
type SemanticWarning struct {
	First  SemanticSide `json:"first"`
	Second SemanticSide `json:"second"`
	// Command is het controlecommando dat faalde; ExitCode zijn exitcode.
	Command  string `json:"command"`
	ExitCode int    `json:"exitCode"`
	// Output is het eind van de uitvoer van het commando.
	Output string `json:"output"`
	// Reason is een zin als "one removes or renames Foo, and two uses it in new lines (a.go)", uit de
	// twee diffs; leeg als die geen naam opleverde. Een aanwijzing, geen bewijs.
	Reason string `json:"reason"`
}

// SemanticReport is de stand van de semantische controle van een repository.
type SemanticReport struct {
	// Command is het controlecommando van de repository; leeg betekent dat de controle uit staat.
	Command string `json:"command"`
	// WithTests zegt dat na het controlecommando ook het testcommando van de merge-wachtrij draait.
	WithTests bool              `json:"withTests"`
	Warnings  []SemanticWarning `json:"warnings"`
	// Checking zegt dat er nu een paar gecontroleerd wordt, of er een wacht.
	Checking bool `json:"checking"`
	// Pairs is hoeveel paren onder controle staan; Skipped hoeveel er buiten vielen door de grens.
	Pairs   int `json:"pairs"`
	Skipped int `json:"skipped"`
}

// SemanticService doet de semantische controle (zie hierboven) en is de kant ervan die de
// frontend ziet. De controle begint bij List: die kijkt welke paren een nieuwe commit kregen
// sinds hun laatste uitslag, en start de achtergrondtaak als er een wacht.
type SemanticService struct {
	workspace *Workspace
	worktrees *WorktreeService
	commands  BuildCommands
	tests     TestCommands
	run       CommandRunner
	notifier  Notifier

	mu    sync.Mutex
	repos map[string]*semanticRepo
	// warned krijgt elke nieuwe waarschuwing (zie onWarning).
	warned []func(SemanticWarning)
}

// semanticRepo is de stand van één repository, op de sleutel van zijn hoofdwerkmap.
type semanticRepo struct {
	main, root string
	// command is het commando waarmee de uitslagen gemaakt zijn: het controlecommando, met bij
	// WithTests het testcommando erachter. build is alleen het controlecommando.
	command, build string
	withTests      bool
	// pairs zijn de paren onder controle, op volgorde; skipped het aantal erbuiten.
	pairs   []*semanticPair
	skipped int
	running bool
	// solo onthoudt per commit of het commando daar alleen al faalt: dan ligt een falend paar niet aan de merge.
	solo map[string]bool
}

// semanticPair is een paar branches met de commits waarvoor de uitslag geldt.
type semanticPair struct {
	first, second SemanticSide
	headA, headB  string
	// done is waar zodra er een uitslag is; warning is die uitslag als hij een waarschuwing is.
	done    bool
	warning *SemanticWarning
	// cancel stopt de controle die nu voor dit paar loopt.
	cancel context.CancelFunc
}

// NewSemanticService maakt een SemanticService. run is nil voor de standaardshell zonder Job object,
// zoals bij NewMergeQueue.
func NewSemanticService(workspace *Workspace, worktrees *WorktreeService, commands BuildCommands, run CommandRunner, notifier Notifier) *SemanticService {
	if run == nil {
		run = runShell
	}

	return &SemanticService{workspace: workspace, worktrees: worktrees, commands: commands, run: run, notifier: notifier, repos: map[string]*semanticRepo{}}
}

// onWarning laat fn aanroepen als een paar voor het eerst een waarschuwing krijgt.
func (s *SemanticService) onWarning(fn func(SemanticWarning)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.warned = append(s.warned, fn)
}

// BuildCommand is het controlecommando van de repository in root; leeg als er geen is.
func (s *SemanticService) BuildCommand(ctx context.Context, root string) (string, error) {
	main, err := s.mainOf(ctx, root)
	if err != nil {
		return "", err
	}

	return s.command(main)
}

// SetBuildCommand bewaart het controlecommando van de repository in root; leeg zet de controle
// uit. Wat al gecontroleerd was, begint bij de volgende List opnieuw.
func (s *SemanticService) SetBuildCommand(ctx context.Context, root, command string) error {
	command = strings.TrimSpace(command)
	if len(command) > MaxTestCommand {
		return invalidArgument(fmt.Sprintf("the build command is longer than %d characters", MaxTestCommand))
	}
	if strings.ContainsFunc(command, unicode.IsControl) {
		return invalidArgument("the build command must be one line")
	}
	main, err := s.mainOf(ctx, root)
	if err != nil {
		return err
	}
	if s.commands == nil {
		return &Error{Code: CodeUnsupported, Detail: "a build command is only possible in the desktop app"}
	}
	if err := s.commands.SetBuildCommand(main, command); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	s.mu.Lock()
	if repo := s.repos[pathKey(main)]; repo != nil {
		repo.reset()
	}
	s.mu.Unlock()
	s.notifier.Emit(EventSemanticConflicts, main)

	return nil
}

// Stop breekt de controle van de repository in root af en laat alles wat nog wacht ongemoeid tot
// een van beide branches een nieuwe commit krijgt.
func (s *SemanticService) Stop(ctx context.Context, root string) error {
	main, err := s.mainOf(ctx, root)
	if err != nil {
		return err
	}

	s.mu.Lock()
	if repo := s.repos[pathKey(main)]; repo != nil {
		for _, pair := range repo.pairs {
			pair.done = true
			if pair.cancel != nil {
				pair.cancel()
			}
		}
	}
	s.mu.Unlock()
	s.notifier.Emit(EventSemanticConflicts, main)

	return nil
}

// List geeft de stand van de semantische controle van de repository in root, en start de controle
// van elk paar open agent-branches dat een nieuwe commit kreeg sinds zijn laatste uitslag. De
// frontend roept het aan met de cockpit; het kijken zelf is een paar goedkope git-aanroepen.
func (s *SemanticService) List(ctx context.Context, root string) (SemanticReport, error) {
	if err := s.workspace.require(root); err != nil {
		return SemanticReport{}, err
	}
	runner := s.workspace.git
	worktrees, err := runner.Worktrees(ctx, root)
	if err != nil {
		return SemanticReport{}, toError(err)
	}
	if len(worktrees) == 0 {
		return SemanticReport{}, &Error{Code: CodeNotFound, Detail: root}
	}
	main := worktrees[0].Path

	build, err := s.command(main)
	if err != nil {
		return SemanticReport{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	command := s.withTests(main, build)

	s.mu.Lock()
	repo := s.repos[pathKey(main)]
	if repo == nil {
		repo = &semanticRepo{main: main, solo: map[string]bool{}}
		s.repos[pathKey(main)] = repo
	}
	repo.root = root
	if command != repo.command {
		repo.reset()
		repo.command = command
	}
	repo.build, repo.withTests = build, command != build
	s.mu.Unlock()

	if command == "" {
		return s.report(repo), nil
	}

	pairs, skipped := s.candidates(ctx, root, main, worktrees)

	start := false
	s.mu.Lock()
	repo.merge(pairs, skipped)
	if !repo.running && slices.ContainsFunc(repo.pairs, func(p *semanticPair) bool { return !p.done }) {
		repo.running, start = true, true
	}
	s.mu.Unlock()

	if start {
		go s.work(repo)
	}

	return s.report(repo), nil
}

// reset vergeet alle uitslagen en breekt de lopende controle af. Onder s.mu.
func (r *semanticRepo) reset() {
	for _, pair := range r.pairs {
		if pair.cancel != nil {
			pair.cancel()
		}
	}
	r.pairs, r.skipped = nil, 0
	r.solo = map[string]bool{}
}

// merge neemt de paren van nu over: een paar met dezelfde commits houdt zijn uitslag, een met een
// nieuwe commit begint opnieuw (en breekt zijn lopende controle af), en wat er niet meer is, gaat
// weg. Onder s.mu.
func (r *semanticRepo) merge(current []*semanticPair, skipped int) {
	next := make([]*semanticPair, 0, len(current))
	for _, pair := range current {
		kept := slices.IndexFunc(r.pairs, func(old *semanticPair) bool {
			return old.first.Path == pair.first.Path && old.second.Path == pair.second.Path && old.headA == pair.headA && old.headB == pair.headB
		})
		if kept >= 0 {
			next = append(next, r.pairs[kept])

			continue
		}
		next = append(next, pair)
	}
	for _, old := range r.pairs {
		if !slices.Contains(next, old) && old.cancel != nil {
			old.cancel()
		}
	}
	r.pairs, r.skipped = next, skipped
}

// candidates zijn de paren open agent-branches die de app controleert, op volgorde van de worktrees,
// hoogstens maxSemanticPairs; skipped telt de rest. Een agent-branch is open als hij eigen commits
// heeft tegenover de huidige branch van root. Niet in een paar: twee pogingen van dezelfde opdracht
// (Best-of-N; van die twee wordt er één gekozen, ze komen nooit samen in de basis), en twee
// branches waarvan de ene al in de andere zit (dan is er geen merge te controleren).
func (s *SemanticService) candidates(ctx context.Context, root, main string, worktrees []git.Worktree) (pairs []*semanticPair, skipped int) {
	runner := s.workspace.git
	head, err := runner.Head(ctx, root)
	if err != nil || head.Commit == "" {
		return nil, 0
	}

	agentDir := filepath.Join(main, agentFolder)
	var agents []SemanticSide
	heads := map[string]string{}
	for _, wt := range worktrees[1:] {
		if wt.Bare || wt.Prunable || wt.Detached || wt.Branch == "" || wt.Head == "" || !insidePath(wt.Path, agentDir) || isTrial(wt.Path, s.worktrees.trials) {
			continue
		}
		ahead, _, err := runner.Divergence(ctx, root, head.Commit, wt.Head)
		if err != nil || ahead == 0 {
			continue
		}
		side := SemanticSide{Name: filepath.Base(wt.Path), Path: wt.Path, Branch: wt.Branch}
		agents = append(agents, side)
		heads[wt.Path] = wt.Head
	}

	s.worktrees.groupsMu.Lock()
	groups, _ := s.worktrees.groups.AgentGroups(main) //nolint:errcheck // Zonder groepen telt elk paar.
	s.worktrees.groupsMu.Unlock()

	for i, a := range agents {
		for _, b := range agents[i+1:] {
			if heads[a.Path] == heads[b.Path] || sameAttempts(groups, a, b) || nested(ctx, runner, root, heads[a.Path], heads[b.Path]) {
				continue
			}
			if len(pairs) == maxSemanticPairs {
				skipped++

				continue
			}
			pairs = append(pairs, &semanticPair{first: a, second: b, headA: heads[a.Path], headB: heads[b.Path]})
		}
	}

	return pairs, skipped
}

// sameAttempts zegt of a en b pogingen van dezelfde opdracht zijn.
func sameAttempts(groups []settings.AgentGroup, a, b SemanticSide) bool {
	return slices.ContainsFunc(groups, func(group settings.AgentGroup) bool {
		_, inA := memberOf(group, a.Path, a.Branch)
		_, inB := memberOf(group, b.Path, b.Branch)

		return inA && inB
	})
}

// nested zegt of de ene commit een voorouder van de andere is.
func nested(ctx context.Context, runner *git.Runner, root, a, b string) bool {
	if inA, err := runner.IsAncestor(ctx, root, a, b); err != nil || inA {
		return true
	}
	inB, err := runner.IsAncestor(ctx, root, b, a)

	return err != nil || inB
}

// report is de stand van repo, als antwoord op List.
func (s *SemanticService) report(repo *semanticRepo) SemanticReport {
	s.mu.Lock()
	defer s.mu.Unlock()

	report := SemanticReport{Command: repo.build, WithTests: repo.withTests, Warnings: []SemanticWarning{}, Pairs: len(repo.pairs), Skipped: repo.skipped}
	for _, pair := range repo.pairs {
		switch {
		case !pair.done:
			report.Checking = true
		case pair.warning != nil:
			report.Warnings = append(report.Warnings, *pair.warning)
		}
	}

	return report
}

// work controleert de paren die wachten, een voor een, tot er geen meer zijn.
func (s *SemanticService) work(repo *semanticRepo) {
	s.notifier.Emit(EventSemanticConflicts, repo.main)

	for {
		s.mu.Lock()
		index := slices.IndexFunc(repo.pairs, func(p *semanticPair) bool { return !p.done })
		if index < 0 {
			repo.running = false
			s.mu.Unlock()
			s.notifier.Emit(EventSemanticConflicts, repo.main)

			return
		}
		pair, command, root := repo.pairs[index], repo.command, repo.root
		ctx, cancel := context.WithCancel(context.Background())
		pair.cancel = cancel
		s.mu.Unlock()

		warning := s.check(ctx, repo, root, command, pair)
		aborted := ctx.Err() != nil
		cancel()

		s.mu.Lock()
		current := slices.Contains(repo.pairs, pair)
		if current && !pair.done {
			pair.done = true
			if !aborted {
				pair.warning = warning
			}
		}
		callbacks := slices.Clone(s.warned)
		s.mu.Unlock()

		if current && pair.warning != nil {
			for _, fn := range callbacks {
				fn(*pair.warning)
			}
		}
		s.notifier.Emit(EventSemanticConflicts, repo.main)
	}
}

// check controleert één paar: een proef-merge, en daarop het controlecommando. Het geeft een
// waarschuwing als de merge schoon is en het commando faalt, tenzij het ook faalt op een van de
// twee branches alleen (dan ligt het niet aan de combinatie).
func (s *SemanticService) check(ctx context.Context, repo *semanticRepo, root, command string, pair *semanticPair) *SemanticWarning {
	merge, conflicts, err := s.workspace.git.TrialMerge(ctx, root, pair.headA, pair.headB, "Trial merge of "+pair.first.Branch+" and "+pair.second.Branch)
	if err != nil || len(conflicts) > 0 {
		// Een conflict is van 46 (Overlaps); een git-fout zegt niets over de bouw.
		return nil
	}

	result := s.build(ctx, root, merge, command)
	if !result.failed() {
		return nil
	}

	for _, head := range []string{pair.headA, pair.headB} {
		if s.brokenAlone(ctx, repo, root, command, head) {
			return nil
		}
	}
	if ctx.Err() != nil {
		return nil
	}

	return &SemanticWarning{
		First: pair.first, Second: pair.second, Command: command,
		ExitCode: result.exitCode, Output: result.output,
		Reason: reasonFor(ctx, s.workspace.git, root, pair),
	}
}

// brokenAlone zegt of het commando ook op commit alleen faalt (of niet te beoordelen is).
func (s *SemanticService) brokenAlone(ctx context.Context, repo *semanticRepo, root, command, commit string) bool {
	s.mu.Lock()
	broken, ok := repo.solo[commit]
	s.mu.Unlock()
	if ok {
		return broken
	}

	result := s.build(ctx, root, commit, command)
	if ctx.Err() != nil {
		return true
	}
	broken = !result.passed

	s.mu.Lock()
	if len(repo.solo) >= maxSolo {
		clear(repo.solo)
	}
	repo.solo[commit] = broken
	s.mu.Unlock()

	return broken
}

// buildResult is de uitslag van het controlecommando op één commit.
type buildResult struct {
	passed   bool
	exitCode int
	output   string
	// unusable: het commando kon niet starten, kreeg een time-out of werd afgebroken; dan is er geen oordeel.
	unusable bool
}

// failed zegt of het commando echt faalde: gestart, op tijd klaar, en niet geslaagd.
func (b buildResult) failed() bool {
	return !b.passed && !b.unusable
}

// build draait command in een tijdelijke worktree met commit, en ruimt die daarna op.
func (s *SemanticService) build(ctx context.Context, root, commit, command string) buildResult {
	result := buildResult{exitCode: -1, unusable: true}
	out := &tailWriter{limit: maxSemanticOutput}

	dir, err := trialPath(s.worktrees.trials)
	if err == nil {
		err = s.workspace.git.AddDetachedWorktree(ctx, root, dir, commit)
	}
	if err != nil {
		return result
	}
	defer removeTrialWorktree(s.workspace.git, root, dir)

	runCtx, cancel := context.WithTimeout(ctx, semanticTimeout)
	defer cancel()

	code, err := s.run(runCtx, dir, command, out)
	result.exitCode = code
	result.output = out.String()
	result.passed = err == nil && code == 0
	result.unusable = runCtx.Err() != nil || err != nil

	return result
}

// SetTestCommands zet het testcommando dat bij WithTests achter het controlecommando komt; in de
// desktop-app dat van de merge-wachtrij.
//
//wails:ignore
func (s *SemanticService) SetTestCommands(tests TestCommands) {
	s.tests = tests
}

// withTests is het commando dat de controle draait: build, en bij de keuze voor tests en een
// testcommando van de wachtrij dat erachter ("build && tests"). Zonder een van beide is het build.
func (s *SemanticService) withTests(main, build string) string {
	options, ok := s.commands.(BuildTestOptions)
	if build == "" || !ok || s.tests == nil {
		return build
	}
	if on, err := options.BuildWithTests(main); err != nil || !on {
		return build
	}
	test, err := s.tests.TestCommand(main)
	if err != nil || strings.TrimSpace(test) == "" {
		return build
	}

	return build + " && " + strings.TrimSpace(test)
}

// BuildWithTests zegt of de controle van de repository in root ook de tests van de wachtrij draait.
func (s *SemanticService) BuildWithTests(ctx context.Context, root string) (bool, error) {
	main, err := s.mainOf(ctx, root)
	if err != nil {
		return false, err
	}
	options, ok := s.commands.(BuildTestOptions)
	if !ok {
		return false, nil
	}
	on, err := options.BuildWithTests(main)
	if err != nil {
		return false, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return on, nil
}

// SetBuildWithTests kiest of de controle na het controlecommando ook het testcommando van de
// merge-wachtrij draait. Het kost tijd per paar (de tests lopen op een proef-merge in een eigen
// checkout, met dezelfde time-out); wat al gecontroleerd was, begint bij de volgende List opnieuw.
func (s *SemanticService) SetBuildWithTests(ctx context.Context, root string, enabled bool) error {
	main, err := s.mainOf(ctx, root)
	if err != nil {
		return err
	}
	options, ok := s.commands.(BuildTestOptions)
	if !ok {
		return &Error{Code: CodeUnsupported, Detail: "tests in the build check are only possible in the desktop app"}
	}
	if err := options.SetBuildWithTests(main, enabled); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	s.notifier.Emit(EventSemanticConflicts, main)

	return nil
}

// command is het controlecommando van de repository met hoofdwerkmap main.
func (s *SemanticService) command(main string) (string, error) {
	if s.commands == nil {
		return "", nil
	}

	return s.commands.BuildCommand(main)
}

// mainOf is de hoofdwerkmap van de repository waar root in ligt.
func (s *SemanticService) mainOf(ctx context.Context, root string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}
	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return "", toError(err)
	}
	if len(worktrees) == 0 {
		return "", &Error{Code: CodeNotFound, Detail: root}
	}

	return worktrees[0].Path, nil
}

// semanticPrompt is de opdracht voor de agent op side: wat er faalde als zijn branch met die van de
// andere agent in de basis komt, met de vraag het te herstellen. other is de andere kant, id een
// kenmerk voor de terminal (zie feedbackPrompt).
func semanticPrompt(warning SemanticWarning, side, other SemanticSide, id string) string {
	header := "Git Client MX"
	if id != "" {
		header += " (request " + id + ")"
	}
	header += fmt.Sprintf(": your branch %s merges cleanly with %s of another agent, but the two together do not build.", side.Branch, other.Branch)

	var b strings.Builder
	b.WriteString(header + "\n\n")
	fmt.Fprintf(&b, "The check command, run on a trial merge of both branches (exit code %d):\n\n    %s\n", warning.ExitCode, literalLine(warning.Command, MaxTestCommand))

	output, cut := lastLines(cleanTerminalText(warning.Output), semanticFeedbackLines, semanticFeedbackBytes)
	if output == "" {
		b.WriteString("\nIt wrote no output.")
	} else {
		if cut {
			b.WriteString("\nThe end of its output:\n\n")
		} else {
			b.WriteString("\nIts output:\n\n")
		}
		fence := codeFence(output)
		b.WriteString(fence + "\n" + output + "\n" + fence)
	}

	if warning.Reason != "" {
		b.WriteString("\n\nA likely cause, from the two diffs: " + warning.Reason + ".")
	}

	fmt.Fprintf(&b, "\n\nThe agent in %s has been told as well. Work out which side should change (for example a rename on one branch "+
		"and a call to the old name on the other), keep to your own worktree, and commit. Fix the cause: do not skip checks to get past "+
		"this. Then call the git-client-mx tool report_status with state done.", other.Name)

	return b.String()
}

// SendFeedback geeft de agent in de worktree op path de opdracht om de semantische botsing met de
// worktree op other te herstellen, zoals SendFeedback van de merge-wachtrij: in zijn terminal in de
// app als hij daar draait, anders is er alleen de opdracht, voor het klembord. De frontend roept
// het voor beide agents van een paar aan.
func (s *SemanticService) SendFeedback(ctx context.Context, root, path, other string) (FeedbackDelivery, error) {
	report, err := s.List(ctx, root)
	if err != nil {
		return FeedbackDelivery{}, err
	}

	for _, warning := range report.Warnings {
		var side, partner SemanticSide
		switch {
		case samePath(warning.First.Path, path) && samePath(warning.Second.Path, other):
			side, partner = warning.First, warning.Second
		case samePath(warning.Second.Path, path) && samePath(warning.First.Path, other):
			side, partner = warning.Second, warning.First
		default:
			continue
		}

		delivery := FeedbackDelivery{Prompt: semanticPrompt(warning, side, partner, "")}
		if s.worktrees == nil || s.worktrees.terminals == nil {
			return delivery, nil
		}
		id := feedbackID()
		terminal, sent := s.worktrees.terminals.submit(side.Path, semanticPrompt(warning, side, partner, id), "request "+id)
		delivery.Terminal, delivery.Sent = terminal.ID, sent

		return delivery, nil
	}

	return FeedbackDelivery{}, &Error{Code: CodeNotFound, Detail: filepath.Base(path) + " and " + filepath.Base(other)}
}
