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
