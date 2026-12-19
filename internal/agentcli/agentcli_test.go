package agentcli

import (
	"errors"
	"slices"
	"testing"
)

func TestLookupFindsClaudeCodeByDefault(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"", Claude} {
		cli, err := Lookup(id)
		if err != nil || cli.ID() != Claude || cli.Program() != "claude" || !cli.Hooks() {
			t.Errorf("Lookup(%q) = %v, %v", id, cli, err)
		}
	}
	if _, err := Lookup("nope"); !errors.Is(err, ErrUnknown) {
		t.Errorf("an unknown agent: %v", err)
	}
	if len(All()) == 0 || All()[0].ID() != Claude {
		t.Errorf("All() = %v", All())
	}
}

func TestClaudeArgs(t *testing.T) {
	t.Parallel()

	cli, _ := Lookup(Claude)
	cases := []struct {
		start Start
		want  []string
	}{
		{Start{}, nil},
		// Een opdracht die met "-" begint, blijft een opdracht.
		{Start{Task: "-p hi"}, []string{"--", "-p hi"}},
		{Start{Model: "sonnet"}, []string{"--model", "sonnet"}},
		{Start{Settings: `C:\hooks\a.json`}, []string{"--settings", `C:\hooks\a.json`}},
		{Start{Task: "fix it", Model: "opus", Settings: "s.json"}, []string{"--model", "opus", "--settings", "s.json", "--", "fix it"}},
	}
	for _, c := range cases {
		if got := cli.Args(c.start); !slices.Equal(got, c.want) {
			t.Errorf("Args(%+v) = %q, want %q", c.start, got, c.want)
		}
	}

	// De lijst van buiten veranderen, verandert de adapter niet.
	models := cli.Models()
	models[0] = "x"
	if cli.Models()[0] == "x" {
		t.Error("Models shares its slice")
	}
}

func TestVibeArgsAndModels(t *testing.T) {
	t.Parallel()

	cli, err := Lookup(Vibe)
	if err != nil || cli.Program() != "vibe" || cli.Hooks() {
		t.Fatalf("Lookup(vibe) = %v, %v", cli, err)
	}

	// Na "--" leest Vibe "--help" en "mcp" als opdracht (nagegaan met vibe 3.2.7); zonder "--" als optie of subcommando.
	if got := cli.Args(Start{Task: "--help", Model: "mistral-medium", Settings: "s.json"}); !slices.Equal(got, []string{"--model", "mistral-medium", "--", "--help"}) {
		t.Errorf("Args = %q", got)
	}
	if got := cli.Args(Start{}); got != nil {
		t.Errorf("Args without anything = %q", got)
	}

	for _, model := range []string{"", "mistral-large-4", "mistral-medium-3.5", "zai-glm-5-3"} {
		if !cli.ValidModel(model) {
			t.Errorf("%q is refused", model)
		}
	}
	for _, model := range []string{"--yolo", "-p", "a b", "a&b", "mistral\nx", "opus;rm"} {
		if cli.ValidModel(model) {
			t.Errorf("%q is accepted", model)
		}
	}

	claude, _ := Lookup(Claude)
	if !claude.ValidModel("opus") || claude.ValidModel("mistral-medium") {
		t.Error("Claude Code accepts only its aliases")
	}
}

func TestGeminiAndCodexArgs(t *testing.T) {
	t.Parallel()

	gemini, _ := Lookup(Gemini)
	// De opdracht zit in één argument met =, ook als hij met "-" begint; zo blijft de sessie interactief.
	if got := gemini.Args(Start{Task: "--help me", Model: "pro", Settings: "s.json"}); !slices.Equal(got, []string{"--model=pro", "--prompt-interactive=--help me"}) {
		t.Errorf("Gemini Args = %q", got)
	}

	codex, _ := Lookup(Codex)
	if got := codex.Args(Start{Task: "exec", Model: "gpt-6.2-sol"}); !slices.Equal(got, []string{"--model", "gpt-6.2-sol", "--", "exec"}) {
		t.Errorf("Codex Args = %q", got)
	}

	for _, cli := range []CLI{gemini, codex} {
		if cli.Hooks() || cli.Args(Start{}) != nil || cli.ValidModel("-m") || !cli.ValidModel(cli.Models()[0]) {
			t.Errorf("%s: hooks, empty args or models wrong", cli.Name())
		}
	}
}
