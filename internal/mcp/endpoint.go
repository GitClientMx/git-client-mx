package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"git-client-mx/internal/events"
	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

const (
	// tokenName is de naam van het token in mcp-secrets.dat.
	tokenName = "token"
	// clipboardClear: zo lang na kopiëren staat de configuratie met het token op het klembord;
	// staat hij er dan nog, dan maakt de app het klembord leeg.
	clipboardClear = time.Minute
	// confirmTimeout: zo lang wacht een actie op de gebruiker in de app.
	confirmTimeout = 2 * time.Minute
	// askTimeout: zo lang wacht een actie op de gebruiker in de client; Claude vraagt servers een antwoord minstens vier minuten aan te
	// nemen.
	askTimeout = 5 * time.Minute
	// maxAudit: zoveel acties onthoudt het auditlog.
	maxAudit = 200
)

// Clipboard is het klembord: desktop.SecureClipboard, in de tests een nep.
type Clipboard interface {
	SetText(text string) bool
	Text() (string, bool)
}

// Options zijn wat het endpoint van main krijgt.
type Options struct {
	Settings *settings.Store
	// Dir is de map voor mcp-secrets.dat en mcp-audit.json, naast het instellingenbestand.
	Dir       string
	Services  Services
	Notifier  services.Notifier
	Clipboard Clipboard
	// Attention haalt het venster naar voren, voor een vraag aan de gebruiker; mag nil zijn.
	Attention func()
	Version   string
	// ServerMode: de app draait als HTTP-server zonder venster (voor tests in de browser). Er is
	// dan geen klembord om de configuratie op te zetten.
	ServerMode bool
	// Token is een vast token in plaats van dat uit de kluis; voor de servermodus en tests.
	Token string
}

// Endpoint is het MCP-endpoint met alles eromheen: de server, het token, de stand van de GUI die
// de tools lezen, de bevestiging van acties en het auditlog. Het implementeert App.
type Endpoint struct {
	options Options
	vault   *settings.Vault
	// tokens bewaart de eigen tokens van clients (client_tokens.go): de kluis, of bij een vast token het geheugen.
	tokens  tokenStore
	tools   *Tools
	server  *Server
	timeout time.Duration
	// askTimeout is askTimeout, in de tests korter.
	askTimeout time.Duration

	saveMu  sync.Mutex // serialiseert Audit van lijst maken tot schrijven; altijd vóór mu
	mu      sync.Mutex
	token   string
	copied  string
	state   GuiState
	pending map[string]chan bool
	audit   []AuditEntry
}

// NewEndpoint maakt het endpoint, nog uit; Start zet het aan als de instellingen dat zeggen.
func NewEndpoint(options Options) *Endpoint {
	e := &Endpoint{
		options:    options,
		vault:      settings.OpenVault(filepath.Join(options.Dir, "mcp-secrets.dat")),
		timeout:    confirmTimeout,
		askTimeout: askTimeout,
		pending:    map[string]chan bool{},
		audit:      loadAudit(filepath.Join(options.Dir, "mcp-audit.json")),
	}
	e.tokens = e.vault
	if options.Token != "" {
		e.tokens = &memoryTokens{values: map[string]string{}}
	}
	e.tools = NewTools(e, options.Services)
	e.server = NewServer(e.tools, options.Version, e.ensureToken, func(last LastCall) {
		events.MCPActivityEvent.Emit(e.options.Notifier, last)
	})
	e.server.clientTokens = e.clientTokens

	return e
}

// Start zet het endpoint aan als de gebruiker dat de vorige keer deed.
func (e *Endpoint) Start() {
	prefs, err := e.options.Settings.MCP()
	if err != nil {
		slog.Warn("MCP settings", "err", err)

		return
	}

	e.server.Apply(prefs.Enabled, prefs.Port)
}

// Stop zet het endpoint uit en haalt de configuratie van het klembord als die er nog staat.
func (e *Endpoint) Stop() {
	e.server.Stop()
	e.clearClipboard()
}

// --- App, voor de tools ---

// State is wat de frontend het laatst meldde.
func (e *Endpoint) State() GuiState {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.state
}

// Show laat de app iets tonen, en haalt het venster naar voren.
func (e *Endpoint) Show(request ShowRequest) {
	events.MCPShowEvent.Emit(e.options.Notifier, request)
	e.attention()
}

// ListsRepositories zegt of de gebruiker list_repositories aan liet staan; bij een fout niet.
func (e *Endpoint) ListsRepositories() bool {
	prefs, err := e.options.Settings.MCP()

	return err == nil && !prefs.RepositoriesOff
}

// Actions zijn de groepen acties die de gebruiker aanzette; bij een fout geen.
func (e *Endpoint) Actions() settings.MCPActions {
	prefs, err := e.options.Settings.MCP()
	if err != nil {
		return settings.MCPActions{}
	}

	return prefs.Actions
}

// Confirm vraagt de gebruiker om een actie goed te keuren, en wacht op het antwoord: niet als de gebruiker de eigen vraag van deze
// client genoeg vindt, de client dat met zijn eigen token bewijst (client_tokens.go), en de actie terug te draaien is en niets op de forge
// zet; in de client als de gebruiker dat voor deze client koos en hij het kan (elicit.go); anders in de app.
func (e *Endpoint) Confirm(ctx context.Context, request ConfirmRequest) (bool, error) {
	approval := e.approvalOf(request.Client)
	if approval == ApprovalTrust && holderOf(ctx) != request.Client {
		slog.Info("MCP client is trusted but did not use its own token; asking in the app", "client", request.Client, "tool", request.Tool)

		approval = ApprovalApp
	}
	if approval == ApprovalTrust && !request.Danger && !request.Outward {
		slog.Info("MCP action approved by the client's own prompt", "client", request.Client, "tool", request.Tool)

		return true, nil
	}

	if a := askerOf(ctx); a != nil && approval == ApprovalAsk {
		if message, ok := AskMessage(request); ok {
			approved, err := e.askInClient(ctx, a, message)
			if !errors.Is(err, errCannotAsk) {
				return approved, err
			}
			slog.Info("MCP confirmation falls back to the app", "client", request.Client)
		}
	}

	return e.confirmInApp(ctx, request)
}

// Waar een actie van een client bevestigd wordt (ClientChoice.Approval).
const (
	// ApprovalApp: in de app.
	ApprovalApp = "app"
	// ApprovalAsk: de client vraagt het de gebruiker zelf, met de tekst van de app (settings.MCP.AskInClient).
	ApprovalAsk = "ask"
	// ApprovalTrust: de eigen toestemmingsvraag van de client is genoeg, behalve bij een actie die niet terug te draaien is of iets op de
	// forge zet, en alleen als de client zijn eigen token gebruikt (settings.MCP.TrustClient, client_tokens.go).
	ApprovalTrust = "trust"
)

// approvalOf is wat de gebruiker voor client koos; zonder naam, of bij een fout, de app.
func (e *Endpoint) approvalOf(client string) string {
	if client == "" {
		return ApprovalApp
	}
	prefs, err := e.options.Settings.MCP()
	if err != nil {
		return ApprovalApp
	}

	return approvalIn(prefs, client)
}

// approvalIn is wat prefs voor client zegt.
func approvalIn(prefs settings.MCP, client string) string {
	switch {
	case slices.Contains(prefs.AskInClient, client):
		return ApprovalAsk
	case slices.Contains(prefs.TrustClient, client):
		return ApprovalTrust
	default:
		return ApprovalApp
	}
}

// askInClient legt de vraag voor in de client en wacht hooguit askTimeout.
func (e *Endpoint) askInClient(ctx context.Context, a asker, message string) (bool, error) {
	waiting, cancel := context.WithTimeout(ctx, e.askTimeout)
	defer cancel()

	action, err := a.ask(waiting, message)
	switch {
	case err == nil:
		return action == actionAccept, nil
	case errors.Is(err, errCannotAsk), ctx.Err() != nil:
		return false, err
	case errors.Is(err, context.DeadlineExceeded):
		return false, ErrNoAnswer
	default:
		return false, err
	}
}

// confirmInApp vraagt de gebruiker in de app om een actie goed te keuren, en wacht op het antwoord.
func (e *Endpoint) confirmInApp(ctx context.Context, request ConfirmRequest) (bool, error) {
	request.ID = randomHex(16)
	answer := make(chan bool, 1)

	e.mu.Lock()
	e.pending[request.ID] = answer
	e.mu.Unlock()

	defer func() {
		e.mu.Lock()
		delete(e.pending, request.ID)
		e.mu.Unlock()
	}()

	events.MCPConfirmEvent.Emit(e.options.Notifier, request)
	e.attention()

	timer := time.NewTimer(e.timeout)
	defer timer.Stop()

	select {
	case approved := <-answer:
		return approved, nil
	case <-timer.C:
		events.MCPConfirmClosedEvent.Emit(e.options.Notifier, events.ConfirmID(request.ID))

		return false, ErrNoAnswer
	case <-ctx.Done():
		events.MCPConfirmClosedEvent.Emit(e.options.Notifier, events.ConfirmID(request.ID))

		return false, ctx.Err()
	}
}

// Audit legt een actie vast, de nieuwste eerst, en bewaart het log.
func (e *Endpoint) Audit(entry AuditEntry) {
	// saveMu serialiseert maken én schrijven: anders kan een oudere lijst een nieuwere
	// overschrijven, of botsen twee schrijvers op dezelfde tempnaam.
	e.saveMu.Lock()
	defer e.saveMu.Unlock()

	e.mu.Lock()
	e.audit = recorded(e.audit, entry)
	if len(e.audit) > maxAudit {
		e.audit = e.audit[:maxAudit]
	}
	list := slices.Clone(e.audit)
	e.mu.Unlock()

	slog.Info("MCP action", "tool", entry.Tool, "client", entry.Client, "outcome", entry.Outcome)

	if err := saveAudit(filepath.Join(e.options.Dir, "mcp-audit.json"), list); err != nil {
		slog.Warn("MCP audit log", "err", err)
	}
}

// eventResources zegt bij welk event van de app welke resources voor abonnees veranderen. Een melding erbij is een regel hier;
// main geeft elk event door en kent deze lijst niet.
//
//   - NameRepositoryChanged komt van de watcher van de app: er veranderde iets in een repository (bestanden, de index, branches). Dan
//     veranderen de status en de lijst met worktrees. Voor elke repository, ook een die niet de open is: een client die
//     `gitmx://status` leest krijgt er dan soms een melding bij die niets blijkt te veranderen, wat goedkoper is dan een pad dat bij
//     Windows op hoofdletters of schuine strepen kan verschillen en dan een echte verandering mist.
//   - NameWorktreeStatus: een agent meldde iets over zichzelf (report_status). Dan verandert de lijst met worktrees.
//
// NameMergeQueueChanged staat er bewust niet in: list_worktrees toont de wachtrij niet, en een branch die landt verandert de repository,
// wat de watcher al meldt.
var eventResources = map[string][]string{
	events.NameRepositoryChanged: {resourceStatus, resourceWorktrees},
	events.NameWorktreeStatus:    {resourceWorktrees},
}

// EventEmitted hoort elk event dat de app naar de frontend stuurt, op naam, en meldt de abonnees de resources die erdoor
// veranderen (eventResources). Een event dat daar niet in staat, meldt niets.
func (e *Endpoint) EventEmitted(name string) {
	for _, uri := range eventResources[name] {
		e.server.Notify(uri)
	}
}

func (e *Endpoint) attention() {
	if e.options.Attention != nil {
		e.options.Attention()
	}
}

// --- Token en klembord ---

// ensureToken geeft het bewaarde token, of maakt er een als er nog geen (bruikbaar) is. Een kluis
// die niet te lezen is (een ander Windows-account), overschrijft Vault niet: dan blijft het
// endpoint uit.
func (e *Endpoint) ensureToken() (string, error) {
	if e.options.Token != "" {
		return e.options.Token, nil
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if e.token != "" {
		return e.token, nil
	}
	if token := e.vault.Get(tokenName); ValidToken(token) {
		e.token = token

		return token, nil
	}

	token := NewToken()
	if err := e.vault.Set(tokenName, token); err != nil {
		return "", err
	}
	e.token = token

	return token, nil
}

// clearClipboard maakt het klembord leeg als daar nog de configuratie van CopyConfig op staat; iets
// anders wat de gebruiker intussen kopieerde, blijft.
func (e *Endpoint) clearClipboard() {
	e.mu.Lock()
	copied := e.copied
	e.mu.Unlock()

	if copied == "" || e.options.Clipboard == nil {
		return
	}
	if current, ok := e.options.Clipboard.Text(); ok && current == copied {
		e.options.Clipboard.SetText("")
	}

	e.mu.Lock()
	if e.copied == copied {
		e.copied = ""
	}
	e.mu.Unlock()
}

// --- Auditlog op schijf ---

func loadAudit(path string) []AuditEntry {
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("MCP audit log", "err", err)
		}

		return []AuditEntry{}
	}

	var entries []AuditEntry
	if json.Unmarshal(data, &entries) != nil {
		// Een kapot log mag het endpoint niet tegenhouden; het begint opnieuw.
		return []AuditEntry{}
	}
	if len(entries) > maxAudit {
		entries = entries[:maxAudit]
	}
	return entries
}

func saveAudit(path string, entries []AuditEntry) error {
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	temp := path + ".tmp"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return err
	}

	return os.Rename(temp, path)
}

// Playbooks zijn de prompts van het endpoint als draaiboeken voor de assistent (zie Tools.Playbooks).
func (e *Endpoint) Playbooks() []Playbook {
	return e.tools.Playbooks()
}

// Playbook maakt de tekst van een draaiboek (zie Tools.Playbook).
func (e *Endpoint) Playbook(name string, args map[string]string) (string, error) {
	return e.tools.Playbook(name, args)
}

// ForAssistant zijn de leestools die de assistent in de app aan Claude aanbiedt (zie Tools.ForAssistant).
func (e *Endpoint) ForAssistant() []Tool {
	return e.tools.ForAssistant()
}

// CallForAssistant voert een van die tools uit in de repository root van het gesprek (zie Tools.CallForAssistant).
func (e *Endpoint) CallForAssistant(ctx context.Context, root, name string, args json.RawMessage) (string, bool) {
	return e.tools.CallForAssistant(ctx, root, name, args)
}
