package assistant

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/services"
)

// heavyService is cloudService met Mistral (sleutel en model) voor het zware werk, en een gesprek dat zijn events op een
// kanaal zet.
func heavyService(t *testing.T, api *cloudAPI) (*Service, *previewAPI, chan Event) {
	t.Helper()

	return heavyServiceFor(t, ProviderMistral, "mistral-large-latest", api)
}

// heavyServiceFor is heavyService voor een willekeurige aanbieder in de cloud.
func heavyServiceFor(t *testing.T, provider, model string, api *cloudAPI) (*Service, *previewAPI, chan Event) {
	t.Helper()

	s, claude, _ := cloudServiceFor(t, map[string]string{provider: api.server(t).URL + "/v1"})
	ctx := context.Background()

	if _, err := s.SaveCloudKey(ctx, provider, fakeCloudKey); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveHeavy(ctx, provider, model); err != nil {
		t.Fatal(err)
	}

	events := make(chan Event, 64)
	s.manager = NewManager(Options{
		Runner: s.options.Runner,
		Key:    s.currentKey,
		Model:  s.currentModel,
		Route:  s.heavyLoop,
		Emit:   func(event Event) { events <- event },
	})

	return s, claude, events
}

// lastEvent wacht op het einde van een antwoord: done, stopped of error.
func lastEvent(t *testing.T, events chan Event) Event {
	t.Helper()

	timeout := time.After(10 * time.Second)
	for {
		select {
		case event := <-events:
			if event.Type == EventDone || event.Type == EventStopped || event.Type == EventError {
				return event
			}
		case <-timeout:
			t.Fatal("no end of the answer")
		}
	}
}

func TestSaveHeavyChecksTheChoice(t *testing.T) {
	s, _, _ := cloudService(t, "http://127.0.0.1:1")
	ctx := context.Background()

	for _, bad := range [][2]string{{"nope", "x"}, {ProviderLocal, "qwen"}, {ProviderMistral, ""}, {ProviderMistral, "a\nb"}} {
		if _, err := s.SaveHeavy(ctx, bad[0], bad[1]); code(err) != services.CodeInvalidArgument {
			t.Errorf("SaveHeavy(%q, %q) = %v", bad[0], bad[1], err)
		}
	}

	status, err := s.SaveHeavy(ctx, ProviderMistral, " mistral-large-latest ")
	if err != nil || status.Heavy != (Heavy{Provider: ProviderMistral, Model: "mistral-large-latest"}) {
		t.Fatalf("SaveHeavy = %+v, %v", status.Heavy, err)
	}

	// Terug naar Claude vergeet het model.
	if status, err := s.SaveHeavy(ctx, ProviderClaude, "mistral-large-latest"); err != nil || status.Heavy != (Heavy{Provider: ProviderClaude}) {
		t.Errorf("back to Claude = %+v, %v", status.Heavy, err)
	}
}

func TestHeavyWorkWithoutAKeyOrModelSendsNothing(t *testing.T) {
	s, claude, _ := cloudService(t, "http://127.0.0.1:1")
	ctx := context.Background()
	dir := stagedRepo(t)

	if _, err := s.SaveHeavy(ctx, ProviderMistral, "mistral-large-latest"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.ReviewStaged(ctx, dir); code(err) != CodeCloudSetup || !strings.Contains(err.Error(), "no key") {
		t.Errorf("ReviewStaged = %v", err)
	}
	if _, err := s.PreviewReview(ctx, dir); code(err) != CodeCloudSetup {
		t.Errorf("PreviewReview = %v", err)
	}
	if _, err := s.AskHistory(ctx, dir, "Waarom?"); code(err) != CodeCloudSetup {
		t.Errorf("AskHistory = %v", err)
	}
	if claude.hits != 0 {
		t.Errorf("Claude got %d calls", claude.hits)
	}
}

func TestHeavyWorkGoesToTheChosenCloud(t *testing.T) {
	api := &cloudAPI{reply: `{"summary":"Ziet er goed uit.","findings":[]}`}
	s, claude, _ := heavyService(t, api)
	ctx := context.Background()
	dir := stagedRepo(t)

	// De preview toont de echte bestemming en het model.
	preview, err := s.PreviewReview(ctx, dir)
	if err != nil || preview.Prompt.Provider != ProviderMistral || preview.Prompt.Model != "mistral-large-latest" || !strings.HasPrefix(preview.Prompt.Destination, "127.0.0.1:") {
		t.Fatalf("PreviewReview = %+v, %v", preview.Prompt, err)
	}

	review, err := s.ReviewStaged(ctx, dir)
	if err != nil || review.Summary != "Ziet er goed uit." {
		t.Fatalf("ReviewStaged = %+v, %v", review, err)
	}

	// De geschiedenis: zonder tool-aanroep geen bronnen, maar de vraag ging wel naar Mistral.
	if _, err := s.AskHistory(ctx, dir, "Waarom?"); code(err) != CodeNoSources {
		t.Errorf("AskHistory = %v", err)
	}

	if claude.hits != 0 {
		t.Errorf("Claude got %d calls", claude.hits)
	}
	for _, body := range api.bodies {
		// Wat alleen Claude kent, gaat niet mee: een model zonder redeneren weigert dan de hele aanvraag.
		if strings.Contains(body, "reasoning_effort") || strings.Contains(body, "tool_search") || !strings.Contains(body, `"model":"mistral-large-latest"`) {
			t.Errorf("request = %s", body)
		}
	}
}

func TestAConversationRunsOnTheChosenCloud(t *testing.T) {
	api := &cloudAPI{reply: "Alles staat klaar om te committen."}
	s, claude, events := heavyService(t, api)
	ctx := context.Background()

	// Geen Claude-sleutel nodig.
	s.key = ""

	id := s.manager.Start(stagedRepo(t), Trouble{})
	if err := s.Ask(ctx, id, "Wat staat er klaar?"); err != nil {
		t.Fatal(err)
	}

	if event := lastEvent(t, events); event.Type != EventDone {
		t.Fatalf("event = %+v", event)
	}
	if claude.hits != 0 || len(api.bodies) != 1 || !strings.Contains(api.bodies[0], `"tools"`) {
		t.Errorf("Claude %d, requests %v", claude.hits, api.bodies)
	}

	// Het commandolog zegt waar de ronde heen ging, niet "claude".
	rounds := 0
	for _, entry := range s.options.Runner.Commands().Entries() {
		if entry.Kind == ProviderClaude {
			t.Errorf("a round is logged as Claude: %+v", entry)
		}
		if entry.Kind == ProviderMistral && strings.HasPrefix(entry.Command, "mistral mistral-large-latest @ 127.0.0.1:") {
			rounds++
		}
	}
	if rounds != 1 {
		t.Errorf("%d rounds logged for Mistral", rounds)
	}

	// Een account zonder abonnement: een fout met de naam en de soort, zonder terugval op Claude.
	s.options.CloudBases[ProviderMistral] = api.server402(t).URL + "/v1"
	if err := s.Ask(ctx, id, "En nu?"); err != nil {
		t.Fatal(err)
	}

	event := lastEvent(t, events)
	if event.Type != EventError || event.Problem != ProblemCloud || !strings.HasPrefix(event.Detail, "Mistral: billing: 402") {
		t.Errorf("event = %+v", event)
	}
	if claude.hits != 0 {
		t.Errorf("Claude got %d calls", claude.hits)
	}
}

func TestAConversationWithoutTheCloudSetUpSaysWhat(t *testing.T) {
	s, _, _ := heavyService(t, &cloudAPI{})
	ctx := context.Background()

	delete(s.vault.(*memoryVault).values, cloudKeyName(ProviderMistral))

	id := s.manager.Start(t.TempDir(), Trouble{})
	if err := s.Ask(ctx, id, "Hoi"); code(err) != CodeCloudSetup {
		t.Errorf("Ask = %v", err)
	}
}

// TestAConversationWithToolsRunsOnMistral test de volledige lus voor Mistral (/chat/completions):
// de aanbieder vraagt een tool aan, de app voert die uit, en het resultaat gaat terug in het OpenAI-formaat.
func TestAConversationWithToolsRunsOnMistral(t *testing.T) {
	api := &cloudAPI{responses: []string{
		// Eerste ronde: de aanbieder vraagt de git-tool aan.
		`{"choices":[{"message":{"role":"assistant","content":null,` +
			`"tool_calls":[{"id":"call_1","type":"function",` +
			`"function":{"name":"git","arguments":"{\"args\":[\"status\"],\"purpose\":\"kijken\"}"}}]},` +
			`"finish_reason":"tool_calls"}]}`,
		// Tweede ronde: de aanbieder geeft een eindantwoord.
		`{"choices":[{"message":{"role":"assistant","content":"Er staat niets klaar."},"finish_reason":"stop"}]}`,
	}}
	s, claude, events := heavyServiceFor(t, ProviderMistral, "mistral-large-latest", api)
	ctx := context.Background()

	// Geen Claude-sleutel nodig.
	s.key = ""

	id := s.manager.Start(stagedRepo(t), Trouble{})
	if err := s.Ask(ctx, id, "Wat staat er klaar?"); err != nil {
		t.Fatal(err)
	}

	if event := lastEvent(t, events); event.Type != EventDone {
		t.Fatalf("event = %+v", event)
	}
	if claude.hits != 0 {
		t.Errorf("Claude got %d calls", claude.hits)
	}
	if len(api.bodies) != 2 {
		t.Fatalf("expected 2 requests, got %d: %v", len(api.bodies), api.bodies)
	}

	// De eerste aanvraag heeft de tools in het OpenAI-formaat.
	var first map[string]any
	if err := json.Unmarshal([]byte(api.bodies[0]), &first); err != nil {
		t.Fatal(err)
	}
	if _, ok := first["tools"]; !ok {
		t.Errorf("first request has no tools: %s", api.bodies[0])
	}

	// De tweede aanvraag heeft de tool-uitkomst als bericht met role "tool" en de juiste tool_call_id.
	var second map[string]any
	if err := json.Unmarshal([]byte(api.bodies[1]), &second); err != nil {
		t.Fatal(err)
	}
	messages, _ := second["messages"].([]any)
	var foundToolResult bool
	for _, m := range messages {
		msg, _ := m.(map[string]any)
		if msg["role"] == "tool" && msg["tool_call_id"] == "call_1" {
			foundToolResult = true
			content, _ := msg["content"].(string)
			if !strings.Contains(content, "exit code") {
				t.Errorf("tool result content = %q, want exit code", content)
			}
		}
	}
	if !foundToolResult {
		t.Errorf("no tool result message with tool_call_id call_1 in second request: %s", api.bodies[1])
	}

	// Het commandolog zegt dat beide rondes naar Mistral gingen, niet naar Claude.
	rounds := 0
	for _, entry := range s.options.Runner.Commands().Entries() {
		if entry.Kind == ProviderClaude {
			t.Errorf("a round is logged as Claude: %+v", entry)
		}
		if entry.Kind == ProviderMistral {
			rounds++
		}
	}
	if rounds != 2 {
		t.Errorf("%d rounds logged for Mistral, want 2", rounds)
	}
}

// TestAConversationWithToolsRunsOnOpenAI test de volledige lus voor OpenAI (Responses API):
// de aanbieder vraagt een tool aan als function_call, de app voert die uit, en het resultaat gaat
// terug als function_call_output.
func TestAConversationWithToolsRunsOnOpenAI(t *testing.T) {
	api := &cloudAPI{responses: []string{
		// Eerste ronde: de aanbieder vraagt de git-tool aan als function_call.
		`{"status":"completed","output":[` +
			`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Ik kijk even."}]},` +
			`{"type":"function_call","id":"fc_1","call_id":"call_1","name":"git",` +
			`"arguments":"{\"args\":[\"status\"],\"purpose\":\"kijken\"}"}],` +
			`"usage":{"input_tokens":50,"output_tokens":10}}`,
		// Tweede ronde: de aanbieder geeft een eindantwoord.
		`{"status":"completed","output":[` +
			`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Er staat niets klaar."}]}],` +
			`"usage":{"input_tokens":80,"output_tokens":5}}`,
	}}
	s, claude, events := heavyServiceFor(t, ProviderOpenAI, "gpt-5", api)
	ctx := context.Background()

	// Geen Claude-sleutel nodig.
	s.key = ""

	id := s.manager.Start(stagedRepo(t), Trouble{})
	if err := s.Ask(ctx, id, "Wat staat er klaar?"); err != nil {
		t.Fatal(err)
	}

	if event := lastEvent(t, events); event.Type != EventDone {
		t.Fatalf("event = %+v", event)
	}
	if claude.hits != 0 {
		t.Errorf("Claude got %d calls", claude.hits)
	}
	if len(api.bodies) != 2 {
		t.Fatalf("expected 2 requests, got %d: %v", len(api.bodies), api.bodies)
	}

	// Beide aanvragen gaan naar /v1/responses, niet naar /v1/chat/completions.
	for i, path := range api.paths {
		if path == "/v1/chat/completions" {
			t.Errorf("request %d went to /v1/chat/completions instead of /v1/responses", i)
		}
	}

	// De eerste aanvraag heeft de tools in het Responses-formaat.
	var first map[string]any
	if err := json.Unmarshal([]byte(api.bodies[0]), &first); err != nil {
		t.Fatal(err)
	}
	if _, ok := first["tools"]; !ok {
		t.Errorf("first request has no tools: %s", api.bodies[0])
	}

	// De tweede aanvraag heeft de tool-uitkomst als function_call_output item in de input.
	var second map[string]any
	if err := json.Unmarshal([]byte(api.bodies[1]), &second); err != nil {
		t.Fatal(err)
	}
	input, _ := second["input"].([]any)
	var foundOutput bool
	for _, item := range input {
		it, _ := item.(map[string]any)
		if it["type"] == "function_call_output" && it["call_id"] == "call_1" {
			foundOutput = true
			output, _ := it["output"].(string)
			if !strings.Contains(output, "exit code") {
				t.Errorf("function_call_output output = %q, want exit code", output)
			}
		}
	}
	if !foundOutput {
		t.Errorf("no function_call_output with call_id call_1 in second request input: %s", api.bodies[1])
	}

	// Het commandolog zegt dat beide rondes naar OpenAI gingen, niet naar Claude.
	rounds := 0
	for _, entry := range s.options.Runner.Commands().Entries() {
		if entry.Kind == ProviderClaude {
			t.Errorf("a round is logged as Claude: %+v", entry)
		}
		if entry.Kind == ProviderOpenAI {
			rounds++
		}
	}
	if rounds != 2 {
		t.Errorf("%d rounds logged for OpenAI, want 2", rounds)
	}
}
