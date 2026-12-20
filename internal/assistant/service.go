package assistant

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/chatlog"
	"git-client-mx/internal/events"
	"git-client-mx/internal/git"
	"git-client-mx/internal/llm"
	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

// FrontendEvent brengt een Event naar de frontend: zie events.NameAssistantEvent. De definitie staat hier omdat package events het
// type Event niet kan importeren.
var FrontendEvent = events.Define[Event](events.NameAssistantEvent)

// keyName is de naam van de sleutel in assistant-secrets.dat.
const keyName = "anthropic"

// Foutcodes van de service; de frontend maakt er tekst van.
const (
	CodeNoKey          = "assistant_no_key"
	CodeKeyShape       = "assistant_key_shape"
	CodeKeyRejected    = "assistant_key_rejected"
	CodeBusy           = "assistant_busy"
	CodeNoConversation = "assistant_no_conversation"
	CodeEmptyQuestion  = "assistant_empty"
	CodeRestoreFailed  = "assistant_restore_failed"
	CodeNothingStaged  = "assistant_nothing_staged"
	CodeNoConflicts    = "assistant_no_conflicts"
	// CodeConfirmRequired: de repository vraagt om bevestiging vooraf; gebruik de preview (roadmap 72).
	CodeConfirmRequired = "assistant_confirm_required"
	// CodeNoPreview: de preview is al verstuurd of verlopen; vraag een nieuwe.
	CodeNoPreview = "assistant_no_preview"
	// CodeNoSources: Claude gaf geen antwoord met een commit als bron; zo'n antwoord wordt niet getoond.
	CodeNoSources = "assistant_no_sources"
	// CodeProblem: de API gaf een fout; Detail is "soort: melding" (zie Problem).
	CodeProblem = "assistant_problem"
	// CodeLocalProblem: het lokale model gaf een fout; Detail is "soort: melding" (zie LocalError). Er is geen terugval op Claude.
	CodeLocalProblem = "assistant_local_problem"
	// CodeLocalEndpoint: het lokale eindpunt is ongeldig, heeft geen modelnaam, of staat niet op deze computer zonder bevestiging.
	CodeLocalEndpoint = "assistant_local_endpoint"
	// CodeCloudProblem: een aanbieder in de cloud (Mistral, Gemini, OpenAI) gaf een fout; Detail is "naam: soort: melding". Er is
	// geen terugval op Claude.
	CodeCloudProblem = "assistant_cloud_problem"
	// CodeCloudSetup: voor een aanbieder in de cloud ontbreekt de sleutel of het model; Detail zegt welke.
	CodeCloudSetup = "assistant_cloud_setup"
)

// Status is wat Instellingen en het paneel van de assistent weten; nooit de sleutel.
type Status struct {
	HasKey bool    `json:"hasKey"`
	Model  string  `json:"model"`
	Models []Model `json:"models"`
	// SmallThings is wie de kleine dingen doet (roadmap 74): Claude of een lokaal model.
	SmallThings SmallThings `json:"smallThings"`
	// Actions zijn de groepen acties van de app die Claude als stap van een plan mag voorstellen.
	Actions settings.MCPActions `json:"actions"`
	// Heavy is wie het zware werk doet: Claude, of een aanbieder in de cloud met een eigen model.
	Heavy Heavy `json:"heavy"`
}

// ServiceOptions zijn wat de service van main krijgt.
type ServiceOptions struct {
	Settings *settings.Store
	// Dir is de map voor assistant-secrets.dat, naast het instellingenbestand.
	Dir    string
	Runner *git.Runner
	// IsOpen zegt of een repository geopend is: de assistent werkt alleen daar.
	IsOpen func(root string) bool
	// Intents geeft wat elke kant van de conflicten in een bestand wilde (ConflictService.Intents); het
	// voorstel voor een conflict krijgt dat mee. Nil zonder: dan geen intenties.
	Intents func(ctx context.Context, root, path string) (services.ConflictIntents, error)
	// Tour geeft de kaart van de Repository tour van de repository in root (TourService.Tour); nil betekent dat de
	// samenvatting niet kan.
	Tour func(ctx context.Context, root string) (services.Tour, error)
	// Handover geeft de overdrachtsnotitie van de agent in de worktree op path (HandoverService.Note); nil betekent dat
	// de samenvatting van een overdracht niet kan.
	Handover func(ctx context.Context, root, path string) (services.Handover, error)
	Emit     func(Event)
	// Toolbox zijn de leestools van de app die de assistent naast git krijgt (de tools van het MCP-endpoint); nil betekent alleen git.
	Toolbox Toolbox
	// Client gaat naar de Manager en TestKey; voor de tests.
	Client []option.RequestOption
	// LocalTimeout is de tijd voor een aanroep van het lokale model of een aanbieder in de cloud; nul betekent de standaard. Voor de tests.
	LocalTimeout time.Duration
	// CloudBases zet per aanbieder in de cloud een ander adres in de plaats van het echte. Voor de tests.
	CloudBases map[string]string
}

// secretStore is de kluis van de assistent (settings.Vault): de sleutel van Claude en de sleutels van lokale eindpunten,
// versleuteld, nooit in settings.json. Een interface zodat een test een kluis in het geheugen kan gebruiken.
type secretStore interface {
	Get(name string) string
	Set(name, value string) error
}

// Service is de assistent voor de frontend: de sleutel en het model, gesprekken, en herstelpunten.
type Service struct {
	options ServiceOptions
	vault   secretStore
	manager *Manager
	// saved zijn de bewaarde gesprekken (roadmap 106).
	saved *chatlog.Conversations

	mu  sync.Mutex
	key string
	// prompts zijn de previews die op een besluit van de gebruiker wachten, op id; promptOrder is de volgorde.
	prompts     map[string]Prompt
	promptOrder []string
	// approvals zijn de routes die op een besluit van de gebruiker wachten, op id (zie approve).
	approvals map[string]chan approvalDecision
}

// PromptPreview is wat de frontend toont voordat er iets naar Claude gaat.
type PromptPreview struct {
	Prompt Prompt `json:"prompt"`
	// Confirm zegt dat de repository om bevestiging vraagt: de preview is dan geen keuze maar een stap.
	Confirm bool `json:"confirm"`
}

// maxKeptPrompts is hoeveel previews tegelijk bewaard blijven.
const maxKeptPrompts = 8

// NewService maakt de service.
func NewService(options ServiceOptions) *Service {
	s := &Service{options: options, vault: settings.OpenVault(filepath.Join(options.Dir, "assistant-secrets.dat")), saved: chatlog.NewConversations(filepath.Join(options.Dir, "conversations"))}
	s.key = s.vault.Get(keyName)
	s.manager = NewManager(Options{
		Runner:  options.Runner,
		Key:     s.currentKey,
		Model:   s.currentModel,
		Route:   s.heavyLoop,
		Emit:    options.Emit,
		Client:  options.Client,
		Approve: s.approve,
		Toolbox: options.Toolbox,
		Record: func(id, root string, create bool, entries []chatlog.Entry) {
			// Bewaren is bijzaak: een volle schijf mag het gesprek niet breken.
			if err := s.saved.Append(id, root, create, entries...); err != nil {
				slog.Warn("assistant: conversation not saved", "error", err)
			}
		},
	})

	return s
}

// Status is de stand: of er een sleutel is, en het model.
func (s *Service) Status(_ context.Context) Status {
	actions, err := s.options.Settings.AssistantActions()
	if err != nil {
		actions = settings.MCPActions{}
	}

	return Status{HasKey: s.currentKey() != "", Model: s.currentModel(), Models: Models, SmallThings: s.smallThings(), Actions: actions, Heavy: s.heavy()}
}

// SaveActions bewaart welke groepen acties van de app Claude als stap van een plan mag voorstellen. Het geldt vanaf het volgende
// verzoek aan Claude: de lijst met tools wijzigt dan, en de cache van de prompt begint opnieuw.
func (s *Service) SaveActions(ctx context.Context, actions settings.MCPActions) (Status, error) {
	if err := s.options.Settings.SetAssistantActions(actions); err != nil {
		return Status{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	return s.Status(ctx), nil
}

// SaveKey controleert de sleutel bij de API (een model opvragen kost niets) en bewaart hem
// versleuteld.
func (s *Service) SaveKey(ctx context.Context, key string) (Status, error) {
	key, err := CleanKey(key)
	if err != nil {
		return Status{}, &services.Error{Code: CodeKeyShape}
	}

	if problem := TestKey(ctx, key, s.currentModel(), s.options.Client...); problem.Kind != "" {
		return Status{}, &services.Error{Code: CodeKeyRejected, Detail: problem.Kind + ": " + problem.Detail}
	}

	if err := s.vault.Set(keyName, key); err != nil {
		return Status{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	s.mu.Lock()
	s.key = key
	s.mu.Unlock()

	return s.Status(ctx), nil
}

// RemoveKey haalt de sleutel weg.
func (s *Service) RemoveKey(ctx context.Context) (Status, error) {
	if err := s.vault.Set(keyName, ""); err != nil {
		return Status{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	s.mu.Lock()
	s.key = ""
	s.mu.Unlock()

	return s.Status(ctx), nil
}

// SaveModel bewaart het model; een onbekend model wordt de standaard.
func (s *Service) SaveModel(ctx context.Context, model string) (Status, error) {
	if !KnownModel(model) {
		return Status{}, &services.Error{Code: services.CodeInvalidArgument, Detail: "unknown model: " + model}
	}
	if err := s.options.Settings.SetAssistantModel(model); err != nil {
		return Status{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	return s.Status(ctx), nil
}

// Start begint een gesprek over root, eventueel vanuit een fout, en geeft het id.
func (s *Service) Start(_ context.Context, root string, trouble Trouble) (string, error) {
	if err := s.requireOpen(root); err != nil {
		return "", err
	}

	return s.manager.Start(root, trouble), nil
}

// Ask stelt een vraag; het antwoord komt als events.
func (s *Service) Ask(_ context.Context, id, question string) error {
	// De bevestiging vooraf komt per ronde, in de lus van het gesprek (zie Options.Approve).
	return toError(s.manager.Ask(id, question))
}

// Decide is het antwoord op een plan of vraag van Claude.
func (s *Service) Decide(_ context.Context, id, request string, approved bool, note string) error {
	return toError(s.manager.Decide(id, request, approved, note))
}

// Stop breekt het antwoord af.
func (s *Service) Stop(_ context.Context, id string) {
	s.manager.Stop(id)
}

// Close sluit het gesprek.
func (s *Service) Close(_ context.Context, id string) {
	s.manager.Close(id)
}

// SuggestCommitMessage vraagt Claude om een commitbericht voor wat in root gestaged is. De
// gestagede diff gaat daarvoor naar Anthropic. Vraagt de repository om bevestiging vooraf (roadmap
// 72), dan weigert dit met CodeConfirmRequired: de frontend gaat dan via PreviewCommitMessage en
// SendCommitMessage, zodat de gebruiker de tekst eerst ziet.
func (s *Service) SuggestCommitMessage(ctx context.Context, root string) (CommitMessage, error) {
	if err := s.requireOpen(root); err != nil {
		return CommitMessage{}, err
	}

	// Alleen Claude heeft de sleutel van Claude nodig; het lokale model of een aanbieder in de cloud krijgt hem nooit.
	local := s.providerFor(FuncCommitMessage) != ProviderClaude

	key := s.currentKey()
	if key == "" && !local {
		return CommitMessage{}, &services.Error{Code: CodeNoKey}
	}

	if s.confirmSetting(root) {
		return CommitMessage{}, &services.Error{Code: CodeConfirmRequired}
	}

	if local {
		prompt, err := s.buildCommitPrompt(ctx, root)
		if err != nil {
			return CommitMessage{}, err
		}

		return s.sendCommitPrompt(ctx, prompt, "", nil)
	}

	message, err := SuggestCommitMessage(ctx, s.options.Runner, root, key, s.options.Client...)

	return message, aiError(err)
}

// smallThings leest de keuze voor de kleine dingen; zonder instelling is het Claude.
func (s *Service) smallThings() SmallThings {
	var prefs settings.Assistant

	if s.options.Settings != nil {
		if stored, err := s.options.Settings.Assistant(); err == nil {
			prefs = stored
		}
	}

	things := describeSmallThings(prefs, func(endpoint string) bool { return s.localKey(endpoint) != "" })
	things.Clouds = s.describeClouds(prefs.CloudModels)

	return things
}

// errEndpointChanged: het eindpunt is na de preview veranderd; wat de gebruiker zag, gaat dan niet daarheen.
var errEndpointChanged = fmt.Errorf("%w: the endpoint changed after the preview", ErrLocalEndpoint)

// errModelChanged: het model is na de preview veranderd; de preview noemde dan een ander model dan wat de tekst krijgt.
var errModelChanged = fmt.Errorf("%w: the model changed after the preview; show what is sent again", ErrLocalEndpoint)

// sameTarget zegt of target nog het doel is dat de preview van prompt liet zien: dezelfde host en hetzelfde model.
func sameTarget(target LocalTarget, prompt Prompt) error {
	if target.Host() != prompt.Destination {
		return errEndpointChanged
	}

	if target.Model != prompt.Model {
		return errModelChanged
	}

	return nil
}

// SaveSmallFunction bewaart wie één kleine functie doet: "claude", "local", of leeg om de standaard te volgen. Kiest de
// gebruiker "local" zonder dat er een bruikbaar eindpunt is, dan geldt dat pas als hij een model en eindpunt bewaart:
// de aanroep zelf weigert dan met een uitleg, en er gaat niets naar Claude.
func (s *Service) SaveSmallFunction(ctx context.Context, function, provider string) (Status, error) {
	if !knownSmallFunction(function) {
		return Status{}, &services.Error{Code: services.CodeInvalidArgument, Detail: "unknown function: " + function}
	}
	if provider != "" && !knownProvider(provider) {
		return Status{}, &services.Error{Code: services.CodeInvalidArgument, Detail: "unknown provider: " + provider}
	}

	if err := s.options.Settings.SetSmallFunction(function, provider); err != nil {
		return Status{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	return s.Status(ctx), nil
}

// SaveLocalKey bewaart de sleutel voor het lokale eindpunt dat nu is ingesteld, versleuteld in assistant-secrets.dat en
// nooit in settings.json. De sleutel hoort bij precies dit adres: een ander eindpunt krijgt hem niet. Leeg haalt hem weg.
func (s *Service) SaveLocalKey(ctx context.Context, key string) (Status, error) {
	endpoint := s.smallThings().Endpoint

	key = strings.TrimSpace(key)
	if strings.ContainsAny(key, "\r\n\x00") {
		return Status{}, &services.Error{Code: services.CodeInvalidArgument, Detail: "a key is one line"}
	}

	if err := s.vault.Set(localKeyName(endpoint), key); err != nil {
		return Status{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	return s.Status(ctx), nil
}

// SaveSmallThings bewaart wie de kleine dingen doet. Staat het eindpunt niet op deze computer, dan moet
// de gebruiker dat met confirmRemote bevestigen; de bevestiging geldt alleen voor dit eindpunt.
func (s *Service) SaveSmallThings(ctx context.Context, provider, endpoint, model string, confirmRemote bool) (Status, error) {
	if !knownProvider(provider) {
		return Status{}, &services.Error{Code: services.CodeInvalidArgument, Detail: "unknown provider: " + provider}
	}

	normal, remote, err := NormalizeEndpoint(endpoint)
	if err != nil {
		return Status{}, &services.Error{Code: CodeLocalEndpoint, Detail: strings.TrimPrefix(err.Error(), ErrLocalEndpoint.Error()+": ")}
	}

	model = strings.TrimSpace(model)
	if provider == ProviderLocal && model == "" {
		return Status{}, &services.Error{Code: CodeLocalEndpoint, Detail: "no model name"}
	}

	ack := ""
	if remote && confirmRemote {
		ack = normal
	}

	if provider == ProviderLocal && remote && ack == "" {
		return Status{}, &services.Error{Code: CodeLocalEndpoint, Detail: LocalTarget{Endpoint: normal}.Host() + " is not on this computer: confirm that the code may be sent there"}
	}

	// De sleutel hoort bij het adres waar hij voor bewaard werd: bij een ander adres vervalt hij.
	if previous := s.smallThings().Endpoint; previous != normal && s.vault != nil {
		_ = s.vault.Set(localKeyName(previous), "") //nolint:errcheck // Een sleutel die blijft staan, wordt nooit gebruikt: de naam hoort bij het oude adres.
	}

	if err := s.options.Settings.SetSmallThings(provider, normal, model, ack); err != nil {
		return Status{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	return s.Status(ctx), nil
}

// buildCommitPrompt bouwt de Prompt voor een commitbericht en richt hem op de gekozen provider. Voor
// het lokale model controleert dit het eindpunt; is dat niet bruikbaar, dan gaat er niets uit.
func (s *Service) buildCommitPrompt(ctx context.Context, root string) (Prompt, error) {
	prompt, err := BuildCommitMessagePrompt(ctx, s.options.Runner, root)
	if err != nil {
		return Prompt{}, aiError(err)
	}

	prompt, err = s.aim(prompt, FuncCommitMessage)
	if err != nil {
		return Prompt{}, aiError(err)
	}

	return prompt, nil
}

// sendCommitPrompt verstuurt een Prompt naar de provider die erop staat. Voor het lokale model of een aanbieder in de cloud
// wordt het doel opnieuw bepaald en moet het nog steeds dat van de preview zijn.
func (s *Service) sendCommitPrompt(ctx context.Context, prompt Prompt, key string, excluded []string) (CommitMessage, error) {
	target, aimed, err := s.targetFor(prompt.Provider)
	if err != nil {
		return CommitMessage{}, aiError(err)
	}

	if !aimed {
		message, err := CompleteCommitMessage(ctx, s.options.Runner, prompt, key, excluded, s.options.Client...)

		return message, aiError(err)
	}

	if err := sameTarget(target, prompt); err != nil {
		return CommitMessage{}, aiError(err)
	}

	message, err := CompleteCommitMessageLocal(ctx, s.options.Runner, prompt, target, excluded, s.smallStream(prompt.Dir, FuncCommitMessage))

	return message, aiError(err)
}

// PreviewCommitMessage bouwt de tekst die naar Claude zou gaan voor een commitbericht, en bewaart hem onder een
// id. SendCommitMessage verstuurt precies dit object; er wordt niets opnieuw opgebouwd.
func (s *Service) PreviewCommitMessage(ctx context.Context, root string) (PromptPreview, error) {
	if err := s.requireOpen(root); err != nil {
		return PromptPreview{}, err
	}

	prompt, err := s.buildCommitPrompt(ctx, root)
	if err != nil {
		return PromptPreview{}, err
	}

	prompt.ID = s.keepPrompt(prompt)

	return PromptPreview{Prompt: prompt, Confirm: s.confirmSetting(root)}, nil
}

// SendCommitMessage verstuurt de Prompt van PreviewCommitMessage, zonder de stukken in excluded, en geeft het
// voorgestelde bericht. Wat er verstuurd is, komt in het commandolog.
func (s *Service) SendCommitMessage(ctx context.Context, root, id string, excluded []string) (CommitMessage, error) {
	if err := s.requireOpen(root); err != nil {
		return CommitMessage{}, err
	}

	prompt, ok := s.takePrompt(id, root)
	if !ok {
		return CommitMessage{}, &services.Error{Code: CodeNoPreview}
	}

	// Alleen Claude heeft een sleutel nodig; het lokale model of een aanbieder in de cloud krijgt hem nooit.
	key := ""
	if prompt.Provider == ProviderClaude || prompt.Provider == "" {
		key = s.currentKey()
		if key == "" {
			return CommitMessage{}, &services.Error{Code: CodeNoKey}
		}
	}

	return s.sendCommitPrompt(ctx, prompt, key, excluded)
}

// DiscardPreview gooit een preview weg die niet verstuurd werd.
func (s *Service) DiscardPreview(_ context.Context, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.prompts, id)
}

// ConfirmBeforeSending zegt of de repository eerst om bevestiging vraagt voordat er iets naar Claude gaat.
func (s *Service) ConfirmBeforeSending(_ context.Context, root string) (bool, error) {
	if s.options.Settings == nil {
		return false, nil
	}

	confirm, err := s.options.Settings.ConfirmBeforeSending(root)
	if err != nil {
		return false, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	return confirm, nil
}

// SetConfirmBeforeSending bewaart de keuze voor de repository.
func (s *Service) SetConfirmBeforeSending(_ context.Context, root string, confirm bool) error {
	if err := s.options.Settings.SetConfirmBeforeSending(root, confirm); err != nil {
		return &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	return nil
}

// confirmSetting leest de instelling; bij een fout geldt de veilige kant: eerst bevestigen.
func (s *Service) confirmSetting(root string) bool {
	if s.options.Settings == nil {
		return false
	}

	confirm, err := s.options.Settings.ConfirmBeforeSending(root)

	return err != nil || confirm
}

// keepPrompt bewaart een Prompt tot hij verstuurd of weggegooid wordt, en geeft zijn id. Er blijven er
// maxKeptPrompts; de oudste valt eruit.
func (s *Service) keepPrompt(prompt Prompt) string {
	var raw [8]byte
	_, _ = rand.Read(raw[:])
	id := hex.EncodeToString(raw[:])

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.prompts == nil {
		s.prompts = map[string]Prompt{}
	}
	prompt.ID = id
	s.prompts[id] = prompt
	s.promptOrder = append(s.promptOrder, id)
	for len(s.promptOrder) > maxKeptPrompts {
		delete(s.prompts, s.promptOrder[0])
		s.promptOrder = s.promptOrder[1:]
	}

	return id
}

// takePrompt haalt een bewaarde Prompt op voor root en haalt hem uit het geheugen: een preview verstuur je één keer.
func (s *Service) takePrompt(id, root string) (Prompt, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	prompt, ok := s.prompts[id]
	if !ok || prompt.Dir != root {
		return Prompt{}, false
	}
	delete(s.prompts, id)

	return prompt, true
}

// aiError vertaalt de fouten van een aanroep van een model naar die van de service.
func aiError(err error) error {
	// Een fout van de service zelf (geen sleutel, een taak zonder tekst) blijft zoals hij was.
	if serviceErr, ok := errors.AsType[*services.Error](err); ok {
		return serviceErr
	}

	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNothingStaged), errors.Is(err, ErrNothingSelected):
		return &services.Error{Code: CodeNothingStaged}
	case errors.Is(err, context.Canceled):
		return &services.Error{Code: services.CodeCancelled}
	case errors.Is(err, ErrLocalEndpoint):
		return &services.Error{Code: CodeLocalEndpoint, Detail: strings.TrimPrefix(err.Error(), ErrLocalEndpoint.Error()+": ")}
	}

	if local, ok := errors.AsType[LocalError](err); ok {
		return &services.Error{Code: CodeLocalProblem, Detail: local.Kind + ": " + local.Detail}
	}

	if cloud, ok := errors.AsType[CloudError](err); ok {
		known, _ := cloudOf(cloud.Provider)

		return cloudFailure(known, llm.EndpointError{Kind: cloud.Kind, Detail: cloud.Detail, Status: cloud.Status})
	}

	problem := classify(err)

	return &services.Error{Code: CodeProblem, Detail: problem.Kind + ": " + problem.Detail}
}

// SuggestResolution vraagt Claude om een oplossing voor elk conflict in text, het resultaat zoals
// de merge-editor het toont voor path. ours en theirs zijn de namen van de kanten. De tekst gaat
// daarvoor naar Anthropic.
func (s *Service) SuggestResolution(ctx context.Context, root, path, text, ours, theirs string) ([]BlockResolution, error) {
	if err := s.requireOpen(root); err != nil {
		return nil, err
	}

	key, err := s.heavyKey()
	if err != nil {
		return nil, err
	}

	if err := s.refuseWhileConfirming(root, "conflict suggestion"); err != nil {
		return nil, err
	}

	prompt, err := BuildResolutionPrompt(root, path, text, ours, theirs, s.resolveIntents(ctx, root, path), s.currentModel())
	if err != nil {
		return nil, resolutionError(err)
	}

	prompt, err = s.aimHeavy(prompt)
	if err != nil {
		return nil, resolutionError(err)
	}

	blocks, err := CompleteResolution(ctx, s.commandLog(), prompt, key, nil, s.options.Client...)

	return blocks, resolutionError(err)
}

// resolveIntents zoekt op wat de kanten van de conflicten in path wilden. Lukt dat niet, dan gaat het voorstel
// zonder intenties: een conflict oplossen hoort daar niet door te mislukken.
func (s *Service) resolveIntents(ctx context.Context, root, path string) ResolveIntents {
	if s.options.Intents == nil {
		return ResolveIntents{}
	}
	found, err := s.options.Intents(ctx, root, path)
	if err != nil {
		return ResolveIntents{}
	}

	return ResolveIntents{Ours: intentLines(found.Ours), Theirs: intentLines(found.Theirs)}
}

// intentLines maakt van de intenties van één kant regels voor de prompt, met de bron erbij zodat Claude
// weet hoe zwaar het weegt: een vraag van de gebruiker, een opdracht, of alleen een commitbericht.
func intentLines(side services.SideIntents) []string {
	lines := make([]string, 0, len(side.Entries))
	for _, entry := range side.Entries {
		var line string
		switch entry.Source {
		case services.IntentFromNote:
			line = "Request of the user: " + entry.Text
			if entry.Approach != "" {
				line += "\nApproach taken: " + entry.Approach
			}
		case services.IntentFromTask:
			line = "Task given to the agent: " + entry.Text
		default:
			line = "Commit message: " + entry.Text
		}
		lines = append(lines, line)
	}

	return lines
}

// maxHistoryQuestion is hoe lang een vraag aan de geschiedenis mag zijn, in tekens.
const maxHistoryQuestion = 1000

// AskHistory laat Claude één vraag over de geschiedenis van de repository in root beantwoorden (roadmap 61). Hij leest
// alleen, en het antwoord komt met de commits die hij gebruikte; zonder commit als bron is de fout CodeNoSources. Wat hij
// leest (commitberichten, diffs, notes) gaat naar Anthropic, zonder wachtwoorden en tokens.
func (s *Service) AskHistory(ctx context.Context, root, question string) (HistoryAnswer, error) {
	if err := s.requireOpen(root); err != nil {
		return HistoryAnswer{}, err
	}

	question = strings.TrimSpace(question)
	switch {
	case question == "":
		return HistoryAnswer{}, &services.Error{Code: CodeEmptyQuestion}
	case utf8.RuneCountInString(question) > maxHistoryQuestion:
		return HistoryAnswer{}, &services.Error{Code: services.CodeInvalidArgument, Detail: "the question is too long"}
	}

	route, err := s.heavyLoop()
	if err != nil {
		return HistoryAnswer{}, err
	}

	// Claude leest hier zelf, via git-commando's: wat er gaat bestaat pas tijdens het gesprek. Met bevestiging vooraf aan
	// komt de preview daarom per ronde (roadmap 72).
	approver := func(ctx context.Context, prompt Prompt) ([]string, error) { return s.approve(ctx, root, "", prompt) }

	answer, err := AskHistory(ctx, s.options.Runner, root, question, route, approver)
	switch {
	case err == nil:
		return answer, nil
	case isCloudError(err):
		return HistoryAnswer{}, aiError(err)
	case errors.Is(err, ErrDeclined):
		return HistoryAnswer{}, &services.Error{Code: CodeDeclined}
	case isConfirmRequired(err):
		return HistoryAnswer{}, err
	case errors.Is(err, ErrNoSources):
		return HistoryAnswer{}, &services.Error{Code: CodeNoSources}
	case errors.Is(err, context.Canceled):
		return HistoryAnswer{}, &services.Error{Code: services.CodeCancelled}
	default:
		problem := classify(err)

		return HistoryAnswer{}, &services.Error{Code: CodeProblem, Detail: problem.Kind + ": " + problem.Detail}
	}
}

// ReviewStaged laat wie het zware werk doet de gestagede wijzigingen in root nakijken. De diff gaat daarvoor naar
// Anthropic, of naar de aanbieder in de cloud die de gebruiker daarvoor koos.
func (s *Service) ReviewStaged(ctx context.Context, root string) (Review, error) {
	if err := s.requireOpen(root); err != nil {
		return Review{}, err
	}

	key, err := s.heavyKey()
	if err != nil {
		return Review{}, err
	}

	if err := s.refuseWhileConfirming(root, "review"); err != nil {
		return Review{}, err
	}

	prompt, err := BuildReviewPrompt(ctx, s.options.Runner, root, s.currentModel())
	if err != nil {
		return Review{}, promptError(err)
	}

	prompt, err = s.aimHeavy(prompt)
	if err != nil {
		return Review{}, err
	}

	review, err := CompleteReview(ctx, s.options.Runner, prompt, key, nil, s.options.Client...)

	return review, promptError(err)
}

// ReviewBranch laat Claude nakijken wat head binnenbrengt sinds hij van base afsplitste, voor de
// merge-wachtrij (services.BranchReviewer). De diff gaat daarvoor naar Anthropic, en met smells ook die
// (genummerd, hoogstens maxReviewSmells), waarbij Claude per teken zegt of het terecht is. Zonder
// API-sleutel geeft het een fout, en slaat de wachtrij de review over.
func (s *Service) ReviewBranch(ctx context.Context, root, base, head, branch string, smells []services.QueueSmell) (services.QueueReview, error) {
	if err := s.requireOpen(root); err != nil {
		return services.QueueReview{}, err
	}

	key, err := s.heavyKey()
	if err != nil {
		return services.QueueReview{}, err
	}

	notes := make([]SmellNote, 0, len(smells))
	for _, smell := range smells {
		notes = append(notes, SmellNote{Kind: string(smell.Kind), Pattern: smell.Pattern, File: smell.File, Line: smell.Line, Text: smell.Text})
	}

	prompt, err := BuildBranchReviewPrompt(ctx, s.options.Runner, root, base, head, branch, notes, s.currentModel())
	if err != nil {
		return services.QueueReview{}, err
	}

	prompt, err = s.aimHeavy(prompt)
	if err != nil {
		return services.QueueReview{}, err
	}

	// De wachtrij vraagt dit op de achtergrond: met bevestiging vooraf aan wacht de backend op het venster Show what is
	// sent (roadmap 72). Streept de gebruiker niets of annuleert hij, dan slaat de wachtrij de review over.
	excluded, err := s.approve(ctx, root, "", prompt)
	if err != nil {
		return services.QueueReview{}, declined(err)
	}

	review, err := CompleteReview(ctx, s.options.Runner, prompt, key, excluded, s.options.Client...)
	if err != nil {
		return services.QueueReview{}, err
	}

	result := services.QueueReview{
		Summary:  review.Summary,
		Findings: make([]services.QueueFinding, 0, len(review.Findings)),
		Smells:   make([]services.QueueSmellVerdict, 0, len(review.Smells)),
	}
	// Alleen oordelen over tekens die Claude echt kreeg: een nummer erbuiten is verzonnen.
	for _, v := range review.Smells {
		if v.Smell <= min(len(smells), maxReviewSmells) {
			result.Smells = append(result.Smells, services.QueueSmellVerdict{Smell: v.Smell, Warranted: v.Warranted, Reason: v.Reason})
		}
	}
	for _, f := range review.Findings {
		result.Findings = append(result.Findings, services.QueueFinding{Severity: string(f.Severity), File: f.File, Line: f.Line, Message: f.Message})
	}

	return result, nil
}

// WriteMergeMessage laat Claude het merge-commitbericht schrijven uit het dossier van een
// agent-branch (services.MergeMessageWriter): voor de proef-merges van de wachtrij, en voor Merge
// into in de cockpit. De vragen aan de agent, zijn melding, de onderwerpen en de bestandsnamen gaan
// daarvoor naar Anthropic, niet de diff. Zonder API-sleutel geeft het een fout; dan geldt het
// sjabloon.
func (s *Service) WriteMergeMessage(ctx context.Context, root string, dossier services.MergeDossier) (string, error) {
	if err := s.requireOpen(root); err != nil {
		return "", err
	}

	key, err := s.heavyKey()
	if err != nil {
		return "", err
	}

	prompt, err := BuildMergeMessagePrompt(ctx, s.options.Runner, root, dossier)
	if err != nil {
		return "", promptError(err)
	}

	prompt, err = s.aimHeavy(prompt)
	if err != nil {
		return "", promptError(err)
	}

	// De wachtrij en Merge into vragen dit zonder eigen venster: met bevestiging vooraf aan wacht de backend op het
	// venster Show what is sent (roadmap 72). Zonder besluit geldt het sjabloon.
	excluded, err := s.approve(ctx, root, "", prompt)
	if err != nil {
		return "", declined(err)
	}

	message, err := CompleteMergeMessage(ctx, s.options.Runner, prompt, key, excluded, s.options.Client...)

	return message, promptError(err)
}

// SuggestRules laat Claude van note één regel voor CLAUDE.md in root maken, als diff. De notitie gaat daarvoor, door
// redact, naar Anthropic, met de bestaande CLAUDE.md. De app schrijft het bestand nooit zelf.
func (s *Service) SuggestRules(ctx context.Context, root, note string) (RuleSuggestion, error) {
	if err := s.requireOpen(root); err != nil {
		return RuleSuggestion{}, err
	}

	key, err := s.heavyKey()
	if err != nil {
		return RuleSuggestion{}, err
	}

	if err := s.refuseWhileConfirming(root, "make a rule"); err != nil {
		return RuleSuggestion{}, err
	}

	prompt, err := BuildRulesPrompt(root, note, s.currentModel())
	if err != nil {
		return RuleSuggestion{}, err
	}

	prompt, err = s.aimHeavy(prompt)
	if err != nil {
		return RuleSuggestion{}, err
	}

	suggestion, err := CompleteRules(ctx, s.commandLog(), prompt, root, key, nil, s.options.Client...)
	if err != nil {
		return RuleSuggestion{}, promptError(err)
	}

	return suggestion, nil
}

// RuleDiff geeft de diff die rule, zoals de gebruiker hem schreef, aan CLAUDE.md in root toevoegt. Er gaat niets naar Claude.
func (s *Service) RuleDiff(root, rule string) (RuleSuggestion, error) {
	if err := s.requireOpen(root); err != nil {
		return RuleSuggestion{}, err
	}

	return NewRuleSuggestion(root, rule), nil
}

// Restore zet root terug naar een herstelpunt.
func (s *Service) Restore(ctx context.Context, root, id string) error {
	if err := s.requireOpen(root); err != nil {
		return err
	}
	if err := Restore(ctx, s.options.Runner, root, id); err != nil {
		if errors.Is(err, ErrNoRestorePoint) {
			return &services.Error{Code: services.CodeNotFound, Detail: id}
		}

		return &services.Error{Code: CodeRestoreFailed, Detail: err.Error()}
	}

	return nil
}

// requireOpen weigert een repository die niet geopend is: de assistent werkt alleen daar.
func (s *Service) requireOpen(root string) error {
	if !s.options.IsOpen(root) {
		return &services.Error{Code: services.CodeNotOpen, Detail: root}
	}

	return nil
}

// requireKey geeft de API-sleutel, of de fout dat er geen is.
func (s *Service) requireKey() (string, error) {
	key := s.currentKey()
	if key == "" {
		return "", &services.Error{Code: CodeNoKey}
	}

	return key, nil
}

func (s *Service) currentKey() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.key
}

func (s *Service) currentModel() string {
	if s.options.Settings == nil {
		return DefaultModel
	}
	prefs, err := s.options.Settings.Assistant()
	if err != nil {
		return DefaultModel
	}

	return ModelOr(prefs.Model)
}

func toError(err error) error {
	// Een fout van de service zelf (geen sleutel of geen model voor de aanbieder in de cloud) blijft zoals hij was.
	if serviceErr, ok := errors.AsType[*services.Error](err); ok {
		return serviceErr
	}

	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNoKey):
		return &services.Error{Code: CodeNoKey}
	case errors.Is(err, ErrBusy):
		return &services.Error{Code: CodeBusy}
	case errors.Is(err, ErrNoConversation), errors.Is(err, ErrNoRequest):
		return &services.Error{Code: CodeNoConversation}
	case errors.Is(err, ErrEmptyQuestion):
		return &services.Error{Code: CodeEmptyQuestion}
	default:
		return &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}
}
