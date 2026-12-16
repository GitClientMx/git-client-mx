package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// blockingTools is een Toolset waarvan elke aanroep blijft hangen tot release sluit; "wait" is een tool die met opzet wacht.
type blockingTools struct {
	entered chan string
	release chan struct{}
}

func (b *blockingTools) List() []Tool { return []Tool{{Name: "work"}, {Name: "wait", Waits: true}} }

func (b *blockingTools) Has(string) bool { return true }

func (b *blockingTools) Call(_ context.Context, _, name string, _ json.RawMessage) (string, bool) {
	b.entered <- name
	<-b.release

	return "ok", false
}

// callTool roept name aan en geeft de tekst van het antwoord.
func callTool(t *testing.T, p *Protocol, name string) string {
	t.Helper()

	reply := handle(t, p, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`","arguments":{}}}`)
	result, _ := reply["result"].(map[string]any)
	content, _ := result["content"].([]any)
	if len(content) == 0 {
		// Geen Fatal: de test roept dit ook vanuit een goroutine aan.
		t.Errorf("tools/call %s = %v", name, reply)

		return ""
	}
	first, _ := content[0].(map[string]any)
	text, _ := first["text"].(string)

	return text
}

func TestWaitingCallsDoNotTakeThePlacesOfOtherCalls(t *testing.T) {
	t.Parallel()

	tools := &blockingTools{entered: make(chan string), release: make(chan struct{})}
	p := NewProtocol(tools, "test", nil)

	done := make(chan string)
	start := func(name string, count int) {
		for range count {
			go func() { done <- callTool(t, p, name) }()
			<-tools.entered
		}
	}

	// Zoveel agents wachten op de merge-wachtrij als er plekken voor gewone aanroepen zijn, en nog een paar.
	start("wait", maxWaiting)
	if text := callTool(t, p, "wait"); !strings.Contains(text, "Too many calls") {
		t.Errorf("a waiting call past the limit = %q", text)
	}

	// Een gewone aanroep komt er nog gewoon door, tot zijn eigen grens.
	start("work", maxInFlight)
	if text := callTool(t, p, "work"); !strings.Contains(text, "Too many calls") {
		t.Errorf("a call past the limit = %q", text)
	}

	close(tools.release)
	for range maxWaiting + maxInFlight {
		if text := <-done; text != "ok" {
			t.Errorf("a call within the limit = %q", text)
		}
	}
}
