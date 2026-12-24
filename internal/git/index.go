package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ErrNothingToCommit betekent dat er niets gestaged is om te committen.
var ErrNothingToCommit = errors.New("git: nothing to commit")

// Stage zet de wijzigingen in paths in de index: nieuwe en gewijzigde bestanden, maar ook
// verwijderde.
//
// Een pad dat nergens meer is, niet in de werkmap en niet in de index, slaat Stage over. Zo'n
// bestand was nieuw en is alweer weg voordat de app het wist (een tijdelijk bestand van een build
// of een ander programma); er valt niets te stagen, en git zou anders de hele opdracht weigeren
// ("pathspec ... did not match any files").
func (r *Runner) Stage(ctx context.Context, root string, paths []string) error {
	paths, err := r.withoutVanished(ctx, root, paths)
	if err != nil {
		return err
	}

	return r.withPaths(ctx, root, paths, "add", "--all")
}

// StageExecutable zet paths in de index als uitvoerbaar bestand (git add --chmod=+x). Op Windows,
// waar git init core.fileMode=false zet, komt een nieuw script anders als 100644 in de commit, en
// weigert Linux het daarna (./gradlew: Permission denied).
func (r *Runner) StageExecutable(ctx context.Context, root string, paths []string) error {
	return r.withPaths(ctx, root, paths, "add", "--chmod=+x")
}

// withoutVanished laat de paden weg die niet in de werkmap staan en ook niet in de index. Een
// gevolgd bestand dat uit de werkmap verdween, blijft: dat is een verwijdering om te stagen.
func (r *Runner) withoutVanished(ctx context.Context, root string, paths []string) ([]string, error) {
	var missing []string

	for _, p := range paths {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p))); err != nil {
			missing = append(missing, p)
		}
	}

	if len(missing) == 0 {
		return paths, nil
	}

	// Alleen als er iets ontbreekt: de gevolgde bestanden die uit de werkmap weg zijn.
	out, err := r.Run(ctx, root, "ls-files", "-z", "--deleted")
	if err != nil {
		return nil, err
	}

	deleted := make(map[string]bool)
	for _, p := range strings.Split(string(out), "\x00") {
		deleted[p] = true
	}

	kept := make([]string, 0, len(paths))
	for _, p := range paths {
		if !slices.Contains(missing, p) || deleted[p] {
			kept = append(kept, p)
		}
	}

	return kept, nil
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
	return r.commit(ctx, root, message, amend, false, nil)
}

// CommitWithCoAuthors is Commit (met skipHooks: zonder hooks) met voor elke mede-auteur een trailer
// Co-authored-by (git commit --trailer, vanaf git 2.32).
func (r *Runner) CommitWithCoAuthors(ctx context.Context, root, message string, amend, skipHooks bool, coAuthors []CoAuthor) error {
	return r.commit(ctx, root, message, amend, skipHooks, coAuthors)
}

// CommitSignedOff is CommitWithCoAuthors met de trailer Signed-off-by van de committer (--signoff).
// Staat die regel al in het bericht, dan komt hij er niet nog een keer bij: git zelf kijkt alleen
// naar de laatste regel, en na een Co-authored-by zou een amend hem verdubbelen.
func (r *Runner) CommitSignedOff(ctx context.Context, root, message string, amend, skipHooks bool, coAuthors []CoAuthor) error {
	if r.signedOffByCommitter(ctx, root, message) {
		return r.commit(ctx, root, message, amend, skipHooks, coAuthors)
	}

	return r.commit(ctx, root, message, amend, skipHooks, coAuthors, "--signoff")
}

// signedOffByCommitter zegt of message al de Signed-off-by-regel van de committer heeft. Zonder
// identiteit niet; de commit zelf meldt dan wat er ontbreekt.
func (r *Runner) signedOffByCommitter(ctx context.Context, root, message string) bool {
	out, err := r.Read(ctx, root, "var", "GIT_COMMITTER_IDENT")
	if err != nil {
		return false
	}
	// "Naam <e-mail> tijd zone"
	end := strings.LastIndex(string(out), ">")
	if end < 0 {
		return false
	}
	line := "Signed-off-by: " + string(out[:end+1])

	return slices.ContainsFunc(strings.Split(message, "\n"), func(found string) bool { return strings.TrimSpace(found) == line })
}

func (r *Runner) commit(ctx context.Context, root, message string, amend, skipHooks bool, coAuthors []CoAuthor, extra ...string) error {
	args := append([]string{"commit", "--quiet", "--file=-"}, extra...)
	for _, coAuthor := range coAuthors {
		trailer, err := coAuthor.Trailer()
		if err != nil {
			return err
		}

		args = append(args, "--trailer", trailer)
	}
	if skipHooks {
		args = append(args, "--no-verify")
	}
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
