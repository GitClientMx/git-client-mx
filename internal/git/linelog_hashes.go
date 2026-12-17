package git

import (
	"context"
	"strconv"
	"strings"
)

// maxChangedRanges is hoeveel regelbereiken per bestand ChangedRanges teruggeeft: meer dan dat is een herschreven bestand, en dan
// zegt een bereik niets meer over wat er bij hoort.
const maxChangedRanges = 10

// ChangedRanges geeft de regels van path in base die de wijziging van base naar head veranderde of verving, als bereiken van de
// oude versie, in de volgorde van het bestand. Een pure toevoeging heeft geen oude regels en telt niet mee. Is path hernoemd, dan
// is het pad in head het enige dat dit ziet: de lijst is dan leeg.
//
// Meer dan maxChangedRanges bereiken geeft de eerste maxChangedRanges.
func (r *Runner) ChangedRanges(ctx context.Context, root, base, head, path string) ([]LineRange, error) {
	if !ValidHash(base) || !ValidHash(head) {
		return nil, ErrInvalidRevision
	}
	if path == "" || strings.ContainsAny(path, "\x00\n") {
		return nil, ErrInvalidLineRange
	}

	out, err := r.Read(ctx, root, "diff", "-U0", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", base, head, "--", path)
	if err != nil {
		return nil, err
	}

	return parseOldRanges(string(out)), nil
}

// parseOldRanges leest de oude kant van de hunk-koppen (`@@ -a,b +c,d @@`) uit een diff zonder context: de regels a tot en met
// a+b-1. Een bereik zonder oude regels (b is 0) slaat het over.
func parseOldRanges(diff string) []LineRange {
	var ranges []LineRange

	for _, line := range strings.Split(diff, "\n") {
		if !strings.HasPrefix(line, "@@ -") {
			continue
		}
		old, _, _ := strings.Cut(strings.TrimPrefix(line, "@@ -"), " ")
		startText, countText, hasCount := strings.Cut(old, ",")

		start, err := strconv.Atoi(startText)
		if err != nil || start < 1 {
			continue
		}
		count := 1
		if hasCount {
			if count, err = strconv.Atoi(countText); err != nil {
				continue
			}
		}
		if count < 1 {
			continue
		}

		ranges = append(ranges, LineRange{Start: start, End: start + count - 1})
		if len(ranges) == maxChangedRanges {
			break
		}
	}

	return ranges
}

// LineLogHashes geeft de hashes van de commits die een van de regelbereiken van path veranderden (`git log -L`), de nieuwste eerst
// en hoogstens limit (0 is geen grens), vanaf revisie rev. Anders dan LineLogCounting zonder diffs: wie alleen wil weten welke commits het
// zijn, hoeft ze niet te lezen. Git volgt de regels zelf over hernoemingen heen.
//
// Dat kan traag zijn, vooral zonder limit: git leest de diff van elke commit van het bestand. Breek af met ctx.
func (r *Runner) LineLogHashes(ctx context.Context, root, path, rev string, ranges []LineRange, limit int) ([]string, error) {
	if !ValidRevision(rev) {
		return nil, ErrInvalidRevision
	}
	if len(ranges) == 0 {
		return nil, ErrInvalidLineRange
	}

	args := []string{"log", "--no-color", "--no-ext-diff", "--no-textconv", "--no-show-signature", "-s", "--format=%H"}
	for _, lines := range ranges {
		spec, err := lineSpec(path, lines)
		if err != nil {
			return nil, err
		}
		args = append(args, "-L"+spec)
	}
	if limit > 0 {
		args = append(args, "--max-count="+strconv.Itoa(limit))
	}
	args = append(args, "--end-of-options", rev)

	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return nil, err
	}

	return strings.Fields(string(out)), nil
}
