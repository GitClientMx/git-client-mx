package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

// Het vangnet: snapshots van ongecommit werk. Ongedaan maken dekt wat je in de app deed, Lost &
// found de commits die je in de terminal kwijtraakte; een snapshot dekt wat nog niet gecommit was,
// ook de niet-gevolgde bestanden, zodat ook een `reset --hard` of `clean` in de terminal terug te
// draaien is.
//
// De app maakt een snapshot vóór een actie die werk kan weggooien (een harde reset, wijzigingen
// weggooien, wisselen, een interactieve rebase, een worktree weghalen) en op een vaste tijd voor
// elke open repository, maar alleen als er iets veranderde. Een snapshot is een commit in de reflog
// van een verborgen ref per worktree (zie git.SnapshotRefPrefix); hij staat nergens als branch.
// Na SnapshotDays dagen ruimt de app hem op.

// SnapshotReason is waarom de app een snapshot maakte.
type SnapshotReason string

// De momenten van een snapshot.
const (
	// SnapshotInterval: op de vaste tijd, zolang de repository open is.
	SnapshotInterval SnapshotReason = "interval"
	// SnapshotOpen: kort nadat de repository in de app geopend werd.
	SnapshotOpen SnapshotReason = "open"
	// SnapshotManual: met de knop in de lijst.
	SnapshotManual         SnapshotReason = "manual"
	SnapshotReset          SnapshotReason = "reset"
	SnapshotDiscard        SnapshotReason = "discard"
	SnapshotSwitch         SnapshotReason = "switch"
	SnapshotRebase         SnapshotReason = "rebase"
	SnapshotRestore        SnapshotReason = "restore"
	SnapshotRemoveWorktree SnapshotReason = "removeWorktree"
	// SnapshotPrompt: vlak voordat een agent een opdracht kreeg (zie RecordPrompts). Anders dan de
	// rest ook als er niets te bewaren is: elke opdracht heeft zo een punt om naar terug te spoelen.
	SnapshotPrompt SnapshotReason = "prompt"
	// SnapshotRound: na een beurt van een agent, vlak voordat de app de tests draait (zie RoundService). De stand die getest
	// werd; is de ronde groen, dan is dit het punt voor Back to last green. Net als SnapshotPrompt altijd.
	SnapshotRound SnapshotReason = "round"
	// SnapshotBisectRepro: vlak voordat een script van de gebruiker draait in de bisect met een
	// reproductie.
	SnapshotBisectRepro SnapshotReason = "bisectRepro"
	// SnapshotApply: vlak voordat een patch wordt toegepast (zie PatchService.Apply).
	SnapshotApply SnapshotReason = "applyPatch"
	// SnapshotHandover: vlak voordat een nieuwe agent het werk van een andere overneemt (zie HandoverService.Snapshot).
	SnapshotHandover SnapshotReason = "handover"
	// SnapshotMergeTool: vlak voordat een conflict naar een externe merge-tool gaat (zie DiffToolService.OpenMerge).
	SnapshotMergeTool SnapshotReason = "mergeTool"
	// SnapshotAbort: voor het afbreken van een merge, rebase, cherry-pick of revert.
	SnapshotAbort SnapshotReason = "abort"
)

// Hoeveel de lijst er hoogstens toont, en hoe groot een niet-gevolgd bestand mag zijn om mee te
// gaan: een grote download of build-uitvoer zou anders steeds opnieuw gelezen worden en de
// .git-map vullen.
const (
	MaxSnapshots         = 500
	MaxSnapshotFileBytes = 50 << 20
)

// De standaardwaarden van de instellingen (zie settings.Snapshots): de tijd tussen twee snapshots
// en hoe lang ze blijven.
const (
	SnapshotMinutes = settings.DefaultSnapshotMinutes
	SnapshotDays    = settings.DefaultSnapshotDays
)

// maxSnapshotFiles is hoeveel paden de lijst per snapshot meegeeft; FileCount telt ze allemaal.
const maxSnapshotFiles = 20

// maxConflictPaths is hoeveel paden een snapshot_conflict noemt.
const maxConflictPaths = 20

// CodeSnapshotConflict betekent: Restore zou bestanden overschrijven die sinds de snapshot zelf
// veranderd zijn; Detail zijn die paden, één per regel. Er is niets veranderd.
const CodeSnapshotConflict = "snapshot_conflict"

// Snapshot is een regel in de lijst van snapshots.
type Snapshot struct {
	Hash string    `json:"hash"`
	Time time.Time `json:"time"`
	// Reason is waarom de app hem maakte; leeg bij een onbekende reden.
	Reason SnapshotReason `json:"reason"`
	// Worktree is het pad van de worktree waarvan hij is; Current zegt of dat de geopende is.
	Worktree string `json:"worktree"`
	Current  bool   `json:"current"`
	// Branch is de branch van HEAD toen; leeg als HEAD los stond. Base is de commit van HEAD toen,
	// leeg zonder commits.
	Branch string `json:"branch"`
	Base   string `json:"base"`
	// Files zijn de eerste paden die hij verandert tegenover Base; FileCount telt ze allemaal.
	Files     []string `json:"files"`
	FileCount int      `json:"fileCount"`
	// Skipped zijn niet-gevolgde bestanden die te groot waren om mee te nemen.
	Skipped []string `json:"skipped"`
	// Prompt is bij SnapshotPrompt het begin van de opdracht die de agent daarna kreeg.
	Prompt string `json:"prompt"`
}

// SnapshotSettings is hoe vaak de app een snapshot maakt en hoe lang hij hem bewaart.
type SnapshotSettings struct {
	// IntervalMinutes is de tijd tussen twee snapshots van een worktree, 1 tot 120.
	IntervalMinutes int `json:"intervalMinutes"`
	// KeepDays is hoeveel dagen een snapshot blijft, 1 tot 90.
	KeepDays int `json:"keepDays"`
}

// SnapshotService toont de snapshots van ongecommit werk en zet ze terug.
type SnapshotService struct {
	workspace *Workspace
	settings  *settings.Store
}

// NewSnapshotService maakt een SnapshotService. Zonder instellingen (nil) gelden de
// standaardwaarden en kunnen ze niet veranderd worden.
func NewSnapshotService(workspace *Workspace, store *settings.Store) *SnapshotService {
	return &SnapshotService{workspace: workspace, settings: store}
}

// Settings geeft het interval en de bewaartijd van de snapshots.
func (s *SnapshotService) Settings(_ context.Context) (SnapshotSettings, error) {
	prefs, err := snapshotPrefs(s.settings)
	if err != nil {
		return SnapshotSettings{}, toError(err)
	}

	return SnapshotSettings{IntervalMinutes: prefs.IntervalMinutes, KeepDays: prefs.KeepDays}, nil
}

// SetSettings bewaart het interval (1 tot 120 minuten) en de bewaartijd (1 tot 90 dagen). De
// lopende lus leest ze elke ronde opnieuw, dus ze gelden meteen.
func (s *SnapshotService) SetSettings(_ context.Context, intervalMinutes, keepDays int) error {
	if s.settings == nil {
		return &Error{Code: CodeUnsupported, Detail: "no settings store"}
	}

	err := s.settings.SetSnapshots(settings.Snapshots{IntervalMinutes: intervalMinutes, KeepDays: keepDays})
	if errors.Is(err, settings.ErrSnapshotRange) {
		return invalidArgument(err.Error())
	}

	return toError(err)
}

// snapshotPrefs leest de instellingen, met de standaardwaarden zonder store.
func snapshotPrefs(store *settings.Store) (settings.Snapshots, error) {
	if store == nil {
		return settings.Snapshots{IntervalMinutes: SnapshotMinutes, KeepDays: SnapshotDays}, nil
	}

	return store.Snapshots()
}

// List geeft de snapshots van alle worktrees van de repository, de nieuwste eerst en hoogstens
// MaxSnapshots.
func (s *SnapshotService) List(ctx context.Context, root string) ([]Snapshot, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	entries, err := s.workspace.git.Snapshots(ctx, root, true)
	if err != nil {
		return nil, toError(err)
	}

	entries = newestFirst(entries)
	entries = entries[:min(len(entries), MaxSnapshots)]

	list := make([]Snapshot, 0, len(entries))
	for _, entry := range entries {
		snapshot := parseSnapshotMessage(entry.Message)
		snapshot.Hash = entry.Hash
		snapshot.Time = entry.Time
		snapshot.Base = entry.Parent
		snapshot.Current = snapshot.Worktree != "" && samePath(snapshot.Worktree, root)
		snapshot.FileCount = len(entry.Files)
		snapshot.Files = nonNil(entry.Files[:min(len(entry.Files), maxSnapshotFiles)])
		list = append(list, snapshot)
	}

	return list, nil
}

// newestFirst zet entries op volgorde, de nieuwste eerst, over de refs van alle worktrees heen.
//
// Niet alleen op de tijd: die heeft seconden als eenheid, en de klok kan terugspringen (WSL zet hem gelijk met Windows).
// Dan zou een oudere snapshot boven een nieuwere komen. De reflog van één ref is wel altijd op volgorde, de nieuwste
// eerst, zoals git hem geeft; daarom telt per ref nooit een latere tijd dan die van de nieuwere snapshot erboven.
func newestFirst(entries []git.SnapshotEntry) []git.SnapshotEntry {
	type keyed struct {
		entry git.SnapshotEntry
		key   time.Time
	}

	newer := make(map[string]time.Time, 1)
	list := make([]keyed, len(entries))
	for i, entry := range entries {
		key := entry.Time
		if above, ok := newer[entry.Ref]; ok && key.After(above) {
			key = above
		}
		newer[entry.Ref] = key
		list[i] = keyed{entry: entry, key: key}
	}

	slices.SortStableFunc(list, func(a, b keyed) int { return b.key.Compare(a.key) })

	sorted := make([]git.SnapshotEntry, len(list))
	for i, item := range list {
		sorted[i] = item.entry
	}

	return sorted
}

// Take maakt nu een snapshot van de werkmap in root. Onwaar als er niets te bewaren was: geen
// ongecommit werk, of hetzelfde als in de vorige snapshot.
func (s *SnapshotService) Take(ctx context.Context, root string) (bool, error) {
	if err := s.workspace.require(root); err != nil {
		return false, err
	}

	hash, err := s.workspace.takeSnapshot(ctx, root, SnapshotManual)

	return hash != "", toError(err)
}

// Restore zet de bestanden van snapshot hash terug in de werkmap van root, zoals ze toen waren:
// wat hij veranderde tegenover zijn HEAD van toen, ook niet-gevolgde en verwijderde bestanden. De
// index blijft zoals hij is; wat gestaged was, komt ongestaged terug.
//
// Er gaat geen werk verloren: een bestand dat sinds de snapshot zelf veranderd is (anders dan in
// de snapshot, zijn HEAD van toen en de huidige HEAD), overschrijft Restore niet; dan is de fout
// snapshot_conflict met die paden. Anders bewaart hij eerst de huidige stand als snapshot, en kan
// het terug met Ongedaan maken. Geeft de paden die hij terugzette; leeg als alles al zo was.
func (s *SnapshotService) Restore(ctx context.Context, root, hash string) ([]string, error) {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return nil, err
	}
	defer release()

	if !git.ValidHash(hash) {
		return nil, invalidArgument("not a snapshot: " + hash)
	}
	if op, err := s.workspace.operation(ctx, root); err != nil || op.Kind != git.OperationNone {
		if err != nil {
			return nil, toError(err)
		}

		return nil, &Error{Code: CodeOperationInProgress, Detail: string(op.Kind)}
	}

	entries, err := s.workspace.git.Snapshots(ctx, root, false)
	if err != nil {
		return nil, toError(err)
	}
	i := slices.IndexFunc(entries, func(e git.SnapshotEntry) bool { return e.Hash == hash })
	if i < 0 {
		return nil, &Error{Code: CodeNotFound, Detail: hash}
	}

	plan, err := s.planRestore(ctx, root, entries[i])
	if err != nil {
		return nil, err
	}
	if len(plan.write)+len(plan.remove) == 0 {
		return []string{}, nil
	}

	return s.applyRestore(ctx, root, entries[i], plan)
}

// Delete gooit één snapshot weg: hij staat daarna niet meer in de lijst en is niet meer terug te
// zetten. De andere blijven. Dat kan niet ongedaan gemaakt worden; de commit en zijn bestanden
// blijven in de objectdatabase tot git ze opruimt (gc). hash is een snapshot uit de lijst, van elke
// worktree van de repository.
func (s *SnapshotService) Delete(ctx context.Context, root, hash string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	if !git.ValidHash(hash) {
		return invalidArgument("not a snapshot: " + hash)
	}

	entries, err := s.workspace.git.Snapshots(ctx, root, false)
	if err != nil {
		return toError(err)
	}
	i := slices.IndexFunc(entries, func(e git.SnapshotEntry) bool { return e.Hash == hash })
	if i < 0 {
		return &Error{Code: CodeNotFound, Detail: hash}
	}

	err = s.workspace.git.DeleteSnapshot(ctx, root, entries[i].Ref, hash)
	if errors.Is(err, git.ErrSnapshotNotInRef) {
		return &Error{Code: CodeNotFound, Detail: hash}
	}

	return toError(err)
}

// restorePlan is wat Restore gaat doen: bestanden schrijven uit de tree van de snapshot en
// bestanden weghalen die er in de snapshot niet waren, plus de huidige stand om eerst te bewaren.
type restorePlan struct {
	tree    string
	write   []string
	remove  []string
	current snapshotState
}

// snapshotState is de werkmap van een worktree als tree, met wat er nodig is om hem als snapshot
// te bewaren.
type snapshotState struct {
	place   snapshotPlace
	tree    string
	skipped []string
	head    git.Head
}

// planRestore bepaalt per pad dat de snapshot veranderde wat Restore doet, en weigert met
// snapshot_conflict als dat eigen werk zou overschrijven.
func (s *SnapshotService) planRestore(ctx context.Context, root string, entry git.SnapshotEntry) (restorePlan, error) {
	runner := s.workspace.git

	current, err := s.workspace.snapshotState(ctx, root)
	if err != nil {
		return restorePlan{}, toError(err)
	}
	snapshotTree, err := runner.TreeOf(ctx, root, entry.Hash)
	if err != nil {
		return restorePlan{}, toError(err)
	}
	baseTree, err := s.workspace.commitTree(ctx, root, entry.Parent)
	if err != nil {
		return restorePlan{}, toError(err)
	}
	headTree, err := s.workspace.commitTree(ctx, root, current.head.Commit)
	if err != nil {
		return restorePlan{}, toError(err)
	}

	changes, err := runner.TreeChanges(ctx, root, baseTree, snapshotTree)
	if err != nil {
		return restorePlan{}, toError(err)
	}
	// Per pad hoe de werkmap nu verschilt van de snapshot, van zijn HEAD van toen en van HEAD nu.
	fromSnapshot, err1 := s.changedPaths(ctx, root, snapshotTree, current.tree)
	fromBase, err2 := s.changedPaths(ctx, root, baseTree, current.tree)
	fromHead, err3 := s.changedPaths(ctx, root, headTree, current.tree)
	if err := errors.Join(err1, err2, err3); err != nil {
		return restorePlan{}, toError(err)
	}

	plan := restorePlan{tree: snapshotTree, current: current}
	var conflicts []string
	for _, change := range changes {
		now, differs := fromSnapshot[change.Path]
		_, ownBase := fromBase[change.Path]
		_, ownHead := fromHead[change.Path]
		switch {
		case !differs:
			// Staat er al zo.
		case isSubmodule(change):
			// Een submodule is een eigen repository; die zet Restore niet terug.
		case now.New.Hash == "" && existsIn(root, change.Path):
			// Er staat iets dat de werkmap niet als bestand bewaart (genegeerd of te groot).
			conflicts = append(conflicts, change.Path)
		case ownBase && ownHead:
			// Eigen werk: anders dan de snapshot, zijn HEAD van toen en HEAD nu.
			conflicts = append(conflicts, change.Path)
		case change.New.Hash == "":
			plan.remove = append(plan.remove, change.Path)
		default:
			plan.write = append(plan.write, change.Path)
		}
	}
	if len(conflicts) > 0 {
		return restorePlan{}, &Error{Code: CodeSnapshotConflict, Detail: conflictList(conflicts)}
	}

	return plan, nil
}

// applyRestore bewaart de huidige stand, schrijft en verwijdert de bestanden van plan, en legt
// vast hoe het terug kan.
func (s *SnapshotService) applyRestore(ctx context.Context, root string, entry git.SnapshotEntry, plan restorePlan) ([]string, error) {
	paths := append(slices.Clone(plan.write), plan.remove...)
	for _, path := range paths {
		if err := validPath(path); err != nil {
			return nil, err
		}
	}

	// Eerst de huidige stand bewaren. Lukt dat niet, dan niet terugzetten: Restore hoort niets
	// te verliezen.
	if _, err := s.workspace.saveSnapshot(ctx, root, plan.current, SnapshotRestore); err != nil {
		return nil, toError(err)
	}
	// Om ongedaan te kunnen maken: de inhoud van de bestanden ervoor.
	files, undoErr := s.workspace.snapshot(ctx, root, paths)

	if err := s.workspace.git.CheckoutFromTree(ctx, root, plan.tree, plan.write); err != nil {
		return nil, toError(err)
	}
	for _, path := range plan.remove {
		full, err := joinInRoot(root, path)
		if err != nil {
			return nil, toError(err)
		}
		if err := os.Remove(full); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, toError(err)
		}
	}

	if undoErr == nil {
		s.workspace.afterSnapshot(ctx, root, files)
		s.workspace.record(ctx, root, undoRecord{
			Kind:  UndoRestoreSnapshot,
			Title: "Restored the snapshot of " + entry.Time.Local().Format("2 Jan 15:04"),
			Files: files,
		})
	}

	slices.Sort(paths)

	return paths, nil
}

// changedPaths geeft per pad dat verschilt tussen from en to de verandering.
func (s *SnapshotService) changedPaths(ctx context.Context, root, from, to string) (map[string]git.TreeChange, error) {
	changes, err := s.workspace.git.TreeChanges(ctx, root, from, to)
	if err != nil {
		return nil, err
	}

	byPath := make(map[string]git.TreeChange, len(changes))
	for _, change := range changes {
		byPath[change.Path] = change
	}

	return byPath, nil
}

func isSubmodule(change git.TreeChange) bool {
	return change.Old.Mode == "160000" || change.New.Mode == "160000"
}

// existsIn zegt of er op path in root iets staat (een bestand, map of link).
func existsIn(root, path string) bool {
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(path)))

	return err == nil
}

// conflictList zet de paden van een snapshot_conflict onder elkaar, hoogstens maxConflictPaths.
func conflictList(paths []string) string {
	if len(paths) <= maxConflictPaths {
		return strings.Join(paths, "\n")
	}

	return strings.Join(paths[:maxConflictPaths], "\n") + "\n… and " + strconv.Itoa(len(paths)-maxConflictPaths) + " more"
}

// snapshotPlace is waar de snapshots van een worktree staan: zijn .git-map (voor de index) en zijn
// snapshot-ref.
type snapshotPlace struct {
	gitDir string
	ref    string
}

// snapshotPlace zoekt de .git-map en de snapshot-ref van worktree. De hoofdwerkmap heet "main",
// een gekoppelde worktree "worktrees/<naam>", met de naam van zijn map onder .git/worktrees: refs
// zijn gedeeld tussen worktrees, en zo heeft elke worktree zijn eigen reflog.
func (w *Workspace) snapshotPlace(ctx context.Context, worktree string) (snapshotPlace, error) {
	gitDir, commonDir, err := w.git.GitDirs(ctx, worktree)
	if err != nil {
		return snapshotPlace{}, err
	}

	name := "main"
	if !samePath(gitDir, commonDir) {
		name = worktreeRefName(filepath.Base(gitDir))
	}

	return snapshotPlace{gitDir: gitDir, ref: git.SnapshotRefPrefix + name}, nil
}

// worktreeRefName is de refnaam (onder SnapshotRefPrefix) van een gekoppelde worktree. Het opschonen
// in refComponent is niet injectief ("a.b", "a-b" en "é" botsen), dus een korte sha256-hash van de volledige
// naam houdt de refs van verschillende worktrees uit elkaar.
func worktreeRefName(base string) string {
	sum := sha256.Sum256([]byte(base))

	return "worktrees/" + refComponent(base) + "-" + hex.EncodeToString(sum[:])[:8]
}

// refComponent maakt van name een deel van een refnaam: alleen letters, cijfers, - en _.
func refComponent(name string) string {
	mapped := strings.Map(func(r rune) rune {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_') {
			return r
		}

		return '-'
	}, name)
	if mapped == "" {
		return "worktree"
	}

	return mapped
}

// snapshotState legt de werkmap van worktree vast als tree, zonder hem op te slaan als snapshot.
func (w *Workspace) snapshotState(ctx context.Context, worktree string) (snapshotState, error) {
	place, err := w.snapshotPlace(ctx, worktree)
	if err != nil {
		return snapshotState{}, err
	}
	head, err := w.git.Head(ctx, worktree)
	if err != nil {
		return snapshotState{}, err
	}
	tree, skipped, err := w.git.WorktreeTree(ctx, worktree, place.gitDir, MaxSnapshotFileBytes)
	if err != nil {
		return snapshotState{}, err
	}

	return snapshotState{place: place, tree: tree, skipped: skipped, head: head}, nil
}

// takeSnapshot maakt een snapshot van de werkmap van worktree (die hoeft niet open te zijn) en
// geeft de hash; leeg als er niets te bewaren was.
func (w *Workspace) takeSnapshot(ctx context.Context, worktree string, reason SnapshotReason) (string, error) {
	state, err := w.snapshotState(ctx, worktree)
	if err != nil {
		return "", err
	}

	return w.saveSnapshot(ctx, worktree, state, reason)
}

// saveSnapshot bewaart state als snapshot, maar niet als de tree die van HEAD is (geen ongecommit
// werk) of die van de vorige snapshot van deze worktree. Geeft de hash, of leeg.
func (w *Workspace) saveSnapshot(ctx context.Context, worktree string, state snapshotState, reason SnapshotReason) (string, error) {
	return w.saveSnapshotNote(ctx, worktree, state, reason, "")
}

// saveSnapshotNote is saveSnapshot met een notitie in het bericht: bij SnapshotPrompt de opdracht. Een
// snapshot voor een opdracht wordt altijd gemaakt, ook zonder ongecommit werk of met dezelfde tree als
// de vorige: de tijdlijn van de agent heeft dan toch een punt per opdracht. Een snapshot na een beurt
// (SnapshotRound) ook: elke ronde heeft zo de stand die getest werd.
func (w *Workspace) saveSnapshotNote(ctx context.Context, worktree string, state snapshotState, reason SnapshotReason, note string) (string, error) {
	runner := w.git

	if reason != SnapshotPrompt && reason != SnapshotRound {
		headTree, err := w.commitTree(ctx, worktree, state.head.Commit)
		if err != nil {
			return "", err
		}
		if state.tree == headTree {
			return "", nil
		}
		previous, err := runner.TreeOf(ctx, worktree, state.place.ref)
		if err != nil {
			return "", err
		}
		if state.tree == previous {
			return "", nil
		}
	}

	message := snapshotMessage(reason, worktree, state.head.Branch, state.skipped)
	if note != "" {
		message += keyPrompt + literalLine(note, maxPromptNote) + "\n"
	}

	commit, err := runner.CommitSnapshot(ctx, worktree, state.tree, state.head.Commit, message)
	if err != nil {
		return "", err
	}
	if err := runner.StoreSnapshot(ctx, worktree, state.place.ref, commit, "snapshot: "+string(reason)); err != nil {
		return "", err
	}

	return commit, nil
}

// commitTree is de tree van commit, of de lege tree zonder commit (een branch zonder commits).
func (w *Workspace) commitTree(ctx context.Context, root, commit string) (string, error) {
	if commit == "" {
		return w.git.EmptyTree(ctx, root)
	}

	return w.git.TreeOf(ctx, root, commit)
}

// safetySnapshot maakt een snapshot vóór een actie die werk kan weggooien. Lukt dat niet, dan
// gaat de actie toch door, net als bij Ongedaan maken: het vangnet is een hulp, en de actie heeft
// zijn eigen bescherming (de prullenbak, Ongedaan maken, of git dat weigert te overschrijven).
func (w *Workspace) safetySnapshot(ctx context.Context, worktree string, reason SnapshotReason) {
	if _, err := w.takeSnapshot(ctx, worktree, reason); err != nil {
		slog.Warn("snapshot", "worktree", worktree, "reason", reason, "error", err)
	}
}

// pruneSnapshots haalt de snapshots van alle worktrees weg die ouder zijn dan keepDays dagen:
// een ref waarvan ook de nieuwste te oud is helemaal, anders de oude regels uit zijn reflog.
func (w *Workspace) pruneSnapshots(ctx context.Context, root string, now time.Time, keepDays int) error {
	runner := w.git

	refs, err := runner.SnapshotRefs(ctx, root)
	if err != nil || len(refs) == 0 {
		return err
	}
	entries, err := runner.Snapshots(ctx, root, false)
	if err != nil {
		return err
	}

	newest := map[string]time.Time{}
	oldest := map[string]time.Time{}
	for _, entry := range entries {
		if t, ok := newest[entry.Ref]; !ok || entry.Time.After(t) {
			newest[entry.Ref] = entry.Time
		}
		if t, ok := oldest[entry.Ref]; !ok || entry.Time.Before(t) {
			oldest[entry.Ref] = entry.Time
		}
	}

	cutoff := now.AddDate(0, 0, -keepDays)
	var errs []error
	for ref, tip := range refs {
		latest, ok := newest[ref]
		switch {
		case !ok || latest.Before(cutoff):
			// Alles is te oud, of de reflog is al leeg: de ref zelf kan weg.
			errs = append(errs, runner.DeleteSnapshotRef(ctx, root, ref, tip))
		case oldest[ref].Before(cutoff):
			errs = append(errs, runner.ExpireSnapshots(ctx, root, ref, cutoff))
		}
	}

	return errors.Join(errs...)
}

// Het bericht van een snapshot: een onderwerp voor wie hem als commit ziet, en daaronder regels
// "Sleutel: waarde" die List weer leest.
const (
	keyWorktree = "Worktree: "
	keyBranch   = "Branch: "
	keyReason   = "Reason: "
	keySkipped  = "Skipped: "
	keyPrompt   = "Prompt: "
)

// maxPromptNote is hoeveel tekens van een opdracht in het bericht van een snapshot komen.
const maxPromptNote = 200

// snapshotSubjects zijn de onderwerpen per reden; Engels, want de app toont ze als commit.
var snapshotSubjects = map[SnapshotReason]string{
	SnapshotInterval:       "Snapshot of uncommitted work",
	SnapshotOpen:           "Snapshot of uncommitted work when the repository was opened",
	SnapshotManual:         "Snapshot of uncommitted work",
	SnapshotReset:          "Snapshot before a hard reset",
	SnapshotDiscard:        "Snapshot before discarding changes",
	SnapshotSwitch:         "Snapshot before switching",
	SnapshotAbort:          "Snapshot before aborting",
	SnapshotRebase:         "Snapshot before an interactive rebase",
	SnapshotRestore:        "Snapshot before restoring another snapshot",
	SnapshotRemoveWorktree: "Snapshot before removing the worktree",
	SnapshotPrompt:         "Snapshot before a prompt to the agent",
	SnapshotRound:          "Snapshot after a turn of the agent, before its tests",
	SnapshotBisectRepro:    "Snapshot before a bisect with a script",
	SnapshotApply:          "Snapshot before applying a patch",
	SnapshotHandover:       "Snapshot before a handover to another agent",
}

// maxSkippedInMessage is hoeveel te grote bestanden het bericht noemt.
const maxSkippedInMessage = 20

func snapshotMessage(reason SnapshotReason, worktree, branch string, skipped []string) string {
	subject, ok := snapshotSubjects[reason]
	if !ok {
		subject = "Snapshot of uncommitted work"
	}

	var b strings.Builder
	b.WriteString(subject + "\n\n")
	b.WriteString(keyWorktree + literalLine(worktree, -1) + "\n")
	if branch != "" {
		b.WriteString(keyBranch + literalLine(branch, -1) + "\n")
	}
	b.WriteString(keyReason + string(reason) + "\n")
	for _, path := range skipped[:min(len(skipped), maxSkippedInMessage)] {
		b.WriteString(keySkipped + literalLine(path, -1) + "\n")
	}

	return b.String()
}

// parseSnapshotMessage leest worktree, branch, reden en overgeslagen bestanden uit het bericht.
func parseSnapshotMessage(message string) Snapshot {
	snapshot := Snapshot{Files: []string{}, Skipped: []string{}}

	for _, line := range strings.Split(message, "\n") {
		switch {
		case strings.HasPrefix(line, keyWorktree):
			snapshot.Worktree = strings.TrimPrefix(line, keyWorktree)
		case strings.HasPrefix(line, keyBranch):
			snapshot.Branch = strings.TrimPrefix(line, keyBranch)
		case strings.HasPrefix(line, keyReason):
			snapshot.Reason = SnapshotReason(strings.TrimPrefix(line, keyReason))
		case strings.HasPrefix(line, keySkipped):
			snapshot.Skipped = append(snapshot.Skipped, strings.TrimPrefix(line, keySkipped))
		case strings.HasPrefix(line, keyPrompt):
			snapshot.Prompt = strings.TrimPrefix(line, keyPrompt)
		}
	}

	return snapshot
}

// KeepSnapshots maakt tot ctx afloopt snapshots van de open repositories en van hun andere
// worktrees, ook agent-worktrees die niet als tab open zijn: kort na het zien, en daarna elke
// IntervalMinutes minuten, alleen als er iets veranderde. Tegelijk ruimt hij de snapshots op die
// ouder zijn dan KeepDays dagen. Beide staan in de instellingen en worden elke ronde opnieuw
// gelezen. Een functie en geen methode van een service: zo wordt hij geen binding voor de frontend.
func KeepSnapshots(ctx context.Context, workspace *Workspace, store *settings.Store) {
	keeper := newSnapshotKeeper(workspace)
	keeper.prefs = func() settings.Snapshots {
		prefs, err := snapshotPrefs(store)
		if err != nil {
			slog.Warn("snapshot settings", "error", err)
		}

		return prefs
	}

	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			keeper.tick(ctx, now)
		}
	}
}

// snapshotKeeper onthoudt per worktree wanneer hij voor het laatst een snapshot probeerde.
type snapshotKeeper struct {
	workspace *Workspace
	last      map[string]time.Time
	// prefs geeft het interval en de bewaartijd; elke ronde opnieuw gelezen.
	prefs func() settings.Snapshots
}

func newSnapshotKeeper(workspace *Workspace) *snapshotKeeper {
	return &snapshotKeeper{
		workspace: workspace,
		last:      map[string]time.Time{},
		prefs: func() settings.Snapshots {
			return settings.Snapshots{IntervalMinutes: SnapshotMinutes, KeepDays: SnapshotDays}
		},
	}
}

// tick doet wat er op tijdstip now te doen is: een nieuw geopende repository opruimen en
// vastleggen, en elke worktree waarvan de tijd om is.
func (k *snapshotKeeper) tick(ctx context.Context, now time.Time) {
	prefs := k.prefs()
	interval := time.Duration(prefs.IntervalMinutes) * time.Minute

	seen := map[string]bool{}
	for _, root := range k.workspace.roots() {
		// Eén keer opruimen per repository per ronde: de refs zijn gedeeld tussen worktrees.
		pruned := false

		for _, worktree := range k.worktreesOf(ctx, root) {
			if seen[worktree.path] {
				continue
			}
			seen[worktree.path] = true

			last, known := k.last[worktree.path]
			reason := SnapshotInterval
			switch {
			case !known && worktree.open:
				reason = SnapshotOpen
			case known && now.Sub(last) < interval:
				continue
			}
			k.last[worktree.path] = now

			if !pruned {
				pruned = true
				if err := k.workspace.pruneSnapshots(ctx, root, now, prefs.KeepDays); err != nil {
					slog.Warn("prune snapshots", "root", root, "error", err)
				}
			}
			k.workspace.safetySnapshot(ctx, worktree.path, reason)
		}
	}

	for path := range k.last {
		if !seen[path] {
			delete(k.last, path)
		}
	}
}

// keptWorktree is een worktree waarvan de keeper snapshots maakt; open zegt of het de open
// repository zelf is en niet een andere worktree ervan.
type keptWorktree struct {
	path string
	open bool
}

// worktreesOf geeft root zelf, gevolgd door de andere worktrees van zijn repository, behalve die
// prunable zijn, bare, of waarvan de map er niet (meer) is. Lukt het opvragen niet, dan alleen root.
func (k *snapshotKeeper) worktreesOf(ctx context.Context, root string) []keptWorktree {
	list := []keptWorktree{{path: root, open: true}}

	worktrees, err := k.workspace.git.Worktrees(ctx, root)
	if err != nil {
		slog.Warn("list worktrees for snapshots", "root", root, "error", err)

		return list
	}

	for _, worktree := range worktrees {
		if worktree.Bare || worktree.Prunable || samePath(worktree.Path, root) {
			continue
		}
		if info, err := os.Stat(worktree.Path); err != nil || !info.IsDir() {
			continue
		}
		list = append(list, keptWorktree{path: worktree.Path})
	}

	return list
}
