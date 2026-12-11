package assistant

import (
	"errors"
	"strings"
	"testing"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/services"
)

func TestBuildBriefPrompt(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"  ", strings.Repeat("é", services.MaxAgentTask+1)} {
		if _, err := BuildBriefPrompt("r", text, DefaultModel); !errors.Is(err, ErrBriefInput) {
			t.Errorf("%d bytes: %v", len(text), err)
		}
	}

	secret := "ghp_" + strings.Repeat("FAKE", 9)
	prompt, err := BuildBriefPrompt("r", "Log in with "+secret, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}

	sent := prompt.User(nil)
	if strings.Contains(sent, secret) || !strings.Contains(sent, redact.Marker) {
		t.Errorf("the secret is not redacted: %s", sent)
	}
}

func TestCheckBrief(t *testing.T) {
	t.Parallel()

	draft, err := checkBrief("```json\n{\"task\":\"**Goal**\\r\\nFix the parser\"}\n```")
	if err != nil || draft.Text != "**Goal**\nFix the parser" {
		t.Fatalf("draft = %+v, %v", draft, err)
	}

	for _, answer := range []string{
		"no json",
		`{"task":"   "}`,
		`{"task":"update"}`,
		`{"task":"bell \u0007 here"}`,
		`{"task":"` + strings.Repeat("word ", maxBrief) + `"}`,
	} {
		if _, err := checkBrief(answer); !errors.Is(err, ErrInvalidBrief) {
			t.Errorf("%.60q: %v", answer, err)
		}
	}
}
