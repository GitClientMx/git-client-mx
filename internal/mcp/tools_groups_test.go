package mcp

import (
	"testing"

	"git-client-mx/internal/services"
)

// Instellingen telt het auditlog per groep acties met Groups: elke tool die iets verandert, staat erin met de groep waar act
// hem op controleert; een tool die alleen leest niet.
func TestGroupsNameTheActionGroupOfEachChangingTool(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	// De notitietools zijn er alleen met AgentNotes, dus die hoort in de opzet.
	svc := r.tools.services
	svc.Notes = services.NewAgentNotes(services.NewNotesService(r.workspace))
	groups := NewTools(r.app, svc).Groups()

	for tool, group := range map[string]string{
		"stage_files":   groupStage,
		"stage_lines":   groupStage,
		"commit":        groupCommit,
		"switch_branch": groupBranches,
		"push":          groupSync,
		"cherry_pick":   groupHistory,
		"remember":      groupNotes,
		"skip_commit":   groupOperation,
		"delete_branch": groupRefs,
		"rebase":        groupRebase,
		"start_agent":   groupAgents,
	} {
		if groups[tool] != group {
			t.Errorf("%s is in group %q, want %q", tool, groups[tool], group)
		}
	}
	for _, tool := range []string{"get_status", "get_diff", "recall"} {
		if group, ok := groups[tool]; ok {
			t.Errorf("%s only reads but is in group %q", tool, group)
		}
	}
}
