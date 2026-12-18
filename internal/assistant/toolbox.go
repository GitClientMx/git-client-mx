package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/textutil"
)

// De gereedschapskist: de tools van de app (die van het MCP-endpoint) naast `git` en `propose_plan`. Lezen kan altijd; een actie
// draait alleen als stap van een goedgekeurd plan. assistant kan mcp niet importeren (mcp haalt services binnen, en die importeert
// assistant); main.go geeft daarom een Toolbox, en dit bestand kent alleen de interface.

// ToolSpec is een tool van de app zoals Claude hem ziet.
type ToolSpec struct {
	Name        string
	Description string
	// Schema is het JSON Schema van de invoer (een object).
	Schema map[string]any
	// Action: de tool verandert iets, en draait alleen als stap van een goedgekeurd plan.
	Action bool
	// Destructive: wat hij verandert is niet zomaar terug te draaien. Outward: hij praat met een remote of een forge; bij een tool die leest
	// betekent het dat wat hij teruggeeft tekst van anderen bevat (een issue, een reviewcommentaar, de uitvoer van CI).
	Destructive, Outward bool
}

// PlaybookArgument is een argument van een draaiboek.
type PlaybookArgument struct {
	Name        string
	Description string
	Required    bool
}

// Playbook is een uitgeschreven werkwijze voor een veelvoorkomende vraag (de prompts van het MCP-endpoint).
type Playbook struct {
	Name        string
	Description string
	Arguments   []PlaybookArgument
	// Needs zijn de tools die het draaiboek noemt; het wordt alleen aangeboden als de assistent ze allemaal heeft.
	Needs []string
}

// Preview is wat een actie de gebruiker zou vragen: de titel en de regels, en of het gevaarlijk is.
type Preview struct {
	Title   string
	Details []string
	Danger  bool
}

// PreviewProblem is waarom een actie niet getoond kon worden. Soft: een voorwaarde die een eerdere stap van het plan pas vervult.
type PreviewProblem struct {
	Text string
	Soft bool
}

// Toolbox zijn de tools van de app die de assistent aan Claude aanbiedt.
type Toolbox interface {
	// Tools zijn de leestools en de acties van de groepen die de gebruiker voor de assistent aanzette.
	Tools() []ToolSpec
	// Call voert een leestool uit in de repository root. De tekst gaat naar Claude; isError zegt of het mislukte.
	Call(ctx context.Context, root, name string, input json.RawMessage) (text string, isError bool)
	// Preview geeft wat een actie zou vragen, zonder iets uit te voeren.
	Preview(ctx context.Context, root, name string, input json.RawMessage) (Preview, *PreviewProblem)
	// Perform voert een actie uit. De vraag van de tool gaat naar confirm; de bewakingen van de tool blijven gelden.
	Perform(ctx context.Context, root, name string, input json.RawMessage, confirm func(context.Context, Preview) (bool, error)) (text string, isError bool)
	// Playbooks zijn de draaiboeken, en Playbook maakt de tekst van één, na controle van de argumenten.
	Playbooks() []Playbook
	Playbook(name string, args map[string]string) (string, error)
}

// contentTools zijn de leestools van de app die tekst uit de repository teruggeven die anderen schreven: commitberichten, diffs,
// bestanden, notities en berichten van agents. Net als bij een tool van de forge (Outward) krijgt een plan daarna een waarschuwing.
var contentTools = map[string]bool{
	"get_commit": true, "get_diff": true, "get_hunks": true, "get_log": true, "get_blame": true, "search_files": true,
	"get_stash": true, "get_snapshot": true, "get_conflict": true, "compare_refs": true, "get_reflog": true, "get_outgoing": true,
	"get_bisect_log": true, "list_notes": true, "recall": true, "list_worktrees": true, "get_lessons": true,
}

// toolNames zijn de namen van de ingebouwde tools; een tool van de app met dezelfde naam valt weg.
var toolNames = []string{"git", "propose_plan"}

// actionNote staat voor de beschrijving van een actie, zodat Claude weet dat hij hem niet zomaar kan aanroepen.
const actionNote = "Changes things, so it only runs as a step of a plan the user approved: give it to propose_plan as a step with tool and input. "

// specs zijn de tools van de app op naam, zonder die de ingebouwde overschrijven.
func (m *Manager) specs() []ToolSpec {
	if m.options.Toolbox == nil {
		return nil
	}

	specs := slices.Clone(m.options.Toolbox.Tools())
	specs = slices.DeleteFunc(specs, func(spec ToolSpec) bool { return spec.Name == "" || slices.Contains(toolNames, spec.Name) })
	slices.SortFunc(specs, func(a, b ToolSpec) int { return strings.Compare(a.Name, b.Name) })

	return specs
}

func (m *Manager) specOf(name string) (ToolSpec, bool) {
	specs := m.specs()
	index := slices.IndexFunc(specs, func(spec ToolSpec) bool { return spec.Name == name })
	if index < 0 {
		return ToolSpec{}, false
	}

	return specs[index], true
}

// coreTools zijn de tools van de app die altijd geladen zijn: wat bijna elk gesprek gebruikt. De rest staat uitgesteld (defer_loading) en laadt
// Claude via de zoektool als hij ze nodig heeft; 80 tools tegelijk kosten context en maken de keuze slechter.
var coreTools = []string{"get_status", "get_log", "get_diff", "list_branches", "list_worktrees"}

// deferAbove: pas boven dit aantal tools van de app wordt de rest uitgesteld; met minder is de zoektool omslachtiger dan ze allemaal tonen.
const deferAbove = 12

// playbooks zijn de draaiboeken waarvan de assistent alle tools heeft.
func (m *Manager) playbooks() []Playbook {
	if m.options.Toolbox == nil {
		return nil
	}

	names := map[string]bool{}
	for _, spec := range m.specs() {
		names[spec.Name] = true
	}

	var list []Playbook
	for _, playbook := range m.options.Toolbox.Playbooks() {
		if !slices.ContainsFunc(playbook.Needs, func(need string) bool { return !names[need] }) {
			list = append(list, playbook)
		}
	}
	slices.SortFunc(list, func(a, b Playbook) int { return strings.Compare(a.Name, b.Name) })

	return list
}

// playbookDefinition is de tool die een draaiboek laadt; de lijst met namen en wat ze doen staat in zijn beschrijving.
func playbookDefinition(playbooks []Playbook) anthropic.BetaToolUnionParam {
	var b strings.Builder
	b.WriteString("Load a written-out way of working for a common request, then follow it. Available:\n")

	names := make([]string, 0, len(playbooks))
	for _, playbook := range playbooks {
		names = append(names, playbook.Name)
		fmt.Fprintf(&b, "- %s: %s", playbook.Name, playbook.Description)
		for _, arg := range playbook.Arguments {
			required := ""
			if arg.Required {
				required = ", required"
			}
			fmt.Fprintf(&b, " [argument %s%s: %s]", arg.Name, required, arg.Description)
		}
		b.WriteString("\n")
	}

	return anthropic.BetaToolUnionParam{OfTool: &anthropic.BetaToolParam{
		Name:        "playbook",
		Description: anthropic.String(b.String()),
		InputSchema: anthropic.BetaToolInputSchemaParam{
			Properties: map[string]any{
				"name":      map[string]any{"type": "string", "enum": names, "description": "Which playbook"},
				"arguments": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "The arguments of the playbook, as text"},
			},
			Required: []string{"name"},
		},
	}}
}

// tools zijn alle tools voor Claude, in een vaste volgorde: de ingebouwde, het draaiboek, dan die van de app op naam. Een vaste lijst houdt de
// cache van de prompt heel van ronde tot ronde (tot de gebruiker een groep aan- of uitzet). Zijn het er veel, dan komt er een zoektool bij en
// zijn alle tools buiten coreTools uitgesteld.
func (m *Manager) tools() []anthropic.BetaToolUnionParam {
	list := slices.Clone(toolDefinitions)

	if playbooks := m.playbooks(); len(playbooks) > 0 {
		list = append(list, playbookDefinition(playbooks))
	}

	specs := m.specs()
	deferred := len(specs) > deferAbove
	if deferred {
		list = append(list, anthropic.BetaToolUnionParam{OfToolSearchToolBm25_20251119: &anthropic.BetaToolSearchToolBm25_20251119Param{
			Type: anthropic.BetaToolSearchToolBm25_20251119TypeToolSearchToolBm25_20251119,
		}})
	}

	for _, spec := range specs {
		properties, _ := spec.Schema["properties"].(map[string]any)
		required, _ := spec.Schema["required"].([]string)
		description := spec.Description
		if spec.Action {
			description = actionNote + description
		}

		tool := &anthropic.BetaToolParam{
			Name:        spec.Name,
			Description: anthropic.String(description),
			InputSchema: anthropic.BetaToolInputSchemaParam{Properties: properties, Required: required},
		}
		if deferred && !slices.Contains(coreTools, spec.Name) {
			tool.DeferLoading = anthropic.Bool(true)
		}
		list = append(list, anthropic.BetaToolUnionParam{OfTool: tool})
	}

	return list
}

// playbookNote staat achter de tekst van een draaiboek: die is geschreven voor een client van het MCP-endpoint, waar elke wijziging een eigen vraag is.
const playbookNote = "\n\nIn this app, tools that change things (their descriptions say so) are not called directly: put them as steps in propose_plan, with tool and input, " +
	"in the order they must run. Tools that only read you call at once. Where this text says to ask the user to confirm an action, the plan is that confirmation."

// playbookTool laadt een draaiboek.
func (m *Manager) playbookTool(c *conversation, input json.RawMessage) (string, bool) {
	var in struct {
		Name      string            `json:"name"`
		Arguments map[string]string `json:"arguments"`
	}
	if err := json.Unmarshal(input, &in); err != nil || in.Name == "" {
		return "Invalid input: give the name of a playbook, and its arguments as text.", true
	}
	if !slices.ContainsFunc(m.playbooks(), func(playbook Playbook) bool { return playbook.Name == in.Name }) {
		return "Unknown playbook: " + textutil.Cut(in.Name, 60), true
	}

	command := &Command{Tool: "playbook", Args: []string{string(input)}, Class: ClassRead}
	text, err := m.options.Toolbox.Playbook(in.Name, in.Arguments)
	if err != nil {
		command.ExitCode = 1
		command.Output = err.Error()
		m.emit(Event{Conversation: c.id, Type: EventCommand, Command: command})

		return err.Error(), true
	}

	command.Output = "Playbook loaded: " + in.Name
	m.emit(Event{Conversation: c.id, Type: EventCommand, Command: command})

	return textutil.Cut(redact.Secrets(text), maxToolOutput) + playbookNote, false
}

// canonical is de invoer van een tool in vaste vorm (gesorteerde sleutels, zonder witruimte): zo is "dezelfde invoer" een gelijke tekst.
func canonical(raw json.RawMessage) (string, error) {
	if len(strings.TrimSpace(string(raw))) == 0 || string(raw) == "null" {
		return "{}", nil
	}

	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", errors.New("input must be a JSON object")
	}
	out, err := json.Marshal(value)
	if err != nil {
		return "", err
	}

	return string(out), nil
}

// appTool voert een tool van de app uit; ok is false als de Toolbox hem niet aanbiedt. Wat terugkomt gaat naar Claude en het paneel,
// na het weghalen van wachtwoorden en tokens: de tools redigeren zelf ook, maar dit is de laatste poort.
func (m *Manager) appTool(ctx context.Context, c *conversation, name string, input json.RawMessage) (text string, isError, ok bool) {
	if name == "playbook" && m.options.Toolbox != nil {
		text, isError = m.playbookTool(c, input)

		return text, isError, true
	}

	spec, found := m.specOf(name)
	if !found {
		return "", false, false
	}
	if spec.Action {
		text, isError = m.actionTool(ctx, c, spec, input)

		return text, isError, true
	}

	if spec.Outward || contentTools[name] {
		// Wat hij teruggeeft is tekst van anderen: een plan dat hierna komt, krijgt een waarschuwing (zie planTool).
		m.mu.Lock()
		c.sawOutside = true
		m.mu.Unlock()
	}

	command := &Command{Tool: name, Args: []string{string(input)}, Class: ClassRead}
	text, isError = m.options.Toolbox.Call(ctx, c.root, name, input)
	text = textutil.Cut(redact.Secrets(text), maxToolOutput)
	command.Output = textutil.Cut(text, maxShownOutput)
	if isError {
		command.ExitCode = 1
	}
	m.emit(Event{Conversation: c.id, Type: EventCommand, Command: command})

	return text, isError, true
}

// toolStep maakt van een stap met een tool een stap van het plan, met wat de tool zelf bij de vraag zou tonen. problem is leeg als het kan.
func (m *Manager) toolStep(ctx context.Context, c *conversation, name string, input json.RawMessage, args []string) (PlanStep, string) {
	if len(args) > 0 {
		return PlanStep{}, "give either args or tool, not both"
	}
	spec, found := m.specOf(name)
	if !found || !spec.Action {
		return PlanStep{}, fmt.Sprintf("%q is not an action you can propose; it is unknown, only reads, or turned off by the user", textutil.Cut(name, 60))
	}
	canon, err := canonical(input)
	if err != nil {
		return PlanStep{}, err.Error()
	}

	step := PlanStep{Tool: name, Input: canon, Class: ClassChange, Outward: spec.Outward}
	preview, problem := m.options.Toolbox.Preview(ctx, c.root, name, json.RawMessage(canon))
	switch {
	case problem != nil && !problem.Soft:
		return PlanStep{}, textutil.Cut(redact.Secrets(problem.Text), 600)
	case problem != nil:
		step.Pending = "Cannot be shown yet, it depends on an earlier step: " + textutil.Cut(redact.Secrets(problem.Text), 300)
	default:
		step.Title, step.Details = textutil.Cut(redact.Secrets(preview.Title), 300), preview.Details
	}

	if spec.Destructive || preview.Danger {
		step.Class = ClassDanger
		step.Reason = step.Title
		if step.Reason == "" {
			step.Reason = "this cannot be undone"
		}
	}

	return step, ""
}

// planStep is stap i van het goedgekeurde plan.
func (m *Manager) planStep(c *conversation, i int) PlanStep {
	m.mu.Lock()
	defer m.mu.Unlock()

	return c.plan.steps[i]
}

// actionTool voert een actie van de app uit, als hij een stap is van het goedgekeurde plan, met dezelfde invoer. De tool vraagt zelf om
// toestemming; die vraag gaat hier naar het plan: goed voor een gewone stap die doet wat het plan toonde, en anders aan de gebruiker.
func (m *Manager) actionTool(ctx context.Context, c *conversation, spec ToolSpec, input json.RawMessage) (string, bool) {
	canon, err := canonical(input)
	command := &Command{Tool: spec.Name, Args: []string{canon}, Class: ClassChange}
	refuse := func(reason, toClaude string) (string, bool) {
		command.Refused = reason
		m.emit(Event{Conversation: c.id, Type: EventCommand, Command: command})

		return toClaude, true
	}
	if err != nil {
		return refuse("Invalid input", "Invalid input: "+err.Error())
	}

	step, point, err := m.prepareChange(ctx, c, func(s PlanStep) bool { return s.Tool == spec.Name && s.Input == canon })
	if err != nil {
		return refuse("Restore point failed", "Could not save a restore point, so nothing was changed: "+err.Error())
	}
	if step < 0 {
		return refuse("Not in the plan", "This action is not in the plan the user approved, so it was not run. Propose a new plan (propose_plan) with the steps that are left.")
	}
	if point != nil {
		m.emit(Event{Conversation: c.id, Type: EventRestorePoint, RestorePoint: point})
	}

	planned := m.planStep(c, step)
	command.Class = planned.Class
	m.markDone(c, step)

	confirm := func(ctx context.Context, p Preview) (bool, error) {
		reason := ""
		switch {
		case p.Danger || planned.Class == ClassDanger:
			reason = planned.Reason
			if reason == "" {
				reason = p.Title
			}
		case planned.Pending != "":
			// Het plan kon niet tonen wat deze stap doet (hij hing af van een eerdere stap): de gebruiker keurde hem dus blind goed.
			reason = "The plan could not show this step in advance; this is what it does."
		case planned.Title != "" && (planned.Title != textutil.Cut(redact.Secrets(p.Title), 300) || !slices.Equal(planned.Details, p.Details)):
			reason = "This is not what the plan showed for this step."
		default:
			return true, nil
		}

		confirmation := &Confirmation{ID: newID(), Tool: spec.Name, Args: []string{canon}, Reason: reason, Title: p.Title, Details: p.Details}
		answer, err := m.wait(ctx, c, confirmation.ID, func() {
			m.emit(Event{Conversation: c.id, Type: EventConfirm, Confirm: confirmation})
		})
		if err != nil {
			return false, err
		}

		return answer.approved, nil
	}

	text, isError := m.options.Toolbox.Perform(ctx, c.root, spec.Name, json.RawMessage(canon), confirm)
	text = textutil.Cut(redact.Secrets(text), maxToolOutput)
	command.Output = textutil.Cut(text, maxShownOutput)
	if isError {
		command.ExitCode = 1
	}
	m.emit(Event{Conversation: c.id, Type: EventCommand, Command: command})

	return text, isError
}
