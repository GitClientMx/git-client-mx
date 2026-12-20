package agentcli

import "slices"

// openAICodex is Codex van OpenAI (`codex`, npm @openai/codex). De app gebruikt zijn hooks nog niet en valt terug op de
// echo. De MCP-server van de app staat in ~/.codex/config.toml (zie internal/mcp).
type openAICodex struct{}

// codexModels zijn modellen die zowel met een ChatGPT-account als met een API-sleutel werken (20 dec. 2026 nagegaan met
// `codex debug models` en de modellijst van de API). gpt-6.2-sol stond hier eerst, maar Codex weigert dat met een
// ChatGPT-account. Zonder keuze kiest Codex zelf. De lijst werkt OpenAI bij, daarom controleert ValidModel alleen de vorm.
var codexModels = []string{"gpt-6-luna", "gpt-5.6-luna"}

func (openAICodex) ID() string      { return Codex }
func (openAICodex) Name() string    { return "Codex" }
func (openAICodex) Program() string { return "codex" }
func (openAICodex) Hooks() bool     { return false }

func (openAICodex) Models() []string { return slices.Clone(codexModels) }

func (openAICodex) ValidModel(model string) bool { return validName(model) }

// Args: `--model M -- opdracht` (`codex [OPTIONS] [PROMPT]`, clap, met subcommando's naast de opdracht). Na "--" leest
// clap alles als waarde: een opdracht "exec" of "--help" blijft de opdracht (20 dec. 2026 nagegaan met codex-cli 0.179.0).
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
