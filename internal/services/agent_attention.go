package services

import (
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Meldingen als een agent op je wacht: een melding van het besturingssysteem (Windows-toast) als
// een agent een vraag heeft, klaar is of vastloopt, of als een item in de merge-wachtrij klaar of
// mislukt is. Zo merk je het ook als het venster niet vooraan staat.

// EventAttentionOpen meldt dat de gebruiker op een melding klikte; de data is het pad van de worktree
// (leeg bij een melding over de wachtrij). De frontend opent dan de cockpit.
const EventAttentionOpen = "attention:open"

// EventTrayAction meldt dat de gebruiker in het menu van het tray-icoon iets koos wat het venster uitvoert; de data is het
// ID van de actie (zie desktop.TrayMenu), bij een recente repository "open:<pad>".
const EventTrayAction = "tray:action"

// AttentionKind is een soort melding; per soort is ze aan of uit te zetten.
type AttentionKind string

// De soorten melding.
const (
	// AttentionAsking: een agent wacht op toestemming of een antwoord.
	AttentionAsking AttentionKind = "asking"
	// AttentionDone: een agent meldde dat hij klaar is.
	AttentionDone AttentionKind = "done"
	// AttentionBlocked: een agent kan niet verder zonder hulp.
	AttentionBlocked AttentionKind = "blocked"
	// AttentionQueue: een item in de merge-wachtrij is klaar om te mergen, of mislukt.
	AttentionQueue AttentionKind = "queue"
	// AttentionSemantic: twee agent-branches mergen schoon maar bouwen samen niet (semantische controle, 81).
	AttentionSemantic AttentionKind = "semantic"
	// AttentionScheduled: de scheduler (111) startte een agent zonder dat iemand erbij was, of kon dat niet.
	AttentionScheduled AttentionKind = "scheduled"
	// AttentionStuck: een agent die werkt loopt in een kringetje of schiet niets meer op (zie StuckWatch).
	AttentionStuck AttentionKind = "stuck"
)

// attentionKinds zijn alle soorten, in de volgorde van Instellingen.
var attentionKinds = []AttentionKind{AttentionAsking, AttentionDone, AttentionBlocked, AttentionQueue, AttentionSemantic, AttentionScheduled, AttentionStuck}

// attentionRepeat is hoe lang dezelfde melding voor dezelfde worktree wordt onderdrukt: een agent
// die vraagt meldt dat via de hook én via report_status, en dat is één vraag.
const attentionRepeat = 10 * time.Second

// Notice is één melding.
type Notice struct {
	Kind  AttentionKind
	Title string
	Body  string
	// Path is de worktree waar de melding over gaat; leeg bij een melding over de wachtrij.
	Path string
}

// AttentionSettings is wat AgentAttention van de instellingen nodig heeft.
type AttentionSettings interface {
	MutedNotices() ([]string, error)
	SetNoticeMuted(kind string, muted bool) error
}

// AttentionOptions zijn de afhankelijkheden van AgentAttention.
type AttentionOptions struct {
	Settings AttentionSettings
	// Send toont de melding. Nil in de servermodus, waar geen venster is.
	Send func(Notice)
	// Focused zegt of het venster vooraan staat; dan is een melding overbodig. Nil telt als nee.
	Focused func() bool
}

// AttentionSetting is een soort melding met of ze aan staat, voor Instellingen.
type AttentionSetting struct {
	Kind    AttentionKind `json:"kind"`
	Enabled bool          `json:"enabled"`
}

// AgentAttention beslist wanneer de app een melding toont, en is ook de service waarmee
// Instellingen de soorten aan of uit zet.
type AgentAttention struct {
	options AttentionOptions
	now     func() time.Time

	mu   sync.Mutex
	last map[string]time.Time
	// pausedUntil is tot wanneer alle meldingen stil staan; alleen in het geheugen, zodat een herstart ze weer aanzet.
	pausedUntil time.Time
}

// PauseUntil zet alle meldingen stil tot until; een tijd in het verleden (of de nulwaarde) zet ze weer aan.
func (a *AgentAttention) PauseUntil(until time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.pausedUntil = until
}

// PausedUntil geeft tot wanneer de meldingen stil staan, of de nulwaarde als ze aan staan.
func (a *AgentAttention) PausedUntil() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()

	if !a.pausedUntil.After(a.now()) {
		return time.Time{}
	}

	return a.pausedUntil
}

// NewAgentAttention maakt een AgentAttention.
func NewAgentAttention(options AttentionOptions) *AgentAttention {
	return &AgentAttention{options: options, now: time.Now, last: map[string]time.Time{}}
}

// Notices geeft per soort melding of ze aan staat.
func (a *AgentAttention) Notices() ([]AttentionSetting, error) {
	muted, err := a.options.Settings.MutedNotices()
	if err != nil {
		return nil, toError(err)
	}

	out := make([]AttentionSetting, 0, len(attentionKinds))
	for _, kind := range attentionKinds {
		out = append(out, AttentionSetting{Kind: kind, Enabled: !slices.Contains(muted, string(kind))})
	}

	return out, nil
}

// SetNotice zet een soort melding aan of uit.
func (a *AgentAttention) SetNotice(kind AttentionKind, enabled bool) error {
	if !slices.Contains(attentionKinds, kind) {
		return &Error{Code: CodeInvalidArgument, Detail: string(kind)}
	}

	return toError(a.options.Settings.SetNoticeMuted(string(kind), !enabled))
}

// Prompt hoort aan te staan bij elke verandering van de stand van een terminal: alleen asking geeft
// een melding. title is de naam van de worktree, path de map.
func (a *AgentAttention) Prompt(title, path string, state PromptState) {
	if state == PromptAsking {
		a.notify(AttentionAsking, path, title+" is waiting for you", "Claude Code asks for permission or an answer.")
	}
}

// Status hoort aan te staan bij elke melding van een agent via report_status.
func (a *AgentAttention) Status(path string, status AgentStatus) {
	title := filepath.Base(path)

	switch status.State {
	case AgentWaiting:
		a.notify(AttentionAsking, path, title+" is waiting for you", status.Message)
	case AgentDone:
		a.notify(AttentionDone, path, title+" is done", status.Message)
	case AgentBlocked:
		a.notify(AttentionBlocked, path, title+" is blocked", status.Message)
	case AgentWorking:
	}
}

// Stuck meldt een agent die vast lijkt te zitten (zie StuckWatch). title is de naam van de worktree, path de map en reason wat de app zag.
func (a *AgentAttention) Stuck(title, path, reason string) {
	a.notify(AttentionStuck, path, title+" looks stuck", reason)
}

// Queue hoort aan te staan als een item in de merge-wachtrij zijn proef afrondde.
func (a *AgentAttention) Queue(item QueueItem) {
	switch item.State {
	case QueueReady:
		a.notify(AttentionQueue, "queue:"+item.Branch, item.Branch+" is ready to merge", "The trial merge and the tests passed.")
	case QueueFailed:
		a.notify(AttentionQueue, "queue:"+item.Branch, item.Branch+" failed in the merge queue", item.Error)
	case QueueConflict:
		a.notify(AttentionQueue, "queue:"+item.Branch, item.Branch+" conflicts with main", "")
	case QueueWaiting, QueueTesting:
	}
}

// Routine hoort aan te staan als een routine zichzelf pauzeerde (roadmap 80); het valt onder de soort queue.
func (a *AgentAttention) Routine(title, reason string) {
	a.notify(AttentionQueue, "queue:routine:"+title, "The routine "+title+" paused itself", reason)
}

// Scheduled meldt iets van de scheduler: een geplande run die niet kon starten, of een bron die zichzelf pauzeerde.
// Elke titel is een eigen melding, dus twee verschillende problemen onderdrukken elkaar niet.
func (a *AgentAttention) Scheduled(title, body string) {
	a.notify(AttentionScheduled, "scheduled:"+title, title, body)
}

// notify toont de melding, tenzij de soort uit staat, het venster vooraan staat, of dezelfde melding
// net al kwam. key is waar de melding over gaat; voor een worktree is dat zijn pad.
func (a *AgentAttention) notify(kind AttentionKind, key, title, body string) {
	if a.options.Send == nil {
		return
	}

	muted, err := a.options.Settings.MutedNotices()
	if err != nil || slices.Contains(muted, string(kind)) {
		return
	}
	if a.options.Focused != nil && a.options.Focused() {
		return
	}

	id := string(kind) + "\x00" + pathKey(key)
	a.mu.Lock()
	now := a.now()
	if now.Before(a.pausedUntil) {
		a.mu.Unlock()

		return
	}
	if previous, ok := a.last[id]; ok && now.Sub(previous) < attentionRepeat {
		a.mu.Unlock()

		return
	}
	a.last[id] = now
	a.mu.Unlock()

	path := key
	if kind == AttentionQueue {
		path = ""
	}
	a.options.Send(Notice{Kind: kind, Title: title, Body: body, Path: path})
}

// Watch laat a meekijken met de terminals, de meldingen van agents en de merge-wachtrij. Elk mag nil zijn.
func (a *AgentAttention) Watch(terminals *TerminalService, statuses *AgentStatuses, queue *MergeQueue) {
	if terminals != nil {
		terminals.onPrompt(func(terminal Terminal, state PromptState) { a.Prompt(terminal.Title, terminal.Path, state) })
	}
	if statuses != nil {
		statuses.observe(a.Status)
	}
	if queue != nil {
		queue.onFinished(a.Queue)
	}
}

// Semantic hoort aan te staan als de semantische controle een paar agent-branches vond dat schoon
// mergt maar samen niet bouwt (81). De melding opent de cockpit bij de eerste van de twee.
func (a *AgentAttention) Semantic(warning SemanticWarning) {
	a.notify(AttentionSemantic, warning.First.Path, warning.First.Name+" and "+warning.Second.Name+" cannot build together",
		"Each merges cleanly, but the check command fails on both together. See the cockpit.")
}

// WatchSemantic laat a meekijken met de semantische controle.
func (a *AgentAttention) WatchSemantic(semantic *SemanticService) {
	if semantic != nil {
		semantic.onWarning(a.Semantic)
	}
}

// NoticeService geeft Instellingen de soorten melding; het is de kant van AgentAttention die de
// frontend ziet. AgentAttention zelf is geen Wails-service: zijn methoden zijn voor de backend.
type NoticeService struct {
	attention *AgentAttention
}

// NewNoticeService maakt een NoticeService.
func NewNoticeService(attention *AgentAttention) *NoticeService {
	return &NoticeService{attention: attention}
}

// Notices geeft per soort melding of ze aan staat.
func (s *NoticeService) Notices() ([]AttentionSetting, error) {
	return s.attention.Notices()
}

// SetNotice zet een soort melding aan of uit.
func (s *NoticeService) SetNotice(kind AttentionKind, enabled bool) error {
	return s.attention.SetNotice(kind, enabled)
}
