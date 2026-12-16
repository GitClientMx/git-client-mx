package services

import (
	"context"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"git-client-mx/internal/events"
	"git-client-mx/internal/textutil"
)

// AgentState is wat een agent in een worktree aan het doen is, zoals hij het zelf meldt.
type AgentState string

// De toestanden van een agent.
const (
	AgentWorking AgentState = "working"
	// AgentWaiting: de agent wacht op de gebruiker, bijvoorbeeld op een antwoord of goedkeuring.
	AgentWaiting AgentState = "waiting"
	AgentDone    AgentState = "done"
	// AgentBlocked: de agent kan niet verder zonder hulp.
	AgentBlocked AgentState = "blocked"
)

// MaxAgentMessage is het langste bericht dat een agent mag meegeven, in tekens.
const MaxAgentMessage = 200

// MaxAgentOptions is het hoogste aantal antwoorden dat een agent bij een vraag mag voorstellen, en
// MaxAgentOption het langste antwoord in tekens. Het question-dossier toont ze als keuzes.
const (
	MaxAgentOptions = 4
	MaxAgentOption  = 80
)

// MaxAgentPlanSteps is het hoogste aantal stappen in het plan dat een agent meldt, en MaxAgentPlanStep de langste stap in tekens.
// Het question-dossier toont het plan als de volgorde van het werk, met de stap waar de agent nu is.
const (
	MaxAgentPlanSteps = 12
	MaxAgentPlanStep  = 120
)

// MaxAgentAnswer is het langste antwoord van de gebruiker op een vraag van een agent, in tekens.
const MaxAgentAnswer = 2000

// AgentStatus is de laatste melding van een agent.
type AgentStatus struct {
	State   AgentState `json:"state"`
	Message string     `json:"message"`
	// Options zijn de antwoorden die de agent bij een vraag voorstelt (alleen bij waiting); leeg
	// zonder. De gebruiker kiest er een of schrijft zelf iets (WorktreeService.Answer).
	Options []string `json:"options"`
	// Plan zijn de stappen die de agent van plan is, en Step de stap die nu loopt (vanaf 1; 0 als dat niet gemeld is). Het plan
	// blijft staan als een latere melding het niet herhaalt; leeg als de agent er nooit een meldde.
	Plan []string `json:"plan"`
	Step int      `json:"step"`
	// Checks zijn de stappen waarmee de gebruiker het werk zelf uitprobeert (zie SendChecks); ze
	// blijven staan tot de agent nieuwe meldt. Leeg zonder.
	Checks []string  `json:"checks"`
	At     time.Time `json:"at"`
}

// AgentStatuses onthoudt per worktree de laatste melding van de agent erin. Alleen in het
// geheugen: na een herstart van de app zijn ze weg, en toont de cockpit weer wat git weet.
type AgentStatuses struct {
	notifier Notifier
	now      func() time.Time

	mu     sync.Mutex
	byPath map[string]AgentStatus
	// criteria zijn per worktree de acceptatiecriteria van zijn spec; ze gaan voor de stappen van de agent.
	criteria map[string][]string
	// prompted is per worktree wanneer de agent erin voor het laatst een opdracht kreeg (zie prompted).
	prompted map[string]time.Time
	// done krijgt de worktree van een agent die done meldt (zie MergeQueue).
	done listeners[func(path string)]
	// observers krijgen elke melding, ook die van een agent die nog bezig is (zie AgentAttention).
	observers listeners[func(path string, status AgentStatus)]
}

// observe laat fn aanroepen bij elke melding van een agent, met het pad van zijn worktree.
func (s *AgentStatuses) observe(fn func(path string, status AgentStatus)) {
	s.observers.add(fn)
}

// onDone laat fn aanroepen als een agent done meldt, met het pad van zijn worktree. Dat gebeurt
// naast de melding: report_status wacht er niet op.
func (s *AgentStatuses) onDone(fn func(path string)) {
	s.done.add(fn)
}

// NewAgentStatuses maakt een leeg register. notifier mag nil zijn.
func NewAgentStatuses(notifier Notifier) *AgentStatuses {
	return &AgentStatuses{notifier: notifierOrSilent(notifier), now: time.Now, byPath: map[string]AgentStatus{}, criteria: map[string][]string{}, prompted: map[string]time.Time{}}
}

// set bewaart een melding voor de worktree op path en meldt dat aan de frontend. path is een
// pad dat git zelf gaf (zie AgentReporter); state, message en options zijn al gecontroleerd.
func (s *AgentStatuses) set(path string, state AgentState, message string, options ...string) {
	s.setWithPlan(path, state, message, options, nil, 0)
}

// setWithPlan is set met een plan: de stappen (nil laat het plan van de vorige melding staan) en de stap die nu loopt.
func (s *AgentStatuses) setWithPlan(path string, state AgentState, message string, options, plan []string, step int) {
	s.mu.Lock()
	status := AgentStatus{State: state, Message: message, Options: slices.Clone(options), Plan: slices.Clone(plan), Step: step, At: s.now()}
	if status.Options == nil {
		status.Options = []string{}
	}
	if status.Plan == nil {
		// Een melding zonder plan houdt het plan van de vorige; de agent hoeft het niet bij elke melding te herhalen.
		status.Plan = slices.Clone(s.byPath[pathKey(path)].Plan)
	}
	if status.Plan == nil {
		status.Plan = []string{}
	}
	status.Checks = slices.Clone(s.byPath[pathKey(path)].Checks)
	if state == AgentDone {
		status.Checks = mergeChecks(s.criteria[pathKey(path)], status.Checks)
	}
	if status.Checks == nil {
		status.Checks = []string{}
	}
	s.byPath[pathKey(path)] = status
	done, observers := s.done.all(), s.observers.all()
	s.mu.Unlock()

	for _, fn := range observers {
		fn(path, status)
	}

	s.changed(path)
	if state == AgentDone {
		for _, fn := range done {
			go fn(path)
		}
	}
}

// changed meldt de frontend dat er iets aan de worktree op path veranderde, zoals een lock.
func (s *AgentStatuses) changed(path string) {
	events.WorktreeStatusEvent.Emit(s.notifier, events.WorktreePath(path))
}

// get geeft de laatste melding voor de worktree op path.
func (s *AgentStatuses) get(path string) (AgentStatus, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	status, ok := s.byPath[pathKey(path)]

	return status, ok
}

// Counts geeft hoeveel agents op de gebruiker wachten (met een vraag) en hoeveel niet verder kunnen, volgens hun laatste melding.
func (s *AgentStatuses) Counts() (waiting, blocked int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, status := range s.byPath {
		switch status.State {
		case AgentWaiting:
			waiting++
		case AgentBlocked:
			blocked++
		case AgentWorking, AgentDone:
		}
	}

	return waiting, blocked
}

// setCriteria onthoudt de acceptatiecriteria van de spec van de worktree op path; leeg vergeet ze.
func (s *AgentStatuses) setCriteria(path string, criteria []string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.criteria[pathKey(path)] = criteria
}

// planOf geeft de stappen van het plan dat de agent op path het laatst meldde.
func (s *AgentStatuses) planOf(path string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.byPath[pathKey(path)].Plan
}

// forget vergeet de melding van een worktree die weg is.
func (s *AgentStatuses) forget(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.byPath, pathKey(path))
	delete(s.criteria, pathKey(path))
	delete(s.prompted, pathKey(path))
}

// notePrompt onthoudt dat de agent in de worktree op path nu een opdracht kreeg: van de gebruiker in zijn terminal, of van
// de app. Wie na een melding nog iets te doen kreeg, is niet verlaten (zie promptedSince).
func (s *AgentStatuses) notePrompt(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.prompted[pathKey(path)] = s.now()
}

// promptedSince zegt of de agent in de worktree op path op of na at nog een opdracht kreeg.
func (s *AgentStatuses) promptedSince(path string, at time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	prompted, ok := s.prompted[pathKey(path)]

	return ok && !prompted.Before(at)
}

// AgentReporter neemt de meldingen van agents aan: de MCP-tool report_status. Hij hoort niet bij
// de bindings van de frontend; alleen het MCP-endpoint gebruikt hem.
type AgentReporter struct {
	workspace *Workspace
	statuses  *AgentStatuses
}

// NewAgentReporter maakt een AgentReporter.
func NewAgentReporter(workspace *Workspace, statuses *AgentStatuses) *AgentReporter {
	return &AgentReporter{workspace: workspace, statuses: statuses}
}

// Report bewaart wat een agent meldt voor de worktree waar path in ligt. Dat moet een worktree
// zijn van een repository die in de app open is; path mag ook een map daarbinnen zijn, zoals de
// werkmap van de agent. Bij waiting mag de agent antwoorden voorstellen (options). Het resultaat is
// het pad van die worktree.
func (r *AgentReporter) Report(ctx context.Context, path string, state AgentState, message string, options ...string) (string, error) {
	return r.ReportPlan(ctx, path, state, message, options, nil, 0)
}

// ReportPlan is Report met het plan van de agent: de stappen die hij van plan is (hoogstens MaxAgentPlanSteps, elk één regel
// van hoogstens MaxAgentPlanStep tekens) en de stap die nu loopt, vanaf 1 (0 als hij dat niet zegt). Zonder plan blijft het plan
// van de vorige melding staan; met alleen een stap verandert alleen de stap.
func (r *AgentReporter) ReportPlan(ctx context.Context, path string, state AgentState, message string, options, plan []string, step int) (string, error) {
	message = strings.TrimSpace(message)
	if err := validAgentStatus(state, message); err != nil {
		return "", err
	}
	options, err := validAgentOptions(state, options)
	if err != nil {
		return "", err
	}
	plan, err = validAgentPlan(plan)
	if err != nil {
		return "", err
	}
	if path == "" || !filepath.IsAbs(path) {
		return "", invalidArgument("worktree must be an absolute path")
	}

	root, best := r.workspace.worktreeOf(ctx, path)
	if best == "" {
		return "", invalidArgument("not a worktree of a repository that is open in Git Client MX: " + textutil.Clip(path, 200))
	}

	if step < 0 || step > MaxAgentPlanSteps {
		return "", invalidArgument("step counts from 1 and cannot be more than 12")
	}
	if step > 0 && len(plan) == 0 && len(r.statuses.planOf(best)) < step {
		return "", invalidArgument("step is beyond the steps of the plan; send the plan with it")
	}
	if len(plan) > 0 && step > len(plan) {
		return "", invalidArgument("step is beyond the steps of the plan")
	}

	if state == AgentDone {
		// De criteria van een spec (101) staan bij done als controlestappen klaar, ook als de agent er geen meldt.
		if head, err := r.workspace.git.Head(ctx, best); err == nil {
			r.statuses.setCriteria(best, specChecks(r.workspace.specOf(ctx, root, head.Branch)))
		}
	}
	r.statuses.setWithPlan(best, state, message, options, plan, step)

	return best, nil
}

// validAgentPlan controleert de stappen van het plan: elk één regel zonder stuurtekens van hoogstens MaxAgentPlanStep tekens,
// hoogstens MaxAgentPlanSteps stappen. Lege stappen vallen weg. Nil blijft nil: dan blijft het plan van de vorige melding staan.
func validAgentPlan(plan []string) ([]string, error) {
	if plan == nil {
		return nil, nil
	}

	clean := make([]string, 0, len(plan))
	for _, step := range plan {
		step = strings.TrimSpace(step)
		if step == "" {
			continue
		}
		if !utf8.ValidString(step) || utf8.RuneCountInString(step) > MaxAgentPlanStep || strings.IndexFunc(step, unicode.IsControl) >= 0 {
			return nil, invalidArgument("each step of the plan must be a single line of at most 120 characters")
		}
		clean = append(clean, step)
	}
	if len(clean) > MaxAgentPlanSteps {
		return nil, invalidArgument("at most 12 steps in the plan")
	}

	return clean, nil
}

// validAgentOptions controleert de antwoorden die een agent bij een vraag voorstelt: alleen bij
// waiting, hoogstens MaxAgentOptions, elk één regel van hoogstens MaxAgentOption tekens. Lege
// antwoorden en dubbele vallen weg; het resultaat is de opgeschoonde lijst.
func validAgentOptions(state AgentState, options []string) ([]string, error) {
	clean := make([]string, 0, len(options))
	for _, option := range options {
		option = strings.TrimSpace(option)
		if option == "" || slices.Contains(clean, option) {
			continue
		}
		if !utf8.ValidString(option) || utf8.RuneCountInString(option) > MaxAgentOption || strings.IndexFunc(option, unicode.IsControl) >= 0 {
			return nil, invalidArgument("each option must be a single line of at most 80 characters")
		}
		clean = append(clean, option)
	}
	if len(clean) > 0 && state != AgentWaiting {
		return nil, invalidArgument("options only go with the state waiting")
	}
	if len(clean) > MaxAgentOptions {
		return nil, invalidArgument("at most 4 options")
	}

	return clean, nil
}

// validAgentStatus controleert een melding van een agent: een bekende toestand, en een kort
// bericht van één regel zonder stuurtekens.
func validAgentStatus(state AgentState, message string) error {
	switch state {
	case AgentWorking, AgentWaiting, AgentDone, AgentBlocked:
	default:
		return invalidArgument("unknown state: " + textutil.Clip(string(state), 40))
	}
	if !utf8.ValidString(message) || utf8.RuneCountInString(message) > MaxAgentMessage {
		return invalidArgument("the message must be valid text of at most 200 characters")
	}
	if strings.IndexFunc(message, unicode.IsControl) >= 0 {
		return invalidArgument("the message must be a single line without control characters")
	}

	return nil
}

// pathKey maakt van een pad een sleutel om op te zoeken: opgeschoond, en op Windows zonder
// verschil tussen hoofd- en kleine letters, net als het bestandssysteem daar.
func pathKey(path string) string {
	key := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}

	return key
}

// samePath zegt of a en b dezelfde map zijn, zoals pathKey ze vergelijkt.
func samePath(a, b string) bool {
	return pathKey(a) == pathKey(b)
}

// insidePath zegt of path in dir ligt (of dir zelf is).
func insidePath(path, dir string) bool {
	rel, err := filepath.Rel(pathKey(dir), pathKey(path))

	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
