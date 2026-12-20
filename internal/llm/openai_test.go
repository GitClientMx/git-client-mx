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

// fakeKey is een nepsleutel; hij mag nooit in een fout terechtkomen.
const fakeKey = "fake-endpoint-key-for-tests"

// openAIServer bootst een OpenAI-compatibel eindpunt na en bewaart het laatste verzoek.
func openAIServer(t *testing.T, reply func(w http.ResponseWriter, r *http.Request)) (*httptest.Server, *map[string]any, *http.Header) {
	t.Helper()

	var (
		body   map[string]any
		header http.Header
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)

			return
		}
		header = r.Header.Clone()
		data, _ := io.ReadAll(r.Body)
		body = nil
		_ = json.Unmarshal(data, &body)
		reply(w, r)
	}))
	t.Cleanup(server.Close)

	return server, &body, &header
}

func openAIProviderFor(t *testing.T, server *httptest.Server, key string) Provider {
	t.Helper()

	provider, err := New(KindOpenAI, Config{BaseURL: server.URL + "/v1/", Key: key, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}

	return provider
}

func sseLines(w http.ResponseWriter, chunks ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, chunk := range chunks {
		_, _ = fmt.Fprintf(w, "data: %s\n\n", chunk)
	}
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
}

func TestOpenAISendsToolsAndHistoryInItsOwnFormat(t *testing.T) {
	server, body, header := openAIServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"Klaar"},"finish_reason":"stop"}],`+
			`"usage":{"prompt_tokens":50,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":20}}}`)
	})
	provider := openAIProviderFor(t, server, fakeKey)

	call := Message{Role: RoleAssistant, Blocks: []Block{
		{Type: BlockText, Text: "Even kijken."},
		{Type: BlockToolUse, ToolID: "c1", ToolName: "git", Input: json.RawMessage(`{"args":["status"]}`)},
	}}
	request := Request{
		Model:     "mistral-large-latest",
		System:    "sys",
		MaxTokens: 100,
		Effort:    EffortHigh,
		Messages:  []Message{UserText("vraag"), call, ToolResults(ToolResult("c1", "fout", true))},
		Tools: []Tool{
			{Name: "git", Description: "d", Properties: map[string]any{"args": map[string]any{"type": "array"}}, Required: []string{"args"}},
			{Builtin: BuiltinToolSearch},
		},
	}

	response, err := provider.Send(context.Background(), request, Handler{})
	if err != nil {
		t.Fatal(err)
	}
	if response.Message.Text() != "Klaar" || response.Stop != StopEnd || response.Usage != (Usage{Input: 30, CacheRead: 20, Output: 5}) {
		t.Errorf("response = %+v", response)
	}
	if got := header.Get("Authorization"); got != "Bearer "+fakeKey {
		t.Errorf("Authorization = %q", got)
	}

	sent, _ := json.Marshal(*body)
	for _, want := range []string{
		`{"content":"sys","role":"system"}`,
		`{"content":"vraag","role":"user"}`,
		`"tool_calls":[{"function":{"arguments":"{\"args\":[\"status\"]}","name":"git"},"id":"c1","type":"function"}]`,
		`{"content":"Error: fout","role":"tool","tool_call_id":"c1"}`,
		`"tools":[{"function":{"description":"d","name":"git","parameters":{"properties":{"args":{"type":"array"}},"required":["args"],"type":"object"}},"type":"function"}]`,
		`"reasoning_effort":"high"`,
		`"max_tokens":100`,
	} {
		if !strings.Contains(string(sent), want) {
			t.Errorf("request misses %s:\n%s", want, sent)
		}
	}
}

func TestOpenAIStreamsTextAndAssemblesToolCalls(t *testing.T) {
	server, _, _ := openAIServer(t, func(w http.ResponseWriter, _ *http.Request) {
		sseLines(w,
			`{"choices":[{"delta":{"role":"assistant","content":"Ik <thi"}}]}`,
			`{"choices":[{"delta":{"content":"nk>hm</think>kijk"}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"git","arguments":"{\"ar"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":1,"id":"c2","type":"function","function":{"name":"who_edits","arguments":"{}"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"gs\":[\"log\"]}"}}]}}]}`,
			`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":3}}`,
		)
	})
	provider := openAIProviderFor(t, server, "")

	var shown strings.Builder
	response, err := provider.Send(context.Background(), Request{Model: "m", Messages: []Message{UserText("x")}, Stream: true},
		Handler{Text: func(text string) { shown.WriteString(text) }})
	if err != nil {
		t.Fatal(err)
	}

	if shown.String() != "Ik kijk" || response.Message.Text() != "Ik kijk" {
		t.Errorf("shown %q, text %q", shown.String(), response.Message.Text())
	}
	uses := response.Message.ToolUses()
	if response.Stop != StopToolUse || len(uses) != 2 || uses[0].ToolID != "c1" || string(uses[0].Input) != `{"args":["log"]}` || uses[1].ToolName != "who_edits" {
		t.Errorf("response = %+v", response)
	}
	if response.Usage != (Usage{Input: 10, Output: 3}) {
		t.Errorf("usage = %+v", response.Usage)
	}
}

// Een redenerend model van Mistral geeft content als lijst stukken: denkstukken komen nooit in het antwoord, gestreamd of niet.
func TestOpenAIReadsContentAsChunksWithoutTheThinking(t *testing.T) {
	thinking := `{"type":"thinking","thinking":[{"type":"text","text":"eerst nadenken"}]}`

	t.Run("whole", func(t *testing.T) {
		server, _, _ := openAIServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":[%s,{"type":"text","text":"Hallo"},{"type":"image_url"}]},"finish_reason":"stop"}]}`, thinking)
		})

		response, err := openAIProviderFor(t, server, "").Send(context.Background(), Request{Model: "m", Messages: []Message{UserText("x")}}, Handler{})
		if err != nil || response.Message.Text() != "Hallo" || response.Stop != StopEnd {
			t.Errorf("response = %+v, %v", response, err)
		}
	})

	t.Run("stream", func(t *testing.T) {
		server, _, _ := openAIServer(t, func(w http.ResponseWriter, _ *http.Request) {
			sseLines(w,
				`{"choices":[{"delta":{"role":"assistant","content":""}}]}`,
				`{"choices":[{"delta":{"content":[`+thinking+`]}}]}`,
				`{"choices":[{"delta":{"content":[{"type":"thinking","thinking":"nog even"}]}}]}`,
				`{"choices":[{"delta":{"content":[{"type":"text","text":"Hal"}]}}]}`,
				`{"choices":[{"delta":{"content":"lo"},"finish_reason":"stop"}]}`,
			)
		})

		var shown strings.Builder
		response, err := openAIProviderFor(t, server, "").Send(context.Background(), Request{Model: "m", Messages: []Message{UserText("x")}, Stream: true},
			Handler{Text: func(text string) { shown.WriteString(text) }})
		if err != nil || shown.String() != "Hallo" || response.Message.Text() != "Hallo" {
			t.Errorf("shown %q, response %+v, %v", shown.String(), response, err)
		}
	})
}

// Afgekapte invoer van een tool-aanroep komt als JSON-tekst terug, zodat de aanroeper hem weigert.
func TestOpenAIToolCallsCountWithoutToolCallsReason(t *testing.T) {
	// Tool-aanroepen met finish_reason "stop", of zonder finish_reason, zijn toch tool-gebruik: anders voert niemand ze uit.
	plain, _, _ := openAIServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"",`+
			`"tool_calls":[{"id":"c1","type":"function","function":{"name":"git","arguments":"{}"}}]},"finish_reason":"stop"}]}`)
	})
	streamed, _, _ := openAIServer(t, func(w http.ResponseWriter, _ *http.Request) {
		sseLines(w, `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"git","arguments":"{}"}}]}}]}`)
	})

	for name, server := range map[string]*httptest.Server{"plain": plain, "streamed": streamed} {
		response, err := openAIProviderFor(t, server, "").Send(context.Background(),
			Request{Model: "m", Messages: []Message{UserText("x")}, Stream: name == "streamed"}, Handler{})
		if err != nil {
			t.Fatal(err)
		}
		if response.Stop != StopToolUse || len(response.Message.ToolUses()) != 1 {
			t.Errorf("%s: response = %+v", name, response)
		}
	}
}

func TestOpenAINamesTheLimitPerProvider(t *testing.T) {
	// OpenAI zelf wil max_completion_tokens (zijn redenerende modellen weigeren max_tokens) en stream_options voor het
	// tokengebruik; de rest kent alleen max_tokens en krijgt geen veld dat hij misschien weigert.
	server, body, _ := openAIServer(t, func(w http.ResponseWriter, _ *http.Request) {
		sseLines(w, `{"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`, `{"choices":[],"usage":{"prompt_tokens":7,"completion_tokens":2}}`)
	})

	for _, openAI := range []bool{false, true} {
		provider, err := New(KindOpenAI, Config{BaseURL: server.URL + "/v1", Timeout: 2 * time.Second, OpenAI: openAI})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := provider.Send(context.Background(), Request{Model: "m", Messages: []Message{UserText("x")}, MaxTokens: 500, Stream: true}, Handler{}); err != nil {
			t.Fatal(err)
		}
		sent, other := "max_tokens", "max_completion_tokens"
		if openAI {
			sent, other = other, sent
		}
		options, _ := (*body)["stream_options"].(map[string]any)
		if (*body)[sent] != float64(500) || (*body)[other] != nil || (options["include_usage"] == true) != openAI {
			t.Errorf("openAI %v: body = %v", openAI, *body)
		}
	}
}

func TestOpenAIEmptyCreditIsBilling(t *testing.T) {
	// OpenAI zegt een leeg tegoed met 429 en insufficient_quota; de melding komt zonder JSON in de fout.
	server, _, _ := openAIServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = fmt.Fprint(w, `{"error":{"message":"You have no credits remaining.","type":"insufficient_quota","code":"insufficient_quota"}}`)
	})

	_, err := openAIProviderFor(t, server, "").Send(context.Background(), Request{Model: "m", Messages: []Message{UserText("x")}}, Handler{})
	endpoint, ok := errors.AsType[EndpointError](err)
	if !ok || endpoint.Kind != EndpointBilling || endpoint.Status != http.StatusTooManyRequests || endpoint.Detail != "429 You have no credits remaining." {
		t.Errorf("err = %#v", err)
	}

	// Een gewone 429 (te veel verzoeken) blijft een statusfout, ook met de melding uit de JSON.
	limited, _, _ := openAIServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = fmt.Fprint(w, `{"error":{"message":"Rate limit reached.","type":"requests","code":"rate_limit_exceeded"}}`)
	})
	_, err = openAIProviderFor(t, limited, "").Send(context.Background(), Request{Model: "m", Messages: []Message{UserText("x")}}, Handler{})
	if endpoint, ok := errors.AsType[EndpointError](err); !ok || endpoint.Kind != EndpointStatus || endpoint.Detail != "429 Rate limit reached." {
		t.Errorf("rate limit err = %#v", err)
	}
}

func TestOpenAIBrokenToolInputStaysValidJSON(t *testing.T) {
	server, _, _ := openAIServer(t, func(w http.ResponseWriter, _ *http.Request) {
		sseLines(w,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"git","arguments":"{\"args\":[\"pu"}}]}}]}`,
			`{"choices":[{"delta":{},"finish_reason":"length"}]}`,
		)
	})

	response, err := openAIProviderFor(t, server, "").Send(context.Background(), Request{Model: "m", Messages: []Message{UserText("x")}, Stream: true}, Handler{})
	if err != nil {
		t.Fatal(err)
	}
	uses := response.Message.ToolUses()
	if response.Stop != StopMaxTokens || len(uses) != 1 || !json.Valid(uses[0].Input) || string(uses[0].Input) != `"{\"args\":[\"pu"` {
		t.Errorf("response = %+v", response)
	}
}

func TestOpenAIErrorsNeverShowTheKey(t *testing.T) {
	cases := []struct {
		name   string
		reply  func(w http.ResponseWriter, r *http.Request)
		kind   string
		status int
	}{
		{"status", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "bad key "+fakeKey, http.StatusUnauthorized)
		}, EndpointStatus, http.StatusUnauthorized},
		{"redirect", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://elders.example/", http.StatusFound)
		}, EndpointRedirect, http.StatusFound},
		{"not json", func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, "<html>") }, EndpointInvalid, 0},
		{"no text", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"<think>alleen denken</think>"},"finish_reason":"stop"}]}`)
		}, EndpointInvalid, 0},
		{"broken stream", func(w http.ResponseWriter, _ *http.Request) { sseLines(w, "not json") }, EndpointInvalid, 0},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			server, _, _ := openAIServer(t, c.reply)
			_, err := openAIProviderFor(t, server, fakeKey).Send(context.Background(), Request{Model: "m", Messages: []Message{UserText("x")}, Stream: c.name == "broken stream"}, Handler{})

			var endpoint EndpointError
			if !errors.As(err, &endpoint) || endpoint.Kind != c.kind || endpoint.Status != c.status {
				t.Fatalf("err = %#v", err)
			}
			if strings.Contains(err.Error(), fakeKey) {
				t.Errorf("the key is in the error: %v", err)
			}
		})
	}
}

func TestOpenAITimesOut(t *testing.T) {
	server, _, _ := openAIServer(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })

	provider, err := New(KindOpenAI, Config{BaseURL: server.URL + "/v1", Timeout: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}

	_, err = provider.Send(context.Background(), Request{Model: "m", Messages: []Message{UserText("x")}}, Handler{})
	var endpoint EndpointError
	if !errors.As(err, &endpoint) || endpoint.Kind != EndpointTimeout {
		t.Errorf("err = %v", err)
	}
}

func TestThinkFilterHidesThinkingAcrossChunks(t *testing.T) {
	var filter thinkFilter

	var shown strings.Builder
	for _, chunk := range []string{"Hal", "lo <thi", "nk>stil", " denken</th", "ink> wereld", " <"} {
		shown.WriteString(filter.feed(chunk))
	}
	shown.WriteString(filter.flush())

	if shown.String() != "Hallo  wereld <" {
		t.Errorf("shown = %q", shown.String())
	}
}
