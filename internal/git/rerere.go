package git

import (
	"context"
	"strings"
)

// rerere: git onthoudt hoe je een conflict oploste (in .git/rr-cache, gedeeld door alle worktrees) en past
// die oplossing toe als hetzelfde conflict terugkomt, bij een lange rebase of een merge die je herhaalt.

// RerereEnabled zegt of rerere aan staat: rerere.enabled in de config, uit welke scope ook.
func (r *Runner) RerereEnabled(ctx context.Context, root string) (bool, error) {
	out, err := r.Read(ctx, root, "config", "--type=bool", "--get", "rerere.enabled")
	if isExit(err, 1) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	return strings.TrimSpace(string(out)) == "true", nil
}

// SetRerere zet rerere.enabled in de config van deze repository op aan of uit. Uit is een expliciet "false":
// een leeg veld zou een globale instelling die aan staat niet overschrijven.
func (r *Runner) SetRerere(ctx context.Context, root string, enabled bool) error {
	value := "false"
	if enabled {
		value = "true"
	}

	return r.SetScopedConfig(ctx, root, "local", "rerere.enabled", value)
}

// RerereRemaining geeft de paden met een conflict dat rerere niet heeft opgelost (git rerere remaining):
// zonder opgeslagen oplossing, of niet te volgen (een submodule). Alleen betrouwbaar als rerere aan staat.
func (r *Runner) RerereRemaining(ctx context.Context, root string) ([]string, error) {
	out, err := r.Read(ctx, root, "rerere", "remaining")
	if err != nil {
		return nil, err
	}

	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			paths = append(paths, line)
		}
	}

	return paths, nil
}

// RerereForget vergeet de opgeslagen oplossing voor het conflict in path (git rerere forget). Het bestand
// moet nog een conflict hebben in de index.
func (r *Runner) RerereForget(ctx context.Context, root, path string) error {
	_, err := r.runEnv(ctx, root, false, nil, []string{"rerere", "forget", "--", path}, []string{"GIT_LITERAL_PATHSPECS=0"})

	return err
}

// CheckoutMerge maakt het conflict in path opnieuw in de werkmap, met conflictmarkeringen, uit de drie versies in
// de index (git checkout --merge). Wat er nu in de werkmap staat, gaat verloren.
func (r *Runner) CheckoutMerge(ctx context.Context, root, path string) error {
	_, err := r.Run(ctx, root, "checkout", "--merge", "--", path)

	return err
}
