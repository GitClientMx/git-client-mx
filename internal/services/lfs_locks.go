package services

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/git"
)

// Locks van Git LFS: een bestand dat niet samen te voegen is (een afbeelding, een model) claim je
// op de LFS-server van de remote, zodat een ander het niet tegelijk verandert. Het werk doet
// git-lfs, met de logins van git; zie internal/git/lfs_locks.go voor wat het daarbij anders doet
// dan je zou denken.

// Foutcodes van de locks.
const (
	// CodeLFSMissing: de repository gebruikt Git LFS, maar git-lfs is niet geïnstalleerd.
	CodeLFSMissing = "lfs_missing"
	// CodeLFSLocksFailed: git-lfs kon de sloten niet lezen of veranderen: geen server, geen rechten,
	// niet bereikbaar, of de server kent geen locks. Detail is de melding van git-lfs.
	CodeLFSLocksFailed = "lfs_locks_failed"
	// CodeLFSPushFailed: git-lfs kon de objecten niet naar de server sturen. Detail is de melding.
	CodeLFSPushFailed = "lfs_push_failed"
	// CodeLFSUnlockUncommitted: git-lfs ontgrendelt een bestand met ongecommitte wijzigingen niet
	// zonder force; het slot staat nog.
	CodeLFSUnlockUncommitted = "lfs_unlock_uncommitted"
	// CodeLFSUnlockRefused: de server weigerde het slot op te heffen, terwijl hij niet zegt van wie
	// sloten zijn (geen verify-API); het slot is waarschijnlijk van een ander. Met force kan het
	// toch. Detail is de reden van de server.
	CodeLFSUnlockRefused = "lfs_unlock_refused"
)

// lfsLockTimeout is hoe lang één aanroep naar de LFS-server mag duren: een server die niet
// antwoordt, mag de weergave niet blokkeren.
const lfsLockTimeout = 60 * time.Second

// LFSLockInfo is een slot op een bestand.
type LFSLockInfo struct {
	ID       string    `json:"id"`
	Path     string    `json:"path"`
	Owner    string    `json:"owner"`
	LockedAt time.Time `json:"lockedAt"`
	// Mine: het slot is van de gebruiker zelf. Alleen te lezen als OwnershipKnown.
	Mine bool `json:"mine"`
}

// LFSLocks zijn de sloten op de LFS-server van de remote.
type LFSLocks struct {
	Locks []LFSLockInfo `json:"locks"`
	// OwnershipKnown: de server vertelde welke sloten van de gebruiker zijn. Zonder dat toont de
	// weergave geen "van jou" en kan een slot van een ander pas bij het ontgrendelen blijken.
	OwnershipKnown bool `json:"ownershipKnown"`
}

// Locks geeft de sloten op de server van de remote van root. Dat is een aanroep over het netwerk,
// dus de weergave vraagt het bij het tonen en na een actie, niet bij elke verandering.
func (s *LFSService) Locks(ctx context.Context, root string) (LFSLocks, error) {
	if err := s.workspace.require(root); err != nil {
		return LFSLocks{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, lfsLockTimeout)
	defer cancel()

	return s.list(ctx, root)
}

func (s *LFSService) list(ctx context.Context, root string) (LFSLocks, error) {
	list, err := s.workspace.git.LFSLocks(ctx, root)
	if err != nil {
		return LFSLocks{}, lfsLocksError(err)
	}

	result := LFSLocks{Locks: make([]LFSLockInfo, 0, len(list.Locks)), OwnershipKnown: list.OwnershipKnown}
	for _, lock := range list.Locks {
		result.Locks = append(result.Locks, LFSLockInfo{ID: lock.ID, Path: lock.Path, Owner: lock.Owner, LockedAt: lock.LockedAt, Mine: lock.Mine})
	}

	return result, nil
}

// LFSLockable zijn de lockable LFS-bestanden die alleen-lezen staan.
type LFSLockable struct {
	// Files zijn paden in de repository, met /, op pad.
	Files []string `json:"files"`
	// Truncated: er zijn meer LFS-bestanden dan de app bekijkt; de lijst is dan niet volledig.
	Truncated bool `json:"truncated"`
}

// Lockable geeft de bestanden met het attribuut `lockable` in .gitattributes die git-lfs
// alleen-lezen zette: zolang niemand er een slot op heeft, staat zo'n bestand in de werkmap
// alleen-lezen, en weet de gebruiker nog niet dat hij het eerst moet vastleggen. Dit is goedkoop en
// gaat niet over het netwerk (`git lfs ls-files`, `git check-attr` en een stat per bestand, met een
// grens); wie er al een slot op heeft, haalt de weergave uit Locks, want dat weet alleen de server.
func (s *LFSService) Lockable(ctx context.Context, root string) (LFSLockable, error) {
	if err := s.workspace.require(root); err != nil {
		return LFSLockable{}, err
	}

	files, truncated, err := s.workspace.git.LFSLockableReadOnly(ctx, root)
	if err != nil {
		return LFSLockable{}, lfsLocksError(err)
	}
	slices.Sort(files)

	return LFSLockable{Files: files, Truncated: truncated}, nil
}

// lfsPullTimeout is hoe lang Pull hoogstens duurt: grote bestanden over een trage lijn.
const lfsPullTimeout = 30 * time.Minute

// Pull haalt de LFS-bestanden van de huidige commit op en zet ze in de werkmap, in plaats van de
// pointers (`git lfs pull`): voor wie zonder ze klonen of een branch wisselde, of een repository
// zonder git-lfs opende. Wat al lokaal is, wordt niet nog eens opgehaald. De logins zijn die van
// git. Zonder git-lfs is de fout CodeLFSMissing.
func (s *LFSService) Pull(ctx context.Context, root string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	ctx, cancel := context.WithTimeout(ctx, lfsPullTimeout)
	defer cancel()

	if err := s.workspace.git.LFSPull(ctx, root); err != nil {
		var gitErr *git.Error
		if errors.As(err, &gitErr) && strings.Contains(gitErr.Stderr, "is not a git command") {
			return &Error{Code: CodeLFSMissing}
		}

		return toError(err)
	}

	return nil
}

// lfsPushTimeout is hoe lang Push hoogstens duurt: grote bestanden over een trage lijn.
const lfsPushTimeout = 30 * time.Minute

// Push stuurt de LFS-objecten van de huidige branch naar de LFS-server van zijn remote (`git lfs
// push <remote> <branch>`): wat de commits van de branch nodig hebben en de server nog niet heeft.
// De remote is die van de upstream, anders origin. De logins zijn die van git. Zonder branch is de
// fout CodeDetached, zonder remote CodeNoRemote, zonder git-lfs CodeLFSMissing; een server die
// weigert of niet antwoordt is CodeLFSPushFailed met de melding van git-lfs.
func (s *LFSService) Push(ctx context.Context, root string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	ctx, cancel := context.WithTimeout(ctx, lfsPushTimeout)
	defer cancel()

	runner := s.workspace.git
	head, err := runner.Head(ctx, root)
	if err != nil {
		return toError(err)
	}
	if head.Detached || head.Unborn {
		return &Error{Code: CodeDetached, Detail: "push LFS files needs a branch with commits"}
	}
	remote, err := runner.RemoteName(ctx, root)
	if err != nil {
		return toError(err)
	}
	if remote == "" {
		return &Error{Code: CodeNoRemote}
	}

	if err := runner.LFSPush(ctx, root, remote, head.Branch); err != nil {
		var gitErr *git.Error
		if errors.As(err, &gitErr) && strings.Contains(gitErr.Stderr, "is not a git command") {
			return &Error{Code: CodeLFSMissing}
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return &Error{Code: CodeLFSPushFailed, Detail: "timed out after " + lfsPushTimeout.String()}
		}

		converted := toError(err)
		var serviceErr *Error
		if errors.As(converted, &serviceErr) && serviceErr.Code == CodeGitFailed {
			return &Error{Code: CodeLFSPushFailed, Detail: serviceErr.Detail}
		}

		return converted
	}

	return nil
}

// Lock legt een slot op een bestand (een pad in de repository). Het bestand moet er zijn: een slot
// op een typfout is een slot dat niemand ooit nodig heeft.
func (s *LFSService) Lock(ctx context.Context, root, file string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	clean, err := lfsLockPath(root, file)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, lfsLockTimeout)
	defer cancel()

	if err := s.workspace.git.LFSLock(ctx, root, clean); err != nil {
		return lfsLocksError(err)
	}

	return nil
}

// Unlock heft het slot met id op. Een slot van de gebruiker zelf gaat op pad, en dan weigert
// git-lfs een bestand met ongecommitte wijzigingen (CodeLFSUnlockUncommitted) tenzij force. Een
// slot van een ander gaat alleen met force. Force overschrijft dus iets van een ander of van jezelf
// dat niet netjes af is; de weergave vraagt daarom eerst.
//
// Zegt de server niet van wie sloten zijn (OwnershipKnown onwaar), dan is een slot van een ander pas
// bij het ontgrendelen te zien: de server weigert, en de fout is CodeLFSUnlockRefused met zijn reden.
// Met force gaat het dan op id, ook voor een slot van een ander, en zonder naar het bestand in de
// werkmap te kijken. De weergave vraagt dan eerst, met de naam van de eigenaar.
func (s *LFSService) Unlock(ctx context.Context, root, id string, force bool) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, lfsLockTimeout)
	defer cancel()

	current, err := s.list(ctx, root)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(current.Locks, func(l LFSLockInfo) bool { return l.ID == id })
	if i < 0 {
		return &Error{Code: CodeNotFound, Detail: id}
	}
	lock := current.Locks[i]
	if current.OwnershipKnown && !lock.Mine && !force {
		return invalidArgument("the lock belongs to " + lock.Owner + "; unlocking it needs force")
	}

	runner := s.workspace.git
	if force && (!current.OwnershipKnown || !lock.Mine) {
		err = runner.LFSUnlockID(ctx, root, lock.ID, true)
	} else {
		err = runner.LFSUnlockPath(ctx, root, lock.Path, force)
	}
	if err == nil {
		return nil
	}

	// git-lfs meldt soms een fout nadat het slot al weg is (het leest het bestand in de werkmap,
	// ook als dat er niet staat). Wat telt is of het slot er nog is.
	after, listErr := s.list(ctx, root)
	if listErr == nil && !slices.ContainsFunc(after.Locks, func(l LFSLockInfo) bool { return l.ID == id }) {
		return nil
	}

	converted := lfsLocksError(err)
	var serviceErr *Error
	if listErr == nil && !current.OwnershipKnown && !force && errors.As(converted, &serviceErr) && serviceErr.Code == CodeLFSLocksFailed {
		// De server antwoordt (de lijst lukte net) en het slot staat er nog: een weigering, waarschijnlijk
		// van een slot van een ander.
		return &Error{Code: CodeLFSUnlockRefused, Detail: serviceErr.Detail}
	}

	return converted
}

// lfsLocksError zet een fout van git-lfs om: de weigering bij ongecommitte wijzigingen krijgt een
// eigen code; de rest is een fout van git-lfs met zijn melding, tenzij het een bekende fout is
// (zoals een login die niet klopt).
func lfsLocksError(err error) error {
	var gitErr *git.Error
	switch {
	case errors.As(err, &gitErr) && git.UncommittedUnlock(gitErr.Stderr):
		return &Error{Code: CodeLFSUnlockUncommitted}
	case errors.As(err, &gitErr) && strings.Contains(gitErr.Stderr, "is not a git command"):
		// "git: 'lfs' is not a git command." Zonder git-lfs.
		return &Error{Code: CodeLFSMissing}
	}

	converted := toError(err)
	var serviceErr *Error
	if errors.As(converted, &serviceErr) && serviceErr.Code == CodeGitFailed {
		return &Error{Code: CodeLFSLocksFailed, Detail: serviceErr.Detail}
	}

	return converted
}

// driveLetter is het begin van een Windows-pad met een schijf ("C:/x", "d:x"). filepath.VolumeName
// kent dat alleen op Windows, en een gebruiker kan zo'n pad overal typen of plakken; een gewone map of
// bestandsnaam van één letter met een dubbele punt komt in een repository niet voor.
var driveLetter = regexp.MustCompile(`^[A-Za-z]:`)

// lfsLockPath maakt van wat de gebruiker typte een pad voor git-lfs: relatief aan root, met /, en
// een gewoon bestand dat er is.
func lfsLockPath(root, file string) (string, error) {
	clean := strings.ReplaceAll(strings.TrimSpace(file), "\\", "/")
	clean = strings.TrimPrefix(clean, "./")

	switch {
	case clean == "", strings.ContainsRune(clean, 0), strings.HasPrefix(clean, "/"), driveLetter.MatchString(clean), filepath.VolumeName(clean) != "":
		return "", invalidArgument("not a path inside the repository")
	case slices.Contains(strings.Split(clean, "/"), ".."):
		return "", invalidArgument("not a path inside the repository")
	}
	clean = path.Clean(clean)

	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(clean)))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "", &Error{Code: CodeNotFound, Detail: clean}
	case err != nil:
		return "", toError(err)
	case !info.Mode().IsRegular():
		return "", invalidArgument("not a file")
	}

	return clean, nil
}
