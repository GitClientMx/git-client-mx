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
)

// EventWorktreeStatus meldt dat een agent zijn status doorgaf; de data is het pad van de worktree.
const EventWorktreeStatus = "worktrees:status"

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

// MaxAgentAnswer is het langste antwoord van de gebruiker op een vraag van een agent, in tekens.
const MaxAgentAnswer = 2000

// AgentStatus is de laatste melding van een agent.
type AgentStatus struct {
	State   AgentState `json:"state"`
	Message string     `json:"message"`
	// Options zijn de antwoorden die de agent bij een vraag voorstelt (alleen bij waiting); leeg
	// zonder. De gebruiker kiest er een of schrijft zelf iets (WorktreeService.Answer).
	Options []string  `json:"options"`
	At      time.Time `json:"at"`
}

// AgentStatuses onthoudt per worktree de laatste melding van de agent erin. Alleen in het
// geheugen: na een herstart van de app zijn ze weg, en toont de cockpit weer wat git weet.
type AgentStatuses struct {
	notifier Notifier
	now      func() time.Time

	mu     sync.Mutex
	byPath map[string]AgentStatus
	// done krijgt de worktree van een agent die done meldt (zie MergeQueue).
	done []func(path string)
	// observers krijgen elke melding, ook die van een agent die nog bezig is (zie AgentAttention).
	observers []func(path string, status AgentStatus)
}

// observe laat fn aanroepen bij elke melding van een agent, met het pad van zijn worktree.
func (s *AgentStatuses) observe(fn func(path string, status AgentStatus)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.observers = append(s.observers, fn)
}

// onDone laat fn aanroepen als een agent done meldt, met het pad van zijn worktree. Dat gebeurt
// naast de melding: report_status wacht er niet op.
func (s *AgentStatuses) onDone(fn func(path string)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.done = append(s.done, fn)
}

// NewAgentStatuses maakt een leeg register. notifier mag nil zijn.
func NewAgentStatuses(notifier Notifier) *AgentStatuses {
	return &AgentStatuses{notifier: notifier, now: time.Now, byPath: map[string]AgentStatus{}}
}

// set bewaart een melding voor de worktree op path en meldt dat aan de frontend. path is een
// pad dat git zelf gaf (zie AgentReporter); state, message en options zijn al gecontroleerd.
func (s *AgentStatuses) set(path string, state AgentState, message string, options ...string) {
	s.mu.Lock()
	status := AgentStatus{State: state, Message: message, Options: slices.Clone(options), At: s.now()}
	if status.Options == nil {
		status.Options = []string{}
	}
	s.byPath[pathKey(path)] = status
	done := slices.Clone(s.done)
	observers := slices.Clone(s.observers)
	s.mu.Unlock()

	for _, fn := range observers {
		fn(path, status)
	}

	if s.notifier != nil {
		s.notifier.Emit(EventWorktreeStatus, path)
	}
	if state == AgentDone {
		for _, fn := range done {
			go fn(path)
		}
	}
}

// changed meldt de frontend dat er iets aan de worktree op path veranderde, zoals een lock.
func (s *AgentStatuses) changed(path string) {
	if s.notifier != nil {
		s.notifier.Emit(EventWorktreeStatus, path)
	}
}

// get geeft de laatste melding voor de worktree op path.
func (s *AgentStatuses) get(path string) (AgentStatus, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	status, ok := s.byPath[pathKey(path)]

	return status, ok
}

// forget vergeet de melding van een worktree die weg is.
func (s *AgentStatuses) forget(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.byPath, pathKey(path))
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
	message = strings.TrimSpace(message)
	if err := validAgentStatus(state, message); err != nil {
		return "", err
	}
	options, err := validAgentOptions(state, options)
	if err != nil {
		return "", err
	}
	if path == "" || !filepath.IsAbs(path) {
		return "", invalidArgument("worktree must be an absolute path")
	}

	_, best := r.workspace.worktreeOf(ctx, path)
	if best == "" {
		return "", invalidArgument("not a worktree of a repository that is open in Git Client MX: " + cutText(path, 200))
	}

	r.statuses.set(best, state, message, options...)

	return best, nil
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
		return invalidArgument("unknown state: " + cutText(string(state), 40))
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

// cutText kort een tekst in tot hoogstens n tekens, voor in een foutmelding.
func cutText(text string, n int) string {
	if utf8.RuneCountInString(text) <= n {
		return text
	}

	return string([]rune(text)[:n]) + "…"
}
