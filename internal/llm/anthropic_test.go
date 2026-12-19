package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// fakeAnthropic beantwoordt elke aanroep met de volgende reply en bewaart de verzoeken als JSON.
type fakeAnthropic struct {
	mu       sync.Mutex
	replies  []string
	requests []map[string]any
}

func (f *fakeAnthropic) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(data, &body)

	f.mu.Lock()
	i := len(f.requests)
	f.requests = append(f.requests, body)
	f.mu.Unlock()

	// Een stream heeft een event per regel; een heel antwoord is één regel JSON.
	reply := f.replies[i]
	if !strings.Contains(reply, "\n") {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, reply)

		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	for _, event := range strings.Split(reply, "\n") {
		var head struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal([]byte(event), &head)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", head.Type, event)
	}
}

func newFakeAnthropic(t *testing.T, replies ...string) (*fakeAnthropic, Provider) {
	t.Helper()

	fake := &fakeAnthropic{replies: replies}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	provider, err := New(KindAnthropic, Config{Key: "test-key-not-real", Anthropic: []option.RequestOption{option.WithBaseURL(server.URL), option.WithMaxRetries(0)}})
	if err != nil {
		t.Fatal(err)
	}

	return fake, provider
}

// streamed is een antwoord met een denkblok, tekst en een tool-aanroep, zoals de API het streamt.
var streamed = strings.Join([]string{
	`{"type":"message_start","message":{"id":"msg","type":"message","role":"assistant","model":"claude-opus-5-5","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":100,"output_tokens":1,"cache_read_input_tokens":40,"cache_creation_input_tokens":10}}}`,
	`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`,
	`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Even kijken."}}`,
	`{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"sig"}}`,
	`{"type":"content_block_stop","index":0}`,
	`{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`,
	`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Ik kijk"}}`,
	`{"type":"content_block_stop","index":1}`,
	`{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"tu1","name":"git","input":{}}}`,
	`{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"args\":[\"status\"]}"}}`,
	`{"type":"content_block_stop","index":2}`,
	`{"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":{"output_tokens":7}}`,
	`{"type":"message_stop"}`,
}, "\n")

const whole = `{"id":"msg","type":"message","role":"assistant","model":"claude-haiku-5-5","content":[{"type":"text","text":"Klaar"}],` +
	`"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":1,"output_tokens":1}}`

func TestAnthropicStreamsTextProgressAndToolUse(t *testing.T) {
	fake, provider := newFakeAnthropic(t, streamed, whole)

	var texts, progress []string
	handler := Handler{Text: func(text string) { texts = append(texts, text) }, Progress: func(text string) { progress = append(progress, text) }}
	request := Request{Model: "claude-opus-5-5", System: "sys", MaxTokens: 100, Messages: []Message{UserText("vraag")}, Stream: true, Thinking: ThinkingUpdates}

	response, err := provider.Send(context.Background(), request, handler)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Join(texts, "") != "Ik kijk" || len(progress) != 1 || progress[0] != "Even kijken." {
		t.Errorf("texts %q, progress %q", texts, progress)
	}
	uses := response.Message.ToolUses()
	if response.Stop != StopToolUse || len(uses) != 1 || uses[0].ToolID != "tu1" || uses[0].ToolName != "git" || string(uses[0].Input) != `{"args":["status"]}` {
		t.Errorf("response = %+v", response)
	}
	if response.Usage != (Usage{Input: 100, CacheWrite: 10, CacheRead: 40, Output: 7}) {
		t.Errorf("usage = %+v", response.Usage)
	}

	// Het antwoord gaat ongewijzigd terug, met het denkblok en zijn handtekening.
	request.Messages = append(request.Messages, response.Message, ToolResults(ToolResult("tu1", "clean", false)))
	request.Stream = false
	if _, err := provider.Send(context.Background(), request, Handler{}); err != nil {
		t.Fatal(err)
	}

	messages, _ := fake.requests[1]["messages"].([]any)
	if len(messages) != 3 {
		t.Fatalf("messages = %v", messages)
	}
	assistant, _ := json.Marshal(messages[1])
	if !strings.Contains(string(assistant), `"signature":"sig"`) || !strings.Contains(string(assistant), `"thinking":"Even kijken."`) {
		t.Errorf("assistant message = %s", assistant)
	}
	result, _ := json.Marshal(messages[2])
	if !strings.Contains(string(result), `"tool_use_id":"tu1"`) || !strings.Contains(string(result), `"type":"tool_result"`) {
		t.Errorf("tool result = %s", result)
	}
}

func TestAnthropicRequestCarriesTheFlags(t *testing.T) {
	fake, provider := newFakeAnthropic(t, whole, whole)

	request := Request{
		Model:     "claude-opus-5-5",
		System:    "sys",
		MaxTokens: 100,
		Messages:  []Message{UserText("vraag")},
		Tools: []Tool{
			{Name: "git", Description: "d", Properties: map[string]any{"args": map[string]any{"type": "array"}}, Required: []string{"args"}, Eager: true},
			{Builtin: BuiltinToolSearch},
			{Name: "later", Description: "e", Deferred: true},
		},
		Effort:   EffortHigh,
		Thinking: ThinkingUpdates,
		Cache:    true,
		Fallback: true,
	}
	response, err := provider.Send(context.Background(), request, Handler{})
	if err != nil {
		t.Fatal(err)
	}
	if response.Message.Text() != "Klaar" || response.Stop != StopEnd {
		t.Errorf("response = %+v", response)
	}

	body, _ := json.Marshal(fake.requests[0])
	for _, want := range []string{
		`"cache_control":{"type":"ephemeral"}`,
		`"effort":"high"`,
		`"display":"updates"`,
		`"fallbacks"`,
		`"eager_input_streaming":true`,
		`"defer_loading":true`,
		`"type":"tool_search_tool_bm25_20251119"`,
		`"system":[{"text":"sys","type":"text"}]`,
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("request misses %s: %s", want, body)
		}
	}

	// Zonder vlaggen gaat er ook niets van mee.
	if _, err := provider.Send(context.Background(), Request{Model: "claude-haiku-5-5", MaxTokens: 10, Messages: []Message{UserText("x")}}, Handler{}); err != nil {
		t.Fatal(err)
	}
	body, _ = json.Marshal(fake.requests[1])
	for _, unwanted := range []string{"cache_control", "effort", "thinking", "fallbacks", "tools", "system"} {
		if strings.Contains(string(body), `"`+unwanted+`"`) {
			t.Errorf("plain request has %s: %s", unwanted, body)
		}
	}
}

func TestNewRefusesAnUnknownKind(t *testing.T) {
	if _, err := New("nope", Config{}); !errors.Is(err, ErrUnknownKind) {
		t.Errorf("err = %v", err)
	}
}
