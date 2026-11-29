package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"git-client-mx/internal/assistant"
	"git-client-mx/internal/mcp"
	"git-client-mx/internal/settings"
)

// endpointToolbox geeft de tools van het MCP-endpoint aan de assistent: de leestools altijd, en de acties van de groepen die de
// gebruiker voor de assistent aanzette (settings.Assistant.Actions, los van de groepen voor MCP-clients). De assistent wordt gemaakt
// vóór het endpoint, dus het endpoint komt via een functie; zolang het er niet is, heeft de assistent alleen git.
type endpointToolbox struct {
	endpoint func() *mcp.Endpoint
	actions  func() settings.MCPActions
}

var _ assistant.Toolbox = endpointToolbox{}

func (b endpointToolbox) Tools() []assistant.ToolSpec {
	endpoint := b.endpoint()
	if endpoint == nil {
		return nil
	}

	var specs []assistant.ToolSpec
	for _, tool := range endpoint.ForAssistant() {
		// OpenWorld bij een leestool: wat hij teruggeeft is tekst van anderen (de forge), en een plan daarna krijgt een waarschuwing.
		specs = append(specs, assistant.ToolSpec{Name: tool.Name, Description: tool.Description, Schema: tool.InputSchema, Outward: tool.OpenWorld})
	}
	for _, tool := range endpoint.ActionsForAssistant(b.actions()) {
		specs = append(specs, assistant.ToolSpec{
			Name: tool.Name, Description: tool.Description, Schema: tool.InputSchema,
			Action: true, Destructive: tool.Destructive, Outward: tool.OpenWorld,
		})
	}

	return specs
}

func (b endpointToolbox) Call(ctx context.Context, root, name string, input json.RawMessage) (string, bool) {
	endpoint := b.endpoint()
	if endpoint == nil {
		return "The app is not ready yet.", true
	}

	return endpoint.CallForAssistant(ctx, root, name, input)
}

func (b endpointToolbox) Preview(ctx context.Context, root, name string, input json.RawMessage) (assistant.Preview, *assistant.PreviewProblem) {
	endpoint := b.endpoint()
	if endpoint == nil {
		return assistant.Preview{}, &assistant.PreviewProblem{Text: "The app is not ready yet."}
	}

	request, problem := endpoint.PreviewForAssistant(ctx, root, name, input, b.actions())
	if problem != nil {
		return assistant.Preview{}, &assistant.PreviewProblem{Text: problem.Text, Soft: problem.Soft}
	}

	return assistant.Preview{Title: request.Title, Details: slices.Clone(request.Details), Danger: request.Danger}, nil
}

func (b endpointToolbox) Perform(ctx context.Context, root, name string, input json.RawMessage, confirm func(context.Context, assistant.Preview) (bool, error)) (string, bool) {
	endpoint := b.endpoint()
	if endpoint == nil {
		return "The app is not ready yet.", true
	}

	return endpoint.PerformForAssistant(ctx, root, name, input, b.actions(), func(ctx context.Context, request mcp.ConfirmRequest) (bool, error) {
		return confirm(ctx, assistant.Preview{Title: request.Title, Details: request.Details, Danger: request.Danger})
	})
}

func (b endpointToolbox) Playbooks() []assistant.Playbook {
	endpoint := b.endpoint()
	if endpoint == nil {
		return nil
	}

	var list []assistant.Playbook
	for _, playbook := range endpoint.Playbooks() {
		item := assistant.Playbook{Name: playbook.Name, Description: playbook.Description, Needs: playbook.Needs}
		for _, arg := range playbook.Arguments {
			item.Arguments = append(item.Arguments, assistant.PlaybookArgument{Name: arg.Name, Description: arg.Description, Required: arg.Required})
		}
		list = append(list, item)
	}

	return list
}

func (b endpointToolbox) Playbook(name string, args map[string]string) (string, error) {
	endpoint := b.endpoint()
	if endpoint == nil {
		return "", errors.New("the app is not ready yet")
	}

	return endpoint.Playbook(name, args)
}
