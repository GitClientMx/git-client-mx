package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"git-client-mx/internal/settings"
)

// Eén blijvende proef-worktree per repository (roadmap A3, docs/ISSUE-MERGE-WACHTRIJ-SNELHEID.md).
//
// Een ronde die elke keer een nieuwe map uitcheckt (en in WSL naar ext4 kopieert), betaalt elke keer het
// hele uitchecken, het hele kopiëren en een koude node_modules. Daarom houdt de wachtrij per repository één
// map onder de trials-map (persistentTrialDir) en zet die per ronde op de proef-merge. De mappen van
// backports, bisect, de mutatiecheck en de semantische controle blijven wegwerpmappen met een willekeurige
// naam, in dezelfde trials-map; zij raken de blijvende map niet.

// persistentTrialPrefix begint de naam van een blijvende proef-worktree, zodat removeStaleTrials en de
// opruiming in WSL (wslCopy) hem herkennen en niet na staleTrialAge weghalen.
const persistentTrialPrefix = "persist-"

// persistentTrialAge is hoe lang een blijvende proef-worktree ongebruikt mag blijven staan, bijvoorbeeld van
// een repository die niet meer bestaat. Elke ronde zet de wijzigingstijd van de map opnieuw.
const persistentTrialAge = 14 * 24 * time.Hour

// trialKeep zijn de namen (op elke diepte) die een ronde in de blijvende worktree laat staan: caches waarvan
// de inhoud bij de bron hoort, zodat een volgende ronde ze warm vindt. Al het andere wat git negeert, zoals
// dist/ of gegenereerde bestanden, gaat weg: dat kon anders een test laten slagen op wat een vorige ronde
// maakte (zie het issue-document).
var trialKeep = []string{"node_modules", ".angular", ".nx", ".turbo", ".parcel-cache", ".gradle"}

// trialLockfiles zijn de bestanden waarvan een wijziging trialKeep ongeldig maakt: andere afhankelijkheden,
// dus een node_modules van een andere ronde hoort niet meer bij deze.
var trialLockfiles = []string{"package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml", "bun.lock", "bun.lockb", "composer.lock"}

// persistentTrialDir is de blijvende worktree van de repository met hoofdwerkmap main. WSL heeft een eigen
// map: die wordt met LF uitgecheckt (AddDetachedWorktreeLF), en zo komt er nooit een CRLF-tree in een
// Linux-proef of andersom.
//
// Een ronde van de merge-trein (merge_queue_speculative.go) heeft naast de eerste een eigen map: slot 1 en 2 krijgen het
// achtervoegsel -s1 en -s2, met hun eigen kopie in WSL en hun eigen slotbestand.
func persistentTrialDir(trials, main string, wsl bool, slot int) string {
	key := filepath.Clean(main)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	sum := sha256.Sum256([]byte(key))
	name := persistentTrialPrefix + hex.EncodeToString(sum[:6])
	if wsl {
		name += "-wsl"
	}
	if slot > 0 {
		name += "-s" + strconv.Itoa(slot)
	}

	return filepath.Join(trials, name)
}

// trialLease is de map waarin een ronde zijn proef-merge test, en wat er na afloop mee moet gebeuren.
type trialLease struct {
	dir string
	// persistent: de map blijft staan voor de volgende ronde.
	persistent bool
	// reused: de map bestond al en is gereset in plaats van nieuw gemaakt.
	reused bool
	// keptCaches: trialKeep staat nog zoals de vorige ronde het liet; anders begint de ronde koud.
	keptCaches bool
	release    func()
}

// leaseTrial geeft de map waarin merge getest wordt: de blijvende worktree van de repository, op merge gezet,
// of, als die bezet is of niet te maken, een nieuwe wegwerpmap zoals voor A3. Een fout is er alleen als ook
// die niet te maken is.
func (q *MergeQueue) leaseTrial(ctx context.Context, environment settings.TestEnvironment, main, root, merge string) (trialLease, error) {
	trials := q.worktrees.trials
	dir := persistentTrialDir(trials, main, environment.WSL, trialSlot(ctx))
	if unlock, ok := lockTrial(dir); ok {
		lease, err := q.preparePersistent(ctx, environment, main, root, dir, merge)
		if err == nil {
			lease.release = func() {
				now := time.Now()
				_ = os.Chtimes(dir, now, now) //nolint:errcheck // Alleen voor de opruiming van ongebruikte mappen.
				unlock()
			}

			return lease, nil
		}
		unlock()
	}

	dir, err := trialPath(trials)
	if err != nil {
		return trialLease{}, err
	}
	if environment.WSL {
		err = q.workspace.git.AddDetachedWorktreeLF(ctx, root, dir, merge)
	} else {
		err = q.workspace.git.AddDetachedWorktree(ctx, root, dir, merge)
	}
	if err != nil {
		return trialLease{}, err
	}

	return trialLease{dir: dir, release: func() { q.removeTrial(root, dir) }}, nil
}

// preparePersistent zet dir op merge: een bestaande worktree van deze repository wordt gereset, al het andere
// (ontbrekend, kapot, van een andere repository) wordt vervangen. De aanroeper heeft dir gelocked.
func (q *MergeQueue) preparePersistent(ctx context.Context, environment settings.TestEnvironment, main, root, dir, merge string) (trialLease, error) {
	runner := q.workspace.git
	lease := trialLease{dir: dir, persistent: true}

	if owner := trialRepository(dir); owner != "" && samePath(owner, main) {
		kept, err := runner.ResetDetachedWorktree(ctx, dir, merge, environment.WSL, trialKeep, trialLockfiles)
		if err == nil {
			lease.reused, lease.keptCaches = true, kept

			return lease, nil
		}
	}

	// Weg ermee, ook de vermelding in git: een ontbrekende maar nog geregistreerde worktree weigert git.
	if _, err := os.Stat(dir); err == nil {
		removeTrialWorktree(runner, root, dir)
	}
	_ = runner.PruneWorktrees(ctx, root) //nolint:errcheck // Mislukt dit, dan meldt het toevoegen het.
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return trialLease{}, err
	}

	var err error
	if environment.WSL {
		err = runner.AddDetachedWorktreeLF(ctx, root, dir, merge)
	} else {
		err = runner.AddDetachedWorktree(ctx, root, dir, merge)
	}
	if err != nil {
		return trialLease{}, err
	}

	return lease, nil
}

// lockTrial neemt het slot op dir: een bestand naast de map, zodat ook een tweede proces (de app en de
// servermodus delen de trials-map) of een backport die dezelfde repository test hem niet halverwege reset.
// Is het slot bezet, dan false, en gebruikt de ronde een wegwerpmap. Een slot ouder dan staleTrialAge is van
// een proces dat stopte en gaat weg: een lopende ronde duurt nooit zo lang.
func lockTrial(dir string) (unlock func(), ok bool) {
	lock := dir + ".lock"
	if err := os.MkdirAll(filepath.Dir(lock), 0o700); err != nil {
		return nil, false
	}

	for range 2 {
		file, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // Eigen map.
		if err == nil {
			_ = file.Close() //nolint:errcheck // Het bestaan is het slot.

			return func() { _ = os.Remove(lock) }, true //nolint:errcheck // Een rest verloopt vanzelf.
		}
		info, statErr := os.Stat(lock)
		if !errors.Is(err, os.ErrExist) || statErr != nil || time.Since(info.ModTime()) < staleTrialAge {
			if errors.Is(statErr, os.ErrNotExist) {
				continue
			}

			return nil, false
		}
		_ = os.Remove(lock) //nolint:errcheck // Lukt het niet, dan is het slot gewoon bezet.
	}

	return nil, false
}
