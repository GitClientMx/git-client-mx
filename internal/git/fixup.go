package git

import (
	"context"
	"strconv"
	"strings"
)

// Een fixup: de gestagede wijzigingen als `fixup!`-commit voor een eerdere commit, die een
// autosquash-rebase er daarna in opneemt.

// CommitFixup maakt van de gestagede wijzigingen de commit `fixup! <onderwerp van target>`. target
// is een volledige of verkorte hash.
func (r *Runner) CommitFixup(ctx context.Context, root, target string) error {
	if !ValidHash(target) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "commit", "--fixup="+target)

	return err
}

// Autosquash bouwt de commits na base opnieuw op en voegt elke `fixup!`-commit samen met de commit
// die hij herstelt. Een lege base is vanaf de eerste commit (`--root`).
//
// De todo-lijst gaat ongelezen door (GIT_SEQUENCE_EDITOR=true): de gebruiker koos al welke commit
// het wordt. Wijzigingen die niet gestaged waren, gaan met --autostash opzij en komen terug. Net
// als bij InteractiveRebase een rechte lijn, zonder wat de config eraan toevoegt.
func (r *Runner) Autosquash(ctx context.Context, root, base string) error {
	args := []string{"rebase", "--interactive", "--autosquash", "--autostash", "--no-rebase-merges", "--no-update-refs"}
	switch {
	case base == "":
		args = append(args, "--root")
	case ValidHash(base):
		args = append(args, "--end-of-options", base)
	default:
		return ErrInvalidRevision
	}

	_, err := r.runEnv(ctx, root, false, nil, args, []string{"GIT_SEQUENCE_EDITOR=true"})

	return err
}

// StagedTouches geeft per bestand de regels van HEAD die de gestagede wijzigingen raken: elke
// verwijderde of veranderde regel, en bij een hunk die alleen iets toevoegt de regel ernaast.
// Het zijn regelnummers zoals in HEAD, bedoeld voor blame. Bestanden die nieuw zijn, ontbreken.
func (r *Runner) StagedTouches(ctx context.Context, root string) (map[string][]int, error) {
	out, err := r.Read(ctx, root, "diff", "--cached", "--name-only", "-z", "--no-renames", "--diff-filter=MD")
	if err != nil {
		return nil, err
	}

	touches := map[string][]int{}
	for _, path := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if path == "" {
			continue
		}

		diff, err := r.DiffIndex(ctx, root, path, "")
		if err != nil {
			return nil, err
		}
		for _, hunk := range diff.Hunks {
			touches[path] = append(touches[path], hunkTouches(hunk)...)
		}
	}

	return touches, nil
}

// hunkTouches zijn de regels van HEAD die een hunk raakt; zie StagedTouches.
func hunkTouches(hunk Hunk) []int {
	var lines []int
	for _, line := range hunk.Lines {
		if line.Kind == LineDeleted && line.OldNumber > 0 {
			lines = append(lines, line.OldNumber)
		}
	}
	if len(lines) > 0 {
		return lines
	}

	// Alleen toegevoegd: de dichtstbijzijnde bestaande regel, eerst die erboven.
	previous := 0
	for _, line := range hunk.Lines {
		switch {
		case line.Kind == LineContext && line.OldNumber > 0:
			previous = line.OldNumber
		case line.Kind == LineAdded && previous > 0:
			return []int{previous}
		case line.Kind == LineAdded:
			for _, next := range hunk.Lines {
				if next.Kind == LineContext && next.OldNumber > 0 {
					return []int{next.OldNumber}
				}
			}

			return nil
		}
	}

	return nil
}

// LinearTail geeft de hashes van de laatste commits van HEAD, de nieuwste eerst: hoogstens limit, en
// tot de eerste merge-commit (die zelf niet meer). Een rebase bouwt geen merges opnieuw op, dus
// verder terug kan een fixup niet.
func (r *Runner) LinearTail(ctx context.Context, root string, limit int) ([]string, error) {
	out, err := r.Read(ctx, root, "rev-list", "--first-parent", "--parents", "--max-count="+strconv.Itoa(limit), "HEAD")
	if isExit(err, 128) {
		// Een branch zonder commits.
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var hashes []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || len(fields) > 2 {
			break
		}
		hashes = append(hashes, fields[0])
	}

	return hashes, nil
}
