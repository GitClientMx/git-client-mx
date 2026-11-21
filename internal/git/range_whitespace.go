package git

import (
	"context"
	"fmt"
	"strings"
)

// RangeContentFiles geeft de bestanden waarvan head sinds het afsplitspunt met base meer
// veranderde dan witruimte: wat overblijft als git alle witruimte negeert (`diff -w`). Een bestand
// dat in RangeFiles staat maar hier niet, is alleen herformatteerd (inspringing, regeleinden). Een
// binair bestand telt als inhoud. De sleutel is het nieuwe pad.
func (r *Runner) RangeContentFiles(ctx context.Context, root, base, head string) (map[string]bool, error) {
	from, err := r.MergeBase(ctx, root, base, head)
	if err != nil {
		return nil, err
	}
	if !ValidHash(from) || !ValidHash(head) {
		return nil, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "diff", "-z", "--numstat", "-w", "--find-renames", "--no-ext-diff", "--end-of-options", from, head, "--")
	if err != nil {
		return nil, err
	}

	return parseContentFiles(out)
}

// parseContentFiles leest `--numstat -z`: de paden met minstens één toegevoegde of verwijderde
// regel, of met een binaire wijziging.
func parseContentFiles(out []byte) (map[string]bool, error) {
	files := map[string]bool{}

	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		if fields[i] == "" {
			continue
		}
		parts := strings.SplitN(fields[i], "\t", 3)
		if len(parts) != 3 {
			return nil, fmt.Errorf("git: unexpected numstat entry %q", fields[i])
		}

		path := parts[2]
		if path == "" {
			// Een hernoeming: daarna volgen het oude en het nieuwe pad.
			if i+2 >= len(fields) || fields[i+2] == "" {
				return nil, fmt.Errorf("git: numstat rename without both paths: %q", fields[i])
			}
			path = fields[i+2]
			i += 2
		}
		if parts[0] != "0" || parts[1] != "0" {
			files[path] = true
		}
	}

	return files, nil
}
