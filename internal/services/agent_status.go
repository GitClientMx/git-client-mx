package services

import (
	"path/filepath"
	"runtime"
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

// AgentStatus is de laatste melding van een agent.
type AgentStatus struct {
	State   AgentState `json:"state"`
	Message string     `json:"message"`
	At      time.Time  `json:"at"`
}

// AgentStatuses onthoudt per worktree de laatste melding van de agent erin. Alleen in het
// geheugen: na een herstart van de app zijn ze weg, en toont de cockpit weer wat git weet.
type AgentStatuses struct {
	notifier Notifier
	now      func() time.Time

	mu     sync.Mutex
	byPath map[string]AgentStatus
}

// NewAgentStatuses maakt een leeg register. notifier mag nil zijn.
func NewAgentStatuses(notifier Notifier) *AgentStatuses {
	return &AgentStatuses{notifier: notifier, now: time.Now, byPath: map[string]AgentStatus{}}
}

// set bewaart een melding voor de worktree op path en meldt dat aan de frontend. path is een
// pad dat git zelf gaf (zie AgentReporter); state en message zijn al gecontroleerd.
func (s *AgentStatuses) set(path string, state AgentState, message string) {
	s.mu.Lock()
	s.byPath[pathKey(path)] = AgentStatus{State: state, Message: message, At: s.now()}
	s.mu.Unlock()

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
