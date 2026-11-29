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
	// Destructive: wat hij verandert is niet zomaar terug te draaien. Outward: hij praat met een remote of een forge.
	Destructive, Outward bool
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

// tools zijn alle tools voor Claude, in een vaste volgorde: de ingebouwde, dan die van de app op naam. Een vaste lijst houdt de cache
// van de prompt heel van ronde tot ronde (tot de gebruiker een groep aan- of uitzet).
func (m *Manager) tools() []anthropic.BetaToolUnionParam {
	list := slices.Clone(toolDefinitions)

	for _, spec := range m.specs() {
		properties, _ := spec.Schema["properties"].(map[string]any)
		required, _ := spec.Schema["required"].([]string)
		description := spec.Description
		if spec.Action {
			description = actionNote + description
		}

		list = append(list, anthropic.BetaToolUnionParam{OfTool: &anthropic.BetaToolParam{
			Name:        spec.Name,
			Description: anthropic.String(description),
			InputSchema: anthropic.BetaToolInputSchemaParam{Properties: properties, Required: required},
		}})
	}

	return list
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
	spec, found := m.specOf(name)
	if !found {
		return "", false, false
	}
	if spec.Action {
		text, isError = m.actionTool(ctx, c, spec, input)

		return text, isError, true
	}

	command := &Command{Tool: name, Args: []string{string(input)}, Class: ClassRead}
	text, isError = m.options.Toolbox.Call(ctx, c.root, name, input)
	text = cut(redact.Secrets(text), maxToolOutput)
	command.Output = cut(text, maxShownOutput)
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
		return PlanStep{}, fmt.Sprintf("%q is not an action you can propose; it is unknown, only reads, or turned off by the user", cut(name, 60))
	}
	canon, err := canonical(input)
	if err != nil {
		return PlanStep{}, err.Error()
	}

	step := PlanStep{Tool: name, Input: canon, Class: ClassChange, Outward: spec.Outward}
	preview, problem := m.options.Toolbox.Preview(ctx, c.root, name, json.RawMessage(canon))
	switch {
	case problem != nil && !problem.Soft:
		return PlanStep{}, cut(redact.Secrets(problem.Text), 600)
	case problem != nil:
		step.Pending = "Cannot be shown yet, it depends on an earlier step: " + cut(redact.Secrets(problem.Text), 300)
	default:
		step.Title, step.Details = cut(redact.Secrets(preview.Title), 300), preview.Details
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
		case planned.Title != "" && (planned.Title != cut(redact.Secrets(p.Title), 300) || !slices.Equal(planned.Details, p.Details)):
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
	text = cut(redact.Secrets(text), maxToolOutput)
	command.Output = cut(text, maxShownOutput)
	if isError {
		command.ExitCode = 1
	}
	m.emit(Event{Conversation: c.id, Type: EventCommand, Command: command})

	return text, isError
}
