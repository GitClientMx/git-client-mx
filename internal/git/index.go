package git

import (
	"context"
	"errors"
	"strings"
)

// ErrNothingToCommit betekent dat er niets gestaged is om te committen.
var ErrNothingToCommit = errors.New("git: nothing to commit")

// Stage zet de wijzigingen in paths in de index: nieuwe en gewijzigde bestanden, maar ook
// verwijderde.
func (r *Runner) Stage(ctx context.Context, root string, paths []string) error {
	return r.withPaths(ctx, root, paths, "add", "--all")
}

// Unstage haalt paths uit de index terug naar de stand van HEAD. Op een branch zonder commits
// worden ze uit de index gehaald.
func (r *Runner) Unstage(ctx context.Context, root string, paths []string) error {
	// `reset` werkt ook zonder HEAD, anders dan `restore --staged`.
	return r.withPaths(ctx, root, paths, "reset", "--quiet")
}

// RestoreWorktree zet gevolgde bestanden in de werkmap terug naar de stand in de index.
// Wat er in de werkmap stond, is daarna weg.
func (r *Runner) RestoreWorktree(ctx context.Context, root string, paths []string) error {
	return r.withPaths(ctx, root, paths, "restore", "--worktree")
}

// withPaths voert een commando uit met paths via stdin. Zo past elk aantal paden, ook boven de
// grens die Windows aan een opdrachtregel stelt, en kan een pad nooit als optie gelezen worden.
func (r *Runner) withPaths(ctx context.Context, root string, paths []string, args ...string) error {
	if len(paths) == 0 {
		return nil
	}

	args = append(args, "--pathspec-from-file=-", "--pathspec-file-nul")
	_, err := r.RunInput(ctx, root, []byte(strings.Join(paths, "\x00")), args...)

	return err
}

// Commit maakt een commit van de index met message, of past met amend de laatste commit aan.
// Hooks draaien gewoon, net als op de opdrachtregel.
func (r *Runner) Commit(ctx context.Context, root, message string, amend bool) error {
	args := []string{"commit", "--quiet", "--file=-"}
	if amend {
		args = append(args, "--amend")
	} else {
		// Vooraf controleren in plaats van de melding van commit te lezen: die heeft meerdere
		// varianten en kan vertaald zijn.
		staged, err := r.HasStagedChanges(ctx, root)
		if err != nil {
			return err
		}
		if !staged {
			// Een merge mag zonder wijzigingen afgerond worden: wie elk conflict met de eigen
			// versie oplost, maakt nog steeds een merge-commit.
			op, err := r.Operation(ctx, root)
			if err != nil {
				return err
			}
			if op.Kind != OperationMerge {
				return ErrNothingToCommit
			}
		}
	}

	_, err := r.RunInput(ctx, root, []byte(message), args...)

	return err
}

// HasStagedChanges zegt of de index verschilt van HEAD (of, zonder commits, of hij iets bevat).
func (r *Runner) HasStagedChanges(ctx context.Context, root string) (bool, error) {
	_, err := r.Read(ctx, root, "diff", "--cached", "--quiet", "--ignore-submodules=none")
	switch {
	case err == nil:
		return false, nil
	case isExit(err, 1):
		return true, nil
	default:
		return false, err
	}
}

// LastCommitMessage geeft het volledige bericht van HEAD; leeg op een branch zonder commits.
func (r *Runner) LastCommitMessage(ctx context.Context, root string) (string, error) {
	out, err := r.Read(ctx, root, "log", "-1", "--format=%B")
	if isExit(err, 128) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	return strings.TrimRight(string(out), "\n"), nil
}

// GitDirs geeft de .git-map van de werkmap en de gedeelde map met refs. Die verschillen alleen
// bij een gekoppelde worktree (`git worktree add`).
func (r *Runner) GitDirs(ctx context.Context, root string) (gitDir, commonDir string, err error) {
	out, err := r.Read(ctx, root, "rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir")
	if err != nil {
		return "", "", err
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 2 {
		return "", "", errors.New("git rev-parse: unexpected output")
	}

	return strings.TrimSpace(lines[0]), strings.TrimSpace(lines[1]), nil
}
