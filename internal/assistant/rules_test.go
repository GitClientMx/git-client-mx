package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/settings"
)

// lessonEvents zijn n afwijzingen met dezelfde smell, de laatste met een token in de tekst.
func lessonEvents(n int) []settings.LessonEvent {
	var events []settings.LessonEvent
	for i := 1; i <= n; i++ {
		e := settings.LessonEvent{
			ID: fmt.Sprintf("e%d", i), Kind: "rejected", At: time.Now(), Branch: fmt.Sprintf("agent/x%d", i),
			Note: "Left fmt.Println in the code", Files: []string{"a.go"}, Smells: []string{"suppressed"},
		}
		if i == n {
			e.Note = "Used the token ghp_abcdefghijklmnopqrstuvwxyz0123 in a test"
		}
		events = append(events, e)
	}

	return events
}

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

func TestSuggestRulesNeedsThreeEventsAndAsksNothingBefore(t *testing.T) {
	var calls atomic.Int32
	var body string
	client := rulesServer(t, `{"rules":[]}`, &calls, &body)

	_, err := SuggestRules(context.Background(), t.TempDir(), lessonEvents(2), DefaultModel, testKey, client...)
	if !errors.Is(err, ErrNoRecurring) || calls.Load() != 0 {
		t.Errorf("SuggestRules(2 gebeurtenissen) = %v na %d aanroepen", err, calls.Load())
	}
}

// Drie woordloze merges die hetzelfde bestand raakten, zijn geen les: Claude wordt niet gevraagd.
func TestSuggestRulesIgnoresFilesWithoutWords(t *testing.T) {
	events := lessonEvents(3)
	for i := range events {
		events[i].Kind, events[i].Note, events[i].Smells = "smell", "", nil
	}

	var calls atomic.Int32
	var body string
	_, err := SuggestRules(context.Background(), t.TempDir(), events, DefaultModel, testKey, rulesServer(t, `{"rules":[]}`, &calls, &body)...)
	if !errors.Is(err, ErrNoRecurring) || calls.Load() != 0 {
		t.Errorf("SuggestRules(woordloos) = %v na %d aanroepen", err, calls.Load())
	}
}

func TestSuggestRulesGivesADiffAndRedacts(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, RulesFile), []byte("# Project\n\nUse tabs.\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var calls atomic.Int32
	var body string
	client := rulesServer(t, "```json\n"+
		`{"rules":[`+
		`{"rule":"- Use the logger package, never fmt.Println.","sources":["e1","e2","e3"]},`+
		`{"rule":"Too few sources.","sources":["e1","e2"]},`+
		`{"rule":"Invented sources.","sources":["e1","x","y"]},`+
		`{"rule":"use the logger package, never fmt.println.","sources":["e1","e2","e3"]}]}`+
		"\n```", &calls, &body)

	got, err := SuggestRules(context.Background(), root, lessonEvents(3), DefaultModel, testKey, client...)
	if err != nil {
		t.Fatal(err)
	}

	// Alleen de regel met drie echte bronnen, en niet twee keer.
	if len(got.Rules) != 1 || got.Rules[0].Rule != "Use the logger package, never fmt.Println." || len(got.Rules[0].Sources) != 3 {
		t.Fatalf("regels = %+v", got.Rules)
	}

	want := "--- a/CLAUDE.md\n+++ b/CLAUDE.md\n@@ -1,3 +1,7 @@\n # Project\n \n Use tabs.\n+\n+## Rules from rejected agent work\n+\n+- Use the logger package, never fmt.Println.\n"
	if got.File != RulesFile || got.Diff != want {
		t.Errorf("diff = %q, wil %q", got.Diff, want)
	}

	// Wat naar Claude ging: de tekst van de gebruiker en CLAUDE.md, zonder het token.
	if calls.Load() != 1 || !strings.Contains(body, "Left fmt.Println") || !strings.Contains(body, "Use tabs.") {
		t.Errorf("aanroepen = %d, verzoek = %s", calls.Load(), body)
	}
	if strings.Contains(body, "ghp_abcdefghijklmnopqrstuvwxyz0123") || !strings.Contains(body, "redacted") {
		t.Errorf("het token ging mee: %s", body)
	}

	// De app schreef niets.
	if data, _ := os.ReadFile(filepath.Join(root, RulesFile)); string(data) != "# Project\n\nUse tabs.\n" {
		t.Errorf("CLAUDE.md is veranderd: %q", data)
	}
}

func TestSuggestRulesWithoutRulesGivesNoDiff(t *testing.T) {
	var calls atomic.Int32
	var body string
	client := rulesServer(t, `{"rules":[]}`, &calls, &body)

	got, err := SuggestRules(context.Background(), t.TempDir(), lessonEvents(3), DefaultModel, testKey, client...)
	if err != nil || len(got.Rules) != 0 || got.Diff != "" {
		t.Errorf("SuggestRules = %+v, %v", got, err)
	}
	if !strings.Contains(body, "no CLAUDE.md yet") {
		t.Errorf("verzoek noemt het ontbrekende bestand niet: %s", body)
	}

	if _, err := SuggestRules(context.Background(), t.TempDir(), lessonEvents(3), DefaultModel, testKey, rulesServer(t, "geen json", &calls, &body)...); err == nil {
		t.Error("een antwoord zonder JSON gaf geen fout")
	}
}

func TestRulesDiffForNewAndUnfinishedFiles(t *testing.T) {
	rules := []SuggestedRule{{Rule: "Run the tests.", Sources: []string{"a", "b", "c"}}}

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

	if rulesDiff("x\n", nil) != "" {
		t.Error("zonder regels moet de diff leeg zijn")
	}
	if got := rulesDiff("a\r\n", rules); !strings.Contains(got, "+- Run the tests.\r\n") {
		t.Errorf("CRLF-bestand: %q", got)
	}
}

func TestRulesDiffAddsToTheExistingSection(t *testing.T) {
	rules := []SuggestedRule{{Rule: "Run the tests."}}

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
