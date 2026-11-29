package assistant

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"git-client-mx/internal/redact"
)

// De gereedschapskist: de leestools van de app (die van het MCP-endpoint) naast `git` en `propose_plan`.
// assistant kan mcp niet importeren (mcp haalt services binnen, en die importeert assistant); main.go
// geeft daarom een Toolbox, en dit bestand kent alleen de interface.

// ToolSpec is een tool van de app zoals Claude hem ziet.
type ToolSpec struct {
	Name        string
	Description string
	// Schema is het JSON Schema van de invoer (een object).
	Schema map[string]any
}

// Toolbox zijn de tools van de app die de assistent aan Claude aanbiedt. Alleen lezen: een wijziging loopt
// via het plan (fase 2), niet hierdoor.
type Toolbox interface {
	// Tools zijn de tools, in een vaste volgorde.
	Tools() []ToolSpec
	// Call voert een tool uit in de repository root. De tekst gaat naar Claude; isError zegt of het mislukte.
	Call(ctx context.Context, root, name string, input json.RawMessage) (text string, isError bool)
}

// toolNames zijn de namen van de ingebouwde tools; een tool van de app met dezelfde naam valt weg.
var toolNames = []string{"git", "propose_plan"}

// tools zijn alle tools voor Claude, in een vaste volgorde: de ingebouwde, dan die van de app op naam. Een
// vaste lijst houdt de cache van de prompt heel van ronde tot ronde.
func (m *Manager) tools() []anthropic.BetaToolUnionParam {
	list := slices.Clone(toolDefinitions)
	if m.options.Toolbox == nil {
		return list
	}

	specs := slices.Clone(m.options.Toolbox.Tools())
	slices.SortFunc(specs, func(a, b ToolSpec) int { return strings.Compare(a.Name, b.Name) })

	for _, spec := range specs {
		if spec.Name == "" || slices.Contains(toolNames, spec.Name) {
			continue
		}

		properties, _ := spec.Schema["properties"].(map[string]any)
		required, _ := spec.Schema["required"].([]string)
		list = append(list, anthropic.BetaToolUnionParam{OfTool: &anthropic.BetaToolParam{
			Name:        spec.Name,
			Description: anthropic.String(spec.Description),
			InputSchema: anthropic.BetaToolInputSchemaParam{Properties: properties, Required: required},
		}})
	}

	return list
}

// appTool voert een tool van de app uit; ok is false als de Toolbox hem niet aanbiedt. Wat terugkomt gaat naar Claude en
// het paneel, na het weghalen van wachtwoorden en tokens: de tools redigeren zelf ook, maar dit is de laatste poort.
func (m *Manager) appTool(ctx context.Context, c *conversation, name string, input json.RawMessage) (text string, isError, ok bool) {
	if m.options.Toolbox == nil || slices.Contains(toolNames, name) {
		return "", false, false
	}
	if !slices.ContainsFunc(m.options.Toolbox.Tools(), func(spec ToolSpec) bool { return spec.Name == name }) {
		return "", false, false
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
