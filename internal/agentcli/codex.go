package agentcli

import "slices"

// openAICodex is Codex van OpenAI (`codex`, npm @openai/codex). De app gebruikt zijn hooks nog niet en valt terug op de
// echo. De MCP-server van de app staat in ~/.codex/config.toml (zie internal/mcp).
type openAICodex struct{}

// codexModels: het model uit de documentatie; de lijst werkt OpenAI bij, daarom controleert ValidModel de vorm.
var codexModels = []string{"gpt-6.2-sol"}

func (openAICodex) ID() string      { return Codex }
func (openAICodex) Name() string    { return "Codex" }
func (openAICodex) Program() string { return "codex" }
func (openAICodex) Hooks() bool     { return false }

func (openAICodex) Models() []string { return slices.Clone(codexModels) }

func (openAICodex) ValidModel(model string) bool { return validName(model) }

// Args: `--model M -- opdracht` (`codex [OPTIONS] [PROMPT]`, clap, met subcommando's naast de opdracht). Na "--" leest
// clap alles als waarde, zoals bij Mistral Vibe met dezelfde opbouw nagegaan: een opdracht "exec" of "--help" blijft dan
// de opdracht.
func (openAICodex) Args(start Start) []string {
	var args []string
	if start.Model != "" {
		args = append(args, "--model", start.Model)
	}
	if start.Task != "" {
		args = append(args, "--", start.Task)
	}

	return args
}
