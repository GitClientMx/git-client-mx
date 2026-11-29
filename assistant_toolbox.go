package main

import (
	"context"
	"encoding/json"

	"git-client-mx/internal/assistant"
	"git-client-mx/internal/mcp"
)

// endpointToolbox geeft de leestools van het MCP-endpoint aan de assistent. De assistent wordt gemaakt vóór het endpoint,
// dus het endpoint komt via een functie; zolang het er niet is, heeft de assistent alleen git.
type endpointToolbox struct {
	endpoint func() *mcp.Endpoint
}

var _ assistant.Toolbox = endpointToolbox{}

func (b endpointToolbox) Tools() []assistant.ToolSpec {
	endpoint := b.endpoint()
	if endpoint == nil {
		return nil
	}

	tools := endpoint.ForAssistant()
	specs := make([]assistant.ToolSpec, 0, len(tools))
	for _, tool := range tools {
		specs = append(specs, assistant.ToolSpec{Name: tool.Name, Description: tool.Description, Schema: tool.InputSchema})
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
