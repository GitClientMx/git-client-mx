package assistant

import (
	"errors"
	"strings"
	"testing"

	"git-client-mx/internal/redact"
)

func TestBuildSpecPrompt(t *testing.T) {
	t.Parallel()

	if _, err := BuildSpecPrompt("r", SpecRequest{Description: "  "}, DefaultModel); !errors.Is(err, ErrSpecInput) {
		t.Fatalf("empty description: %v", err)
	}

	secret := "ghp_" + strings.Repeat("a1B2", 9)
	prompt, err := BuildSpecPrompt("r", SpecRequest{
		Description: "Log in with " + secret,
		Text:        "# Spec: Login\nSecond line",
		Comments:    []SpecComment{{Line: 2, Comment: "Make it shorter"}, {Line: 9, Comment: "no such line"}},
	}, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}

	sent := prompt.User(nil)
	if strings.Contains(sent, secret) || !strings.Contains(sent, redact.Marker) {
		t.Errorf("the secret is not redacted: %s", sent)
	}
	if !strings.Contains(sent, `Line 2 ("Second line"): Make it shorter`) || strings.Contains(sent, "no such line") {
		t.Errorf("comments: %s", sent)
	}
}

func TestCheckSpec(t *testing.T) {
	t.Parallel()

	draft, err := checkSpec("```json\n{\"spec\":\"# Spec: A\\n\\n## Acceptance criteria\\n- It works\"}\n```")
	if err != nil || len(draft.Criteria) != 1 || draft.Criteria[0] != "It works" {
		t.Fatalf("draft = %+v, %v", draft, err)
	}

	for _, answer := range []string{
		"no json",
		`{"spec":"# Spec: A\n\nNo criteria"}`,
		`{"spec":"## Acceptance criteria\n- no title"}`,
		`{"spec":"# Spec: A\n## Acceptance criteria` + strings.Repeat(`\n- x`, 9) + `"}`,
	} {
		if _, err := checkSpec(answer); !errors.Is(err, ErrInvalidSpec) {
			t.Errorf("%q: %v", answer, err)
		}
	}
}
