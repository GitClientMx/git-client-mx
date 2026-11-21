package git

import (
	"context"
	"strings"
)

// Range-diff tussen twee rondes van een branch (nice 66): wat er tussen twee versies van dezelfde
// reeks commits veranderde. Het werk doet `git range-diff`; hier alleen het aanroepen en het
// opzoeken van eerdere standen van een branch in zijn reflog.

// RoundDiff draait `git range-diff oldBase..oldTip newBase..newTip` en geeft de uitvoer zoals git
// hem schrijft, zonder kleur: per commit een kopregel met "=" (gelijk), "!" (veranderd), "<"
// (alleen oud) of ">" (alleen nieuw), en bij "!" de diff van de twee diffs.
func (r *Runner) RoundDiff(ctx context.Context, root, oldBase, oldTip, newBase, newTip string) ([]byte, error) {
	for _, hash := range []string{oldBase, oldTip, newBase, newTip} {
		if !ValidHash(hash) {
			return nil, ErrInvalidRevision
		}
	}

	return r.Read(ctx, root, "range-diff", "--no-color", "--end-of-options", oldBase+".."+oldTip, newBase+".."+newTip)
}

// BranchTips geeft de commits waar de lokale branch stond, volgens zijn reflog: de nieuwste eerst, elke
// hash één keer. Een branch zonder reflog geeft niets terug.
func (r *Runner) BranchTips(ctx context.Context, root, branch string) ([]string, error) {
	if !safeRefName(branch) {
		return nil, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "reflog", "show", "--format=%H", "--end-of-options", "refs/heads/"+branch, "--")
	if isExit(err, 128) {
		// De branch bestaat niet, of heeft geen reflog.
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var tips []string
	seen := map[string]bool{}
	for line := range strings.SplitSeq(string(out), "\n") {
		hash := strings.TrimSpace(line)
		if ValidHash(hash) && !seen[hash] {
			seen[hash] = true
			tips = append(tips, hash)
		}
	}

	return tips, nil
}
