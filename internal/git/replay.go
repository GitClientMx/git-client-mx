package git

import (
	"context"
	"strings"
)

// ReplayCommit is een commit die een rebase opnieuw zou toepassen of laten vallen.
type ReplayCommit struct {
	Hash    string
	Subject string
	// Merge: een merge-commit; een gewone rebase laat die weg.
	Merge bool
	// Published: de commit staat al op een remote branch.
	Published bool
}

// ReplayRange zijn de commits van head die niet in onto zitten, de oudste eerst, en het aantal
// commits van onto dat head mist. Beide zijn volledige hashes.
func (r *Runner) ReplayRange(ctx context.Context, root, head, onto string) (commits []ReplayCommit, behind int, err error) {
	if !FullHash(head) || !FullHash(onto) {
		return nil, 0, ErrInvalidRevision
	}

	// Wat onto heeft en head niet, staat bij Divergence van head naar onto vooraan.
	behind, _, err = r.Divergence(ctx, root, head, onto)
	if err != nil {
		return nil, 0, err
	}

	revisions := []string{head, "^" + onto}
	out, err := r.Read(ctx, root, append([]string{"log", "--reverse", "--topo-order", "--format=%H%x09%P%x09%s"}, append(revisions, "--")...)...)
	if err != nil {
		return nil, 0, err
	}
	local, err := r.Read(ctx, root, append(append([]string{"rev-list"}, revisions...), "--not", "--remotes")...)
	if err != nil {
		return nil, 0, err
	}
	unpublished := map[string]bool{}
	for _, hash := range strings.Fields(string(local)) {
		unpublished[hash] = true
	}

	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) != 3 {
			continue
		}
		commits = append(commits, ReplayCommit{
			Hash:      fields[0],
			Subject:   fields[2],
			Merge:     len(strings.Fields(fields[1])) > 1,
			Published: !unpublished[fields[0]],
		})
	}

	return commits, behind, nil
}
