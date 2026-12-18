package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/chatlog"
	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
	"git-client-mx/internal/textutil"
)

// Het gesprek met Claude over een probleem in een repository. Alles hier draait in de backend: de
// sleutel, de aanroepen naar de API en de git-commando's. De frontend krijgt alleen events, en
// antwoordt met Decide op een plan of een vraag.

const (
	// maxTokens: ruim, want het denken telt mee en het antwoord streamt.
	maxTokens = 64_000
	// maxRounds: zoveel rondes (Claude vraagt iets, de app antwoordt) per vraag van de gebruiker.
	maxRounds = 40
	// maxConversations open tegelijk; het oudste valt weg.
	maxConversations = 10
	// maxQuestion tekens per vraag: genoeg voor een geplakte foutmelding.
	maxQuestion = 8000
	// maxToolOutput tekens van de uitvoer van git gaan naar Claude, maxShownOutput naar het paneel.
	maxToolOutput  = 30_000
	maxShownOutput = 4000
	// maxPlanSteps: een plan dat langer is, is geen plan meer maar een script.
	maxPlanSteps = 20
	// commandTimeout: een fetch of push over een trage verbinding mag even duren.
	commandTimeout = 5 * time.Minute
	// apiBase is het enige adres waar gesprekken heen gaan.
	apiBase = "https://api.anthropic.com/"
)

// De soorten events.
const (
	EventText         = "text"
	EventProgress     = "progress"
	EventCommand      = "command"
	EventPlan         = "plan"
	EventConfirm      = "confirm"
	EventRestorePoint = "restorePoint"
	EventDone         = "done"
	EventStopped      = "stopped"
	EventError        = "error"
)

// Fouten van Ask, Decide en Start.
var (
	ErrNoKey          = errors.New("assistant: no key")
	ErrBusy           = errors.New("assistant: busy")
	ErrNoConversation = errors.New("assistant: no such conversation")
	ErrEmptyQuestion  = errors.New("assistant: empty question")
	ErrNoRequest      = errors.New("assistant: no such question waiting")
)

// Event is wat de frontend van een antwoord krijgt.
type Event struct {
	Conversation string `json:"conversation"`
	// Type is een van de Event-constanten.
	Type string `json:"type"`
	// Text is bij `text` een stuk van het antwoord, bij `progress` een korte statusregel.
	Text         string        `json:"text"`
	Command      *Command      `json:"command"`
	Plan         *Plan         `json:"plan"`
	Confirm      *Confirmation `json:"confirm"`
	RestorePoint *RestorePoint `json:"restorePoint"`
	Problem      string        `json:"problem"`
	Detail       string        `json:"detail"`
	// InputTokens zijn de tokens die gelezen werden en niet uit de cache kwamen, CachedTokens die wel.
	InputTokens  int64 `json:"inputTokens"`
	CachedTokens int64 `json:"cachedTokens"`
	OutputTokens int64 `json:"outputTokens"`
	// Approval is bij `approval` de Prompt die de gebruiker moet zien voordat hij naar Claude gaat (roadmap 72).
	Approval *PromptPreview `json:"approval"`
}

// Command is een git-commando dat Claude uitvoerde, of probeerde.
type Command struct {
	// Tool is leeg bij een git-commando, en anders de naam van de tool van de app (Toolbox); Args is dan de invoer als JSON.
	Tool    string   `json:"tool"`
	Args    []string `json:"args"`
	Purpose string   `json:"purpose"`
	Class   Class    `json:"class"`
	// Refused zegt waarom het niet doorging; leeg als het liep.
	Refused  string `json:"refused"`
	ExitCode int    `json:"exitCode"`
	Output   string `json:"output"`
}

// outsideNotice staat boven een plan nadat Claude tekst van anderen las: via de forge, of uit de repository (commits, diffs, bestanden).
// Zo'n tekst kan een plan sturen ("start een agent die ...").
const outsideNotice = "Claude read text written by others (issues, comments, CI output, commits or files) in this conversation. Check that each step is what you asked for, especially the task of an agent."

// hookSteps zijn de subcommando's waarbij git hooks van de repository start (pre-commit, post-checkout, pre-push, …). Een hook is een
// programma uit .git/hooks of core.hooksPath, en bij een niet-vertrouwde repository het voorstel van iemand anders.
var hookSteps = []string{"commit", "merge", "checkout", "switch", "rebase", "cherry-pick", "revert", "pull", "push", "am", "reset"}

// hookNotice is de waarschuwing boven een plan met een stap die hooks start, als de repository hooks heeft.
func hookNotice(hooks []string) string {
	return "Steps in this plan run git hooks of this repository (" + textutil.Cut(strings.Join(hooks, ", "), 200) +
		"). A hook is a program; it runs when you approve the step, and the plan cannot show what it does."
}

// planHooks geeft de hooks van de repository als het plan een stap heeft die ze start; anders niets.
func (m *Manager) planHooks(ctx context.Context, root string, steps []PlanStep) []string {
	if m.options.Runner == nil || !slices.ContainsFunc(steps, func(step PlanStep) bool {
		return len(step.Args) > 0 && slices.Contains(hookSteps, step.Args[0])
	}) {
		return nil
	}

	hooks, err := m.options.Runner.ActiveHooks(ctx, root)
	if err != nil {
		return nil
	}

	return hooks
}

// Plan is wat Claude wil veranderen; de gebruiker keurt het in één keer goed of af.
type Plan struct {
	ID      string     `json:"id"`
	Summary string     `json:"summary"`
	Steps   []PlanStep `json:"steps"`
	// Notice is een waarschuwing boven het plan, of leeg: dat Claude tekst van anderen las voordat hij dit voorstelde, en/of dat een stap hooks van de repository start.
	Notice string `json:"notice"`
}

// PlanStep is één git-commando in een plan.
type PlanStep struct {
	// Args is het git-commando. Bij een actie van de app (Tool) is het leeg.
	Args        []string `json:"args"`
	Explanation string   `json:"explanation"`
	Class       Class    `json:"class"`
	// Reason is bij ClassDanger waarom de app er straks nog een keer naar vraagt.
	Reason string `json:"reason"`
	// Tool is de naam van een actie van de app (Toolbox), en Input haar invoer als JSON in vaste vorm: samen zijn ze wat de gebruiker
	// goedkeurt. Title en Details zijn wat de tool zelf bij de vraag zou tonen; Pending zegt waarom ze er nog niet zijn (de stap hangt
	// af van een eerdere stap). Outward: de stap gaat buiten de repository, dus het herstelpunt zet hem niet terug.
	Tool    string   `json:"tool"`
	Input   string   `json:"input"`
	Title   string   `json:"title"`
	Details []string `json:"details"`
	Pending string   `json:"pending"`
	Outward bool     `json:"outward"`
}

// Confirmation is de vraag of een gevaarlijk commando (push, weggooien) nu door mag.
type Confirmation struct {
	ID     string   `json:"id"`
	Args   []string `json:"args"`
	Reason string   `json:"reason"`
	// Tool, Title en Details horen bij een actie van de app: Args is dan de invoer.
	Tool    string   `json:"tool"`
	Title   string   `json:"title"`
	Details []string `json:"details"`
}

// Trouble is de fout waar de gebruiker tegenaan liep, als hij Claude vanuit een melding opende.
type Trouble struct {
	// Title is de melding zoals de app hem toonde.
	Title string `json:"title"`
	Code  string `json:"code"`
	// Detail is wat git zei.
	Detail string `json:"detail"`
}

// Options zijn wat de Manager van buiten krijgt.
type Options struct {
	Runner *git.Runner
	// Key is de bewaarde sleutel, of leeg.
	Key func() string
	// Model is het model uit de instellingen.
	Model func() string
	Emit  func(Event)
	// Client komt achter de opties van de client; de tests zetten er een eigen adres in.
	Client []option.RequestOption
	// Approve legt wat in een ronde nieuw naar Claude gaat voor aan de gebruiker als de repository om bevestiging vooraf
	// vraagt (roadmap 72), en geeft de doorgestreepte onderdelen. Het gesprek leest zelf, met git-commando's: wat er gaat
	// bestaan pas tijdens het gesprek, dus de preview komt per ronde. Nil betekent: nooit bevestigen.
	Approve func(ctx context.Context, root, conversation string, prompt Prompt) ([]string, error)
	// Toolbox zijn de leestools van de app naast git; nil betekent alleen git.
	Toolbox Toolbox
	// Record bewaart wat de gebruiker van een gesprek te zien kreeg (roadmap 106); nil bewaart niets. Alleen met
	// create ontstaat een bewaard gesprek.
	Record func(id, root string, create bool, entries []chatlog.Entry)
}

// Manager houdt de gesprekken bij.
type Manager struct {
	options Options

	mu            sync.Mutex
	conversations map[string]*conversation
	order         []string
	// turns is per gesprek wat van het lopende antwoord bewaard gaat worden (zie record).
	turns map[string][]chatlog.Entry
}

type conversation struct {
	id      string
	root    string
	trouble Trouble
	history []anthropic.BetaMessageParam
	cancel  context.CancelFunc
	// plan is het plan dat de gebruiker goedkeurde, of nil.
	plan *approvedPlan
	// waiting zijn de plannen en vragen die op een antwoord van de gebruiker wachten.
	waiting map[string]chan decision
	// sawOutside: Claude las in dit gesprek tekst van anderen: een issue, een reviewcommentaar of CI-uitvoer via een tool van de forge,
	// of een commitbericht, diff of bestand via git of een leestool (readsOthers, contentTools).
	sawOutside bool
}

type approvedPlan struct {
	summary string
	steps   []PlanStep
	done    []bool
	// restorePoint is het herstelpunt van dit plan, zodra er een is.
	restorePoint string
}

type decision struct {
	approved bool
	note     string
}

// NewManager maakt een Manager.
func NewManager(options Options) *Manager {
	return &Manager{options: options, conversations: map[string]*conversation{}, turns: map[string][]chatlog.Entry{}}
}

// Start begint een gesprek over root, eventueel vanuit een fout. Het oudste gesprek valt weg als
// er te veel open zijn.
func (m *Manager) Start(root string, trouble Trouble) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	for len(m.order) >= maxConversations {
		m.closeLocked(m.order[0])
	}

	c := &conversation{id: newID(), root: root, trouble: trouble, waiting: map[string]chan decision{}}
	m.conversations[c.id] = c
	m.order = append(m.order, c.id)

	return c.id
}

// Ask stelt een vraag in gesprek id. Het antwoord komt als events; Ask wacht er niet op.
func (m *Manager) Ask(id, question string) error {
	question = strings.TrimSpace(question)
	if question == "" {
		return ErrEmptyQuestion
	}
	question = textutil.Cut(question, maxQuestion)

	key := m.options.Key()
	if key == "" {
		return ErrNoKey
	}

	m.mu.Lock()
	c, ok := m.conversations[id]
	if !ok {
		m.mu.Unlock()

		return ErrNoConversation
	}
	if c.cancel != nil {
		m.mu.Unlock()

		return ErrBusy
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	m.mu.Unlock()

	m.keep(c, true, chatlog.Entry{Kind: "question", Text: question})
	go m.answer(ctx, c, key, question)

	return nil
}

// Decide is het antwoord van de gebruiker op een plan of een vraag (request is het id ervan).
func (m *Manager) Decide(id, request string, approved bool, note string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	c, ok := m.conversations[id]
	if !ok {
		return ErrNoConversation
	}
	answer, ok := c.waiting[request]
	if !ok {
		return ErrNoRequest
	}

	select {
	case answer <- decision{approved: approved, note: textutil.Cut(strings.TrimSpace(note), 2000)}:
	default:
	}

	return nil
}

// Stop breekt het antwoord in gesprek id af; een plan of vraag die wacht, gaat niet door.
func (m *Manager) Stop(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if c, ok := m.conversations[id]; ok && c.cancel != nil {
		c.cancel()
	}
}

// Close sluit gesprek id.
func (m *Manager) Close(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.closeLocked(id)
}

// Root is de repository van gesprek id.
func (m *Manager) Root(id string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	c, ok := m.conversations[id]
	if !ok {
		return "", false
	}

	return c.root, true
}

func (m *Manager) closeLocked(id string) {
	if c, ok := m.conversations[id]; ok && c.cancel != nil {
		c.cancel()
	}
	delete(m.conversations, id)
	m.order = slices.DeleteFunc(m.order, func(other string) bool { return other == id })
}

func (m *Manager) emit(event Event) {
	m.record(event)
	if m.options.Emit != nil {
		m.options.Emit(event)
	}
}

// answer loopt in een eigen goroutine tot het antwoord er is, afgebroken wordt of mislukt.
func (m *Manager) answer(ctx context.Context, c *conversation, key, question string) {
	m.mu.Lock()
	before := slices.Clone(c.history)
	m.mu.Unlock()

	history, total, err := m.run(ctx, c, key, before, question)

	m.mu.Lock()
	c.cancel = nil
	// Alleen een heel antwoord komt in het gesprek: een half antwoord met een tool-aanroep zonder
	// resultaat maakt de volgende vraag ongeldig.
	if err == nil {
		c.history = history
	}
	m.mu.Unlock()

	event := Event{Conversation: c.id}
	switch {
	case err == nil:
		event.Type = EventDone
		event.InputTokens, event.CachedTokens, event.OutputTokens = total.input, total.cached, total.output
	case ctx.Err() != nil:
		event.Type = EventStopped
	default:
		problem := classify(err)
		event.Type, event.Problem, event.Detail = EventError, problem.Kind, problem.Detail
	}
	m.record(event)
	// Eerst bewaren, dan melden: wie op het einde wacht, vindt het gesprek terug.
	m.flush(c)
	if m.options.Emit != nil {
		m.options.Emit(event)
	}
}

type usage struct {
	input, cached, output int64
}

// run is de lus: een ronde streamen, de tools uitvoeren als Claude erom vraagt, de uitkomsten terug,
// tot Claude antwoordt. Geeft de geschiedenis met de vraag en het antwoord erbij.
func (m *Manager) run(ctx context.Context, c *conversation, key string, history []anthropic.BetaMessageParam, question string) ([]anthropic.BetaMessageParam, usage, error) {
	var total usage

	// Wat in een ronde nieuw naar Claude gaat: eerst de vraag (met wat de app weet), daarna de uitkomsten van de tools.
	next := textRound(newPart("question", "Question", question, false))
	if len(history) == 0 {
		next = m.firstMessage(ctx, c, question)
	}

	model := ModelOr(m.options.Model())
	messages := slices.Clone(history)
	tools := m.tools()
	client := anthropic.NewClient(clientOptions(key, m.options.Client)...)
	wroteText := false

	for number := 1; number <= maxRounds; number++ {
		var approver RoundApprover
		if m.options.Approve != nil {
			approver = func(ctx context.Context, prompt Prompt) ([]string, error) {
				return m.options.Approve(ctx, c.root, c.id, prompt)
			}
		}

		sent, err := next.approve(ctx, approver, m.log(), next.prompt("assistant chat", model, systemPrompt, c.root, number))
		if err != nil {
			return nil, total, err
		}
		messages = append(messages, sent)

		stream := client.Beta.Messages.NewStreaming(ctx, requestParams(model, tools, messages))
		message := anthropic.BetaMessage{}
		separated := false

		for stream.Next() {
			event := stream.Current()
			if err := message.Accumulate(event); err != nil {
				return nil, total, err
			}

			switch event := event.AsAny().(type) {
			case anthropic.BetaRawContentBlockDeltaEvent:
				part, ok := event.Delta.AsAny().(anthropic.BetaTextDelta)
				if !ok || part.Text == "" {
					continue
				}
				// Tekst van een volgende ronde, na een commando, begint op een nieuwe alinea.
				if wroteText && !separated {
					m.emit(Event{Conversation: c.id, Type: EventText, Text: "\n\n"})
				}
				separated, wroteText = true, true
				m.emit(Event{Conversation: c.id, Type: EventText, Text: part.Text})
			case anthropic.BetaRawContentBlockStopEvent:
				// Met display "updates" is elk denkblok met tekst een korte voortgangsmelding. Pas
				// aan het eind van het blok is hij heel: het paneel toont er dan één regel van.
				if i := int(event.Index); i < len(message.Content) && message.Content[i].Type == "thinking" {
					if text := strings.TrimSpace(message.Content[i].Thinking); text != "" {
						m.emit(Event{Conversation: c.id, Type: EventProgress, Text: text})
					}
				}
			}
		}
		if err := stream.Err(); err != nil {
			return nil, total, err
		}

		total.input += message.Usage.InputTokens + message.Usage.CacheCreationInputTokens
		total.cached += message.Usage.CacheReadInputTokens
		total.output += message.Usage.OutputTokens

		// Een weigering (ook na de fallback) kan een tool-aanroep halverwege afbreken; nooit uitvoeren.
		if message.StopReason == anthropic.BetaStopReasonRefusal {
			return nil, total, problemError{ProblemRefused}
		}

		var uses []anthropic.BetaContentBlockUnion
		for _, block := range message.Content {
			if block.Type == "tool_use" {
				uses = append(uses, block)
			}
		}

		// Een afgekapte invoer kan toch geldig lijken; niet uitvoeren.
		if message.StopReason == anthropic.BetaStopReasonMaxTokens && len(uses) > 0 {
			return nil, total, problemError{ProblemTooLong}
		}

		// Het antwoord ongewijzigd terug in de geschiedenis, met de denkblokken: de API controleert ze.
		messages = append(messages, message.ToParam())
		if message.StopReason != anthropic.BetaStopReasonToolUse || len(uses) == 0 {
			return messages, total, nil
		}

		// Alle uitkomsten van een ronde in één bericht terug.
		// Ze gaan pas mee na de bevestiging aan het begin van de volgende ronde.
		results := make([]roundResult, 0, len(uses))
		labels := make([]string, 0, len(uses))
		for _, use := range uses {
			if ctx.Err() != nil {
				return nil, total, ctx.Err()
			}
			// Input is wat Accumulate uit de stukjes JSON samenstelde; JSON.Input is de lege start.
			result, isError := m.tool(ctx, c, use.Name, use.Input)
			results = append(results, roundResult{id: use.ID, text: result, isError: isError})
			labels = append(labels, useLabel(use))
		}
		next = resultRound(results, labels)
	}

	return nil, total, problemError{ProblemRounds}
}

// log is het commandolog waarin komt wat naar Claude gaat; nil zonder runner.
func (m *Manager) log() *git.CommandLog {
	if m.options.Runner == nil {
		return nil
	}

	return m.options.Runner.Commands()
}

// firstMessage is wat de app weet (status, een lopende bewerking, de fout) en de vraag, als stukken: wat de app weet
// kan de gebruiker doorstrepen, de vraag niet.
func (m *Manager) firstMessage(ctx context.Context, c *conversation, question string) round {
	var b strings.Builder

	fmt.Fprintf(&b, "Repository: %s\n\n", c.root)

	if status, err := m.options.Runner.Exec(ctx, c.root, true, "status"); err == nil {
		fmt.Fprintf(&b, "Output of `git status`:\n```\n%s\n```\n\n", textutil.Cut(redact.Secrets(strings.TrimSpace(string(status.Stdout)+string(status.Stderr))), 8000))
	}

	if op, err := m.options.Runner.Operation(ctx, c.root); err == nil && op.Kind != git.OperationNone {
		fmt.Fprintf(&b, "In progress: %s", op.Kind)
		if op.Incoming != "" {
			fmt.Fprintf(&b, " (incoming commit %s)", op.Incoming)
		}
		if op.Total > 0 {
			fmt.Fprintf(&b, ", step %d of %d", op.Step, op.Total)
		}
		b.WriteString(".\n\n")
	}

	if c.trouble.Title != "" || c.trouble.Detail != "" {
		b.WriteString("The user opened this conversation from an error in the app.\n")
		fmt.Fprintf(&b, "Message shown by the app: %s\n", c.trouble.Title)
		if c.trouble.Code != "" {
			fmt.Fprintf(&b, "Error code: %s\n", c.trouble.Code)
		}
		if c.trouble.Detail != "" {
			fmt.Fprintf(&b, "What git said:\n```\n%s\n```\n", textutil.Cut(redact.Secrets(c.trouble.Detail), 4000))
		}
		b.WriteString("\n")
	}

	return textRound(newPart("context", "What the app knows", strings.TrimSpace(b.String()), true), newPart("question", "Question", question, false))
}

// requestParams is het verzoek voor één ronde. Alles voor de geschiedenis blijft elke ronde gelijk
// (tools, prompt), zodat het uit de cache komt; de cache-markering schuift met het laatste bericht mee.
func requestParams(model string, tools []anthropic.BetaToolUnionParam, messages []anthropic.BetaMessageParam) anthropic.BetaMessageNewParams {
	params := anthropic.BetaMessageNewParams{
		Model:        anthropic.Model(model),
		MaxTokens:    maxTokens,
		System:       []anthropic.BetaTextBlockParam{{Text: systemPrompt}},
		Tools:        tools,
		Messages:     messages,
		CacheControl: anthropic.NewBetaCacheControlEphemeralParam(),
		// Een probleem ontwarren is denkwerk: effort hoog (Opus 5.5 staat anders op medium).
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortHigh},
	}

	// Met "updates" komen de korte meldingen tussen de commando's door als tekst, zodat het paneel
	// niet minutenlang stil is. Haiku kent die weergave niet.
	if withUpdates(model) {
		params.Thinking = anthropic.BetaThinkingConfigParamUnion{
			OfAdaptive: &anthropic.BetaThinkingConfigAdaptiveParam{Display: anthropic.BetaThinkingConfigAdaptiveDisplayUpdates},
		}
		params.Betas = append(params.Betas, anthropic.AnthropicBetaThinkingDisplayUpdates2026_08_18)
	}

	// Bij een weigering laat de API een ander model antwoorden, gekozen op de reden, binnen dezelfde
	// aanroep.
	if withFallback(model) {
		params.Betas = append(params.Betas, anthropic.AnthropicBetaServerSideFallback2026_07_01)
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
	}

	return params
}

// withUpdates zegt of het model voortgangsmeldingen als denkblokken kan geven.
func withUpdates(model string) bool {
	return model != "claude-haiku-5-5"
}

// clientOptions zijn de opties van de client: alleen de bewaarde sleutel en api.anthropic.com. Zonder
// de standaarden van de SDK, die ANTHROPIC_BASE_URL, ANTHROPIC_AUTH_TOKEN en de profielen van
// `ant auth login` lezen: dan zou een omgevingsvariabele de repository en de sleutel naar een ander
// adres sturen. extra komt erachter; de tests zetten daar een eigen adres in.
func clientOptions(key string, extra []option.RequestOption) []option.RequestOption {
	return append([]option.RequestOption{option.WithoutEnvironmentDefaults(), option.WithBaseURL(apiBase), option.WithAPIKey(key)}, extra...)
}

// TestKey kijkt of de sleutel werkt met dit model: het opvragen van een model kost niets.
func TestKey(ctx context.Context, key, model string, extra ...option.RequestOption) Problem {
	client := anthropic.NewClient(clientOptions(key, extra)...)
	if _, err := client.Models.Get(ctx, ModelOr(model), anthropic.ModelGetParams{}); err != nil {
		return classify(err)
	}

	return Problem{}
}

// --- Tools ---

// tool voert een tool van Claude uit. De tekst gaat terug naar Claude; isError zegt of het mislukte.
func (m *Manager) tool(ctx context.Context, c *conversation, name string, input json.RawMessage) (string, bool) {
	switch name {
	case "git":
		return m.gitTool(ctx, c, input)
	case "propose_plan":
		return m.planTool(ctx, c, input)
	default:
		if text, isError, ok := m.appTool(ctx, c, name, input); ok {
			return text, isError
		}

		return "Unknown tool: " + textutil.Cut(name, 100), true
	}
}

func (m *Manager) gitTool(ctx context.Context, c *conversation, input json.RawMessage) (string, bool) {
	var in struct {
		Args    []string `json:"args"`
		Purpose string   `json:"purpose"`
	}
	if err := json.Unmarshal(input, &in); err != nil || len(in.Args) == 0 {
		return "Invalid input: give args, the git arguments as a list without \"git\".", true
	}
	command := &Command{Args: in.Args, Purpose: textutil.Cut(in.Purpose, 200)}
	refuse := func(reason, toClaude string) (string, bool) {
		command.Refused = reason
		m.emit(Event{Conversation: c.id, Type: EventCommand, Command: command})

		return toClaude, true
	}

	verdict, err := Check(in.Args)
	if err != nil {
		return refuse("Not allowed", "Not allowed: "+err.Error())
	}
	command.Class = verdict.Class

	if verdict.Class != ClassRead {
		step, point, err := m.prepareChange(ctx, c, func(s PlanStep) bool { return s.Tool == "" && slices.Equal(s.Args, in.Args) })
		if err != nil {
			return refuse("Restore point failed", "Could not save a restore point, so nothing was changed: "+err.Error())
		}
		if step < 0 {
			return refuse("Not in the plan", "This command is not in the plan the user approved, so it was not run. Propose a new plan (propose_plan) with the steps that are left.")
		}
		if point != nil {
			m.emit(Event{Conversation: c.id, Type: EventRestorePoint, RestorePoint: point})
		}

		if verdict.Class == ClassDanger {
			confirmation := &Confirmation{ID: newID(), Args: in.Args, Reason: verdict.Reason}
			answer, err := m.wait(ctx, c, confirmation.ID, func() {
				m.emit(Event{Conversation: c.id, Type: EventConfirm, Confirm: confirmation})
			})
			if err != nil {
				return refuse("Stopped", "Stopped.")
			}
			if !answer.approved {
				return refuse("Declined", "The user refused this command; it was not run. Do not run it again unless the user asks."+noteFor(answer.note))
			}
		}

		m.markDone(c, step)
	}

	runCtx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	// stash -u ruimt op met `git clean … :/`; met de letterlijke paden van de runner blijven de
	// niet-gevolgde bestanden dan staan (zie git.PushStash).
	args := in.Args
	if args[0] == "stash" {
		args = append([]string{"--no-literal-pathspecs"}, args...)
	}

	result, err := m.options.Runner.Exec(runCtx, c.root, verdict.Class == ClassRead, args...)
	if err != nil {
		return refuse("Failed", "git could not run: "+err.Error())
	}
	if readsOthers(in.Args) {
		// Wat git teruggeeft is tekst van anderen: een plan dat hierna komt, krijgt een waarschuwing (zie planTool).
		m.mu.Lock()
		c.sawOutside = true
		m.mu.Unlock()
	}

	// Wat naar Claude gaat en in het gesprek staat, zonder wachtwoorden en tokens: `git remote -v`
	// en `git config --list` tonen een token in een remote-URL of http.extraHeader letterlijk.
	result.Stdout = []byte(redact.Secrets(string(result.Stdout)))
	result.Stderr = []byte(redact.Secrets(string(result.Stderr)))
	output := strings.TrimSpace(string(result.Stdout) + "\n" + string(result.Stderr))
	command.ExitCode = result.ExitCode
	command.Output = textutil.Cut(output, maxShownOutput)
	m.emit(Event{Conversation: c.id, Type: EventCommand, Command: command})

	return formatResult(result), result.ExitCode != 0
}

// othersSubcommands zijn de subcommando's van git die tekst laten zien die anderen schreven: commitberichten, diffs, de inhoud van
// bestanden, notities en tagberichten. status, rev-parse en dergelijke tonen alleen namen en standen.
var othersSubcommands = []string{
	"show", "log", "diff", "grep", "blame", "annotate", "cat-file", "shortlog", "whatchanged", "notes", "stash", "range-diff",
	"reflog", "for-each-ref", "tag", "format-patch", "show-branch",
}

// readsOthers zegt of het git-commando args tekst van anderen teruggeeft (zie othersSubcommands).
func readsOthers(args []string) bool {
	return len(args) > 0 && slices.Contains(othersSubcommands, args[0])
}

// prepareChange zoekt het commando in het goedgekeurde plan, en maakt het herstelpunt als dat de
// eerste wijziging van het plan is. step is -1 als het commando niet in het plan staat.
func (m *Manager) prepareChange(ctx context.Context, c *conversation, match func(PlanStep) bool) (int, *RestorePoint, error) {
	m.mu.Lock()
	plan := c.plan
	step := -1
	if plan != nil {
		for i, s := range plan.steps {
			if !plan.done[i] && match(s) {
				step = i

				break
			}
		}
	}
	needPoint := step >= 0 && plan.restorePoint == ""
	summary := ""
	if plan != nil {
		summary = plan.summary
	}
	m.mu.Unlock()

	if !needPoint {
		return step, nil, nil
	}

	point, err := CreateRestorePoint(ctx, m.options.Runner, c.root, summary)
	if err != nil {
		return step, nil, err
	}

	m.mu.Lock()
	plan.restorePoint = point.ID
	m.mu.Unlock()

	return step, &point, nil
}

func (m *Manager) markDone(c *conversation, step int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if c.plan != nil && step < len(c.plan.done) {
		c.plan.done[step] = true
	}
}

func (m *Manager) planTool(ctx context.Context, c *conversation, input json.RawMessage) (string, bool) {
	var in struct {
		Summary string `json:"summary"`
		Steps   []struct {
			Args        []string        `json:"args"`
			Tool        string          `json:"tool"`
			Input       json.RawMessage `json:"input"`
			Explanation string          `json:"explanation"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(input, &in); err != nil || strings.TrimSpace(in.Summary) == "" || len(in.Steps) == 0 {
		return "Invalid input: give a summary and at least one step.", true
	}
	if len(in.Steps) > maxPlanSteps {
		return fmt.Sprintf("A plan has at most %d steps.", maxPlanSteps), true
	}

	plan := &Plan{ID: newID(), Summary: textutil.Cut(in.Summary, 2000)}
	m.mu.Lock()
	if c.sawOutside {
		plan.Notice = outsideNotice
	}
	m.mu.Unlock()
	var problems []string
	for i, step := range in.Steps {
		if step.Tool != "" {
			planned, problem := m.toolStep(ctx, c, step.Tool, step.Input, step.Args)
			if problem != "" {
				problems = append(problems, fmt.Sprintf("step %d: %s", i+1, problem))

				continue
			}
			planned.Explanation = textutil.Cut(step.Explanation, 500)
			plan.Steps = append(plan.Steps, planned)

			continue
		}

		verdict, err := Check(step.Args)
		if err != nil {
			problems = append(problems, fmt.Sprintf("step %d: %v", i+1, err))

			continue
		}
		plan.Steps = append(plan.Steps, PlanStep{Args: step.Args, Explanation: textutil.Cut(step.Explanation, 500), Class: verdict.Class, Reason: verdict.Reason})
	}
	if len(problems) > 0 {
		return "The plan was not shown to the user, because some steps are not allowed:\n" + strings.Join(problems, "\n"), true
	}

	if hooks := m.planHooks(ctx, c.root, plan.Steps); len(hooks) > 0 {
		plan.Notice = strings.TrimSpace(plan.Notice + " " + hookNotice(hooks))
	}

	answer, err := m.wait(ctx, c, plan.ID, func() {
		m.emit(Event{Conversation: c.id, Type: EventPlan, Plan: plan})
	})
	if err != nil {
		return "Stopped.", true
	}

	m.mu.Lock()
	if answer.approved {
		c.plan = &approvedPlan{summary: plan.Summary, steps: plan.Steps, done: make([]bool, len(plan.Steps))}
	} else {
		c.plan = nil
	}
	m.mu.Unlock()

	if !answer.approved {
		return "The user did not approve the plan; nothing was changed." + noteFor(answer.note), false
	}

	return "The user approved the plan. Run the steps in order with the git tool, exactly as proposed. " +
		"Steps marked as dangerous ask the user again when you run them." + noteFor(answer.note), false
}

// wait wacht op het antwoord van de gebruiker op een plan of vraag. ask stuurt het event dat erom vraagt; dat gebeurt pas
// nadat het antwoord klaarstaat. Anders kan een snelle Decide (de gebruiker, of een test) tussen het event en het wachten
// vallen, ErrNoRequest krijgen en het gesprek voor altijd laten wachten.
func (m *Manager) wait(ctx context.Context, c *conversation, request string, ask func()) (decision, error) {
	answer := make(chan decision, 1)

	m.mu.Lock()
	c.waiting[request] = answer
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		delete(c.waiting, request)
		m.mu.Unlock()
	}()

	ask()

	select {
	case d := <-answer:
		return d, nil
	case <-ctx.Done():
		return decision{}, ctx.Err()
	}
}

func noteFor(note string) string {
	if note == "" {
		return ""
	}

	return "\nThe user added: " + note
}

// formatResult is de uitkomst van git voor Claude: de exitcode, uitvoer en foutuitvoer.
func formatResult(result git.Result) string {
	var b strings.Builder

	fmt.Fprintf(&b, "exit code %d\n", result.ExitCode)
	if stdout := strings.TrimRight(string(result.Stdout), "\n"); stdout != "" {
		b.WriteString("stdout:\n" + stdout + "\n")
	}
	if stderr := strings.TrimRight(string(result.Stderr), "\n"); stderr != "" {
		b.WriteString("stderr:\n" + stderr + "\n")
	}

	text := b.String()
	if len(text) > maxToolOutput {
		text = textutil.Cut(text, maxToolOutput) + "\n… (cut off; narrow the command, for example with -n or a path)"
	}

	return text
}

// toolDefinitions zijn de twee tools. Invoer streamt meteen mee (eager_input_streaming); de app
// controleert hem zelf, en een afgekapte invoer wordt nooit uitgevoerd (zie run).
var toolDefinitions = []anthropic.BetaToolUnionParam{
	{OfTool: &anthropic.BetaToolParam{
		Name: "git",
		Description: anthropic.String("Run one git command in the repository, without a shell. Give the arguments as a list, starting with the subcommand " +
			"(for example [\"log\", \"--oneline\", \"-n\", \"20\"]). Read-only commands (status, log, show, diff, branch -vv, stash list, reflog, …) always run. " +
			"Commands that change the repository run only when they are a step of the plan the user approved, exactly as written there. " +
			"Push, clean, branch -D and stash drop ask the user once more. Not available: interactive options, editors, hooks skipping, changing the config or remotes, and global options such as -c."),
		InputSchema: anthropic.BetaToolInputSchemaParam{
			Properties: map[string]any{
				"args": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string"},
					"minItems":    1,
					"description": "The arguments to git, starting with the subcommand",
				},
				"purpose": map[string]any{"type": "string", "description": "Why you run this, in a few English words, shown to the user"},
			},
			Required: []string{"args", "purpose"},
		},
		EagerInputStreaming: anthropic.Bool(true),
	}},
	{OfTool: &anthropic.BetaToolParam{
		Name: "propose_plan",
		Description: anthropic.String("Propose the changes you want to make, in order. A step is a git command (args), or an action of the app (tool and input, for the tools in your list that say they only run as a step of a plan). " +
			"The user approves or rejects the whole plan at once; nothing changes before that. " +
			"Before the first change the app saves a restore point. Only steps from an approved plan can change the repository."),
		InputSchema: anthropic.BetaToolInputSchemaParam{
			Properties: map[string]any{
				"summary": map[string]any{"type": "string", "description": "In English: what is wrong and what the plan does, in two or three sentences"},
				"steps": map[string]any{
					"type":     "array",
					"minItems": 1,
					"maxItems": maxPlanSteps,
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"args":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 1, "description": "The git arguments, starting with the subcommand. Give this or tool, not both"},
							"tool":        map[string]any{"type": "string", "description": "The name of an action of the app, instead of git args"},
							"input":       map[string]any{"type": "object", "description": "The input of that tool, exactly as its schema says"},
							"explanation": map[string]any{"type": "string", "description": "In English: what this step does"},
						},
						"required": []string{"explanation"},
					},
				},
			},
			Required: []string{"summary", "steps"},
		},
		EagerInputStreaming: anthropic.Bool(true),
	}},
}
