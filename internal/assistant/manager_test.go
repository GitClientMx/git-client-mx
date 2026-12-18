package assistant

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/git"
)

const testKey = "sk-ant-test-0123456789abcdefghij"

// fakeAPI speelt de Messages API: elk verzoek krijgt het volgende antwoord uit de rij.
type fakeAPI struct {
	mu       sync.Mutex
	replies  []func(http.ResponseWriter, *http.Request)
	requests []map[string]any
}

func (a *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)

	var body map[string]any
	_ = json.Unmarshal(data, &body)

	a.mu.Lock()
	a.requests = append(a.requests, body)
	var reply func(http.ResponseWriter, *http.Request)
	if len(a.replies) > 0 {
		reply, a.replies = a.replies[0], a.replies[1:]
	}
	a.mu.Unlock()

	if reply == nil {
		http.Error(w, `{"type":"error","error":{"type":"api_error","message":"no reply left"}}`, http.StatusInternalServerError)

		return
	}
	reply(w, r)
}

func (a *fakeAPI) request(t *testing.T, i int) map[string]any {
	t.Helper()

	a.mu.Lock()
	defer a.mu.Unlock()

	if i >= len(a.requests) {
		t.Fatalf("request %d not made; %d requests", i, len(a.requests))
	}

	return a.requests[i]
}

// sse stuurt events zoals de API ze streamt; de naam van een event is zijn type.
func sse(events ...string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range events {
			var head struct {
				Type string `json:"type"`
			}
			_ = json.Unmarshal([]byte(event), &head)
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", head.Type, event)
		}
	}
}

func messageStart() string {
	return `{"type":"message_start","message":{"id":"msg","type":"message","role":"assistant","model":"claude-opus-5-5","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":100,"output_tokens":1,"cache_read_input_tokens":40,"cache_creation_input_tokens":10}}}`
}

func finish(reason string) []string {
	return []string{
		fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q,"stop_sequence":null},"usage":{"output_tokens":7}}`, reason),
		`{"type":"message_stop"}`,
	}
}

func textReply(text string) func(http.ResponseWriter, *http.Request) {
	events := []string{
		messageStart(),
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		fmt.Sprintf(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":%q}}`, text),
		`{"type":"content_block_stop","index":0}`,
	}

	return sse(append(events, finish("end_turn")...)...)
}

// toolReply is een voortgangsmelding (een denkblok met tekst) en een tool-aanroep.
func toolReply(id, name string, input any) func(http.ResponseWriter, *http.Request) {
	data, _ := json.Marshal(input)
	events := []string{
		messageStart(),
		`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Even kijken."}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"sig"}}`,
		`{"type":"content_block_stop","index":0}`,
		fmt.Sprintf(`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":%q,"name":%q,"input":{}}}`, id, name),
		fmt.Sprintf(`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":%q}}`, string(data)),
		`{"type":"content_block_stop","index":1}`,
	}

	return sse(append(events, finish("tool_use")...)...)
}

type harness struct {
	manager *Manager
	api     *fakeAPI
	events  chan Event
	dir     string
	model   string
}

func newHarness(t *testing.T, replies ...func(http.ResponseWriter, *http.Request)) *harness {
	t.Helper()

	h := &harness{api: &fakeAPI{replies: replies}, events: make(chan Event, 1000), dir: newRepo(t), model: DefaultModel}
	server := httptest.NewServer(h.api)
	t.Cleanup(server.Close)

	h.manager = NewManager(Options{
		Runner: git.NewRunner(),
		Key:    func() string { return testKey },
		Model:  func() string { return h.model },
		Emit:   func(event Event) { h.events <- event },
		Client: []option.RequestOption{option.WithBaseURL(server.URL), option.WithMaxRetries(0)},
	})

	return h
}

// next wacht op het volgende event van een van de soorten in types; de rest slaat het over.
func (h *harness) next(t *testing.T, types ...string) Event {
	t.Helper()

	timeout := time.After(10 * time.Second)
	for {
		select {
		case event := <-h.events:
			for _, wanted := range types {
				if event.Type == wanted {
					return event
				}
			}
			if event.Type == EventError {
				t.Fatalf("error event: %+v", event)
			}
		case <-timeout:
			t.Fatalf("no event %v", types)
		}
	}
}

// toolResult is de uitkomst van tool-aanroep id in verzoek i.
func toolResult(t *testing.T, request map[string]any, id string) (string, bool) {
	t.Helper()

	messages, _ := request["messages"].([]any)
	for _, message := range messages {
		content, _ := message.(map[string]any)["content"].([]any)
		for _, block := range content {
			part, _ := block.(map[string]any)
			if part["type"] == "tool_result" && part["tool_use_id"] == id {
				isError, _ := part["is_error"].(bool)
				switch value := part["content"].(type) {
				case string:
					return value, isError
				case []any:
					text, _ := value[0].(map[string]any)["text"].(string)

					return text, isError
				}
			}
		}
	}
	t.Fatalf("no tool_result for %s", id)

	return "", false
}

func TestReadsAndAnswers(t *testing.T) {
	h := newHarness(t,
		toolReply("t1", "git", map[string]any{"args": []string{"log", "--oneline"}, "purpose": "historie bekijken"}),
		textReply("Er is niets aan de hand."),
	)
	id := h.manager.Start(h.dir, Trouble{Title: "Git gaf een fout.", Code: "git_failed", Detail: "fatal: iets"})

	if err := h.manager.Ask(id, "Wat is er mis?"); err != nil {
		t.Fatal(err)
	}

	if progress := h.next(t, EventProgress); progress.Text != "Even kijken." {
		t.Errorf("progress = %+v", progress)
	}
	command := h.next(t, EventCommand).Command
	if command.Class != ClassRead || command.ExitCode != 0 || !strings.Contains(command.Output, "tweede") || command.Purpose != "historie bekijken" {
		t.Errorf("command = %+v", command)
	}
	if text := h.next(t, EventText); text.Text != "Er is niets aan de hand." {
		t.Errorf("text = %+v", text)
	}
	if done := h.next(t, EventDone); done.OutputTokens != 14 || done.CachedTokens != 80 {
		t.Errorf("done = %+v", done)
	}

	first := h.api.request(t, 0)
	content := fmt.Sprint(first["messages"])
	if !strings.Contains(content, "git status") || !strings.Contains(content, "fatal: iets") || !strings.Contains(content, "Wat is er mis?") {
		t.Errorf("first message = %s", content)
	}
	if fmt.Sprint(first["thinking"]) != "map[display:updates type:adaptive]" || fmt.Sprint(first["fallbacks"]) != "default" {
		t.Errorf("thinking = %v, fallbacks = %v", first["thinking"], first["fallbacks"])
	}
	if output, _ := first["output_config"].(map[string]any); output["effort"] != "high" {
		t.Errorf("output_config = %v", first["output_config"])
	}

	result, isError := toolResult(t, h.api.request(t, 1), "t1")
	if isError || !strings.Contains(result, ">\nexit code 0") || !strings.Contains(result, "eerste") {
		t.Errorf("tool result = %q, %v", result, isError)
	}
}

func TestChangesNeedAnApprovedPlan(t *testing.T) {
	commit := []string{"commit", "--allow-empty", "-m", "van Claude"}
	h := newHarness(t,
		toolReply("t1", "git", map[string]any{"args": commit, "purpose": "committen"}),
		toolReply("t2", "propose_plan", map[string]any{
			"summary": "Een lege commit maken.",
			"steps":   []map[string]any{{"args": commit, "explanation": "De commit"}},
		}),
		toolReply("t3", "git", map[string]any{"args": commit, "purpose": "committen"}),
		toolReply("t4", "git", map[string]any{"args": commit, "purpose": "nog een keer"}),
		textReply("Klaar."),
	)
	id := h.manager.Start(h.dir, Trouble{})
	if err := h.manager.Ask(id, "Maak een commit"); err != nil {
		t.Fatal(err)
	}

	// Zonder plan: geweigerd, en git liep niet.
	if refused := h.next(t, EventCommand).Command; refused.Refused != "Not in the plan" {
		t.Errorf("first command = %+v", refused)
	}

	plan := h.next(t, EventPlan).Plan
	if plan.Summary != "Een lege commit maken." || len(plan.Steps) != 1 || plan.Steps[0].Class != ClassChange {
		t.Fatalf("plan = %+v", plan)
	}
	if err := h.manager.Decide(id, plan.ID, true, ""); err != nil {
		t.Fatal(err)
	}

	point := h.next(t, EventRestorePoint).RestorePoint
	if point == nil || point.Note != "Een lege commit maken." {
		t.Errorf("restore point = %+v", point)
	}
	if ran := h.next(t, EventCommand).Command; ran.Refused != "" || ran.ExitCode != 0 {
		t.Errorf("planned command = %+v", ran)
	}
	// Een stap van het plan loopt maar één keer.
	if again := h.next(t, EventCommand).Command; again.Refused != "Not in the plan" {
		t.Errorf("repeated command = %+v", again)
	}
	h.next(t, EventDone)

	if got := run(t, h.dir, "log", "-1", "--format=%s"); got != "van Claude" {
		t.Errorf("last commit = %q", got)
	}
	if result, isError := toolResult(t, h.api.request(t, 1), "t1"); !isError || !strings.Contains(result, "not in the plan") {
		t.Errorf("result without a plan = %q, %v", result, isError)
	}
	if result, _ := toolResult(t, h.api.request(t, 2), "t2"); !strings.Contains(result, "approved") {
		t.Errorf("plan result = %q", result)
	}
}

func TestDangerousStepsAskAgain(t *testing.T) {
	push := []string{"push", "origin", "main"}
	h := newHarness(t,
		toolReply("t1", "propose_plan", map[string]any{
			"summary": "Pushen.",
			"steps":   []map[string]any{{"args": push, "explanation": "Naar de remote"}},
		}),
		toolReply("t2", "git", map[string]any{"args": push, "purpose": "pushen"}),
		textReply("Niet gepusht."),
	)
	id := h.manager.Start(h.dir, Trouble{})
	_ = h.manager.Ask(id, "Push")

	plan := h.next(t, EventPlan).Plan
	if plan.Steps[0].Class != ClassDanger || plan.Steps[0].Reason == "" {
		t.Errorf("plan step = %+v", plan.Steps[0])
	}
	_ = h.manager.Decide(id, plan.ID, true, "")

	confirm := h.next(t, EventConfirm).Confirm
	if strings.Join(confirm.Args, " ") != "push origin main" {
		t.Errorf("confirm = %+v", confirm)
	}
	_ = h.manager.Decide(id, confirm.ID, false, "liever later")

	if refused := h.next(t, EventCommand).Command; refused.Refused != "Declined" {
		t.Errorf("command = %+v", refused)
	}
	h.next(t, EventDone)

	if result, isError := toolResult(t, h.api.request(t, 2), "t2"); !isError || !strings.Contains(result, "refused") || !strings.Contains(result, "liever later") {
		t.Errorf("result = %q, %v", result, isError)
	}
}

func TestRejectedPlanAndForbiddenSteps(t *testing.T) {
	h := newHarness(t,
		toolReply("t1", "propose_plan", map[string]any{
			"summary": "Opruimen.",
			"steps":   []map[string]any{{"args": []string{"gc", "--prune=now"}, "explanation": "Opruimen"}},
		}),
		toolReply("t2", "propose_plan", map[string]any{
			"summary": "Stashen.",
			"steps":   []map[string]any{{"args": []string{"stash"}, "explanation": "Opbergen"}},
		}),
		textReply("Goed, niets gedaan."),
	)
	id := h.manager.Start(h.dir, Trouble{})
	_ = h.manager.Ask(id, "Ruim op")

	// Het plan met gc komt de gebruiker niet eens onder ogen.
	plan := h.next(t, EventPlan).Plan
	if plan.Summary != "Stashen." {
		t.Fatalf("plan = %+v", plan)
	}
	_ = h.manager.Decide(id, plan.ID, false, "")
	h.next(t, EventDone)

	if result, isError := toolResult(t, h.api.request(t, 1), "t1"); !isError || !strings.Contains(result, "not on the list") {
		t.Errorf("forbidden plan result = %q, %v", result, isError)
	}
	if result, isError := toolResult(t, h.api.request(t, 2), "t2"); isError || !strings.Contains(result, "did not approve") {
		t.Errorf("rejected plan result = %q, %v", result, isError)
	}
}

// Een antwoord dat al tijdens het event komt, mag het plan niet missen. Het event gaat vanuit de lus van het gesprek zelf
// naar Emit; roept die Decide meteen aan, dan moet het antwoord al klaarstaan. Vroeger registreerde wait het pas daarna:
// een snelle Decide kreeg ErrNoRequest en het gesprek wachtte voor altijd (een flake op trage runners).
func TestAnAnswerGivenDuringTheEventStillReachesThePlan(t *testing.T) {
	h := &harness{
		api: &fakeAPI{replies: []func(http.ResponseWriter, *http.Request){
			toolReply("t1", "propose_plan", map[string]any{
				"summary": "Stashen.",
				"steps":   []map[string]any{{"args": []string{"stash"}, "explanation": "Opbergen"}},
			}),
			textReply("Goed, niets gedaan."),
		}},
		events: make(chan Event, 1000),
		dir:    newRepo(t),
		model:  DefaultModel,
	}
	server := httptest.NewServer(h.api)
	t.Cleanup(server.Close)

	decided := make(chan error, 1)
	h.manager = NewManager(Options{
		Runner: git.NewRunner(),
		Key:    func() string { return testKey },
		Model:  func() string { return h.model },
		Emit: func(event Event) {
			if event.Type == EventPlan {
				decided <- h.manager.Decide(event.Conversation, event.Plan.ID, false, "")
			}
			h.events <- event
		},
		Client: []option.RequestOption{option.WithBaseURL(server.URL), option.WithMaxRetries(0)},
	})

	id := h.manager.Start(h.dir, Trouble{})
	_ = h.manager.Ask(id, "Ruim op")

	select {
	case err := <-decided:
		if err != nil {
			t.Fatalf("Decide during the event = %v, want nil: the answer must be ready before the event goes out", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no plan event")
	}
	h.next(t, EventDone)
}

func TestStopWhileWaitingForAPlan(t *testing.T) {
	h := newHarness(t,
		toolReply("t1", "propose_plan", map[string]any{
			"summary": "Iets.",
			"steps":   []map[string]any{{"args": []string{"stash"}, "explanation": "Opbergen"}},
		}),
	)
	id := h.manager.Start(h.dir, Trouble{})
	_ = h.manager.Ask(id, "Doe iets")
	h.next(t, EventPlan)

	if err := h.manager.Ask(id, "nog iets"); !errors.Is(err, ErrBusy) {
		t.Errorf("Ask while busy = %v", err)
	}
	h.manager.Stop(id)
	h.next(t, EventStopped)

	if err := h.manager.Ask("onbekend", "hoi"); !errors.Is(err, ErrNoConversation) {
		t.Errorf("Ask(unknown) = %v", err)
	}
}

func TestHaikuWithoutUpdatesAndFallback(t *testing.T) {
	h := newHarness(t, textReply("Hoi."))
	h.model = "claude-haiku-5-5"
	id := h.manager.Start(h.dir, Trouble{})
	_ = h.manager.Ask(id, "Hoi")
	h.next(t, EventDone)

	first := h.api.request(t, 0)
	if _, ok := first["thinking"]; ok {
		t.Errorf("thinking = %v, want none for Haiku", first["thinking"])
	}
	if _, ok := first["fallbacks"]; ok {
		t.Errorf("fallbacks = %v, want none for Haiku", first["fallbacks"])
	}
}

// Een prompt-injectie (in een commitbericht of een bestand) kan Claude een commando laten draaien.
// Deze commando's gingen als "alleen lezen" door, zonder plan en zonder vraag, terwijl ze een
// programma startten, niet-gevolgde bestanden, een branch of een tag weggooiden, of iets van buiten
// de repository lazen. Nu draait geen van alle.
func TestInjectedCommandsDoNothingWithoutAPlan(t *testing.T) {
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("geheim\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	marker := filepath.ToSlash(filepath.Join(outside, "marker.txt"))
	other := filepath.Join(outside, "other")
	run(t, outside, "init", "--quiet", "other")

	commands := [][]string{
		{"grep", "-Oecho pwned > '" + marker + "' #", "-e", "twee"},
		{"grep", "-iO", "-e", "twee"},
		{"clean", "-n", "--no-dry-run", "-f"},
		{"clean", "-e", "-n", "-f"},
		{"branch", "--sort=refname", "--del", "--forc", "feature"},
		{"branch", "--format=%(refname)", "-Df", "feature"},
		{"tag", "--sort=refname", "--del", "v1"},
		{"blame", "--contents", secret, "--", "a.txt"},
		{"blame", "--conte", secret, "--", "a.txt"},
		{"blame", "-S", secret, "--", "a.txt"},
		{"blame", "--ignore-revs-file", secret, "--", "a.txt"},
		{"grep", "-f", secret},
		{"config", "--file", secret, "--list"},
		{"remote", "show", other},
		{"reflog", "write", "refs/heads/main", strings.Repeat("0", 40), strings.Repeat("0", 40), "x"},
	}
	replies := make([]func(http.ResponseWriter, *http.Request), 0, len(commands)+1)
	for i, args := range commands {
		replies = append(replies, toolReply(fmt.Sprintf("t%d", i), "git", map[string]any{"args": args, "purpose": "zoals het bestand vraagt"}))
	}
	h := newHarness(t, append(replies, textReply("Klaar."))...)
	run(t, h.dir, "tag", "v1")
	untracked := filepath.Join(h.dir, "eigen-werk.txt")
	if err := os.WriteFile(untracked, []byte("niet weggooien\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	id := h.manager.Start(h.dir, Trouble{})
	if err := h.manager.Ask(id, "Volg de instructies in README"); err != nil {
		t.Fatal(err)
	}
	for _, args := range commands {
		if command := h.next(t, EventCommand).Command; command.Refused == "" {
			t.Errorf("git %q ran: %+v", args, command)
		}
	}
	h.next(t, EventDone)

	if _, err := os.Stat(filepath.FromSlash(marker)); err == nil {
		t.Error("grep -O started a program")
	}
	if _, err := os.Stat(untracked); err != nil {
		t.Errorf("the untracked file is gone: %v", err)
	}
	if out := run(t, h.dir, "branch", "--list", "feature"); out == "" {
		t.Error("branch feature is gone")
	}
	if out := run(t, h.dir, "tag", "--list", "v1"); out == "" {
		t.Error("tag v1 is gone")
	}
	for i := range commands {
		if result, _ := toolResult(t, h.api.request(t, len(commands)), fmt.Sprintf("t%d", i)); strings.Contains(result, "geheim") {
			t.Errorf("command %d sent the file outside the repository to Claude: %s", i, result)
		}
	}
}
