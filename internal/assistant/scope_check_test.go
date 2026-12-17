package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
)

// jsonReply is een antwoord van de nep-API met text als tekst, zonder streaming.
func jsonReply(text string) func(http.ResponseWriter, *http.Request) {
	quoted, _ := json.Marshal(text)

	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"id":"msg","type":"message","role":"assistant","model":"claude-haiku-5-5",`+
			`"content":[{"type":"text","text":%s}],"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":50,"output_tokens":20}}`, quoted)
	}
}

func TestParseScopeCheck(t *testing.T) {
	t.Parallel()

	paths := []string{"a.txt", "b.txt", "c.txt"}
	answer := "```json\n" + `{"summary":" Blijft binnen de opdracht. ","belongs":[` +
		`{"file":"a.txt","why":" Gevraagd. "},{"file":"verzonnen.txt","why":"bestaat niet"},{"file":"a.txt","why":"dubbel"}],` +
		`"outside":[{"file":"b.txt","why":"Niet gevraagd."},{"file":"a.txt","why":"al bij belongs"}]}` + "\n```"

	check, err := parseScopeCheck(answer, paths)
	if err != nil {
		t.Fatal(err)
	}

	want := services.ScopeCheck{
		Summary: "Blijft binnen de opdracht.",
		Belongs: []services.ScopeItem{{File: "a.txt", Why: "Gevraagd."}},
		Outside: []services.ScopeItem{{File: "b.txt", Why: "Niet gevraagd."}},
	}
	if !reflect.DeepEqual(check, want) {
		t.Errorf("check = %+v", check)
	}

	for _, bad := range []string{"geen json", `{"summary":"","belongs":[],"outside":[]}`} {
		if _, err := parseScopeCheck(bad, paths); err == nil {
			t.Errorf("parseScopeCheck(%q) = nil error", bad)
		}
	}
}

func TestCheckScope(t *testing.T) {
	dir := newRepo(t)
	runner := git.NewRunner()
	ctx := context.Background()
	base := run(t, dir, "rev-parse", "HEAD")
	run(t, dir, "switch", "--quiet", "-c", "agent/drie")
	write(t, dir, "drie\n")
	run(t, dir, "commit", "--quiet", "-am", "Zet a.txt op drie")
	head := run(t, dir, "rev-parse", "HEAD")

	var body map[string]any
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
		jsonReply(`{"summary":"Binnen de opdracht.","belongs":[{"file":"a.txt","why":"Gevraagd."}],"outside":[]}`)(w, r)
	}))
	t.Cleanup(api.Close)
	client := []option.RequestOption{option.WithBaseURL(api.URL), option.WithMaxRetries(0)}

	dossier := services.MergeDossier{
		Branch:     "agent/drie",
		BaseCommit: base,
		Head:       head,
		Requests:   []services.DossierRequest{{Request: "Laat a.txt tot drie tellen, clone https://gebruiker:geheimwoord@example.com/x.git"}},
	}

	check, err := checkScope(ctx, runner, dir, dossier, client...)
	if err != nil {
		t.Fatal(err)
	}
	if check.Summary != "Binnen de opdracht." || len(check.Belongs) != 1 || len(check.Outside) != 0 {
		t.Errorf("check = %+v", check)
	}

	content := fmt.Sprint(body["messages"])
	for _, want := range []string{"Branch: agent/drie", "Laat a.txt tot drie tellen", "diff --git a/a.txt b/a.txt", "+drie"} {
		if !strings.Contains(content, want) {
			t.Errorf("request misses %q: %s", want, content)
		}
	}
	if strings.Contains(content, "geheimwoord") {
		t.Errorf("een geheim ging ongeredigeerd naar Claude: %s", content)
	}

	// Zonder opdracht gaat er niets naar Claude.
	before := calls.Load()
	dossier.Requests = nil
	if _, err := checkScope(ctx, runner, dir, dossier, client...); !errors.Is(err, ErrNoRequest) {
		t.Errorf("checkScope zonder opdracht = %v", err)
	}
	if calls.Load() != before {
		t.Error("Claude werd aangeroepen zonder opdracht")
	}

	dossier.Requests = []services.DossierRequest{{Request: "x"}}
	dossier.BaseCommit = "--all"
	if _, err := checkScope(ctx, runner, dir, dossier, client...); err == nil {
		t.Error("checkScope met een optie als basis lukte")
	}
}

// checkScope gaat de route van Service.CheckScope zonder de preview: BuildScopePrompt en dan CompleteScope.
func checkScope(ctx context.Context, runner *git.Runner, root string, dossier services.MergeDossier, extra ...option.RequestOption) (services.ScopeCheck, error) {
	prompt, err := BuildScopePrompt(ctx, runner, root, dossier, DefaultModel)
	if err != nil {
		return services.ScopeCheck{}, err
	}

	return CompleteScope(ctx, runner, root, dossier, prompt, testKey, nil, extra...)
}
