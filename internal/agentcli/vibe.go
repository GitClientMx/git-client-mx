package agentcli

import (
	"regexp"
	"slices"
)

// mistralVibe is Mistral Vibe (`vibe`). Hij heeft geen hooks: de app ziet aan de echo van de opdracht wat hij doet. De
// MCP-server van de app staat in zijn eigen configuratie (`vibe mcp add`, zie internal/mcp).
type mistralVibe struct{}

// vibeModels zijn aliassen uit de modelcatalogus van Vibe. Die catalogus werkt Mistral bij; daarom controleert ValidModel
// de vorm, niet deze lijst.
var vibeModels = []string{"mistral-medium", "mistral-large-4", "mistral-5-flash"}

// vibeModel is de vorm van een alias: begint met een letter of cijfer, dus nooit als optie te lezen.
var vibeModel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)

func (mistralVibe) ID() string      { return Vibe }
func (mistralVibe) Name() string    { return "Mistral Vibe" }
func (mistralVibe) Program() string { return "vibe" }
func (mistralVibe) Hooks() bool     { return false }

func (mistralVibe) Models() []string { return slices.Clone(vibeModels) }

func (mistralVibe) ValidModel(model string) bool {
	return model == "" || vibeModel.MatchString(model)
}

// Args: `--model` en dan "--" en de opdracht (`vibe [OPTIONS] [INITIAL_PROMPT] [COMMAND]`). Na "--" leest Vibe een opdracht
// als "--help" of "mcp" als opdracht, niet als optie of subcommando: zonder "--" wel. Hooks heeft Vibe niet; Settings
// gaat niet mee.
func (mistralVibe) Args(start Start) []string {
	var args []string
	if start.Model != "" {
		args = append(args, "--model", start.Model)
	}
	if start.Task != "" {
		args = append(args, "--", start.Task)
	}

	return args
}
