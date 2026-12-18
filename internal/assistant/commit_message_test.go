package assistant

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

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/git"
)

func TestParseCommitMessage(t *testing.T) {
	tests := []struct {
		text string
		want CommitMessage
	}{
		{"Voeg stash toe", CommitMessage{Summary: "Voeg stash toe"}},
		{"Voeg stash toe\n\nOmdat het kan.\nEn moet.", CommitMessage{Summary: "Voeg stash toe", Description: "Omdat het kan.\nEn moet."}},
		{"```text\nfix: lege lijst\n\nUitleg\n```", CommitMessage{Summary: "fix: lege lijst", Description: "Uitleg"}},
		{"\"Tussen aanhalingstekens\"\r\n", CommitMessage{Summary: "Tussen aanhalingstekens"}},
		// Onzichtbare tekens die Claude uit een diff overnam, staan zichtbaar in het voorstel.
		{"Fix" + string(rune(0x202E)) + "\n\nZie" + string(rune(0xE0041)), CommitMessage{Summary: "Fix⟦U+202E⟧", Description: `Zie⟦tags: "A"⟧`}},
	}

	for _, tt := range tests {
		if got := parseCommitMessage(tt.text); got != tt.want {
			t.Errorf("parseCommitMessage(%q) = %+v, want %+v", tt.text, got, tt.want)
		}
	}
}

func TestSuggestCommitMessage(t *testing.T) {
	dir := newRepo(t)
	runner := git.NewRunner()
	ctx := context.Background()

	var body map[string]any
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"id":"msg","type":"message","role":"assistant","model":"claude-haiku-5-5",`+
			`"content":[{"type":"text","text":"Zet a.txt op drie\n\nDe tekst klopte niet meer."}],`+
			`"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":120,"output_tokens":14}}`)
	}))
	t.Cleanup(api.Close)
	client := []option.RequestOption{option.WithBaseURL(api.URL), option.WithMaxRetries(0)}

	if _, err := SuggestCommitMessage(ctx, runner, dir, testKey, client...); !errors.Is(err, ErrNothingStaged) {
		t.Fatalf("SuggestCommitMessage(nothing staged) = %v", err)
	}

	write(t, dir, "drie\n")
	run(t, dir, "add", "a.txt")

	message, err := SuggestCommitMessage(ctx, runner, dir, testKey, client...)
	if err != nil {
		t.Fatal(err)
	}
	if message.Summary != "Zet a.txt op drie" || message.Description != "De tekst klopte niet meer." {
		t.Errorf("message = %+v", message)
	}

	if body["model"] != commitMessageModel {
		t.Errorf("model = %v", body["model"])
	}
	content := fmt.Sprint(body["messages"])
	for _, want := range []string{"Branch: main", "tweede", "eerste", "+drie"} {
		if !strings.Contains(content, want) {
			t.Errorf("request misses %q: %s", want, content)
		}
	}
}
