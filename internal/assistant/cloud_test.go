package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"git-client-mx/internal/settings"
)

// fakeCloudKey is een nepsleutel voor een aanbieder in de cloud; nooit een echte.
const fakeCloudKey = "fake-mistral-key-for-tests"

// cloudAPI bootst een aanbieder in de cloud na die het OpenAI-formaat spreekt.
type cloudAPI struct {
	mu    sync.Mutex
	auth  []string
	paths []string
	// bodies zijn de aanvragen aan /chat/completions of /responses.
	bodies []string
	// reply is de inhoud van het antwoord; leeg is een taaklabel.
	reply string
	// responses zijn ruwe JSON-lichamen van antwoorden, één per aanroep aan /chat/completions of /responses.
	// Als responses leeg is, geldt reply. Een lege string in responses betekent: gebruik reply.
	responses []string
}

func (a *cloudAPI) server(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		a.mu.Lock()
		a.auth = append(a.auth, r.Header.Get("Authorization"))
		a.paths = append(a.paths, r.URL.Path)
		var raw string
		if r.URL.Path == "/v1/chat/completions" || r.URL.Path == "/v1/responses" {
			a.bodies = append(a.bodies, string(body))
			if len(a.responses) > 0 {
				raw, a.responses = a.responses[0], a.responses[1:]
			}
		}
		reply := a.reply
		a.mu.Unlock()
		if reply == "" {
			reply = "Retry-logica herstellen"
		}

		if r.Header.Get("Authorization") != "Bearer "+fakeCloudKey {
			http.Error(w, `{"message":"Unauthorized"}`, http.StatusUnauthorized)

			return
		}

		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/models":
			_, _ = fmt.Fprint(w, `{"data":[{"id":"mistral-small-latest","capabilities":{"completion_chat":true}},`+
				`{"id":"mistral-embed","capabilities":{"completion_chat":false}},{"id":"codestral-latest"}]}`)
		case "/v1/chat/completions", "/v1/responses":
			if raw != "" {
				_, _ = fmt.Fprint(w, raw)

				return
			}
			if r.URL.Path == "/v1/responses" {
				http.NotFound(w, r)

				return
			}
			content, _ := json.Marshal(reply)
			_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":%s},"finish_reason":"stop"}]}`, content)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	return server
}

// server402 weigert elke chat-aanroep zoals Mistral bij een account zonder abonnement.
func (a *cloudAPI) server402(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = fmt.Fprint(w, `{"object":"error","message":"You need a subscription to access this API.","type":"billing_no_api_budget_configured"}`)
	}))
	t.Cleanup(server.Close)

	return server
}

// cloudService is een service met een Claude-sleutel en een nagebootste Claude-API (een terugval wordt een hit), en
// Mistral op een nagebootst adres.
func cloudService(t *testing.T, mistral string) (*Service, *previewAPI, string) {
	t.Helper()

	return cloudServiceFor(t, map[string]string{ProviderMistral: mistral + "/v1"})
}

// cloudServiceFor is cloudService voor willekeurige aanbieders in de cloud, op nagebootste adressen.
func cloudServiceFor(t *testing.T, bases map[string]string) (*Service, *previewAPI, string) {
	t.Helper()

	s, claude := localService(t, "")
	dir := t.TempDir()
	s.options.Settings = settings.NewStore(filepath.Join(dir, "settings.json"))
	s.options.CloudBases = bases
	s.vault = &memoryVault{values: map[string]string{}}

	return s, claude, dir
}

func cloudStatus(status Status, id string) CloudStatus {
	index := slices.IndexFunc(status.SmallThings.Clouds, func(cloud CloudStatus) bool { return cloud.ID == id })
	if index < 0 {
		return CloudStatus{}
	}

	return status.SmallThings.Clouds[index]
}

func TestCloudKeyIsCheckedAndKeptOnlyInTheVault(t *testing.T) {
	api := &cloudAPI{}
	s, _, dir := cloudService(t, api.server(t).URL)
	ctx := context.Background()

	if _, err := s.SaveCloudKey(ctx, ProviderMistral, "wrong-key"); code(err) != CodeKeyRejected {
		t.Fatalf("a wrong key: %v", err)
	}
	if _, err := s.SaveCloudKey(ctx, "nope", fakeCloudKey); code(err) == "" {
		t.Fatal("an unknown provider was accepted")
	}

	status, err := s.SaveCloudKey(ctx, ProviderMistral, "  "+fakeCloudKey+"\t")
	if err != nil || !cloudStatus(status, ProviderMistral).HasKey || cloudStatus(status, ProviderGemini).HasKey {
		t.Fatalf("SaveCloudKey = %+v, %v", status.SmallThings.Clouds, err)
	}

	models, err := s.CloudModels(ctx, ProviderMistral)
	if err != nil || !slices.Equal(models, []string{"codestral-latest", "mistral-small-latest"}) {
		t.Errorf("CloudModels = %v, %v", models, err)
	}

	if data, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil && strings.Contains(string(data), fakeCloudKey) {
		t.Errorf("the key is in settings.json: %s", data)
	}

	if status, err := s.SaveCloudKey(ctx, ProviderMistral, ""); err != nil || cloudStatus(status, ProviderMistral).HasKey {
		t.Errorf("removing the key: %+v, %v", status.SmallThings.Clouds, err)
	}
}

func TestASmallFunctionGoesToTheChosenCloudAndNeverFallsBack(t *testing.T) {
	api := &cloudAPI{}
	s, claude, _ := cloudService(t, api.server(t).URL)
	ctx := context.Background()
	root := t.TempDir()

	if _, err := s.SaveSmallFunction(ctx, FuncTaskLabel, ProviderMistral); err != nil {
		t.Fatal(err)
	}

	// Zonder sleutel of model gaat er niets uit, ook niet naar Claude.
	if _, err := s.SuggestTaskLabel(ctx, root, "Repareer de retry-logica"); code(err) != CodeCloudSetup {
		t.Fatalf("without a key: %v", err)
	}
	if _, err := s.SaveCloudKey(ctx, ProviderMistral, fakeCloudKey); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SuggestTaskLabel(ctx, root, "Repareer de retry-logica"); code(err) != CodeCloudSetup || !strings.Contains(err.Error(), "no model") {
		t.Fatalf("without a model: %v", err)
	}

	status, err := s.SaveCloudModel(ctx, ProviderMistral, "mistral-small-latest")
	if err != nil || cloudStatus(status, ProviderMistral).Model != "mistral-small-latest" {
		t.Fatalf("SaveCloudModel = %+v, %v", status.SmallThings.Clouds, err)
	}

	label, err := s.SuggestTaskLabel(ctx, root, "Repareer de retry-logica")
	if err != nil || label.Label != "Retry-logica herstellen" || label.Provider != ProviderMistral || label.Model != "mistral-small-latest" {
		t.Fatalf("SuggestTaskLabel = %+v, %v", label, err)
	}

	entries := s.options.Runner.Commands().Entries()
	last := entries[len(entries)-1]
	if last.Kind != ProviderMistral || !strings.HasPrefix(last.Command, "mistral mistral-small-latest @ ") || strings.Contains(last.Sent, fakeCloudKey) {
		t.Errorf("command log = %+v", last)
	}

	// Een geweigerde sleutel is CodeKeyRejected, en ook dan geen terugval op Claude.
	s.vault.(*memoryVault).values[cloudKeyName(ProviderMistral)] = "revoked-key"
	if _, err := s.SuggestTaskLabel(ctx, root, "Repareer de retry-logica"); code(err) != CodeKeyRejected {
		t.Errorf("a revoked key: %v", err)
	}
	// Een account zonder abonnement of budget (402) is een eigen soort, zodat de frontend zegt wat er moet gebeuren.
	s.vault.(*memoryVault).values[cloudKeyName(ProviderMistral)] = fakeCloudKey
	s.options.CloudBases[ProviderMistral] = api.server402(t).URL + "/v1"
	if _, err := s.SuggestTaskLabel(ctx, root, "Repareer de retry-logica"); code(err) != CodeCloudProblem || !strings.Contains(err.Error(), "Mistral: billing: 402") {
		t.Errorf("no budget: %v", err)
	}
	if claude.hits != 0 {
		t.Errorf("Claude got %d calls", claude.hits)
	}
}
