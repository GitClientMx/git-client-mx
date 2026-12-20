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
	"testing"
	"time"
)

// responsesServer bootst /v1/responses na; bodies zijn de aanvragen, in volgorde.
func responsesServer(t *testing.T, reply func(w http.ResponseWriter, call int)) (Provider, *[]map[string]any) {
	t.Helper()

	var bodies []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer test-key-not-real" {
			http.NotFound(w, r)

			return
		}
		data, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(data, &body)
		bodies = append(bodies, body)
		reply(w, len(bodies))
	}))
	t.Cleanup(server.Close)

	provider, err := New(KindOpenAI, Config{BaseURL: server.URL + "/v1", Key: "test-key-not-real", Timeout: 2 * time.Second, OpenAI: true})
	if err != nil {
		t.Fatal(err)
	}

	return provider, &bodies
}

const reasoningItem = `{"id":"rs_1","type":"reasoning","summary":[],"encrypted_content":"versleuteld-denkwerk"}`

func TestResponsesSendsItsOwnFormatAndReturnsTheReasoning(t *testing.T) {
	provider, bodies := responsesServer(t, func(w http.ResponseWriter, call int) {
		w.Header().Set("Content-Type", "application/json")
		if call == 1 {
			_, _ = fmt.Fprint(w, `{"status":"completed","output":[`+reasoningItem+`,`+
				`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Ik kijk."}]},`+
				`{"type":"function_call","id":"fc_1","call_id":"call_1","name":"git","arguments":"{\"args\":[\"status\"]}"}],`+
				`"usage":{"input_tokens":50,"output_tokens":9,"input_tokens_details":{"cached_tokens":20}}}`)

			return
		}
		_, _ = fmt.Fprint(w, `{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Schoon."}]}]}`)
	})

	tools := []Tool{{Name: "git", Description: "Run git", Properties: map[string]any{"args": map[string]any{"type": "array"}}, Required: []string{"args"}}}
	request := Request{Model: "gpt-x", System: "Je helpt.", Messages: []Message{UserText("Wat is er?")}, Tools: tools, MaxTokens: 900, Effort: EffortHigh}
	first, err := provider.Send(context.Background(), request, Handler{})
	if err != nil {
		t.Fatal(err)
	}

	uses := first.Message.ToolUses()
	if first.Stop != StopToolUse || first.Message.Text() != "Ik kijk." || len(uses) != 1 || uses[0].ToolID != "call_1" || string(uses[0].Input) != `{"args":["status"]}` {
		t.Errorf("first = %+v", first)
	}
	if first.Usage != (Usage{Input: 30, CacheRead: 20, Output: 9}) {
		t.Errorf("usage = %+v", first.Usage)
	}

	sent := (*bodies)[0]
	tool, _ := sent["tools"].([]any)[0].(map[string]any)
	reasoning, _ := sent["reasoning"].(map[string]any)
	if sent["instructions"] != "Je helpt." || sent["store"] != false || sent["max_output_tokens"] != float64(900) || reasoning["effort"] != "high" ||
		tool["type"] != "function" || tool["name"] != "git" || tool["parameters"] == nil || sent["max_tokens"] != nil {
		t.Errorf("first request = %v", sent)
	}
	if include, _ := sent["include"].([]any); len(include) != 1 || include[0] != "reasoning.encrypted_content" {
		t.Errorf("include = %v", sent["include"])
	}

	// De tweede ronde stuurt het antwoord ongewijzigd terug, met het denkwerk, en daarna de uitkomst van de tool.
	request.Messages = append(request.Messages, first.Message, ToolResults(ToolResult("call_1", "nothing to commit", false)))
	if _, err := provider.Send(context.Background(), request, Handler{}); err != nil {
		t.Fatal(err)
	}
	input, _ := json.Marshal((*bodies)[1]["input"])
	want := `[{"content":"Wat is er?","role":"user"},` + `{"encrypted_content":"versleuteld-denkwerk","id":"rs_1","summary":[],"type":"reasoning"},`
	if !strings.HasPrefix(string(input), want) ||
		!strings.Contains(string(input), `{"arguments":"{\"args\":[\"status\"]}","call_id":"call_1","id":"fc_1","name":"git","type":"function_call"}`) ||
		!strings.HasSuffix(string(input), `{"call_id":"call_1","output":"nothing to commit","type":"function_call_output"}]`) {
		t.Errorf("second input = %s", input)
	}
}

func TestResponsesStreamsTheTextAndTakesTheLastEvent(t *testing.T) {
	provider, _ := responsesServer(t, func(w http.ResponseWriter, _ int) {
		sseLines(w,
			`{"type":"response.created","response":{"status":"in_progress","output":[]}}`,
			`{"type":"response.output_text.delta","delta":"Hal"}`,
			`{"type":"response.output_text.delta","delta":"lo"}`,
			`{"type":"response.completed","response":{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Hallo"}]}],`+
				`"usage":{"input_tokens":5,"output_tokens":2}}}`,
		)
	})

	var shown strings.Builder
	response, err := provider.Send(context.Background(), Request{Model: "m", Messages: []Message{UserText("x")}, Stream: true}, Handler{Text: func(s string) { shown.WriteString(s) }})
	if err != nil {
		t.Fatal(err)
	}
	if shown.String() != "Hallo" || response.Message.Text() != "Hallo" || response.Stop != StopEnd || response.Usage.Output != 2 {
		t.Errorf("shown %q, response %+v", shown.String(), response)
	}
}

func TestResponsesSaysWhyItStopped(t *testing.T) {
	cases := map[string]struct {
		body string
		stop StopReason
		fail string
	}{
		"afgekapt": {body: `{"type":"response.incomplete","response":{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[]}}`, stop: StopMaxTokens},
		"geweigerd": {body: `{"type":"response.completed","response":{"status":"completed","output":[` +
			`{"type":"message","role":"assistant","content":[{"type":"refusal","refusal":"Dat doe ik niet."}]}]}}`, stop: StopRefusal},
		"mislukt":      {body: `{"type":"response.failed","response":{"status":"failed","error":{"code":"server_error","message":"Er ging iets mis."},"output":[]}}`, fail: "server_error Er ging iets mis."},
		"fout":         {body: `{"type":"error","code":"rate_limit_exceeded","message":"Te snel."}`, fail: "rate_limit_exceeded Te snel."},
		"afgebroken":   {body: `{"type":"response.output_text.delta","delta":"Half"}`, fail: "the answer stopped before it was complete"},
		"zonder tekst": {body: `{"type":"response.completed","response":{"status":"completed","output":[` + reasoningItem + `]}}`, fail: "the answer has no text"},
	}

	for name, c := range cases {
		provider, _ := responsesServer(t, func(w http.ResponseWriter, _ int) {
			sseLines(w, c.body)
		})
		response, err := provider.Send(context.Background(), Request{Model: "m", Messages: []Message{UserText("x")}, Stream: true}, Handler{})
		if c.fail != "" {
			if endpoint, ok := errors.AsType[EndpointError](err); !ok || endpoint.Detail != c.fail {
				t.Errorf("%s: err = %v", name, err)
			}

			continue
		}
		if err != nil || response.Stop != c.stop {
			t.Errorf("%s: response %+v, err %v", name, response, err)
		}
	}
}

func TestOnlyOpenAIGetsTheResponsesAPI(t *testing.T) {
	// Mistral, Gemini en lokale servers blijven op /chat/completions; openAIServer kent /v1/responses niet.
	server, body, _ := openAIServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
	})
	provider, err := New(KindOpenAI, Config{BaseURL: server.URL + "/v1", Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Send(context.Background(), Request{Model: "m", Messages: []Message{UserText("x")}, MaxTokens: 50}, Handler{}); err != nil {
		t.Fatal(err)
	}
	if (*body)["max_tokens"] != float64(50) || (*body)["store"] != nil {
		t.Errorf("body = %v", *body)
	}
}
