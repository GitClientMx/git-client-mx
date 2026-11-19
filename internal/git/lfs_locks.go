package git

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Locks van Git LFS (`git lfs lock`, `unlock` en `locks`): een bestand dat niet samen te voegen is,
// zoals een afbeelding of een model, claim je zodat een ander het niet tegelijk verandert. De
// sloten staan op de LFS-server van de remote (https://github.com/git-lfs/git-lfs/blob/main/docs/api/locking.md);
// de app praat daar niet zelf mee, maar laat git-lfs het doen, met de logins van git.
//
// Wat git-lfs hier anders doet dan je zou verwachten, en waar deze code op let:
//   - `locks --json` geeft exitcode 0 en `[]` ook als de server weg is, 404 geeft of om een login
//     vraagt. Zonder `--json` meldt het die fouten wel (exitcode 2 en een melding). Een lege lijst
//     controleert LFSLocks daarom met een tweede aanroep.
//   - `locks --verify --json` geeft bij een server zonder verify-API stil een lege uitkomst; dan
//     weten we wel de sloten, maar niet welke van de gebruiker zelf zijn.
//   - `unlock` op een pad weigert een bestand met ongecommitte wijzigingen; op `--id` doet het dat
//     niet. Een slot van een ander kan alleen op id, want git-lfs leest bij `--force` het bestand
//     in de werkmap, ook als het daar niet staat.
//   - Die laatste stap kan ná een geslaagde `unlock` mislukken: het slot is dan weg op de server,
//     maar git-lfs meldt een fout. Wie unlock aanroept, kijkt daarna of het slot echt weg is.

// ErrInvalidLockID betekent dat een id van een slot niet bruikbaar is als argument.
var ErrInvalidLockID = errors.New("invalid lock id")

// lockID: wat servers als id geven (getallen, uuid's); streepjes mogen, maar niet vooraan.
var lockID = regexp.MustCompile(`^[A-Za-z0-9_:.][A-Za-z0-9_:.-]{0,127}$`)

// LFSLock is een slot op een bestand.
type LFSLock struct {
	ID       string
	Path     string
	Owner    string
	LockedAt time.Time
	// Mine: de server zegt dat het slot van de gebruiker zelf is. Alleen te lezen als
	// LFSLockList.OwnershipKnown.
	Mine bool
}

// LFSLockList zijn de sloten op de server van de remote.
type LFSLockList struct {
	Locks []LFSLock
	// OwnershipKnown: de server heeft verteld welke sloten van de gebruiker zijn. Zonder dat staat
	// Mine overal op onwaar.
	OwnershipKnown bool
}

type lfsLockJSON struct {
	ID       string    `json:"id"`
	Path     string    `json:"path"`
	LockedAt time.Time `json:"locked_at"`
	Owner    struct {
		Name string `json:"name"`
	} `json:"owner"`
}

// LFSLocks geeft de sloten van de LFS-server van de remote. Een fout (geen server, geen rechten,
// niet bereikbaar, geen login) is een *Error met de melding van git-lfs.
func (r *Runner) LFSLocks(ctx context.Context, root string) (LFSLockList, error) {
	out, err := r.Read(ctx, root, "lfs", "locks", "--json")
	if err != nil {
		return LFSLockList{}, err
	}

	var found []lfsLockJSON
	if err := json.Unmarshal(out, &found); err != nil {
		return LFSLockList{}, fmt.Errorf("git lfs locks: unexpected output: %w", err)
	}

	if len(found) == 0 {
		// Zonder --json komt een fout wel naar buiten; leeg met exitcode 0 is dan echt "geen sloten".
		if _, err := r.Read(ctx, root, "lfs", "locks"); err != nil {
			return LFSLockList{}, err
		}

		return LFSLockList{Locks: []LFSLock{}}, nil
	}

	list := LFSLockList{Locks: make([]LFSLock, 0, len(found))}
	for _, lock := range found {
		list.Locks = append(list.Locks, LFSLock{ID: lock.ID, Path: lock.Path, Owner: lock.Owner.Name, LockedAt: lock.LockedAt})
	}

	// Welke zijn van de gebruiker zelf: dat weet alleen de server (de naam in het slot is die van
	// het account daar, niet user.name). Een fout of een lege uitkomst betekent: niet te weten.
	verified, err := r.Read(ctx, root, "lfs", "locks", "--verify", "--json")
	if err != nil {
		return list, nil
	}

	var sides struct {
		Ours   []lfsLockJSON `json:"ours"`
		Theirs []lfsLockJSON `json:"theirs"`
	}
	if err := json.Unmarshal(verified, &sides); err != nil || len(sides.Ours)+len(sides.Theirs) == 0 {
		return list, nil
	}

	list.OwnershipKnown = true
	ours := map[string]bool{}
	for _, lock := range sides.Ours {
		ours[lock.ID] = true
	}
	for i := range list.Locks {
		list.Locks[i].Mine = ours[list.Locks[i].ID]
	}

	return list, nil
}

// LFSLock legt een slot op path (een pad in de repository, met /). Een slot dat er al is, geeft een
// *Error ("Locking a.psd failed: already created lock").
func (r *Runner) LFSLock(ctx context.Context, root, path string) error {
	if path == "" || strings.ContainsRune(path, 0) {
		return ErrInvalidRevision
	}

	// Na -- is een pad dat met - begint gewoon een pad; --json moet er dus vóór.
	_, err := r.Run(ctx, root, "lfs", "lock", "--json", "--", path)

	return err
}

// LFSUnlockPath heft het slot van de gebruiker op path op. Zonder force weigert git-lfs een
// bestand met ongecommitte wijzigingen ("Cannot unlock file with uncommitted changes").
func (r *Runner) LFSUnlockPath(ctx context.Context, root, path string, force bool) error {
	if path == "" || strings.ContainsRune(path, 0) {
		return ErrInvalidRevision
	}

	args := []string{"lfs", "unlock", "--json"}
	if force {
		args = append(args, "--force")
	}
	_, err := r.Run(ctx, root, append(args, "--", path)...)

	return err
}

// LFSUnlockID heft een slot op id op, ook van een ander met force. Dit controleert niet op
// ongecommitte wijzigingen.
func (r *Runner) LFSUnlockID(ctx context.Context, root, id string, force bool) error {
	if !lockID.MatchString(id) {
		return ErrInvalidLockID
	}

	args := []string{"lfs", "unlock", "--json", "--id=" + id}
	if force {
		args = append(args, "--force")
	}
	_, err := r.Run(ctx, root, args...)

	return err
}

// UncommittedUnlock herkent de weigering van git-lfs om een bestand met ongecommitte wijzigingen
// te ontgrendelen.
func UncommittedUnlock(stderr string) bool {
	return strings.Contains(stderr, "uncommitted changes")
}

// maxLockableScan is hoeveel LFS-bestanden LFSLockableReadOnly hoogstens bekijkt: het is een
// goedkope aanvulling op de lijst met sloten, geen scan van een repository met honderdduizend
// bestanden. Meer dan dit meldt Truncated.
const maxLockableScan = 2000

// LFSLockableReadOnly geeft de LFS-bestanden met het attribuut `lockable` in .gitattributes die
// alleen-lezen in de werkmap staan. git-lfs zet een lockable bestand alleen-lezen zolang niemand
// (jij) er een slot op heeft; wie het wil bewerken, moet het eerst vastleggen. Welke daarvan al een
// slot hebben, weet alleen de server: filter die er zelf uit (zie LFSLockList).
//
// Het kost twee git-processen (`git lfs ls-files` en `git check-attr`) en een stat per bestand, en
// gaat niet over het netwerk. truncated is waar als er meer LFS-bestanden zijn dan de app bekijkt.
func (r *Runner) LFSLockableReadOnly(ctx context.Context, root string) (files []string, truncated bool, err error) {
	// git-lfs geeft pathspecs door aan git; de runner zet ze letterlijk, en dan gaat het stil mis.
	out, err := r.runEnv(ctx, root, true, nil, []string{"lfs", "ls-files", "--name-only"}, []string{"GIT_LITERAL_PATHSPECS=0"})
	if err != nil {
		return nil, false, err
	}

	var names []string
	for _, line := range strings.Split(string(out), "\n") {
		if name := strings.TrimRight(line, "\r"); name != "" {
			names = append(names, name)
		}
	}
	if len(names) > maxLockableScan {
		names, truncated = names[:maxLockableScan], true
	}
	if len(names) == 0 {
		return []string{}, false, nil
	}

	attrs, err := r.RunInput(ctx, root, []byte(strings.Join(names, "\x00")+"\x00"), "check-attr", "-z", "--stdin", "lockable")
	if err != nil {
		return nil, false, err
	}

	// Uitvoer per bestand: pad, attribuut, waarde, elk met een NUL erachter.
	fields := strings.Split(string(attrs), "\x00")
	files = []string{}
	for i := 0; i+2 < len(fields); i += 3 {
		if fields[i+2] != "set" {
			continue
		}
		info, statErr := os.Lstat(filepath.Join(root, filepath.FromSlash(fields[i])))
		if statErr == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o200 == 0 {
			files = append(files, fields[i])
		}
	}

	return files, truncated, nil
}
