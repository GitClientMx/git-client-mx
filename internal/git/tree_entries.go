package git

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// ReadChange is een bestand dat verschilt tussen twee commits, met wat de leesvolgorde (nice 70) nodig
// heeft: het kenmerk (blob) van de nieuwe versie en het aantal regels.
type ReadChange struct {
	CommitFile
	// Blob is het kenmerk van de nieuwe versie van het bestand; bij een verwijderd bestand alleen nullen.
	Blob string
	// Added en Deleted zijn de regels van dit bestand; Binary zegt dat git ze niet telt.
	Added, Deleted int
	Binary         bool
}

// ReadChanges geeft de bestanden die verschillen tussen de commits from en to, met hernoemingen, de
// blob van de nieuwe versie en de regels per bestand: `git diff-tree --raw` en `--numstat`.
func (r *Runner) ReadChanges(ctx context.Context, root, from, to string) ([]ReadChange, error) {
	if !ValidHash(from) || !ValidHash(to) {
		return nil, ErrInvalidRevision
	}

	raw, err := r.Read(ctx, root, "diff-tree", "-r", "-z", "--raw", "--find-renames", "--no-commit-id", "--end-of-options", from, to)
	if err != nil {
		return nil, err
	}
	entries, err := parseRaw(raw)
	if err != nil {
		return nil, err
	}

	stat, err := r.Read(ctx, root, "diff-tree", "-r", "-z", "--numstat", "--find-renames", "--no-commit-id", "--end-of-options", from, to)
	if err != nil {
		return nil, err
	}
	counts, err := parseFileCounts(stat)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		if count, ok := counts[entries[i].Path]; ok {
			entries[i].Added, entries[i].Deleted, entries[i].Binary = count.added, count.deleted, count.binary
		}
	}

	return entries, nil
}

// parseRaw leest `diff-tree --raw -z`: ":oudmode nieuwmode oudblob nieuwblob status", daarna het pad, bij een
// hernoeming of kopie het oude en het nieuwe pad.
func parseRaw(out []byte) ([]ReadChange, error) {
	var entries []ReadChange

	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	for i := 0; i < len(fields); i++ {
		head := fields[i]
		if head == "" {
			continue
		}

		parts := strings.Fields(head)
		if len(parts) != 5 || !strings.HasPrefix(parts[0], ":") {
			return nil, fmt.Errorf("git diff-tree: unexpected raw entry %q", head)
		}
		status := parts[4]

		switch status[0] {
		case 'R', 'C':
			if i+2 >= len(fields) {
				return nil, fmt.Errorf("git diff-tree: unexpected output near %q", head)
			}
			entries = append(entries, ReadChange{CommitFile: CommitFile{OrigPath: fields[i+1], Path: fields[i+2], Change: changeKind(status[0])}, Blob: parts[3]})
			i += 2
		default:
			if i+1 >= len(fields) {
				return nil, fmt.Errorf("git diff-tree: unexpected output near %q", head)
			}
			entries = append(entries, ReadChange{CommitFile: CommitFile{Path: fields[i+1], Change: changeKind(status[0])}, Blob: parts[3]})
			i++
		}
	}

	return entries, nil
}

// fileCount zijn de regels van één bestand uit --numstat.
type fileCount struct {
	added, deleted int
	binary         bool
}

// parseFileCounts leest `--numstat -z` per bestand, met het nieuwe pad als sleutel.
func parseFileCounts(out []byte) (map[string]fileCount, error) {
	counts := map[string]fileCount{}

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
			if i+2 >= len(fields) || fields[i+2] == "" {
				return nil, fmt.Errorf("git: numstat rename without both paths: %q", fields[i])
			}
			path = fields[i+2]
			i += 2
		}

		if parts[0] == "-" || parts[1] == "-" {
			counts[path] = fileCount{binary: true}

			continue
		}
		added, errAdded := strconv.Atoi(parts[0])
		deleted, errDeleted := strconv.Atoi(parts[1])
		if errAdded != nil || errDeleted != nil {
			return nil, fmt.Errorf("git: unexpected numstat counts %q", fields[i])
		}
		counts[path] = fileCount{added: added, deleted: deleted}
	}

	return counts, nil
}
