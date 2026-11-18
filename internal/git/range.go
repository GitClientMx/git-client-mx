package git

import (
	"context"
	"regexp"
	"slices"
	"strconv"
)

// RangeCommits geeft de eigen commits van head die nog niet in base zitten (`base..head`), de
// oudste eerst. Merge-commits blijven weg: bij een agent-branch is dat een merge van de basis
// erin, en die zegt niets over zijn werk.
func (r *Runner) RangeCommits(ctx context.Context, root, base, head string) ([]Commit, error) {
	if !ValidHash(base) || !ValidHash(head) {
		return nil, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "log", "--no-merges", "--reverse", "--topo-order", "--format="+logFormat, "--end-of-options", base+".."+head, "--")
	if err != nil {
		return nil, err
	}

	return parseCommits(out)
}

// RangeStat telt wat een merge van head in base zou binnenbrengen, net als
// `git diff --shortstat base...head`: gewijzigde bestanden, toegevoegde en weggehaalde regels.
func (r *Runner) RangeStat(ctx context.Context, root, base, head string) (files, insertions, deletions int, err error) {
	from, err := r.MergeBase(ctx, root, base, head)
	if err != nil {
		return 0, 0, 0, err
	}

	out, err := r.Read(ctx, root, "diff", "--shortstat", "--find-renames", "--no-ext-diff", "--end-of-options", from, head, "--")
	if err != nil {
		return 0, 0, 0, err
	}

	files, insertions, deletions = parseShortStat(string(out))

	return files, insertions, deletions, nil
}

// shortStatPattern leest " 3 files changed, 10 insertions(+), 2 deletions(-)"; elk deel kan
// ontbreken, en git zegt "1 file" en "1 insertion".
var shortStatPattern = regexp.MustCompile(`(\d+) (files? changed|insertions?\(\+\)|deletions?\(-\))`)

func parseShortStat(text string) (files, insertions, deletions int) {
	for _, match := range shortStatPattern.FindAllStringSubmatch(text, -1) {
		n, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		switch {
		case slices.Contains([]string{"file changed", "files changed"}, match[2]):
			files = n
		case match[2][0] == 'i':
			insertions = n
		default:
			deletions = n
		}
	}

	return files, insertions, deletions
}
