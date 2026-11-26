package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/services"
)

func TestSuggestResolutionSendsIntents(t *testing.T) {
	const token = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"

	answer := `{"blocks":[{"text":"a\n","explanation":"Ours wants x gone, theirs wants it added; I kept ours.","intentsExclude":true},{"text":"b\n","explanation":"x"}]}`

	var body map[string]any
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
		textReply(answer)(w, r)
	}))
	t.Cleanup(api.Close)
	client := []option.RequestOption{option.WithBaseURL(api.URL), option.WithMaxRetries(0)}

	intents := ResolveIntents{
		Ours:   []string{"Request of the user: Simplify the API\nApproach taken: drop field x"},
		Theirs: []string{"Task given to the agent: add field x, token " + token},
	}
	blocks, err := SuggestResolution(context.Background(), "a.ini", conflicted, "main", "feature", intents, DefaultModel, testKey, client...)
	if err != nil {
		t.Fatal(err)
	}
	if !blocks[0].IntentsExclude || blocks[1].IntentsExclude {
		t.Errorf("flags = %v, %v, want true for the first block and false for the second", blocks[0].IntentsExclude, blocks[1].IntentsExclude)
	}

	request := fmt.Sprint(body["messages"])
	for _, want := range []string{"Intent of Ours:", "Simplify the API", "drop field x", "Intent of Theirs:", "add field x", "<redacted>"} {
		if !strings.Contains(request, want) {
			t.Errorf("the request has no %q: %s", want, request)
		}
	}
	if strings.Contains(request, token) {
		t.Errorf("the token reached Claude: %s", request)
	}
	if !strings.Contains(fmt.Sprint(body["system"]), "intentsExclude") {
		t.Errorf("the prompt does not tell Claude to flag intents that exclude each other: %v", body["system"])
	}
}

// Claude kan een intentie niet tegenspreken die hij niet kreeg: zonder de intenties van beide kanten telt de vlag niet,
// hoe stellig het antwoord ook is.
func TestResolutionFlagNeedsTheIntentsOfBothSides(t *testing.T) {
	const answer = `{"blocks":[{"text":"a\n","explanation":"x","intentsExclude":true},{"text":"b\n","explanation":"y","intentsExclude":true}]}`

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { textReply(answer)(w, r) }))
	t.Cleanup(api.Close)
	client := []option.RequestOption{option.WithBaseURL(api.URL), option.WithMaxRetries(0)}

	both := ResolveIntents{Ours: []string{"Simplify the API"}, Theirs: []string{"Add field x"}}
	build := func(intents ResolveIntents) Prompt {
		prompt, err := BuildResolutionPrompt("/repo", "a.ini", conflicted, "main", "feature", intents, DefaultModel)
		if err != nil {
			t.Fatal(err)
		}

		return prompt
	}

	for name, test := range map[string]struct {
		prompt   Prompt
		excluded []string
		want     bool
	}{
		"both intents": {build(both), nil, true},
		"only ours":    {build(ResolveIntents{Ours: both.Ours}), nil, false},
		"only theirs":  {build(ResolveIntents{Theirs: both.Theirs}), nil, false},
		"none":         {build(ResolveIntents{}), nil, false},
	} {
		blocks, err := CompleteResolution(context.Background(), nil, test.prompt, testKey, test.excluded, client...)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for i, block := range blocks {
			if block.IntentsExclude != test.want {
				t.Errorf("%s: block %d has IntentsExclude = %v, want %v", name, i, block.IntentsExclude, test.want)
			}
		}
	}
}

func TestSuggestResolutionWithoutIntentsInventsNone(t *testing.T) {
	var body map[string]any
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
		textReply(`{"blocks":[{"text":"a\n","explanation":"x"},{"text":"b\n","explanation":"y"}]}`)(w, r)
	}))
	t.Cleanup(api.Close)
	client := []option.RequestOption{option.WithBaseURL(api.URL), option.WithMaxRetries(0)}

	if _, err := SuggestResolution(context.Background(), "a.ini", conflicted, "main", "feature", ResolveIntents{}, DefaultModel, testKey, client...); err != nil {
		t.Fatal(err)
	}
	if request := fmt.Sprint(body["messages"]); strings.Contains(request, "Intent of") {
		t.Errorf("an intent section without intents: %s", request)
	}
}

func TestIntentSection(t *testing.T) {
	if got := intentSection(ResolveIntents{}); got != "" {
		t.Errorf("without intents: %q", got)
	}

	// Een kant zonder intentie zegt dat, in plaats van iets te laten raden.
	got := intentSection(ResolveIntents{Theirs: []string{"Commit message: add x"}})
	if !strings.Contains(got, "Intent of Ours: not known") || !strings.Contains(got, "Intent of Theirs:\n- Commit message: add x\n") {
		t.Errorf("intentSection = %q", got)
	}

	many := make([]string, 8)
	for i := range many {
		many[i] = fmt.Sprint("line ", i)
	}
	if got := intentSection(ResolveIntents{Ours: many}); strings.Count(got, "- line") != maxIntentLines {
		t.Errorf("lines = %d: %q", strings.Count(got, "- line"), got)
	}
}

func TestIntentLines(t *testing.T) {
	got := intentLines(services.SideIntents{Entries: []services.ConflictIntent{
		{Source: services.IntentFromNote, Text: "Simplify the API", Approach: "drop x"},
		{Source: services.IntentFromTask, Text: "add y"},
		{Source: services.IntentFromMessage, Text: "fix z"},
	}})
	want := []string{"Request of the user: Simplify the API\nApproach taken: drop x", "Task given to the agent: add y", "Commit message: fix z"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("intentLines = %q", got)
	}

	if got := intentLines(services.SideIntents{}); len(got) != 0 {
		t.Errorf("without entries: %q", got)
	}
}
