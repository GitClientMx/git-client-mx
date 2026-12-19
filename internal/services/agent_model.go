package services

import (
	"context"
	"slices"

	"git-client-mx/internal/agentcli"
)

// Het model van een agent kies je bij het aanmaken (New agent, het startvak op Dossiers). Het blijft bij de branch staan, ook
// nadat Claude Code ermee gestart is: start je de agent later opnieuw, dan draait hij op hetzelfde model. Anders dan de
// opdracht (pending_task.go) wordt het dus niet vergeten bij de eerste start.

// agentModels zijn de modellen die een agent kan krijgen: die van zijn adapter (agentcli), nu Claude Code met de aliassen
// voor `claude --model`. Leeg is de standaard van de agent zelf.
func agentModels() []string {
	cli, err := agentcli.Lookup(agentcli.Claude)
	if err != nil {
		return nil
	}

	return cli.Models()
}

// agentModel is het model dat bij een agent-branch bewaard is.
type agentModel struct {
	Model string `json:"model"`
}

func agentModelKey(branch string) string { return "model:" + branch }

// validModel controleert model: leeg of een van agentModels. Alleen een vaste lijst, zodat er nooit iets anders dan een
// alias als argument naar Claude Code gaat.
func validModel(model string) (string, error) {
	if model == "" || slices.Contains(agentModels(), model) {
		return model, nil
	}

	return "", invalidArgument("choose the model fable, opus, sonnet or haiku, or none for the default of Claude Code")
}

// saveAgentModels bewaart model bij elke branch, of vergeet een oud model als er geen is: een branchnaam kan opnieuw gebruikt
// worden. Lukt het niet, dan blijft de agent aanmaken gewoon werken; hij start dan op de standaard.
func (w *Workspace) saveAgentModels(ctx context.Context, root, model string, branches []string) {
	path, err := resultsPath(ctx, w, root, "agent-models")
	if err != nil {
		return
	}
	for _, branch := range branches {
		if model == "" {
			deleteResult(path, agentModelKey(branch))
		} else if err := saveResult(path, agentModelKey(branch), agentModel{Model: model}); err != nil {
			return
		}
	}
}

// agentModelOf geeft het model dat bij branch bewaard is, of leeg voor de standaard. Een bewaard model dat (niet meer) in
// agentModels staat, telt als leeg.
func (w *Workspace) agentModelOf(ctx context.Context, root, branch string) string {
	if branch == "" {
		return ""
	}
	path, err := resultsPath(ctx, w, root, "agent-models")
	if err != nil {
		return ""
	}

	var value agentModel
	if _, found := loadResult(path, agentModelKey(branch), &value); !found {
		return ""
	}
	if model, err := validModel(value.Model); err == nil {
		return model
	}

	return ""
}
