package agentcli

import "slices"

// claudeCode is Claude Code (`claude`).
type claudeCode struct{}

// claudeModels zijn de aliassen van Claude Code voor `--model`. Een alias wijst steeds naar het nieuwste model van die
// familie; leeg is de standaard van Claude Code zelf.
var claudeModels = []string{"fable", "opus", "sonnet", "haiku"}

func (claudeCode) ID() string      { return Claude }
func (claudeCode) Name() string    { return "Claude Code" }
func (claudeCode) Program() string { return "claude" }
func (claudeCode) Hooks() bool     { return true }

func (claudeCode) Models() []string { return slices.Clone(claudeModels) }

// ValidModel: alleen de aliassen, een vaste lijst.
func (claudeCode) ValidModel(model string) bool {
	return model == "" || slices.Contains(claudeModels, model)
}

// Args: eerst de opties (`--model`, `--settings` voor de hooks), dan "--" en de opdracht. Na "--" leest Claude Code een
// opdracht die met "-" begint niet als optie, zoals "--dangerously-skip-permissions". Zonder opdracht en opties nil, zoals
// voorheen.
func (claudeCode) Args(start Start) []string {
	var args []string
	if start.Model != "" {
		args = append(args, "--model", start.Model)
	}
	if start.Settings != "" {
		args = append(args, "--settings", start.Settings)
	}
	if start.Task != "" {
		args = append(args, "--", start.Task)
	}

	return args
}
