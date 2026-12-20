package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

// chatRequest is het verzoek zoals het eindpunt het kreeg.
type chatRequest struct {
	Model    string `json:"model"`
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
	Stream bool `json:"stream"`
}

// localAPI bootst een lokaal eindpunt na dat het OpenAI-formaat spreekt; nooit een echt model.
type localAPI struct {
	hits    atomic.Int32
	request chatRequest
	header  http.Header
	path    string
	reply   func(w http.ResponseWriter, r *http.Request)
}

func (a *localAPI) server(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.hits.Add(1)
		a.header = r.Header.Clone()
		a.path = r.URL.Path
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &a.request)

		if a.reply != nil {
			a.reply(w, r)

			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"id":"x","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"Zet a.txt op drie"},"finish_reason":"stop"}]}`)
	}))
	t.Cleanup(server.Close)

	return server
}

// localService is een service met een Claude-sleutel en een nagebootste Claude-API, zodat een
// terugval op Claude zichtbaar wordt als hit.
func localService(t *testing.T, endpoint string) (*Service, *previewAPI) {
	t.Helper()

	claude := &previewAPI{}
	s := &Service{options: ServiceOptions{
		Settings:     settings.NewStore(filepath.Join(t.TempDir(), "settings.json")),
		Runner:       git.NewRunner(),
		IsOpen:       func(string) bool { return true },
		Client:       claude.client(t),
		LocalTimeout: 2 * time.Second,
	}, key: testKey}

	if endpoint != "" {
		if _, err := s.SaveSmallThings(context.Background(), ProviderLocal, endpoint, "qwen2.5-coder", false); err != nil {
			t.Fatal(err)
		}
	}

	return s, claude
}

func TestNormalizeEndpoint(t *testing.T) {
	cases := []struct {
		raw      string
		endpoint string
		remote   bool
		invalid  bool
	}{
		{"", "http://127.0.0.1:11434", false, false},
		{"http://localhost:8080/", "http://localhost:8080", false, false},
		{"http://127.5.6.7:1234", "http://127.5.6.7:1234", false, false},
		{"http://[::1]:11434", "http://[::1]:11434", false, false},
		{"http://LocalHost.:11434", "http://LocalHost.:11434", false, false},
		{"http://192.168.1.20:11434", "http://192.168.1.20:11434", true, false},
		{"https://llm.example.com/v1", "https://llm.example.com/v1", true, false},
		{"http://localhost.evil.example:11434", "http://localhost.evil.example:11434", true, false},
		{"http://0.0.0.0:11434", "http://0.0.0.0:11434", true, false},
		{"ftp://127.0.0.1", "", false, true},
		{"127.0.0.1:11434", "", false, true},
		{"http://user:pw@127.0.0.1:11434", "", false, true},
		{"http://127.0.0.1:11434?x=1", "", false, true},
		{"http://", "", false, true},
	}

	for _, c := range cases {
		endpoint, remote, err := NormalizeEndpoint(c.raw)
		if c.invalid {
			if err == nil {
				t.Errorf("%q: want an error, got %q", c.raw, endpoint)
			}

			continue
		}

		if err != nil || endpoint != c.endpoint || remote != c.remote {
			t.Errorf("%q = %q, remote %v, %v; want %q, %v", c.raw, endpoint, remote, err, c.endpoint, c.remote)
		}
	}
}

func TestChatURLAvoidsDoubleV1(t *testing.T) {
	if got := (LocalTarget{Endpoint: "http://127.0.0.1:1234/v1"}).chatURL(); got != "http://127.0.0.1:1234/v1/chat/completions" {
		t.Errorf("chatURL = %s", got)
	}
	if got := (LocalTarget{Endpoint: "http://127.0.0.1:11434"}).chatURL(); got != "http://127.0.0.1:11434/v1/chat/completions" {
		t.Errorf("chatURL = %s", got)
	}
}

func TestSmallThingsDefaultIsClaude(t *testing.T) {
	s, claude := localService(t, "")
	dir := stagedRepo(t)

	if things := s.Status(context.Background()).SmallThings; things.Provider != ProviderClaude || things.Endpoint != DefaultLocalEndpoint {
		t.Errorf("default = %+v", things)
	}

	message, err := s.SuggestCommitMessage(context.Background(), dir)
	if err != nil || claude.hits != 1 || message.Provider != ProviderClaude {
		t.Fatalf("Suggest = %+v, %v, hits %d", message, err, claude.hits)
	}
}

func TestLocalPreviewSendRedactsLogsAndKeepsKeyAway(t *testing.T) {
	api := &localAPI{}
	server := api.server(t)
	s, claude := localService(t, server.URL)
	dir := stagedRepo(t)
	ctx := context.Background()

	preview, err := s.PreviewCommitMessage(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}

	prompt := preview.Prompt
	if prompt.Provider != ProviderLocal || prompt.Model != "qwen2.5-coder" || prompt.Remote || prompt.Destination != strings.TrimPrefix(server.URL, "http://") {
		t.Errorf("prompt = %+v", prompt)
	}
	if api.hits.Load() != 0 {
		t.Fatal("a preview must not send anything")
	}

	message, err := s.SendCommitMessage(ctx, dir, prompt.ID, []string{"file:1"})
	if err != nil {
		t.Fatal(err)
	}

	if message.Summary != "Zet a.txt op drie" || message.Provider != ProviderLocal || message.Model != "qwen2.5-coder" {
		t.Errorf("message = %+v", message)
	}

	// Het eindpunt kreeg het OpenAI-formaat, met precies de tekst van de preview min het doorgestreepte stuk.
	if api.path != "/v1/chat/completions" || api.request.Model != "qwen2.5-coder" || api.request.Stream || len(api.request.Messages) != 2 {
		t.Fatalf("request = %s %+v", api.path, api.request)
	}
	if api.request.Messages[0].Role != "system" || api.request.Messages[0].Content != prompt.System || api.request.Messages[1].Content != prompt.User([]string{"file:1"}) {
		t.Errorf("messages = %+v", api.request.Messages)
	}
	if strings.Contains(api.request.Messages[1].Content, "b.txt") || strings.Contains(api.request.Messages[1].Content, previewToken) {
		t.Errorf("struck or secret text was sent: %s", api.request.Messages[1].Content)
	}

	// Nooit de Claude-sleutel, en geen enkele inloggegevens-kop.
	for name, values := range api.header {
		if strings.EqualFold(name, "Authorization") || strings.EqualFold(name, "X-Api-Key") || strings.Contains(strings.Join(values, ""), testKey) {
			t.Errorf("header %s = %v", name, values)
		}
	}
	if claude.hits != 0 {
		t.Errorf("Claude got %d requests", claude.hits)
	}

	// Het commandolog zegt dat het lokale model de tekst kreeg.
	var local *git.CommandEntry
	for _, entry := range s.options.Runner.Commands().Entries() {
		if entry.Kind == "local" {
			local = &entry
		}
		if entry.Kind == "claude" {
			t.Errorf("claude entry in the log: %+v", entry)
		}
	}
	if local == nil || !strings.Contains(local.Command, "local qwen2.5-coder @ ") || !strings.Contains(local.Sent, "To: "+server.URL+"/v1/chat/completions") || !strings.Contains(local.Sent, "+drie") {
		t.Fatalf("log entry = %+v", local)
	}
}

func TestLocalSuggestWithoutKeyAndConfirmStillApplies(t *testing.T) {
	api := &localAPI{}
	s, _ := localService(t, api.server(t).URL)
	s.key = ""
	dir := stagedRepo(t)
	ctx := context.Background()

	message, err := s.SuggestCommitMessage(ctx, dir)
	if err != nil || message.Provider != ProviderLocal {
		t.Fatalf("Suggest = %+v, %v", message, err)
	}

	// De bevestigingsinstelling geldt ook voor het lokale model.
	if err := s.SetConfirmBeforeSending(ctx, dir, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SuggestCommitMessage(ctx, dir); code(err) != CodeConfirmRequired || api.hits.Load() != 1 {
		t.Errorf("Suggest with confirm = %v, hits %d", err, api.hits.Load())
	}
}

func TestLocalErrorsDoNotFallBackToClaude(t *testing.T) {
	other := &localAPI{}
	otherServer := other.server(t)

	cases := []struct {
		name  string
		reply func(w http.ResponseWriter, r *http.Request)
		kind  string
	}{
		{"status", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "model not found", http.StatusNotFound) }, LocalStatus},
		{"invalid json", func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, "<html>not json</html>") }, LocalInvalid},
		{"no choices", func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, `{"choices":[]}`) }, LocalInvalid},
		{"empty text", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"<think>hm</think>"}}]}`)
		}, LocalInvalid},
		{"timeout", func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(3 * time.Second):
			}
		}, LocalTimeout},
		{"redirect", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, otherServer.URL+"/v1/chat/completions", http.StatusTemporaryRedirect)
		}, LocalRedirect},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			api := &localAPI{reply: c.reply}
			s, claude := localService(t, api.server(t).URL)
			s.options.LocalTimeout = 100 * time.Millisecond

			_, err := s.SuggestCommitMessage(context.Background(), stagedRepo(t))

			if code(err) != CodeLocalProblem || !strings.Contains(err.Error(), c.kind+":") {
				t.Fatalf("err = %v, want %s", err, c.kind)
			}
			if claude.hits != 0 {
				t.Errorf("fell back to Claude: %d requests", claude.hits)
			}
			if other.hits.Load() != 0 {
				t.Errorf("a redirect was followed: %d requests", other.hits.Load())
			}
		})
	}
}

func TestLocalUnreachableIsClearErrorWithoutFallback(t *testing.T) {
	api := &localAPI{}
	server := api.server(t)
	url := server.URL
	server.Close()

	s, claude := localService(t, url)

	_, err := s.SuggestCommitMessage(context.Background(), stagedRepo(t))
	if code(err) != CodeLocalProblem || !strings.Contains(err.Error(), LocalUnreachable+":") {
		t.Fatalf("err = %v", err)
	}
	if claude.hits != 0 {
		t.Errorf("fell back to Claude: %d requests", claude.hits)
	}
}

func TestLocalThinkBlockIsStripped(t *testing.T) {
	api := &localAPI{reply: func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"<think>eerst nadenken\nover de diff</think>\nZet a.txt op drie"}}]}`)
	}}
	s, _ := localService(t, api.server(t).URL)

	message, err := s.SuggestCommitMessage(context.Background(), stagedRepo(t))
	if err != nil || message.Summary != "Zet a.txt op drie" {
		t.Fatalf("message = %+v, %v", message, err)
	}
}

func TestRemoteEndpointNeedsExplicitConfirmation(t *testing.T) {
	s, claude := localService(t, "")
	ctx := context.Background()

	// Zonder bevestiging bewaart de service een extern eindpunt niet als lokale provider.
	if _, err := s.SaveSmallThings(ctx, ProviderLocal, "http://192.0.2.10:11434", "m", false); code(err) != CodeLocalEndpoint {
		t.Fatalf("unconfirmed = %v", err)
	}
	if things := s.Status(ctx).SmallThings; things.Provider != ProviderClaude {
		t.Errorf("provider changed: %+v", things)
	}

	status, err := s.SaveSmallThings(ctx, ProviderLocal, "http://192.0.2.10:11434", "m", true)
	if err != nil {
		t.Fatal(err)
	}
	if things := status.SmallThings; !things.Remote || !things.RemoteConfirmed || things.Host != "192.0.2.10:11434" {
		t.Errorf("confirmed = %+v", things)
	}

	// Een ander eindpunt erft de bevestiging niet: de preview weigert dat zonder iets te sturen.
	if err := s.options.Settings.SetSmallThings(ProviderLocal, "http://192.0.2.11:11434", "m", "http://192.0.2.10:11434"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PreviewCommitMessage(ctx, stagedRepo(t)); code(err) != CodeLocalEndpoint {
		t.Errorf("preview with stale confirmation = %v", err)
	}
	if _, err := s.SuggestCommitMessage(ctx, stagedRepo(t)); code(err) != CodeLocalEndpoint || claude.hits != 0 {
		t.Errorf("suggest with stale confirmation = %v, claude hits %d", err, claude.hits)
	}

	// Het eindpunt dat de preview liet zien is het eindpunt dat de tekst krijgt.
	api := &localAPI{}
	good := api.server(t)
	if _, err := s.SaveSmallThings(ctx, ProviderLocal, good.URL, "m", false); err != nil {
		t.Fatal(err)
	}
	dir := stagedRepo(t)
	preview, err := s.PreviewCommitMessage(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSmallThings(ctx, ProviderLocal, "http://127.0.0.1:1", "m", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SendCommitMessage(ctx, dir, preview.Prompt.ID, nil); code(err) != CodeLocalEndpoint || api.hits.Load() != 0 {
		t.Errorf("send after the endpoint changed = %v, hits %d", err, api.hits.Load())
	}

	// Hetzelfde eindpunt met een ander model: de preview noemde het oude model, dus ook dan gaat er niets heen.
	if _, err := s.SaveSmallThings(ctx, ProviderLocal, good.URL, "m", false); err != nil {
		t.Fatal(err)
	}
	preview, err = s.PreviewCommitMessage(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSmallThings(ctx, ProviderLocal, good.URL, "other-model", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SendCommitMessage(ctx, dir, preview.Prompt.ID, nil); code(err) != CodeLocalEndpoint || api.hits.Load() != 0 {
		t.Errorf("send after the model changed = %v, hits %d", err, api.hits.Load())
	}
}

func TestSaveSmallThingsValidates(t *testing.T) {
	s, _ := localService(t, "")
	ctx := context.Background()

	if _, err := s.SaveSmallThings(ctx, "gpt", "", "m", false); code(err) != "invalid_argument" {
		t.Errorf("unknown provider = %v", err)
	}
	if _, err := s.SaveSmallThings(ctx, ProviderLocal, "ftp://127.0.0.1", "m", false); code(err) != CodeLocalEndpoint {
		t.Errorf("bad endpoint = %v", err)
	}
	if _, err := s.SaveSmallThings(ctx, ProviderLocal, "", "  ", false); code(err) != CodeLocalEndpoint {
		t.Errorf("no model = %v", err)
	}

	status, err := s.SaveSmallThings(ctx, ProviderLocal, "http://localhost:8080/", " llama3.2 ", false)
	if err != nil || status.SmallThings.Endpoint != "http://localhost:8080" || status.SmallThings.Model != "llama3.2" || status.SmallThings.Remote {
		t.Errorf("saved = %+v, %v", status.SmallThings, err)
	}
}

func TestOnlyOpenAIGetsTheOpenAIForm(t *testing.T) {
	for provider, want := range map[string]bool{ProviderOpenAI: true, ProviderMistral: false, ProviderGemini: false, ProviderLocal: false} {
		if got := (LocalTarget{Provider: provider}).config().OpenAI; got != want {
			t.Errorf("%s: OpenAI = %v, want %v", provider, got, want)
		}
	}
}

func TestOpenAIIsSentToTheResponsesAPI(t *testing.T) {
	// Het voorbeeldvenster noemt het adres dat de tekst echt krijgt.
	if got := (LocalTarget{Provider: ProviderOpenAI, Endpoint: "https://api.openai.com/v1"}).chatURL(); got != "https://api.openai.com/v1/responses" {
		t.Errorf("openai = %q", got)
	}
	if got := (LocalTarget{Provider: ProviderMistral, Endpoint: "https://api.mistral.ai/v1"}).chatURL(); got != "https://api.mistral.ai/v1/chat/completions" {
		t.Errorf("mistral = %q", got)
	}
}
