package agentcli

import "slices"

// geminiCLI is Gemini CLI van Google (`gemini`, npm @google/gemini-cli). Hij heeft hooks, maar in een andere vorm dan
// Claude Code (commando's met JSON op stdin, BeforeAgent en AfterAgent); de app gebruikt ze nog niet en valt terug op de
// echo. De MCP-server van de app staat in ~/.gemini/settings.json (`gemini mcp add -s user`, zie internal/mcp).
type geminiCLI struct{}

// geminiModels zijn de aliassen uit de documentatie (cli-reference.md): auto en pro wijzen naar het nieuwste Pro-model.
var geminiModels = []string{"auto", "pro", "flash", "flash-lite"}

func (geminiCLI) ID() string      { return Gemini }
func (geminiCLI) Name() string    { return "Gemini CLI" }
func (geminiCLI) Program() string { return "gemini" }
func (geminiCLI) Hooks() bool     { return false }

func (geminiCLI) Models() []string { return slices.Clone(geminiModels) }

func (geminiCLI) ValidModel(model string) bool { return validName(model) }

// Args: `--model=M --prompt-interactive=opdracht`. Gemini CLI leest zijn argumenten met yargs; hoe dat "--" behandelt, is
// niet vastgelegd. In de vorm --naam=waarde hoort de hele tekst bij de optie, ook een opdracht die met "-" begint, en
// blijft de sessie interactief (-p zou hem headless maken).
func (geminiCLI) Args(start Start) []string {
	var args []string
	if start.Model != "" {
		args = append(args, "--model="+start.Model)
	}
	if start.Task != "" {
		args = append(args, "--prompt-interactive="+start.Task)
	}

	return args
}
