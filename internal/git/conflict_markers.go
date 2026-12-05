package git

import (
	"context"
	"slices"
	"strings"
)

// StagedConflictMarkers geeft de bestanden waarvan de index regels toevoegt die conflictmarkeringen zijn: wat een
// commit zou vastleggen als iemand een conflict half oploste.
func (r *Runner) StagedConflictMarkers(ctx context.Context, root string) ([]string, error) {
	// --check meldt met exitcode 2 ook witruimte; alleen de markeringen tellen. De melding is niet vertaald.
	result, err := r.Exec(ctx, root, true, "-c", "core.quotePath=false", "diff", "--cached", "--check", "--no-color")
	if err != nil {
		return nil, err
	}

	paths := []string{}
	for line := range strings.Lines(string(result.Stdout)) {
		// "<pad>:<regel>: leftover conflict marker"
		before, ok := strings.CutSuffix(strings.TrimRight(line, "\r\n"), ": leftover conflict marker")
		if !ok {
			continue
		}
		if i := strings.LastIndex(before, ":"); i > 0 && !slices.Contains(paths, before[:i]) {
			paths = append(paths, before[:i])
		}
	}

	return paths, nil
}
