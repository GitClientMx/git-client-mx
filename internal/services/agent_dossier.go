package services

import (
	"context"
	"path/filepath"

	"git-client-mx/internal/textutil"
)

// AgentDossier geeft agents het merge-dossier van hun eigen branch: de MCP-tool get_merge_dossier.
// Net als AgentReporter en AgentQueue hoort hij niet bij de bindings van de frontend.
type AgentDossier struct {
	dossiers *DossierService
}

// NewAgentDossier maakt een AgentDossier voor dossiers.
func NewAgentDossier(dossiers *DossierService) *AgentDossier {
	return &AgentDossier{dossiers: dossiers}
}

// Dossier geeft het dossier van de worktree waar path in ligt, voor een merge in de branch van de
// repository waar hij bij hoort: wat de gebruiker te zien krijgt voor hij mergt. path is, zoals bij
// report_status, een absoluut pad in een worktree van een repository die in de app open is.
func (a *AgentDossier) Dossier(ctx context.Context, path string) (MergeDossier, error) {
	if path == "" || !filepath.IsAbs(path) {
		return MergeDossier{}, invalidArgument("worktree must be an absolute path")
	}

	root, worktree := a.dossiers.workspace.worktreeOf(ctx, path)
	if root == "" {
		return MergeDossier{}, invalidArgument("not a worktree of a repository that is open in Git Client MX: " + textutil.Clip(path, 200))
	}

	return a.dossiers.Dossier(ctx, root, worktree)
}
