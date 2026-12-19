package services

import (
	"context"
	"fmt"
	"strings"

	"git-client-mx/internal/agentcli"
)

// Welke agent (Claude Code, Mistral Vibe, …) en welk model kies je bij het aanmaken (New agent, het startvak op Dossiers).
// Ze blijven bij de branch staan, ook nadat de agent ermee gestart is: start je hem later opnieuw, dan draait hij met
// dezelfde agent en hetzelfde model. Anders dan de opdracht (pending_task.go) wordt het dus niet vergeten bij de eerste start.

// agentModel is wat bij een agent-branch bewaard is. CLI leeg is Claude Code: zo lezen ook branches van voor de keuze.
type agentModel struct {
	CLI   string `json:"cli,omitempty"`
	Model string `json:"model"`
}

func agentModelKey(branch string) string { return "model:" + branch }

// validAgent controleert de agent en het model: een bekende agent (leeg is Claude Code) en een model dat die agent als
// argument aankan (leeg is zijn standaard). Zo gaat er nooit iets anders dan een model als argument naar de agent.
func validAgent(id, model string) (agentModel, error) {
	cli, err := agentcli.Lookup(id)
	if err != nil {
		return agentModel{}, invalidArgument("unknown agent: " + id)
	}
	if !cli.ValidModel(model) {
		return agentModel{}, invalidArgument(fmt.Sprintf("choose a model of %s (%s), or none for its default", cli.Name(), strings.Join(cli.Models(), ", ")))
	}

	return agentModel{CLI: cli.ID(), Model: model}, nil
}

// saveAgentModels bewaart de agent en het model bij elke branch, of vergeet een oude keuze als het Claude Code op zijn
// standaard is: een branchnaam kan opnieuw gebruikt worden. Lukt het niet, dan blijft de agent aanmaken gewoon werken; hij
// start dan als Claude Code op de standaard.
func (w *Workspace) saveAgentModels(ctx context.Context, root string, agent agentModel, branches []string) {
	path, err := resultsPath(ctx, w, root, "agent-models")
	if err != nil {
		return
	}
	for _, branch := range branches {
		if agent.Model == "" && agent.CLI == agentcli.Claude {
			deleteResult(path, agentModelKey(branch))
		} else if err := saveResult(path, agentModelKey(branch), agent); err != nil {
			return
		}
	}
}

// agentModelOf geeft de agent en het model die bij branch bewaard zijn; zonder (of met een keuze die niet meer klopt)
// Claude Code op zijn standaard.
func (w *Workspace) agentModelOf(ctx context.Context, root, branch string) agentModel {
	standard := agentModel{CLI: agentcli.Claude}
	if branch == "" {
		return standard
	}
	path, err := resultsPath(ctx, w, root, "agent-models")
	if err != nil {
		return standard
	}

	var value agentModel
	if _, found := loadResult(path, agentModelKey(branch), &value); !found {
		return standard
	}
	if agent, err := validAgent(value.CLI, value.Model); err == nil {
		return agent
	}

	return standard
}

// AgentCLI is een agent om uit te kiezen bij een nieuwe agent: een programma in de terminal, zoals Claude Code of
// Mistral Vibe.
type AgentCLI struct {
	// ID is wat NewAgents.CLI aanneemt: "claude", "vibe", "gemini" of "codex".
	ID   string `json:"id"`
	Name string `json:"name"`
	// Models zijn de modellen om uit te kiezen; leeg (niet in de lijst) is de standaard van de agent.
	Models []string `json:"models"`
	// Installed: het programma staat op het PATH. Zonder kun je de agent wel aanmaken, maar niet starten.
	Installed bool `json:"installed"`
}

// AgentCLIs geeft de agents die de app kan starten, Claude Code eerst.
func (s *WorktreeService) AgentCLIs() []AgentCLI {
	all := agentcli.All()
	list := make([]AgentCLI, 0, len(all))
	for _, cli := range all {
		_, err := s.lookPath(cli.Program())
		list = append(list, AgentCLI{ID: cli.ID(), Name: cli.Name(), Models: cli.Models(), Installed: err == nil})
	}

	return list
}
