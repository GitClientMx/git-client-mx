package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// readProbe leest mcp-clients.json.
func readProbe(t *testing.T, path string) ([]ProbeShape, string) {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var shapes []ProbeShape
	if err := json.Unmarshal(data, &shapes); err != nil {
		t.Fatalf("mcp-clients.json is geen lijst: %v\n%s", err, data)
	}

	return shapes, string(data)
}

func findShape(shapes []ProbeShape, method string) (ProbeShape, bool) {
	for _, shape := range shapes {
		if shape.Method == method {
			return shape, true
		}
	}

	return ProbeShape{}, false
}

// Wat een client bij initialize over zichzelf zegt, komt in het bestand; de argumenten van een tool en het token niet.
func TestProbeRecordsInitializeAndNotArguments(t *testing.T) {
	env := newStreamEnv(t)
	path := filepath.Join(t.TempDir(), "mcp-clients.json")
	env.server.ProbeTo(path)

	response, body := env.post(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25",`+
		`"capabilities":{"elicitation": {"form": {}}, "roots":{}},"clientInfo":{"name":"claude-ai","version":"0.1.0"}}}`, "")
	session := response.Header.Get("Mcp-Session-Id")
	if session == "" {
		t.Fatalf("geen sessie: %s", body)
	}
	env.post(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_status","arguments":{"secret-argument":"do-not-store"}}}`, session)

	shapes, raw := readProbe(t, path)
	initialize, ok := findShape(shapes, "initialize")
	if !ok {
		t.Fatalf("geen initialize in %s", raw)
	}
	if initialize.Client != "claude-ai" || initialize.ClientVersion != "0.1.0" || initialize.ProtocolVersion != "2025-11-25" {
		t.Errorf("initialize = %+v", initialize)
	}
	if initialize.Capabilities != `{"elicitation":{"form":{}},"roots":{}}` {
		t.Errorf("capabilities = %q", initialize.Capabilities)
	}

	call, ok := findShape(shapes, "tools/call")
	if !ok || call.Client != "claude-ai" || !call.HasSession {
		t.Errorf("tools/call = %+v (gevonden: %v)", call, ok)
	}
	if strings.Contains(raw, "do-not-store") || strings.Contains(raw, env.secret()) {
		t.Errorf("argumenten of token in het bestand:\n%s", raw)
	}
}

// Een verzoek zoals 2026-07-28 het stuurt: versie, client en capabilities in _meta, en de koppen erbij. Het endpoint kent die versie
// (nog) niet en weigert het met 400; de proef legt het toch vast, met die status.
func TestProbeRecordsModernMeta(t *testing.T) {
	env := newStreamEnv(t)
	path := filepath.Join(t.TempDir(), "mcp-clients.json")
	env.server.ProbeTo(path)

	request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, env.listener.URL+Path, strings.NewReader(
		`{"jsonrpc":"2.0","id":"discover-1","method":"server/discover","params":{"_meta":{`+
			`"io.modelcontextprotocol/protocolVersion":"2026-07-28",`+
			`"io.modelcontextprotocol/clientInfo":{"name":"ExampleClient","version":"1.0.0"},`+
			`"io.modelcontextprotocol/clientCapabilities":{"elicitation":{}}}}}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Authorization", "Bearer "+env.secret())
	request.Header.Set("MCP-Protocol-Version", "2026-07-28")
	request.Header.Set("Mcp-Method", "server/discover")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Errorf("status %d, want 400 voor een onbekende protocolversie", response.StatusCode)
	}

	shapes, raw := readProbe(t, path)
	discover, ok := findShape(shapes, "server/discover")
	if !ok {
		t.Fatalf("geen server/discover in %s", raw)
	}
	want := ProbeShape{
		FirstSeen: discover.FirstSeen, HTTPMethod: http.MethodPost, Method: "server/discover", Client: "ExampleClient", ClientVersion: "1.0.0",
		ProtocolVersion: "2026-07-28", HeaderProtocolVersion: "2026-07-28", HeaderMethod: "server/discover",
		Accept: "application/json, text/event-stream", Capabilities: `{"elicitation":{}}`, Refused: http.StatusBadRequest,
	}
	if discover != want {
		t.Errorf("server/discover =\n%+v\nwant\n%+v", discover, want)
	}
}

// Dezelfde vorm twee keer is één regel; een antwoord van de client heet (response); boven het maximum gaat de oudste eruit.
func TestProbeKeepsDistinctShapesUpToTheLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp-clients.json")
	clock := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	p := newProbe(path, func() time.Time {
		clock = clock.Add(time.Second)

		return clock
	})
	post := func(body string) {
		request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://127.0.0.1/mcp", strings.NewReader(body))
		p.Record(request, []byte(body), "", 0)
	}

	post(`{"jsonrpc":"2.0","id":7,"result":{"action":"accept"}}`)
	post(`{"jsonrpc":"2.0","id":8,"result":{"action":"decline"}}`)
	if shapes, raw := readProbe(t, path); len(shapes) != 1 || shapes[0].Method != "(response)" {
		t.Fatalf("twee antwoorden van dezelfde vorm: %s", raw)
	}

	for i := range maxProbeShapes + 5 {
		post(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"m%d"}`, i))
	}
	shapes, raw := readProbe(t, path)
	if len(shapes) != maxProbeShapes {
		t.Fatalf("%d vormen, want %d", len(shapes), maxProbeShapes)
	}
	if shapes[0].Method != fmt.Sprintf("m%d", maxProbeShapes+4) {
		t.Errorf("de nieuwste niet eerst: %s", raw[:200])
	}
	if _, ok := findShape(shapes, "(response)"); ok {
		t.Error("de oudste vorm bleef staan")
	}
}

// Zonder ProbeTo legt de server niets vast.
func TestProbeOffWithoutPath(t *testing.T) {
	var p *probe
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://127.0.0.1/mcp", nil)
	p.Record(request, []byte(`{"jsonrpc":"2.0","id":1,"method":"ping"}`), "", 0)
}
