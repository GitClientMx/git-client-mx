package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Een stash van alleen de gekozen bestanden. `git stash push -- <paden>` kan dat niet: het neemt ook
// andere gestagede bestanden in de stash mee, terwijl die gewoon blijven staan, en het weigert een
// bestand dat met `git rm` verwijderd is. Daarom bouwt PushStashPaths de stash zelf, in het formaat
// van git: een commit met als ouders HEAD, de index en zo nodig de niet-gevolgde bestanden. De bomen
// komen uit tijdelijke indexen, zodat de index van de gebruiker pas verandert als de stash bestaat.

// ErrConflictedFiles betekent dat er onopgeloste conflicten zijn; dan is er niet te stashen.
var ErrConflictedFiles = errors.New("git: there are unresolved conflicts")

// ErrSubmodulePath betekent dat een gekozen pad een submodule of een geneste repository is.
var ErrSubmodulePath = errors.New("git: a submodule or nested repository cannot be stashed")

// ErrUnchangedPath betekent dat een gekozen pad geen wijzigingen heeft.
var ErrUnchangedPath = errors.New("git: a selected file has no changes")

// ErrStashWouldOverwrite betekent dat het terugzetten van de gekozen paden een bestand zou wissen dat niet gekozen is.
var ErrStashWouldOverwrite = errors.New("git: a file that is not selected is in the way; select it too, or move it")

// stashSelection zijn de gekozen paden, verdeeld naar wat ermee moet gebeuren.
type stashSelection struct {
	// staged zijn de paden waarvan de index afwijkt van HEAD.
	staged []string
	// worktree zijn de paden waarvan de stand in de werkmap in de stash komt.
	worktree []string
	// untracked zijn de niet-gevolgde bestanden.
	untracked []string
	// added staan niet in HEAD, inHead wel: samen alles wat terug naar HEAD moet.
	added  []string
	inHead []string
}

// PushStashPaths bergt de wijzigingen van paths op, gestaged en niet gestaged, ook als een pad
// niet-gevolgd is; de rest van de werkmap en de index blijft zoals hij is. Bij een hernoemd bestand
// gaat het oude pad mee. Een leeg bericht maakt zoals git "WIP on …". Geeft de hash van de stash.
func (r *Runner) PushStashPaths(ctx context.Context, root, message string, paths []string) (string, error) {
	if len(paths) == 0 {
		return "", ErrNothingToStash
	}

	status, err := r.Status(ctx, root)
	if err != nil {
		return "", err
	}
	selection, err := selectForStash(status.Files, paths)
	if err != nil {
		return "", err
	}

	if selection.overwrites(root) {
		return "", ErrStashWouldOverwrite
	}

	head, err := r.Head(ctx, root)
	if err != nil {
		return "", err
	}
	if head.Commit == "" {
		// Net als git stash: zonder commit is er niets om de wijzigingen tegen te bewaren.
		return "", ErrNothingToStash
	}

	hash, subject, err := r.buildStash(ctx, root, head, message, selection)
	if err != nil {
		return "", err
	}
	// Eerst bewaren, dan pas weghalen: mislukt het terugzetten, dan staat het werk al in de lijst.
	if _, err := r.Run(ctx, root, "stash", "store", "--message", subject, hash); err != nil {
		return "", err
	}

	return hash, r.removeStashed(ctx, root, selection)
}

// overwrites zegt of het terugzetten uit HEAD iets zou wissen dat niet in de stash komt: een bestand dat de plaats van een
// map innam, of nieuwe bestanden in een map die de plaats van een bestand innam.
func (s stashSelection) overwrites(root string) bool {
	return FileInWay(root, s.inHead, slices.Concat(s.worktree, s.untracked))
}

// selectForStash zoekt paths op in de status. Een pad kan er twee keer staan: verwijderd in de
// index en opnieuw aangemaakt als niet-gevolgd bestand.
func selectForStash(files []FileStatus, paths []string) (stashSelection, error) {
	wanted := make(map[string]bool, len(paths))
	for _, p := range paths {
		wanted[p] = false
	}

	var chosen []FileStatus
	// untracked zijn alle niet-gevolgde paden, ook de niet gekozen.
	untracked := map[string]bool{}
	for _, f := range files {
		if f.Unstaged == ChangeUntracked {
			untracked[f.Path] = true
		}
		if f.Conflict != ConflictNone {
			return stashSelection{}, ErrConflictedFiles
		}
		if _, ok := wanted[f.Path]; !ok {
			continue
		}
		if f.Submodule || strings.HasSuffix(f.Path, "/") {
			return stashSelection{}, fmt.Errorf("%w: %s", ErrSubmodulePath, f.Path)
		}
		wanted[f.Path] = true
		chosen = append(chosen, f)
	}
	for path, found := range wanted {
		if !found {
			return stashSelection{}, fmt.Errorf("%w: %s", ErrUnchangedPath, path)
		}
	}

	var s stashSelection
	for _, f := range chosen {
		if f.Unstaged == ChangeUntracked {
			s.untracked = append(s.untracked, f.Path)

			continue
		}

		if f.Staged != ChangeNone {
			s.staged = append(s.staged, f.Path)
		}
		// Staat er op dit pad ook een niet-gevolgd bestand, dan hoort dat bij untracked en niet hier.
		if !untracked[f.Path] {
			s.worktree = append(s.worktree, f.Path)
		}
		if isNewPath(f.Staged) || isNewPath(f.Unstaged) {
			s.added = append(s.added, f.Path)
		} else {
			s.inHead = append(s.inHead, f.Path)
		}

		// Een hernoeming is twee paden: zonder het oude blijft de helft achter.
		if f.OrigPath != "" && (f.Staged == ChangeRenamed || f.Unstaged == ChangeRenamed) {
			if f.Staged == ChangeRenamed {
				s.staged = append(s.staged, f.OrigPath)
			}
			// Een nieuw bestand op de oude naam is een eigen wijziging: gekozen gaat het mee als niet-gevolgd bestand,
			// anders houdt overwrites de stash tegen.
			if !untracked[f.OrigPath] {
				s.worktree = append(s.worktree, f.OrigPath)
			}
			s.inHead = append(s.inHead, f.OrigPath)
		}
	}

	return s, nil
}

// isNewPath zegt of een wijziging een pad oplevert dat HEAD niet heeft.
func isNewPath(change ChangeKind) bool {
	return change == ChangeAdded || change == ChangeRenamed || change == ChangeCopied
}

// buildStash maakt de commits van de stash en geeft de hash en de regel voor de lijst.
func (r *Runner) buildStash(ctx context.Context, root string, head Head, message string, s stashSelection) (hash, subject string, err error) {
	dir, err := os.MkdirTemp("", "git-client-mx-stash-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(dir)

	env := []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}
	indexTree, err := r.stashIndexTree(ctx, root, head.Commit, env, s.staged)
	if err != nil {
		return "", "", err
	}

	// De werkmap bouwt voort op de index, net als bij git stash.
	if err := r.updateIndexPaths(ctx, root, env, s.worktree); err != nil {
		return "", "", err
	}
	worktreeTree, err := r.writeTree(ctx, root, env)
	if err != nil {
		return "", "", err
	}

	base, subject, err := r.stashNames(ctx, root, head, message)
	if err != nil {
		return "", "", err
	}

	indexCommit, err := r.commitStashTree(ctx, root, indexTree, "index on "+base, head.Commit)
	if err != nil {
		return "", "", err
	}
	parents := []string{head.Commit, indexCommit}

	if len(s.untracked) > 0 {
		untrackedCommit, err := r.stashUntrackedCommit(ctx, root, filepath.Join(dir, "untracked"), base, s.untracked)
		if err != nil {
			return "", "", err
		}
		parents = append(parents, untrackedCommit)
	}

	hash, err = r.commitStashTree(ctx, root, worktreeTree, subject, parents...)

	return hash, subject, err
}

// stashNames geeft wat git in de berichten van een stash zet: base ("<branch>: <hash> <onderwerp>")
// en de regel voor de lijst.
func (r *Runner) stashNames(ctx context.Context, root string, head Head, message string) (base, subject string, err error) {
	branch := head.Branch
	if branch == "" {
		branch = "(no branch)"
	}
	out, err := r.Read(ctx, root, "log", "-1", "--format=%h %s", head.Commit)
	if err != nil {
		return "", "", err
	}
	base = branch + ": " + strings.TrimSpace(string(out))
	if message != "" {
		return base, "On " + branch + ": " + message, nil
	}

	return base, "WIP on " + base, nil
}

// stashIndexTree is HEAD met daarop de gestagede wijzigingen van paths, in de index van env.
func (r *Runner) stashIndexTree(ctx context.Context, root, head string, env, paths []string) (string, error) {
	if _, err := r.runEnv(ctx, root, false, nil, indexArgs("read-tree", head), env); err != nil {
		return "", err
	}

	if len(paths) > 0 {
		out, err := r.Read(ctx, root, "ls-files", "--stage", "-z")
		if err != nil {
			return "", err
		}
		// Elke regel is "<modus> <hash> <stage>\t<pad>", wat --index-info zo weer inleest.
		entries := map[string]string{}
		for _, line := range strings.Split(string(out), "\x00") {
			if _, path, found := strings.Cut(line, "\t"); found {
				entries[path] = line
			}
		}

		// Eerst de verwijderingen, zodat een map die een bestand wordt (of andersom) niet botst.
		var removed, present []string
		for _, path := range paths {
			if line, ok := entries[path]; ok {
				present = append(present, line)
			} else {
				removed = append(removed, "0 "+strings.Repeat("0", len(head))+"\t"+path)
			}
		}
		input := []byte(strings.Join(append(removed, present...), "\x00") + "\x00")
		if _, err := r.runEnv(ctx, root, false, input, indexArgs("update-index", "-z", "--index-info"), env); err != nil {
			return "", err
		}
	}

	return r.writeTree(ctx, root, env)
}

// stashUntrackedCommit is de derde ouder van een stash: alleen de niet-gevolgde bestanden, zonder ouder.
func (r *Runner) stashUntrackedCommit(ctx context.Context, root, index, base string, paths []string) (string, error) {
	env := []string{"GIT_INDEX_FILE=" + index}
	if err := r.updateIndexPaths(ctx, root, env, paths); err != nil {
		return "", err
	}
	tree, err := r.writeTree(ctx, root, env)
	if err != nil {
		return "", err
	}

	return r.commitStashTree(ctx, root, tree, "untracked files on "+base)
}

// updateIndexPaths zet de stand van paths in de werkmap in de index van env; wat er niet meer is,
// gaat eruit. Anders dan `git add` klaagt update-index niet over een pad dat nergens meer staat.
func (r *Runner) updateIndexPaths(ctx context.Context, root string, env, paths []string) error {
	if len(paths) == 0 {
		return nil
	}

	input := []byte(strings.Join(paths, "\x00") + "\x00")
	args := []string{"-c", "core.splitIndex=false", "update-index", "--add", "--remove", "--replace", "-z", "--stdin"}
	_, err := r.runEnv(ctx, root, false, input, args, env)

	return err
}

func (r *Runner) writeTree(ctx context.Context, root string, env []string) (string, error) {
	out, err := r.runEnv(ctx, root, false, nil, indexArgs("write-tree"), env)
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// commitStashTree maakt een commit van tree met de identiteit van de gebruiker, zoals git stash.
func (r *Runner) commitStashTree(ctx context.Context, root, tree, message string, parents ...string) (string, error) {
	args := []string{"commit-tree", tree}
	for _, parent := range parents {
		args = append(args, "-p", parent)
	}
	out, err := r.RunInput(ctx, root, []byte(message+"\n"), append(args, "-F", "-")...)
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// removeStashed zet de opgeborgen bestanden terug naar HEAD en haalt de niet-gevolgde weg. De
// volgorde telt: eerst weg wat HEAD niet heeft, want op die plek kan HEAD iets anders terugzetten.
func (r *Runner) removeStashed(ctx context.Context, root string, s stashSelection) error {
	for _, path := range s.untracked {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(path))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		removeEmptyParents(root, path)
	}

	for _, paths := range [][]string{s.added, s.inHead} {
		if err := r.withPaths(ctx, root, paths, "restore", "--source=HEAD", "--staged", "--worktree"); err != nil {
			return err
		}
	}

	return nil
}

// removeEmptyParents haalt de mappen boven path weg die leeg achterblijven, tot aan root.
func removeEmptyParents(root, path string) {
	for dir := filepath.Dir(filepath.FromSlash(path)); dir != "."; dir = filepath.Dir(dir) {
		// Remove weigert een map die niet leeg is; dan zijn de mappen erboven dat ook niet.
		if err := os.Remove(filepath.Join(root, dir)); err != nil {
			return
		}
	}
}
