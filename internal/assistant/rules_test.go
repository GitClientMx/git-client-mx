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
	"strings"
	"sync/atomic"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/services"
)

// rulesServer is een nepserver van de API die answer teruggeeft, en onthoudt hoe vaak en wat er kwam.
func rulesServer(t *testing.T, answer string, calls *atomic.Int32, body *string) []option.RequestOption {
	t.Helper()

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		data, _ := io.ReadAll(r.Body)
		*body = string(data)

		reply, _ := json.Marshal(answer)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"id":"msg","type":"message","role":"assistant","model":"claude-haiku-5-5",`+
			`"content":[{"type":"text","text":%s}],"stop_reason":"end_turn","stop_sequence":null,`+
			`"usage":{"input_tokens":1,"output_tokens":1}}`, reply)
	}))
	t.Cleanup(api.Close)

	return []option.RequestOption{option.WithBaseURL(api.URL), option.WithMaxRetries(0)}
}

const ruleNote = "Left fmt.Println in the code, with the token ghp_abcdefghijklmnopqrstuvwxyz0123 next to it"

func TestMakingARuleOfANoteGivesADiffAndRedacts(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, services.RulesFile), []byte("# Project\n\nUse tabs.\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var calls atomic.Int32
	var body string
	client := rulesServer(t, "```json\n"+`{"rule":"- Use the logger package, never fmt.Println."}`+"\n```", &calls, &body)

	prompt, err := BuildRulesPrompt(root, ruleNote, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	got, err := CompleteRules(context.Background(), nil, prompt, root, testKey, nil, client...)
	if err != nil {
		t.Fatal(err)
	}

	want := "--- a/CLAUDE.md\n+++ b/CLAUDE.md\n@@ -1,3 +1,7 @@\n # Project\n \n Use tabs.\n+\n+## Rules from rejected agent work\n+\n+- Use the logger package, never fmt.Println.\n"
	if got.File != services.RulesFile || got.Rule != "Use the logger package, never fmt.Println." || got.Diff != want {
		t.Errorf("voorstel = %+v", got)
	}

	// Wat naar Claude ging: de notitie en CLAUDE.md, zonder het token.
	if calls.Load() != 1 || !strings.Contains(body, "Left fmt.Println") || !strings.Contains(body, "Use tabs.") {
		t.Errorf("aanroepen = %d, verzoek = %s", calls.Load(), body)
	}
	if strings.Contains(body, "ghp_abcdefghijklmnopqrstuvwxyz0123") || !strings.Contains(body, "redacted") {
		t.Errorf("het token ging mee: %s", body)
	}

	// De app schreef niets.
	if data, _ := os.ReadFile(filepath.Join(root, services.RulesFile)); string(data) != "# Project\n\nUse tabs.\n" {
		t.Errorf("CLAUDE.md is veranderd: %q", data)
	}
}

func TestMakingARuleWithNothingToLearnGivesNoDiff(t *testing.T) {
	if _, err := BuildRulesPrompt(t.TempDir(), "  ", DefaultModel); err == nil {
		t.Error("een lege notitie ging naar Claude")
	}

	var calls atomic.Int32
	var body string
	root := t.TempDir()
	prompt, err := BuildRulesPrompt(root, "just merge", DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	got, err := CompleteRules(context.Background(), nil, prompt, root, testKey, nil, rulesServer(t, `{"rule":""}`, &calls, &body)...)
	if err != nil || got.Rule != "" || got.Diff != "" {
		t.Errorf("voorstel = %+v, %v", got, err)
	}
	if !strings.Contains(body, "no CLAUDE.md yet") {
		t.Errorf("verzoek noemt het ontbrekende bestand niet: %s", body)
	}

	if _, err := CompleteRules(context.Background(), nil, prompt, root, testKey, nil, rulesServer(t, "geen json", &calls, &body)...); err == nil {
		t.Error("een antwoord zonder JSON gaf geen fout")
	}
}

func TestRulesDiffForNewAndUnfinishedFiles(t *testing.T) {
	rules := "Run the tests."

	fresh := "--- /dev/null\n+++ b/CLAUDE.md\n@@ -0,0 +1,3 @@\n+## Rules from rejected agent work\n+\n+- Run the tests.\n"
	if got := rulesDiff("", rules); got != fresh {
		t.Errorf("nieuw bestand: %q", got)
	}

	// Zonder slotregel staat de laatste regel als veranderd in de diff.
	unfinished := "--- a/CLAUDE.md\n+++ b/CLAUDE.md\n@@ -1,1 +1,5 @@\n-Use tabs.\n\\ No newline at end of file\n+Use tabs.\n+\n+## Rules from rejected agent work\n+\n+- Run the tests.\n"
	if got := rulesDiff("Use tabs.", rules); got != unfinished {
		t.Errorf("zonder slotregel: %q", got)
	}

	// Lange bestanden: alleen de laatste drie regels als context, met de juiste regelnummers.
	long := "1\n2\n3\n4\n5\n"
	if got := rulesDiff(long, rules); !strings.Contains(got, "@@ -3,3 +3,7 @@\n 3\n 4\n 5\n+\n") {
		t.Errorf("lang bestand: %q", got)
	}

	if rulesDiff("x\n", "") != "" {
		t.Error("zonder regels moet de diff leeg zijn")
	}
	if got := rulesDiff("a\r\n", rules); !strings.Contains(got, "+- Run the tests.\r\n") {
		t.Errorf("CRLF-bestand: %q", got)
	}
}

func TestRulesDiffAddsToTheExistingSection(t *testing.T) {
	rules := "Run the tests."

	current := "# Project\n\n## Rules from rejected agent work\n\n- Use tabs.\n\n## Other\n\nText.\n"
	want := "--- a/CLAUDE.md\n+++ b/CLAUDE.md\n@@ -3,6 +3,7 @@\n ## Rules from rejected agent work\n \n - Use tabs.\n+- Run the tests.\n \n ## Other\n \n"
	if got := rulesDiff(current, rules); got != want {
		t.Errorf("onder de bestaande kop: %q", got)
	}

	// De kop is het laatste en de slotregel ontbreekt.
	want = "--- a/CLAUDE.md\n+++ b/CLAUDE.md\n@@ -1,3 +1,4 @@\n ## Rules from rejected agent work\n \n-- Use tabs.\n\\ No newline at end of file\n+- Use tabs.\n+- Run the tests.\n"
	if got := rulesDiff("## Rules from rejected agent work\n\n- Use tabs.", rules); got != want {
		t.Errorf("onderaan zonder slotregel: %q", got)
	}
}

// Een CLAUDE.md of regelbestand dat een symlink naar een bestand buiten de repository is, gaat niet als prompt naar Claude.
func TestRulesFilesThroughASymlinkLeavingTheRepositoryAreNotRead(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "geheim.txt")
	if err := os.WriteFile(outside, []byte("niet van de repository\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".claude", "rules"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".claude", "rules", "echt.md"), []byte("Use tabs.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Symlinks in een tijdelijke map, nooit in de repository (Vite loopt er anders over).
	if err := os.Symlink(outside, filepath.Join(root, services.RulesFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, ".claude", "rules", "link.md")); err != nil {
		t.Fatal(err)
	}

	if got := readRulesFile(root); got != "" {
		t.Errorf("readRulesFile(symlink to a file outside) = %q, want nothing", got)
	}
	local := readLocalRules(root)
	if strings.Contains(local, "niet van de repository") || !strings.Contains(local, "Use tabs.") {
		t.Errorf("readLocalRules = %q, want only the real file", local)
	}
}
