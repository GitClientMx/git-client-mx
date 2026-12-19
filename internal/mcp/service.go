package mcp

import (
	"context"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// EndpointStatus is wat Instellingen van het endpoint toont; nooit het token.
type EndpointStatus struct {
	// CanCopy: de configuratie kan op het klembord (niet in de servermodus).
	CanCopy bool `json:"canCopy"`
	Enabled bool `json:"enabled"`
	// Running: het endpoint luistert.
	Running bool   `json:"running"`
	Port    int    `json:"port"`
	URL     string `json:"url"`
	// Problem is waarom het aan staat maar niet luistert (Problem…), Detail de fout zelf.
	Problem  string    `json:"problem"`
	Detail   string    `json:"detail"`
	LastCall *LastCall `json:"lastCall"`
	Tools    []string  `json:"tools"`
	// Groups zegt per tool die iets verandert in welke groep acties hij valt (een sleutel van settings.MCPActions), zodat
	// Instellingen het auditlog per groep kan tellen.
	Groups  map[string]string   `json:"groups"`
	Actions settings.MCPActions `json:"actions"`
	// Repositories: list_repositories staat aan (settings.MCP.RepositoriesOff omgekeerd).
	Repositories bool `json:"repositories"`
	// Clients zijn de clients die zich sinds de start lieten zien, en die waarvoor de gebruiker koos dat ze zelf om bevestiging vragen.
	Clients []ClientChoice `json:"clients"`
}

// ClientChoice is één client in Instellingen: waar een actie bevestigd wordt.
type ClientChoice struct {
	Name string `json:"name"`
	// Seen: de client liet zich zien sinds de app startte; CanAsk: hij zei dat hij de gebruiker zelf iets kan vragen.
	Seen   bool `json:"seen"`
	CanAsk bool `json:"canAsk"`
	// Approval is wat de gebruiker koos: ApprovalApp, ApprovalAsk of ApprovalTrust.
	Approval string `json:"approval"`
	// OwnToken: de app heeft een eigen token voor deze client (bij ApprovalTrust); UsesOwnToken: hij verbond er sinds de start ook mee.
	// Zonder dat laatste geldt trust nog niet, en vraagt de app het zelf.
	OwnToken     bool `json:"ownToken"`
	UsesOwnToken bool `json:"usesOwnToken"`
}

// EndpointService is de kant van het MCP-endpoint die de frontend ziet: Instellingen (aan of uit,
// poort, acties, token, configuratie kopiëren, auditlog), het antwoord op een bevestiging, en de
// stand van de GUI die de tools lezen.
type EndpointService struct {
	endpoint *Endpoint
}

// NewEndpointService maakt de service voor endpoint.
func NewEndpointService(endpoint *Endpoint) *EndpointService {
	return &EndpointService{endpoint: endpoint}
}

// Status is de stand van het endpoint.
func (s *EndpointService) Status(_ context.Context) (EndpointStatus, error) {
	return s.status()
}

// Save zet het endpoint aan of uit, op port, en bewaart dat.
func (s *EndpointService) Save(_ context.Context, enabled bool, port int) (EndpointStatus, error) {
	if err := ValidPort(port); err != nil {
		return EndpointStatus{}, &services.Error{Code: services.CodeInvalidArgument, Detail: err.Error()}
	}

	prefs, err := s.endpoint.options.Settings.UpdateMCP(func(m *settings.MCP) {
		m.Enabled, m.Port = enabled, port
	})
	if err != nil {
		return EndpointStatus{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	s.endpoint.server.Apply(prefs.Enabled, prefs.Port)

	return s.status()
}

// SaveActions bewaart welke groepen acties een client mag vragen. Het geldt meteen, ook voor een
// client die al verbonden is.
func (s *EndpointService) SaveActions(_ context.Context, actions settings.MCPActions) (EndpointStatus, error) {
	before := s.endpoint.Actions()
	if _, err := s.endpoint.options.Settings.UpdateMCP(func(m *settings.MCP) { m.Actions = actions }); err != nil {
		return EndpointStatus{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	// tools/list toont alleen de acties van groepen die aan staan: een client die al verbonden is, moet de lijst opnieuw lezen.
	if actions != before {
		s.endpoint.server.ToolsChanged()
	}

	return s.status()
}

// SaveRepositories zet list_repositories aan of uit, de leestool die alle repositories van de gebruiker bij een forge toont. Het geldt meteen,
// ook voor een client die al verbonden is.
func (s *EndpointService) SaveRepositories(_ context.Context, on bool) (EndpointStatus, error) {
	before := s.endpoint.ListsRepositories()
	if _, err := s.endpoint.options.Settings.UpdateMCP(func(m *settings.MCP) { m.RepositoriesOff = !on }); err != nil {
		return EndpointStatus{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	// tools/list toont list_repositories alleen als hij aan staat.
	if on != before {
		s.endpoint.server.ToolsChanged()
	}

	return s.status()
}

// SetApproval kiest waar een actie van client bevestigd wordt: ApprovalApp, ApprovalAsk (de client vraagt het zelf) of ApprovalTrust (de
// eigen toestemmingsvraag van de client is genoeg, behalve bij een actie die niet terug te draaien is of iets op de forge zet). Het geldt
// meteen. Bij ApprovalTrust krijgt de client een eigen token, dat de gebruiker hem met CopyConfig geeft; bij iets anders verdwijnt het.
func (s *EndpointService) SetApproval(_ context.Context, client, approval string) (EndpointStatus, error) {
	if client == "" || ClientName(client) != client {
		return EndpointStatus{}, &services.Error{Code: services.CodeInvalidArgument, Detail: "not a client name"}
	}
	if approval != ApprovalApp && approval != ApprovalAsk && approval != ApprovalTrust {
		return EndpointStatus{}, &services.Error{Code: services.CodeInvalidArgument, Detail: "approval must be app, ask or trust"}
	}

	token := s.endpoint.dropClientToken
	if approval == ApprovalTrust {
		token = s.endpoint.ensureClientToken
	}
	if err := token(client); err != nil {
		return EndpointStatus{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	_, err := s.endpoint.options.Settings.UpdateMCP(func(m *settings.MCP) {
		other := func(name string) bool { return name == client }
		m.AskInClient = slices.DeleteFunc(m.AskInClient, other)
		m.TrustClient = slices.DeleteFunc(m.TrustClient, other)
		switch approval {
		case ApprovalAsk:
			m.AskInClient = append(m.AskInClient, client)
			slices.Sort(m.AskInClient)
		case ApprovalTrust:
			m.TrustClient = append(m.TrustClient, client)
			slices.Sort(m.TrustClient)
		}
	})
	if err != nil {
		return EndpointStatus{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	return s.status()
}

// RenewToken maakt een nieuw token, en een nieuw eigen token voor elke client die er een heeft; elke client met een oud token moet de
// configuratie opnieuw krijgen.
func (s *EndpointService) RenewToken(_ context.Context) (EndpointStatus, error) {
	e := s.endpoint
	if e.options.Token != "" {
		return EndpointStatus{}, &services.Error{Code: services.CodeUnsupported, Detail: "the token is fixed in server mode"}
	}

	// Onder mu, net als ensureToken: de kluis en het geheugen houden zo hetzelfde token. Het
	// endpoint vraagt het token bij elk verzoek, dus het oude werkt meteen niet meer.
	e.mu.Lock()
	token := NewToken()
	err := e.vault.Set(tokenName, token)
	if err == nil {
		e.token = token
		err = e.renewClientTokens()
	}
	e.mu.Unlock()

	if err != nil {
		return EndpointStatus{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	return s.status()
}

// CopyConfig zet de configuratie voor een soort client (ClientClaudeCode, ClientVibe, ClientGemini, ClientCodex of ClientClaudeDesktop) op het klembord, en haalt hem er na
// een minuut weer af als hij er dan nog staat. Zonder holder met het gedeelde token; met de naam van een vertrouwde client met diens
// eigen token (client_tokens.go).
func (s *EndpointService) CopyConfig(_ context.Context, kind, holder string) error {
	e := s.endpoint
	if e.options.ServerMode || e.options.Clipboard == nil {
		return &services.Error{Code: services.CodeUnsupported, Detail: "there is no clipboard in server mode"}
	}

	token, err := e.ensureToken()
	if err != nil {
		return &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}
	prefs, err := e.options.Settings.MCP()
	if err != nil {
		return &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}
	if holder != "" {
		if approvalIn(prefs, holder) != ApprovalTrust {
			return &services.Error{Code: services.CodeInvalidArgument, Detail: "only a trusted client gets a token of its own"}
		}
		// Een client die al vertrouwd werd voor er eigen tokens waren, krijgt het nu.
		if err := e.ensureClientToken(holder); err != nil {
			return &services.Error{Code: services.CodeInternal, Detail: err.Error()}
		}
		token = e.clientToken(holder)
	}
	text, err := ConfigText(kind, URL(prefs.Port), token)
	if err != nil {
		return &services.Error{Code: services.CodeInvalidArgument, Detail: err.Error()}
	}

	if !e.options.Clipboard.SetText(text) {
		return &services.Error{Code: services.CodeInternal, Detail: "the configuration could not be put on the clipboard"}
	}

	e.mu.Lock()
	e.copied = text
	e.mu.Unlock()
	time.AfterFunc(clipboardClear, e.clearClipboard)

	return nil
}

// AuditLog zijn de acties die MCP-clients vroegen, de nieuwste eerst.
func (s *EndpointService) AuditLog(_ context.Context) []AuditEntry {
	s.endpoint.mu.Lock()
	defer s.endpoint.mu.Unlock()

	return slices.Clone(s.endpoint.audit)
}

// Answer is het antwoord van de gebruiker op een bevestiging. Een vraag die al voorbij is (te laat,
// of de client ging weg), negeert het.
func (s *EndpointService) Answer(_ context.Context, id string, approved bool) {
	e := s.endpoint

	e.mu.Lock()
	answer, ok := e.pending[id]
	e.mu.Unlock()

	if ok {
		select {
		case answer <- approved:
		default:
		}
	}
}

// ReportState is wat de gebruiker nu ziet; de frontend meldt het bij elke verandering.
func (s *EndpointService) ReportState(_ context.Context, state GuiState) {
	state.View = textutil.Cut(state.View, 20)
	state.Commit = textutil.Cut(strings.TrimSpace(state.Commit), 64)
	if state.File != nil && state.File.Path == "" {
		state.File = nil
	}

	e := s.endpoint
	e.mu.Lock()
	e.state = state
	e.mu.Unlock()
}

func (s *EndpointService) status() (EndpointStatus, error) {
	e := s.endpoint

	prefs, err := e.options.Settings.MCP()
	if err != nil {
		return EndpointStatus{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}
	current := e.server.Status()

	return EndpointStatus{
		CanCopy:      !e.options.ServerMode && e.options.Clipboard != nil,
		Enabled:      prefs.Enabled,
		Running:      current.Running,
		Port:         prefs.Port,
		URL:          URL(prefs.Port),
		Problem:      current.Problem,
		Detail:       current.Detail,
		LastCall:     current.LastCall,
		Tools:        e.tools.Names(),
		Groups:       e.tools.Groups(),
		Actions:      prefs.Actions,
		Repositories: !prefs.RepositoriesOff,
		Clients:      clientChoices(e.server.protocol.Clients(), prefs, e.clientTokens()),
	}, nil
}

// clientChoices zijn de geziene clients en die met een keuze, samen, op naam; tokens zijn de eigen tokens van clients (Endpoint.clientTokens).
func clientChoices(seen []SeenClient, prefs settings.MCP, tokens map[string]string) []ClientChoice {
	choices := []ClientChoice{}
	for _, client := range seen {
		_, own := tokens[client.Name]
		choices = append(choices, ClientChoice{
			Name: client.Name, Seen: true, CanAsk: client.CanAsk, Approval: approvalIn(prefs, client.Name),
			OwnToken: own, UsesOwnToken: own && client.OwnToken,
		})
	}
	for _, name := range slices.Concat(prefs.AskInClient, prefs.TrustClient) {
		if !slices.ContainsFunc(choices, func(choice ClientChoice) bool { return choice.Name == name }) {
			_, own := tokens[name]
			choices = append(choices, ClientChoice{Name: name, Approval: approvalIn(prefs, name), OwnToken: own})
		}
	}
	slices.SortFunc(choices, func(a, b ClientChoice) int { return strings.Compare(a.Name, b.Name) })

	return choices
}
