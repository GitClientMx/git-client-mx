package git

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Het vangnet: snapshots van ongecommit werk (zie services.SnapshotService). Een snapshot is een
// gewone commit met de werkmap zoals hij is als tree (gewijzigde, gestagede en niet-gevolgde
// bestanden, zonder de genegeerde) en HEAD als ouder. Hij komt in de reflog van een verborgen ref
// per worktree, refs/git-client-mx/snapshots/<worktree>, zoals git stash zijn stashes in de reflog
// van refs/stash bewaart: zo ruimt git ze niet op, en toont `git log --all` in de terminal er
// hoogstens één per worktree.
//
// De index en de werkmap van de gebruiker blijven onaangeroerd: alles loopt via een tijdelijke
// kopie van de index (GIT_INDEX_FILE).

// SnapshotRefPrefix is waar de refs van de snapshots staan, één per worktree.
const SnapshotRefPrefix = "refs/git-client-mx/snapshots/"

// snapshotIdentity is de auteur van een snapshot: vast, zodat een snapshot ook lukt zonder
// user.name en user.email.
var snapshotIdentity = []string{
	"GIT_AUTHOR_NAME=Git Client MX",
	"GIT_AUTHOR_EMAIL=snapshots@git-client-mx.invalid",
	"GIT_COMMITTER_NAME=Git Client MX",
	"GIT_COMMITTER_EMAIL=snapshots@git-client-mx.invalid",
}

// indexArgs zijn de argumenten voor een commando dat in de tijdelijke index schrijft. Met
// core.safecrlf=true weigert git een bestand met gemengde regeleinden; een snapshot moet het dan
// toch bewaren. Een gesplitste index zou bij het schrijven een gedeeld indexbestand in de .git-map
// van de gebruiker maken.
func indexArgs(args ...string) []string {
	return append([]string{"-c", "core.safecrlf=false", "-c", "core.splitIndex=false", "-c", "advice.addEmbeddedRepo=false"}, args...)
}

// TreeEntry is een bestand in een tree: modus en object.
type TreeEntry struct {
	Mode string
	Hash string
}

// TreeChange is een pad dat verschilt tussen twee trees; een kant waar het pad niet bestaat, heeft
// een lege Hash.
type TreeChange struct {
	Path string
	Old  TreeEntry
	New  TreeEntry
}

// SnapshotEntry is een snapshot uit de reflog van een snapshot-ref.
type SnapshotEntry struct {
	// Ref is de volledige naam van de ref (SnapshotRefPrefix + worktree).
	Ref  string
	Hash string
	// Parent is HEAD toen de snapshot gemaakt werd; leeg zonder commits.
	Parent string
	// Time is wanneer de snapshot in de reflog kwam.
	Time    time.Time
	Message string
	// Files zijn de paden die de snapshot verandert tegenover Parent, als daarom gevraagd is.
	Files []string
}

// WorktreeTree legt de werkmap in root vast als tree, zonder index of werkmap aan te raken: een
// kopie van de index uit gitDir, daarin de gewijzigde en verwijderde gevolgde bestanden en de
// niet-gevolgde (niet de genegeerde), en daarvan de tree. Niet-gevolgde bestanden groter dan
// maxFileBytes blijven erbuiten; skipped zijn hun paden.
func (r *Runner) WorktreeTree(ctx context.Context, root, gitDir string, maxFileBytes int64) (tree string, skipped []string, err error) {
	index, cleanup, err := copyIndex(gitDir)
	if err != nil {
		return "", nil, err
	}
	defer cleanup()

	env := []string{"GIT_INDEX_FILE=" + index}

	// --ignore-errors: een bestand dat niet te lezen is (op Windows open in een ander programma),
	// laat de rest niet mislukken. git eindigt dan met exitcode 1, maar schrijft de index wel.
	if _, err := r.runEnv(ctx, root, false, nil, indexArgs("add", "--update", "--ignore-errors"), env); err != nil && !isExit(err, 1) {
		return "", nil, err
	}

	untracked, skipped, err := r.untrackedFiles(ctx, root, env, maxFileBytes)
	if err != nil {
		return "", nil, err
	}
	if len(untracked) > 0 {
		input := []byte(strings.Join(untracked, "\x00"))
		args := indexArgs("add", "--ignore-errors", "--pathspec-from-file=-", "--pathspec-file-nul")
		if _, err := r.runEnv(ctx, root, false, input, args, env); err != nil && !isExit(err, 1) {
			return "", nil, err
		}
	}

	out, err := r.runEnv(ctx, root, false, nil, indexArgs("write-tree"), env)
	if err != nil {
		return "", nil, err
	}

	return strings.TrimSpace(string(out)), skipped, nil
}

// UntrackedTree legt alleen de niet-gevolgde bestanden (niet de genegeerde) vast als tree, zonder
// index of werkmap aan te raken. Zonder zulke bestanden is tree leeg. skipped zijn de paden die niet
// mee konden: groter dan maxFileBytes, of niet te lezen.
func (r *Runner) UntrackedTree(ctx context.Context, root string, maxFileBytes int64) (tree string, skipped []string, err error) {
	files, skipped, err := r.untrackedFiles(ctx, root, nil, maxFileBytes)
	if err != nil || len(files) == 0 {
		return "", skipped, err
	}

	dir, err := os.MkdirTemp("", "git-client-mx-untracked-")
	if err != nil {
		return "", nil, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // Een tijdelijke map.

	env := []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}
	input := []byte(strings.Join(files, "\x00"))
	args := indexArgs("add", "--ignore-errors", "--pathspec-from-file=-", "--pathspec-file-nul")
	if _, err := r.runEnv(ctx, root, false, input, args, env); err != nil && !isExit(err, 1) {
		return "", nil, err
	}

	// Wat git niet kon lezen, staat niet in de index: dat hoort bij skipped, niet stil weg.
	out, err := r.runEnv(ctx, root, true, nil, []string{"ls-files", "-z", "--cached"}, env)
	if err != nil {
		return "", nil, err
	}
	added := map[string]bool{}
	for _, path := range strings.Split(string(out), "\x00") {
		added[path] = true
	}
	for _, path := range files {
		if !added[path] {
			skipped = append(skipped, path)
		}
	}

	out, err = r.runEnv(ctx, root, false, nil, indexArgs("write-tree"), env)
	if err != nil {
		return "", nil, err
	}

	return strings.TrimSpace(string(out)), skipped, nil
}

// SameAsEntry zegt of het bestand op path in de werkmap nog de inhoud van entry heeft, met de filters
// van git (regeleinden). Een map of een onleesbaar bestand is niet hetzelfde.
func (r *Runner) SameAsEntry(ctx context.Context, root, path string, entry TreeEntry) bool {
	full := filepath.Join(root, filepath.FromSlash(path))
	info, err := os.Lstat(full)
	if err != nil || info.IsDir() {
		return false
	}

	var out []byte
	if info.Mode()&fs.ModeSymlink != 0 {
		target, linkErr := os.Readlink(full)
		if linkErr != nil {
			return false
		}
		out, err = r.RunInput(ctx, root, []byte(target), "hash-object", "--no-filters", "--stdin")
	} else {
		out, err = r.Read(ctx, root, "-c", "core.safecrlf=false", "hash-object", "--", path)
	}

	return err == nil && strings.TrimSpace(string(out)) == entry.Hash
}

// untrackedFiles zijn de niet-gevolgde bestanden die niet genegeerd worden, zonder de bestanden
// groter dan maxFileBytes (die staan in skipped) en zonder geneste repositories ("map/").
func (r *Runner) untrackedFiles(ctx context.Context, root string, env []string, maxFileBytes int64) (files, skipped []string, err error) {
	out, err := r.runEnv(ctx, root, true, nil, []string{"ls-files", "-z", "--others", "--exclude-standard"}, env)
	if err != nil {
		return nil, nil, err
	}

	for _, path := range strings.Split(string(out), "\x00") {
		if path == "" || strings.HasSuffix(path, "/") {
			continue
		}

		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(path)))
		switch {
		case err != nil:
			// Net weer verdwenen: niets te bewaren.
			continue
		case info.Mode().IsRegular() && info.Size() > maxFileBytes:
			skipped = append(skipped, path)
		default:
			files = append(files, path)
		}
	}

	return files, skipped, nil
}

// copyIndex kopieert de index uit gitDir naar een tijdelijk bestand, met dezelfde wijzigingstijd:
// git vergelijkt die met de tijden van de bestanden om te zien welke het opnieuw moet lezen. Zonder
// index (nog niets gestaged) is het een pad waar nog niets staat; git begint dan leeg.
func copyIndex(gitDir string) (path string, cleanup func(), err error) {
	file, err := os.CreateTemp("", "git-client-mx-snapshot-*.index")
	if err != nil {
		return "", nil, err
	}
	path = file.Name()
	cleanup = func() {
		_ = os.Remove(path)
		_ = os.Remove(path + ".lock")
	}

	modified, err := copyFile(file, filepath.Join(gitDir, "index"))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	// Pas na het sluiten: Windows kan de tijd bij het sluiten nog bijwerken.
	if err == nil {
		err = os.Chtimes(path, modified, modified)
	}
	if errors.Is(err, fs.ErrNotExist) {
		// Een leeg bestand leest git als kapotte index; geen bestand is een lege index.
		_ = os.Remove(path)

		return path, cleanup, nil
	}
	if err != nil {
		cleanup()

		return "", nil, err
	}

	return path, cleanup, nil
}

// copyFile kopieert source naar target en geeft de wijzigingstijd van source.
func copyFile(target io.Writer, source string) (time.Time, error) {
	in, err := os.Open(source)
	if err != nil {
		return time.Time{}, err
	}
	defer in.Close() //nolint:errcheck // Alleen gelezen.

	info, err := in.Stat()
	if err != nil {
		return time.Time{}, err
	}
	_, err = io.Copy(target, in)

	return info.ModTime(), err
}

// EmptyTree is de hash van de lege tree, zonder hem op te slaan: git kent hem altijd.
func (r *Runner) EmptyTree(ctx context.Context, root string) (string, error) {
	out, err := r.RunInput(ctx, root, []byte{}, "hash-object", "-t", "tree", "--stdin")
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// TreeOf is de tree van rev (een commit of ref), of leeg als rev niet bestaat. rev komt van de app
// zelf (een hash of SnapshotRefPrefix + naam), nooit van de gebruiker.
func (r *Runner) TreeOf(ctx context.Context, root, rev string) (string, error) {
	if rev == "" || strings.HasPrefix(rev, "-") {
		return "", ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{tree}")
	if isExit(err, 1) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// CommitSnapshot maakt een commit van tree met parent als ouder (leeg: zonder ouder) en message als
// bericht, met de vaste auteur van de app en zonder handtekening: een snapshot op de achtergrond mag
// niet om een wachtwoord van een sleutel vragen.
func (r *Runner) CommitSnapshot(ctx context.Context, root, tree, parent, message string) (string, error) {
	if !ValidHash(tree) || (parent != "" && !ValidHash(parent)) {
		return "", ErrInvalidRevision
	}

	args := []string{"commit-tree", "--no-gpg-sign", "-F", "-"}
	if parent != "" {
		args = append(args, "-p", parent)
	}
	args = append(args, tree)

	out, err := r.runEnv(ctx, root, false, []byte(message), args, snapshotIdentity)
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// StoreSnapshot zet ref (onder SnapshotRefPrefix) op commit en schrijft dat in zijn reflog, met
// reason als bericht. --create-reflog: buiten refs/heads houdt git anders geen reflog bij.
func (r *Runner) StoreSnapshot(ctx context.Context, root, ref, commit, reason string) error {
	if !validSnapshotRef(ref) || !ValidHash(commit) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "update-ref", "--create-reflog", "-m", reason, ref, commit)

	return err
}

// DeleteSnapshotRef verwijdert ref met zijn reflog, maar alleen als hij nog op old staat: is er
// intussen een snapshot bij gekomen, dan blijft hij.
func (r *Runner) DeleteSnapshotRef(ctx context.Context, root, ref, old string) error {
	if !validSnapshotRef(ref) || !ValidHash(old) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "update-ref", "-d", ref, old)

	return err
}

// ErrSnapshotNotInRef geeft aan dat de snapshot niet (meer) in de reflog van de ref staat.
var ErrSnapshotNotInRef = errors.New("snapshot is not in the reflog of this ref")

// DeleteSnapshot haalt één snapshot uit de reflog van ref (`git reflog delete --rewrite
// --updateref`); de andere blijven staan. Is het de enige, dan gaat de ref zelf weg. De commit en
// zijn bestanden blijven in de objectdatabase tot git opruimt (gc); de snapshot is daarna niet
// meer te vinden of terug te zetten. Staat hij niet in de reflog, dan is de fout ErrSnapshotNotInRef.
func (r *Runner) DeleteSnapshot(ctx context.Context, root, ref, hash string) error {
	if !validSnapshotRef(ref) || !ValidHash(hash) {
		return ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "reflog", "show", "--format=%H", ref, "--")
	if err != nil {
		return err
	}
	hashes := strings.Fields(string(out))
	index := slices.Index(hashes, hash)
	if index < 0 {
		return ErrSnapshotNotInRef
	}
	if len(hashes) == 1 {
		return r.DeleteSnapshotRef(ctx, root, ref, hash)
	}

	// Tussen het lezen en het verwijderen kan er een snapshot bij gekomen zijn, en dan schuift de
	// teller op: controleer dat ref@{index} nog de goede is.
	selector := fmt.Sprintf("%s@{%d}", ref, index)
	if now, err := r.Read(ctx, root, "rev-parse", "--verify", "--end-of-options", selector); err != nil || strings.TrimSpace(string(now)) != hash {
		return ErrSnapshotNotInRef
	}

	_, err = r.Run(ctx, root, "reflog", "delete", "--rewrite", "--updateref", selector)

	return err
}

// ExpireSnapshots haalt de regels van voor before uit de reflog van ref. Alleen op tijd: met
// dezelfde grens voor bereikbare en onbereikbare regels hoeft git de historie niet door te lopen.
func (r *Runner) ExpireSnapshots(ctx context.Context, root, ref string, before time.Time) error {
	if !validSnapshotRef(ref) {
		return ErrInvalidRevision
	}

	at := fmt.Sprintf("@%d", before.Unix())
	_, err := r.Run(ctx, root, "reflog", "expire", "--expire="+at, "--expire-unreachable="+at, ref)

	return err
}

// validSnapshotRef zegt of ref een snapshot-ref is die de app zelf maakte.
func validSnapshotRef(ref string) bool {
	name, ok := strings.CutPrefix(ref, SnapshotRefPrefix)

	return ok && name != "" && !strings.ContainsAny(name, " \t\n\\:?*[~^") && !strings.Contains(name, "..")
}

// SnapshotRefs zijn de snapshot-refs met hun commit: één per worktree die ooit een snapshot had.
func (r *Runner) SnapshotRefs(ctx context.Context, root string) (map[string]string, error) {
	out, err := r.Read(ctx, root, "for-each-ref", "--format=%(refname)%00%(objectname)", SnapshotRefPrefix)
	if err != nil {
		return nil, err
	}

	refs := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if name, hash, ok := strings.Cut(strings.TrimSpace(line), "\x00"); ok && validSnapshotRef(name) && ValidHash(hash) {
			refs[name] = hash
		}
	}

	return refs, nil
}

// snapshotFormat: per regel uit de reflog de commit, de selector met de tijd ("ref@{1700000000}"
// met --date=unix), het reflog-bericht, de ouders en het commitbericht; met -z elk gevolgd door
// NUL, en daarna eventueel de gewijzigde bestanden.
const snapshotFormat = "%x1e%H%x00%gD%x00%gs%x00%P%x00%B%x00"

// Snapshots geeft de snapshots uit de reflog van elke snapshot-ref, per ref de nieuwste eerst, en
// met files ook de paden die elke snapshot verandert.
func (r *Runner) Snapshots(ctx context.Context, root string, files bool) ([]SnapshotEntry, error) {
	refs, err := r.SnapshotRefs(ctx, root)
	if err != nil || len(refs) == 0 {
		return nil, err
	}

	names := make([]string, 0, len(refs))
	for name := range refs {
		names = append(names, name)
	}

	// Geen handtekeningen in de uitvoer, en een snapshot zonder ouder (een repository zonder
	// commits) ook met zijn bestanden.
	args := []string{"-c", "log.showSignature=false", "-c", "log.showRoot=true", "log", "--walk-reflogs", "--date=unix", "--format=" + snapshotFormat, "-z"}
	if files {
		args = append(args, "--name-status", "--no-renames")
	}
	args = append(args, "--stdin")

	out, err := r.run(ctx, root, true, []byte(strings.Join(names, "\n")+"\n"), args)
	if err != nil {
		return nil, err
	}

	return parseSnapshots(out)
}

// parseSnapshots leest de uitvoer van Snapshots.
func parseSnapshots(out []byte) ([]SnapshotEntry, error) {
	var entries []SnapshotEntry

	for _, record := range strings.Split(string(out), "\x1e") {
		if strings.Trim(record, "\x00\n") == "" {
			continue
		}

		fields := strings.SplitN(record, "\x00", 6)
		if len(fields) < 5 || !ValidHash(fields[0]) {
			return nil, fmt.Errorf("git log -g: unexpected snapshot record %q", record)
		}
		ref, when, ok := parseSelector(fields[1])
		if !ok {
			return nil, fmt.Errorf("git log -g: unexpected snapshot record %q", record)
		}

		entry := SnapshotEntry{Ref: ref, Hash: fields[0], Time: when, Message: strings.TrimRight(fields[4], "\n")}
		if parents := strings.Fields(fields[3]); len(parents) > 0 {
			entry.Parent = parents[0]
		}
		if len(fields) == 6 {
			// Ervoor staan nog de NUL en het regeleinde die git na de opmaak zet.
			files, err := parseNameStatus([]byte(strings.TrimLeft(fields[5], "\x00\n")))
			if err != nil {
				return nil, err
			}
			for _, file := range files {
				entry.Files = append(entry.Files, file.Path)
			}
		}

		entries = append(entries, entry)
	}

	return entries, nil
}

// TreeChanges geeft de paden die verschillen tussen tree of commit from en to, met beide kanten.
// Niet als hernoeming: elk pad op zich.
func (r *Runner) TreeChanges(ctx context.Context, root, from, to string) ([]TreeChange, error) {
	if !ValidHash(from) || !ValidHash(to) {
		return nil, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "diff-tree", "-r", "-z", "--no-renames", "--no-ext-diff", from, to, "--")
	if err != nil {
		return nil, err
	}

	return parseRawDiff(string(out))
}

// parseRawDiff leest ":oudemodus nieuwemodus oud nieuw status␀pad␀" van diff-tree -z.
func parseRawDiff(text string) ([]TreeChange, error) {
	tokens := strings.Split(strings.TrimRight(text, "\x00"), "\x00")

	var changes []TreeChange
	for i := 0; i+1 < len(tokens); i += 2 {
		fields := strings.Fields(strings.TrimPrefix(tokens[i], ":"))
		if len(fields) != 5 {
			return nil, fmt.Errorf("git diff-tree: unexpected line %q", tokens[i])
		}

		change := TreeChange{Path: tokens[i+1], Old: TreeEntry{Mode: fields[0], Hash: fields[2]}, New: TreeEntry{Mode: fields[1], Hash: fields[3]}}
		if strings.Trim(change.Old.Hash, "0") == "" {
			change.Old = TreeEntry{}
		}
		if strings.Trim(change.New.Hash, "0") == "" {
			change.New = TreeEntry{}
		}
		changes = append(changes, change)
	}

	return changes, nil
}

// CheckoutFromTree schrijft paths zoals ze in tree staan in de werkmap van root, met de filters
// van git (regeleinden, LFS) en de juiste modus, zonder de index te veranderen: via een tijdelijke
// index met alleen die tree. Elk pad moet in tree bestaan.
func (r *Runner) CheckoutFromTree(ctx context.Context, root, tree string, paths []string) error {
	if !ValidHash(tree) {
		return ErrInvalidRevision
	}
	if len(paths) == 0 {
		return nil
	}

	dir, err := os.MkdirTemp("", "git-client-mx-restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // Een tijdelijke map.

	env := []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}
	if _, err := r.runEnv(ctx, root, false, nil, indexArgs("read-tree", tree), env); err != nil {
		return err
	}

	input := []byte(strings.Join(paths, "\x00"))
	_, err = r.runEnv(ctx, root, false, input, indexArgs("checkout-index", "--force", "-z", "--stdin"), env)

	return err
}
