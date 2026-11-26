package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

// routeAPI is een nagebootste API die elk verzoek beantwoordt met answer, gestreamd of niet naargelang het verzoek,
// en onthoudt het laatste verzoek en hoeveel er kwamen.
type routeAPI struct {
	answer string
	hits   atomic.Int32
	body   atomic.Value
}

func (a *routeAPI) client(t *testing.T) []option.RequestOption {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)

		var body map[string]any
		_ = json.Unmarshal(data, &body)
		a.body.Store(body)
		a.hits.Add(1)

		if streaming, _ := body["stream"].(bool); streaming {
			textReply(a.answer)(w, r)

			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"id":"msg","type":"message","role":"assistant","model":"claude-haiku-5-5",`+
			`"content":[{"type":"text","text":%q}],"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":1,"output_tokens":1}}`, a.answer)
	}))
	t.Cleanup(server.Close)

	return []option.RequestOption{option.WithBaseURL(server.URL), option.WithMaxRetries(0)}
}

// userText is het bericht zoals de API het laatst kreeg.
func (a *routeAPI) userText() string {
	body, _ := a.body.Load().(map[string]any)
	messages, _ := body["messages"].([]any)
	if len(messages) == 0 {
		return ""
	}
	content, _ := messages[0].(map[string]any)["content"].([]any)
	if len(content) == 0 {
		return ""
	}
	text, _ := content[0].(map[string]any)["text"].(string)

	return text
}

// routeService is een service met een nagebootste API en een repository die om bevestiging vraagt.
func routeService(t *testing.T, answer string) (*Service, *routeAPI, string) {
	t.Helper()

	dir := stagedRepo(t)
	api := &routeAPI{answer: answer}

	s := &Service{options: ServiceOptions{
		Settings: settings.NewStore(filepath.Join(t.TempDir(), "settings.json")),
		Runner:   git.NewRunner(),
		IsOpen:   func(string) bool { return true },
		Client:   api.client(t),
		Lessons:  func(context.Context, string) ([]settings.LessonEvent, error) { return lessonEvents(3), nil },
	}, key: testKey}
	s.manager = NewManager(Options{Runner: s.options.Runner, Key: s.currentKey, Model: s.currentModel, Client: s.options.Client, Approve: s.approve})

	return s, api, dir
}

func claudeEntries(runner *git.Runner) []git.CommandEntry {
	var entries []git.CommandEntry
	for _, entry := range runner.Commands().Entries() {
		if entry.Kind == "claude" {
			entries = append(entries, entry)
		}
	}

	return entries
}

// De instelling is nooit een leugen: met bevestiging vooraf aan weigert elke route die niet via de preview gaat, en
// er gaat niets naar de API.
func TestEveryRouteRefusesWhileConfirming(t *testing.T) {
	s, api, dir := routeService(t, "{}")
	ctx := context.Background()
	// Een commit met wat gestaged is, zonder de index aan te raken: zo is er een echt verschil tussen base en head.
	base := run(t, dir, "rev-parse", "HEAD")
	head := run(t, dir, "commit-tree", run(t, dir, "write-tree"), "-p", base, "-m", "x")
	dossier := services.MergeDossier{Branch: "agent/x", BaseCommit: base, Head: head, Requests: []services.DossierRequest{{Request: "doe iets"}}}

	if err := s.SetConfirmBeforeSending(ctx, dir, true); err != nil {
		t.Fatal(err)
	}

	routes := map[string]func() error{
		"resolution": func() error {
			_, err := s.SuggestResolution(ctx, dir, "a.ini", conflicted, "main", "feature")
			return err
		},
		"review": func() error { _, err := s.ReviewStaged(ctx, dir); return err },
		"branch": func() error {
			_, err := s.ReviewBranch(ctx, dir, dossier.BaseCommit, dossier.Head, "agent/x", nil)
			return err
		},
		"merge":    func() error { _, err := s.WriteMergeMessage(ctx, dir, dossier); return err },
		"scope":    func() error { _, err := s.CheckScope(ctx, dir, dossier); return err },
		"rules":    func() error { _, err := s.SuggestRules(ctx, dir); return err },
		"history":  func() error { _, err := s.AskHistory(ctx, dir, "Waarom?"); return err },
		"handover": func() error { _, err := s.SummarizeHandover(ctx, dir, dir); return err },
		"commit":   func() error { _, err := s.SuggestCommitMessage(ctx, dir); return err },
	}

	for name, route := range routes {
		if got := code(route()); got != CodeConfirmRequired {
			t.Errorf("%s with confirm on = %q, want %q", name, got, CodeConfirmRequired)
		}
	}
	if api.hits.Load() != 0 {
		t.Errorf("the API got %d requests while confirming", api.hits.Load())
	}
}

// Een gesprek dat al loopt als de instelling aan gaat, stuurt zijn volgende ronde niet.
func TestChatStopsWhenTheRoundIsDeclined(t *testing.T) {
	var refuse atomic.Bool
	refuse.Store(true)

	api := &routeAPI{answer: "hallo"}
	events := make(chan Event, 8)
	manager := NewManager(Options{
		Runner: git.NewRunner(),
		Key:    func() string { return testKey },
		Model:  func() string { return DefaultModel },
		Emit:   func(event Event) { events <- event },
		Client: api.client(t),
		Approve: func(context.Context, string, string, Prompt) ([]string, error) {
			if refuse.Load() {
				return nil, ErrDeclined
			}

			return nil, nil
		},
	})

	id := manager.Start(t.TempDir(), Trouble{})
	if err := manager.Ask(id, "Hoi"); err != nil {
		t.Fatal(err)
	}

	event := <-events
	if event.Type != EventError || event.Problem != ProblemDeclined || api.hits.Load() != 0 {
		t.Errorf("event = %+v, hits %d", event, api.hits.Load())
	}
}

// Zonder bevestiging vooraf werken de oude routes gewoon, en elke krijgt een regel in het commandolog met precies
// de tekst die naar de API ging.
func TestRoutesLogWhatTheySend(t *testing.T) {
	ctx := context.Background()

	t.Run("review", func(t *testing.T) {
		s, api, dir := routeService(t, `{"summary":"Ziet er goed uit.","findings":[]}`)

		review, err := s.ReviewStaged(ctx, dir)
		if err != nil || review.Summary != "Ziet er goed uit." {
			t.Fatalf("ReviewStaged = %+v, %v", review, err)
		}

		entries := claudeEntries(s.options.Runner)
		if len(entries) != 1 || !strings.Contains(entries[0].Sent, api.userText()) || strings.Contains(entries[0].Sent, previewToken) {
			t.Errorf("log = %+v, request %q", entries, api.userText())
		}
		if strings.Contains(api.userText(), previewToken) || !strings.Contains(api.userText(), "<redacted>") {
			t.Errorf("the token was not redacted: %s", api.userText())
		}
	})

	t.Run("rules", func(t *testing.T) {
		s, api, dir := routeService(t, `{"rules":[{"rule":"Use the logger.","sources":["e1","e2","e3"]}]}`)

		suggestion, err := s.SuggestRules(ctx, dir)
		if err != nil || len(suggestion.Rules) != 1 {
			t.Fatalf("SuggestRules = %+v, %v", suggestion, err)
		}
		if entries := claudeEntries(s.options.Runner); len(entries) != 1 || !strings.Contains(entries[0].Sent, api.userText()) {
			t.Errorf("log = %+v", entries)
		}
	})

	t.Run("resolution", func(t *testing.T) {
		s, api, dir := routeService(t, `{"blocks":[{"text":"a\n","explanation":"x"},{"text":"b\n","explanation":"y"}]}`)

		blocks, err := s.SuggestResolution(ctx, dir, "a.ini", conflicted, "main", "feature")
		if err != nil || len(blocks) != 2 {
			t.Fatalf("SuggestResolution = %+v, %v", blocks, err)
		}
		if entries := claudeEntries(s.options.Runner); len(entries) != 1 || !strings.Contains(entries[0].Sent, api.userText()) {
			t.Errorf("log = %+v", entries)
		}
	})
}

func TestPreviewReviewThenSend(t *testing.T) {
	s, api, dir := routeService(t, `{"summary":"Klaar.","findings":[]}`)
	ctx := context.Background()

	if err := s.SetConfirmBeforeSending(ctx, dir, true); err != nil {
		t.Fatal(err)
	}

	preview, err := s.PreviewReview(ctx, dir)
	if err != nil || !preview.Confirm || preview.Prompt.Function != "review" || api.hits.Load() != 0 {
		t.Fatalf("PreviewReview = %+v, %v, hits %d", preview, err, api.hits.Load())
	}

	var struck string
	for _, part := range preview.Prompt.Parts {
		if part.Label == "b.txt" {
			struck = part.ID
		}
	}
	if struck == "" {
		t.Fatalf("no part for b.txt in %+v", preview.Prompt.Parts)
	}

	review, err := s.SendReview(ctx, dir, preview.Prompt.ID, []string{struck})
	if err != nil || review.Summary != "Klaar." {
		t.Fatalf("SendReview = %+v, %v", review, err)
	}
	if strings.Contains(api.userText(), "b.txt") || !strings.Contains(api.userText(), "a.txt") {
		t.Errorf("request = %s", api.userText())
	}
	if entries := claudeEntries(s.options.Runner); len(entries) != 1 || strings.Contains(entries[0].Sent, "b.txt") {
		t.Errorf("log = %+v", entries)
	}

	if _, err := s.SendReview(ctx, dir, preview.Prompt.ID, nil); code(err) != CodeNoPreview {
		t.Errorf("SendReview(again) = %v", err)
	}
}

func TestPreviewResolutionKeepsTheFileAndHidesSecrets(t *testing.T) {
	text := "begin\n<<<<<<< main\nsleutel = " + previewToken + "\n=======\nsleutel = nieuw\n>>>>>>> feature\neinde\n"

	s, api, dir := routeService(t, `{"blocks":[{"text":"sleutel = nieuw\n","explanation":"De kant van feature."}]}`)
	ctx := context.Background()

	if err := s.SetConfirmBeforeSending(ctx, dir, true); err != nil {
		t.Fatal(err)
	}

	preview, err := s.PreviewResolution(ctx, dir, "a.ini", text, "main", "feature")
	if err != nil || preview.Prompt.Function != "resolve" {
		t.Fatalf("PreviewResolution = %+v, %v", preview, err)
	}

	whole := preview.Prompt.User(nil)
	if strings.Contains(whole, previewToken) || !strings.Contains(whole, "<redacted>") || !strings.Contains(whole, "Conflict blocks: 1") {
		t.Errorf("preview = %s", whole)
	}

	// Er is geen optioneel stuk: de tekst is één geheel, en gaat dus mee.
	blocks, err := s.SendResolution(ctx, dir, preview.Prompt.ID, nil)
	if err != nil || len(blocks) != 1 || api.userText() != whole {
		t.Fatalf("SendResolution = %+v, %v; request %q", blocks, err, api.userText())
	}

	if _, err := s.PreviewResolution(ctx, dir, "a.ini", "geen conflicten\n", "main", "feature"); code(err) != CodeNoConflicts {
		t.Errorf("PreviewResolution(no conflicts) = %v", err)
	}
}

// Een voorstel dat de plaatsvervanger van een weggepoetst geheim bevat, zou het geheim in het bestand vervangen.
func TestResolutionWithRedactedAnswerIsRefused(t *testing.T) {
	text := "<<<<<<< main\nsleutel = " + previewToken + "\n=======\nsleutel = nieuw\n>>>>>>> feature\n"

	api := &routeAPI{answer: `{"blocks":[{"text":"sleutel = <redacted>\n","explanation":"x"}]}`}
	prompt, err := BuildResolutionPrompt(t.TempDir(), "a.ini", text, "main", "feature", ResolveIntents{}, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := CompleteResolution(context.Background(), nil, prompt, testKey, nil, api.client(t)...); !errors.Is(err, ErrRedactedAnswer) {
		t.Errorf("CompleteResolution = %v", err)
	}
}

func TestPreviewRulesThenSend(t *testing.T) {
	s, api, dir := routeService(t, `{"rules":[{"rule":"Use the logger.","sources":["e1","e2","e3"]}]}`)
	ctx := context.Background()

	preview, err := s.PreviewRules(ctx, dir)
	if err != nil || preview.Prompt.Function != "rules" || api.hits.Load() != 0 {
		t.Fatalf("PreviewRules = %+v, %v", preview, err)
	}
	if strings.Contains(preview.Prompt.User(nil), "ghp_abcdefghijklmnopqrstuvwxyz0123") {
		t.Errorf("the token is in the preview: %s", preview.Prompt.User(nil))
	}

	var groups []string
	for _, part := range preview.Prompt.Parts {
		if part.Optional && strings.HasPrefix(part.ID, "group:") {
			groups = append(groups, part.ID)
		}
	}
	if len(groups) == 0 {
		t.Fatalf("no group parts in %+v", preview.Prompt.Parts)
	}

	if _, err := s.SendRules(ctx, dir, preview.Prompt.ID, groups); code(err) != CodeNothingSelected {
		// Het bestand CLAUDE.md ontbreekt, dus alleen de groepen zijn optioneel: alles doorgestreept is niets om te lezen.
		t.Errorf("SendRules(all struck) = %v", err)
	}

	preview, err = s.PreviewRules(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	suggestion, err := s.SendRules(ctx, dir, preview.Prompt.ID, nil)
	if err != nil || len(suggestion.Rules) != 1 {
		t.Fatalf("SendRules = %+v, %v", suggestion, err)
	}
	if entries := claudeEntries(s.options.Runner); len(entries) != 1 {
		t.Errorf("log = %+v", entries)
	}
}

func TestMergeMessageAndScopeGoThroughTheBuilder(t *testing.T) {
	dir := newRepo(t)
	runner := git.NewRunner()
	ctx := context.Background()
	base := run(t, dir, "rev-parse", "HEAD")
	run(t, dir, "switch", "--quiet", "-c", "agent/drie")
	write(t, dir, "drie\n")
	run(t, dir, "commit", "--quiet", "-am", "Zet a.txt op drie")
	head := run(t, dir, "rev-parse", "HEAD")

	dossier := services.MergeDossier{
		Branch: "agent/drie", Base: "main", BaseCommit: base, Head: head,
		Requests: []services.DossierRequest{{Request: "Laat a.txt tot drie tellen"}},
	}

	prompt, err := BuildMergeMessagePrompt(ctx, runner, dir, dossier)
	if err != nil {
		t.Fatal(err)
	}

	api := &routeAPI{answer: "Merge branch 'agent/drie': drie\n\nDe gebruiker vroeg erom."}
	skip := []string{"changed", "commits"}
	if _, err := CompleteMergeMessage(ctx, runner, prompt, testKey, skip, api.client(t)...); err != nil {
		t.Fatal(err)
	}
	if api.userText() != prompt.User(skip) || strings.Contains(api.userText(), "Changed:") {
		t.Errorf("request = %q", api.userText())
	}

	scope, err := BuildScopePrompt(ctx, runner, dir, dossier, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	if scope.Function != "scope_check" || len(scope.Parts) < 3 {
		t.Errorf("scope prompt = %+v", scope)
	}

	if entries := claudeEntries(runner); len(entries) != 1 || !strings.Contains(entries[0].Command, "merge commit message") {
		t.Errorf("log = %+v", entries)
	}
}
