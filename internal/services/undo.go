package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/git"
)

// Ongedaan maken. De services leggen na een geslaagde actie vast hoe hij terug kan (record); de
// UndoService toont die lijst en voert het terugdraaien uit, maar pas na een controle dat dat nog
// veilig kan: is HEAD intussen verschoven of een bestand weer veranderd, dan weigert hij.

// UndoKind is de soort actie die ongedaan gemaakt kan worden.
type UndoKind string

// De acties die terug kunnen.
const (
	UndoCommit UndoKind = "commit"
	UndoAmend  UndoKind = "amend"
	// UndoFixup zet HEAD terug voor een fixup (zie OperationService.Fixup); de wijzigingen staan dan
	// weer gestaged, want de boom van HEAD veranderde alleen door de fixup.
	UndoFixup UndoKind = "fixup"
	// UndoSplit zet de branch terug op de oude commits na een splitsing (zie OperationService.SplitCommits).
	// De boom was gelijk, dus een soft reset laat werkmap en index zoals ze zijn.
	UndoSplit        UndoKind = "split"
	UndoDiscard      UndoKind = "discard"
	UndoDeleteBranch UndoKind = "deleteBranch"
	UndoMerge        UndoKind = "merge"
	UndoRebase       UndoKind = "rebase"
	UndoPull         UndoKind = "pull"
	UndoDropStash    UndoKind = "dropStash"
	UndoCherryPick   UndoKind = "cherryPick"
	UndoRevert       UndoKind = "revert"
	UndoReset        UndoKind = "reset"
	UndoCreateTag    UndoKind = "createTag"
	// UndoSignTag zet een tag terug zoals hij was voor hij achteraf ondertekend werd (zie
	// BranchService.SignTag).
	UndoSignTag UndoKind = "signTag"
	// UndoRestoreSnapshot zet de bestanden terug zoals ze vóór het terugzetten van een snapshot
	// waren (zie SnapshotService.Restore).
	UndoRestoreSnapshot UndoKind = "restoreSnapshot"
	// UndoLongPaths zet core.longpaths in de config van de repository terug op de waarde van
	// ervoor (zie HealthService.EnableLongPaths).
	UndoLongPaths UndoKind = "longPaths"
	// UndoRepoConfig zet een instelling in de config van de repository terug op de waarde van ervoor
	// (core.fsmonitor en core.untrackedCache; zie HealthService.SetFSMonitor).
	UndoRepoConfig UndoKind = "repoConfig"
	// UndoSparse zet de sparse checkout terug zoals hij was: dezelfde mappen, of uit (zie
	// HealthService.SetSparse).
	UndoSparse UndoKind = "sparse"
	// UndoMaintenance draait het starten of stoppen van het onderhoud op de achtergrond terug (zie
	// HealthService.StartMaintenance).
	UndoMaintenance UndoKind = "maintenance"
	// UndoGitattributes zet .gitattributes terug zoals hij was, of haalt hem weg als hij er niet
	// was (zie HealthService.WriteGitattributes).
	UndoGitattributes UndoKind = "gitattributes"
	// UndoBackport verwijdert de branch die een backport maakte (zie BackportService.Run). De doeltak
	// en de werkmap zijn nooit veranderd, dus er is niets anders terug te zetten.
	UndoBackport UndoKind = "backport"
	// UndoDeleteTag zet een verwijderde tag terug op hetzelfde object (zie BranchService.DeleteTag).
	UndoDeleteTag UndoKind = "deleteTag"
)

// Waarom ongedaan maken niet (meer) kan.
const (
	// BlockedHeadMoved: er is sindsdien een commit gemaakt, gewisseld of gereset.
	BlockedHeadMoved = "head_moved"
	// BlockedFileChanged: een weggegooid bestand is sindsdien weer veranderd.
	BlockedFileChanged = "file_changed"
	// BlockedBranchExists: er is weer een branch met die naam.
	BlockedBranchExists = "branch_exists"
	// BlockedOperation: er loopt een merge, rebase of andere bewerking.
	BlockedOperation = "operation"
	// BlockedStashBack: de stash staat al weer in de lijst.
	BlockedStashBack = "stash_back"
	// BlockedWorktreeChanged: er zijn sinds een harde reset weer wijzigingen in de werkmap.
	BlockedWorktreeChanged = "worktree_changed"
	// BlockedTagMoved: de tag is weg of wijst intussen naar een andere commit.
	BlockedTagMoved = "tag_moved"
	// BlockedTagExists: er is weer een tag met die naam.
	BlockedTagExists = "tag_exists"
	// BlockedConfigChanged: de instelling in de config is sindsdien weer veranderd.
	BlockedConfigChanged = "config_changed"
)

// CodeUndoBlocked betekent: ongedaan maken kan niet meer; Detail is een van de Blocked-redenen.
const CodeUndoBlocked = "undo_blocked"

// maxUndo is hoeveel acties per repository bewaard blijven.
const maxUndo = 30

// UndoItem is een actie in de lijst van Ongedaan maken.
type UndoItem struct {
	ID    string    `json:"id"`
	Kind  UndoKind  `json:"kind"`
	Title string    `json:"title"`
	At    time.Time `json:"at"`
	// Blocked zegt waarom het niet meer kan (een van de Blocked-constanten); leeg als het kan.
	Blocked string `json:"blocked"`
}

// undoRecord is wat er nodig is om een actie terug te draaien.
type undoRecord struct {
	ID    string    `json:"id"`
	Kind  UndoKind  `json:"kind"`
	Title string    `json:"title"`
	At    time.Time `json:"at"`
	// Branch, Before en After: de branch en HEAD voor en na een commit, merge, rebase of pull.
	Branch string `json:"branch,omitempty"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	// Files: de weggegooide of door een snapshot overschreven bestanden.
	Files []undoFile `json:"files,omitempty"`
	// Name, Hash en Upstream: een verwijderde branch. Hash en Message: een weggegooide stash.
	Name     string `json:"name,omitempty"`
	Hash     string `json:"hash,omitempty"`
	Upstream string `json:"upstream,omitempty"`
	Message  string `json:"message,omitempty"`
	// Mode is de soort reset; Hash is dan de stash-commit met de wijzigingen van voor een harde reset.
	Mode string `json:"mode,omitempty"`
	// Text en Existed: .gitattributes zoals hij was, en of hij er was. After is dan de hash van wat
	// de app schreef (zie gitattributesHash).
	Text    string `json:"text,omitempty"`
	Existed bool   `json:"existed,omitempty"`
	// Refs: de branches die een rebase meeverplaatste.
	Refs []undoRef `json:"refs,omitempty"`
	// Index: alleen in redo.json, de boom van de index vlak na het ongedaan maken (zie offerRedo).
	Index string `json:"index,omitempty"`
}

// undoFile is een bestand in de werkmap voor en na het weggooien: de hash van de inhoud, of leeg
// als het bestand er niet was.
type undoFile struct {
	Path   string      `json:"path"`
	Before string      `json:"before,omitempty"`
	After  string      `json:"after,omitempty"`
	Mode   fs.FileMode `json:"mode,omitempty"`
}

// undoLog bewaart per repository de acties in <git-dir>/git-client-mx/undo.json, en houdt in het
// geheugen een merge, rebase of pull bij die voor conflicten stopte: die komt pas in de lijst als
// hij af is.
type undoLog struct {
	mu      sync.Mutex
	pending map[string]undoRecord
}

func newUndoLog() *undoLog {
	return &undoLog{pending: map[string]undoRecord{}}
}

func undoPath(gitDir string) string {
	return filepath.Join(gitDir, "git-client-mx", "undo.json")
}

func readUndo(gitDir string) []undoRecord {
	// Een fout (het bestand is niet te lezen) is hier een lege lijst: ongedaan maken is een hulp, geen voorwaarde.
	records, err := readJSONState(undoPath(gitDir), func() []undoRecord { return nil })
	if err != nil {
		slog.Warn("undo log", "error", err)
	}

	return records
}

func writeUndo(gitDir string, records []undoRecord) error {
	return writeJSONState(undoPath(gitDir), records)
}

// record legt een geslaagde actie vast. Lukt dat niet, dan gaat de actie gewoon door: ongedaan
// maken is een hulp, geen voorwaarde.
func (w *Workspace) record(ctx context.Context, root string, rec undoRecord) {
	gitDir, err := w.gitDir(ctx, root)
	if err != nil {
		return
	}

	rec.ID = newUndoID()
	if rec.At.IsZero() {
		rec.At = time.Now()
	}

	w.undo.mu.Lock()
	defer w.undo.mu.Unlock()

	records := append([]undoRecord{rec}, readUndo(gitDir)...)
	if len(records) > maxUndo {
		records = records[:maxUndo]
	}
	_ = writeUndo(gitDir, records)
	// Na een nieuwe actie is opnieuw doen geen vervolg meer.
	clearRedo(gitDir)
}

// editRun is hoe lang na de vorige keer opslaan een volgende nog bij dezelfde bewerking hoort.
const editRun = 5 * time.Minute

// recordEdit legt het opslaan van een bestand uit de editor vast. De editor slaat vanzelf op, dus elke keer een eigen actie
// zou de lijst vullen: volgt rec direct op de vorige keer (dezelfde titel, niets ertussen op schijf), dan loopt die actie
// door en zet Ongedaan maken het bestand terug zoals het voor de hele reeks was.
func (w *Workspace) recordEdit(ctx context.Context, root string, rec undoRecord) {
	gitDir, err := w.gitDir(ctx, root)
	if err != nil {
		return
	}

	w.undo.mu.Lock()
	records := readUndo(gitDir)
	if len(records) > 0 && continuesEdit(records[0], rec) {
		records[0].Files[0].After = rec.Files[0].After
		records[0].At = time.Now()
		_ = writeUndo(gitDir, records)
		clearRedo(gitDir)
		w.undo.mu.Unlock()

		return
	}
	w.undo.mu.Unlock()

	w.record(ctx, root, rec)
}

func continuesEdit(last, next undoRecord) bool {
	return last.Kind == next.Kind && last.Title == next.Title && len(last.Files) == 1 && len(next.Files) == 1 &&
		last.Files[0].After == next.Files[0].Before && time.Since(last.At) < editRun
}

// startPending onthoudt een merge, rebase of pull die voor conflicten stopte.
func (w *Workspace) startPending(root string, rec undoRecord) {
	w.undo.mu.Lock()
	defer w.undo.mu.Unlock()

	w.undo.pending[root] = rec
}

// finishPending legt de bewerking vast die voor conflicten stopte, nu hij af is.
func (w *Workspace) finishPending(ctx context.Context, root string) {
	w.undo.mu.Lock()
	rec, ok := w.undo.pending[root]
	delete(w.undo.pending, root)
	w.undo.mu.Unlock()

	if !ok {
		return
	}
	if op, err := w.operation(ctx, root); err != nil || op.Kind != git.OperationNone {
		// Nog niet af (een rebase met meer stappen): blijven wachten.
		w.startPending(root, rec)

		return
	}

	head, err := w.git.Head(ctx, root)
	if err != nil || head.Commit == rec.Before {
		return
	}
	rec.After = head.Commit
	rec.Refs = w.movedRefs(ctx, root, rec.Refs)
	w.record(ctx, root, rec)
}

// dropPending vergeet een afgebroken bewerking.
func (w *Workspace) dropPending(root string) {
	w.undo.mu.Lock()
	defer w.undo.mu.Unlock()

	delete(w.undo.pending, root)
}

// afterOperation legt een merge, rebase of pull vast: meteen als hij lukte, of als hij voor
// conflicten stopte pas als hij af is (zie finishPending).
func (w *Workspace) afterOperation(ctx context.Context, root string, kind UndoKind, title string, before git.Head, err error) {
	var serviceErr *Error
	switch {
	case err == nil:
		w.recordHeadChange(ctx, root, kind, title, before)
	case errors.As(err, &serviceErr) && serviceErr.Code == CodeConflict:
		w.startPending(root, undoRecord{Kind: kind, Title: title, Branch: before.Branch, Before: before.Commit})
	}
}

// recordHeadChange legt een commit, merge, rebase of pull vast als HEAD veranderde.
func (w *Workspace) recordHeadChange(ctx context.Context, root string, kind UndoKind, title string, before git.Head) {
	after, err := w.git.Head(ctx, root)
	if err != nil || after.Commit == before.Commit || after.Commit == "" {
		return
	}

	w.record(ctx, root, undoRecord{Kind: kind, Title: title, Branch: before.Branch, Before: before.Commit, After: after.Commit})
}

// snapshot bewaart de inhoud van bestanden in de werkmap als objecten, om ze terug te kunnen
// zetten. Een bestand dat er niet is, krijgt een lege hash.
func (w *Workspace) snapshot(ctx context.Context, root string, paths []string) ([]undoFile, error) {
	files := make([]undoFile, 0, len(paths))
	for _, path := range paths {
		file := undoFile{Path: path}

		full, err := joinInRoot(root, path)
		if err != nil {
			return nil, err
		}
		info, err := os.Lstat(full)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return nil, err
		case info.Mode().IsRegular():
			content, err := os.ReadFile(full)
			if err != nil {
				return nil, err
			}
			if file.Before, err = w.git.WriteBlob(ctx, root, content); err != nil {
				return nil, err
			}
			file.Mode = info.Mode().Perm()
		default:
			// Een symlink of map is niet terug te zetten als bestand; dan geen undo.
			return nil, errors.New("not a regular file: " + path)
		}

		files = append(files, file)
	}

	return files, nil
}

// afterSnapshot vult de hash na het weggooien in.
func (w *Workspace) afterSnapshot(ctx context.Context, root string, files []undoFile) {
	for i := range files {
		files[i].After, _ = w.currentHash(ctx, root, files[i].Path)
	}
}

// currentHash is de hash van het bestand zoals het nu in de werkmap staat, of leeg als het er niet is.
func (w *Workspace) currentHash(ctx context.Context, root, path string) (string, error) {
	full, err := joinInRoot(root, path)
	if err != nil {
		return "", err
	}
	content, err := os.ReadFile(full)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	return w.git.HashBlob(ctx, root, content)
}

func newUndoID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)

	return time.Now().Format("20060102-150405") + "-" + hex.EncodeToString(b)
}

// UndoService toont de acties die terug kunnen, en draait ze terug.
type UndoService struct {
	workspace *Workspace
}

// NewUndoService maakt een UndoService.
func NewUndoService(workspace *Workspace) *UndoService {
	return &UndoService{workspace: workspace}
}

// List geeft de acties die ongedaan gemaakt kunnen worden, de nieuwste eerst, met bij elke actie
// of het nog kan.
func (s *UndoService) List(ctx context.Context, root string) ([]UndoItem, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	gitDir, err := s.workspace.gitDir(ctx, root)
	if err != nil {
		return nil, toError(err)
	}

	s.workspace.undo.mu.Lock()
	records := readUndo(gitDir)
	s.workspace.undo.mu.Unlock()

	items := make([]UndoItem, 0, len(records))
	for _, rec := range records {
		items = append(items, UndoItem{ID: rec.ID, Kind: rec.Kind, Title: rec.Title, At: rec.At, Blocked: s.blocked(ctx, root, rec)})
	}

	return items, nil
}

// Undo draait actie id terug. Kan dat niet meer, dan is de fout undo_blocked met de reden.
func (s *UndoService) Undo(ctx context.Context, root, id string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	gitDir, err := s.workspace.gitDir(ctx, root)
	if err != nil {
		return toError(err)
	}

	s.workspace.undo.mu.Lock()
	records := readUndo(gitDir)
	s.workspace.undo.mu.Unlock()

	i := slices.IndexFunc(records, func(rec undoRecord) bool { return rec.ID == id })
	if i < 0 {
		return &Error{Code: CodeNotFound, Detail: id}
	}
	rec := records[i]

	if reason := s.blocked(ctx, root, rec); reason != "" {
		return &Error{Code: CodeUndoBlocked, Detail: reason}
	}
	if err := s.apply(ctx, root, rec); err != nil {
		return toError(err)
	}

	s.workspace.undo.mu.Lock()
	records = slices.DeleteFunc(readUndo(gitDir), func(other undoRecord) bool { return other.ID == id })
	_ = writeUndo(gitDir, records)
	s.workspace.undo.mu.Unlock()

	s.workspace.offerRedo(ctx, root, gitDir, rec)

	return nil
}

// blocked zegt waarom rec niet (meer) terug kan, of leeg als het kan.
func (s *UndoService) blocked(ctx context.Context, root string, rec undoRecord) string {
	runner := s.workspace.git

	switch rec.Kind {
	case UndoCommit, UndoAmend, UndoFixup, UndoSplit, UndoMerge, UndoRebase, UndoPull, UndoCherryPick, UndoRevert, UndoReset:
		if op, err := s.workspace.operation(ctx, root); err != nil || op.Kind != git.OperationNone {
			return BlockedOperation
		}
		head, err := runner.Head(ctx, root)
		if err != nil || head.Commit != rec.After || head.Branch != rec.Branch {
			return BlockedHeadMoved
		}
		if !s.workspace.refsUnmoved(ctx, root, rec.Refs) {
			return BlockedHeadMoved
		}
		// Een harde reset terugdraaien zet de werkmap terug; wat er sindsdien veranderde, zou weg zijn.
		// Bij merge, rebase, pull, cherry-pick en revert draait `reset --merge`: wat sindsdien gestaged is
		// gaat terug naar het doel, en er is geen snapshot als vangnet.
		if hard := rec.Kind == UndoReset && rec.Mode == string(ResetHard); hard || rewindsIndex(rec.Kind) {
			if dirty, err := s.workspace.hasTrackedChanges(ctx, root); err != nil || dirty {
				return BlockedWorktreeChanged
			}
			if s.wouldOverwrite(ctx, root, rec) {
				return BlockedFileInWay
			}
		}
	case UndoCreateTag:
		if !runner.TagPointsTo(ctx, root, rec.Name, rec.Hash) {
			return BlockedTagMoved
		}
	case UndoDeleteTag:
		if object, err := runner.TagObject(ctx, root, rec.Name); err != nil || object != "" {
			return BlockedTagExists
		}
	case UndoSignTag:
		if object, err := runner.TagObject(ctx, root, rec.Name); err != nil || object != rec.After {
			return BlockedTagMoved
		}
	case UndoLongPaths, UndoRepoConfig:
		current, err := runner.ScopedConfig(ctx, root, "local", rec.Name)
		if err != nil || current != rec.After {
			return BlockedConfigChanged
		}
	case UndoSparse:
		state, err := runner.Sparse(ctx, root)
		switch {
		case err != nil:
			return BlockedConfigChanged
		case rec.Mode == "disable" && state.Enabled:
			return BlockedConfigChanged
		case rec.Mode == "set" && (!state.Enabled || !state.Cone || strings.Join(state.Dirs, "\n") != rec.After):
			return BlockedConfigChanged
		}
	case UndoMaintenance:
		registered, err := runner.MaintenanceRegistered(ctx, root)
		if err != nil || registered != (rec.Mode == "start") {
			return BlockedConfigChanged
		}
	case UndoGitattributes:
		current, err := readGitattributes(root)
		if err != nil || gitattributesHash(current) != rec.After {
			return BlockedFileChanged
		}
	case UndoDiscard, UndoRestoreSnapshot:
		for _, f := range rec.Files {
			if current, err := s.workspace.currentHash(ctx, root, f.Path); err != nil || current != f.After {
				return BlockedFileChanged
			}
		}
	case UndoBackport:
		// De branch moet er nog staan op de commit die de backport maakte; is hij verder gewerkt, dan is
		// hij van de gebruiker geworden en laten we hem staan.
		branches, err := runner.Branches(ctx, root)
		if err != nil || !slices.ContainsFunc(branches, func(b git.Branch) bool { return !b.Remote && b.Name == rec.Name && b.Commit == rec.Hash }) {
			return BlockedHeadMoved
		}
	case UndoDeleteBranch:
		branches, err := runner.Branches(ctx, root)
		if err != nil || slices.ContainsFunc(branches, func(b git.Branch) bool { return !b.Remote && b.Name == rec.Name }) {
			return BlockedBranchExists
		}
	case UndoDropStash:
		stashes, err := runner.Stashes(ctx, root)
		if err != nil || slices.ContainsFunc(stashes, func(st git.Stash) bool { return st.Hash == rec.Hash }) {
			return BlockedStashBack
		}
	}

	return ""
}

// wouldOverwrite zegt of het terugzetten van de werkmap een bestand zou overschrijven dat git niet
// volgt of negeert. `reset --hard` doet dat zonder iets te zeggen, `reset --merge` en het terugzetten
// van de stash bij genegeerde bestanden.
func (s *UndoService) wouldOverwrite(ctx context.Context, root string, rec undoRecord) bool {
	added, deleted, err := s.workspace.git.AddedAndDeleted(ctx, root, rec.After, rec.Before)
	if err != nil {
		return true
	}
	// Na een harde reset komt ook terug wat toen nog niet gecommit was; rec.Hash is die stash-commit.
	if rec.Kind == UndoReset && rec.Hash != "" {
		stashed, _, err := s.workspace.git.AddedAndDeleted(ctx, root, rec.After, rec.Hash)
		if err != nil {
			return true
		}
		added = append(added, stashed...)
	}

	return git.FileInWay(root, added, deleted)
}

// apply draait rec terug; blocked heeft al gezegd dat het kan.
func (s *UndoService) apply(ctx context.Context, root string, rec undoRecord) error {
	runner := s.workspace.git

	switch rec.Kind {
	case UndoCommit, UndoAmend, UndoFixup, UndoSplit:
		// De wijzigingen van de commit blijven gestaged; de commit zelf staat nog in de reflog.
		return runner.ResetSoft(ctx, root, rec.Before)
	case UndoMerge, UndoRebase, UndoPull, UndoCherryPick, UndoRevert:
		if err := runner.ResetMerge(ctx, root, rec.Before); err != nil {
			return err
		}
		for _, ref := range rec.Refs {
			if err := runner.MoveBranch(ctx, root, ref.Name, ref.Before, ref.After, "undo: "+rec.Title); err != nil {
				return err
			}
		}

		return nil
	case UndoReset:
		return s.undoReset(ctx, root, rec)
	case UndoCreateTag:
		return runner.DeleteTag(ctx, root, rec.Name)
	case UndoDeleteTag:
		return runner.RestoreTag(ctx, root, rec.Name, rec.Before)
	case UndoSignTag:
		return runner.SetTagObject(ctx, root, rec.Name, rec.Before, rec.After)
	case UndoLongPaths, UndoRepoConfig:
		// Een lege waarde haalt de sleutel weg: dan was hij er niet.
		return runner.SetScopedConfig(ctx, root, "local", rec.Name, rec.Before)
	case UndoSparse:
		if !rec.Existed {
			return runner.SparseDisable(ctx, root)
		}

		return runner.SparseSet(ctx, root, sparseDirs(rec.Text))
	case UndoMaintenance:
		if rec.Mode == "start" {
			return stopMaintenance(ctx, runner, root)
		}

		return runner.MaintenanceStart(ctx, root)
	case UndoGitattributes:
		return restoreGitattributes(root, rec)
	case UndoDiscard, UndoRestoreSnapshot:
		return s.restoreFiles(ctx, root, rec.Files)
	case UndoBackport:
		return runner.DeleteBranch(ctx, root, rec.Name, true)
	case UndoDeleteBranch:
		if err := runner.CreateBranch(ctx, root, rec.Name, rec.Hash, false); err != nil {
			return err
		}
		if rec.Upstream != "" {
			// De upstream kan intussen weg zijn; de branch is er dan toch weer.
			_ = runner.SetUpstream(ctx, root, rec.Name, rec.Upstream)
		}

		return nil
	case UndoDropStash:
		return runner.StoreStash(ctx, root, rec.Hash, rec.Message)
	default:
		return errors.New("unknown undo kind: " + string(rec.Kind))
	}
}

// undoReset zet de branch terug waar hij voor de reset stond. Soft en mixed laten de werkmap
// staan; hard zet ook de werkmap terug, met de wijzigingen die de reset weggooide.
func (s *UndoService) undoReset(ctx context.Context, root string, rec undoRecord) error {
	runner := s.workspace.git

	switch ResetMode(rec.Mode) {
	case ResetSoft:
		return runner.ResetSoft(ctx, root, rec.Before)
	case ResetMixed:
		return runner.Reset(ctx, root, git.ResetMixed, rec.Before)
	default:
		if err := runner.Reset(ctx, root, git.ResetHard, rec.Before); err != nil {
			return err
		}
		if rec.Hash == "" {
			return nil
		}

		if err := runner.ApplyStashCommit(ctx, root, rec.Hash); err != nil {
			// HEAD terugzetten: anders blijft het record staan met BlockedHeadMoved en zijn de
			// weggegooide wijzigingen alleen nog via hun hash te vinden. De werkmap was schoon
			// (blocked controleerde dat), dus een harde reset naar rec.After haalt ook een half
			// toegepaste stash weg.
			if back := runner.Reset(ctx, root, git.ResetHard, rec.After); back != nil {
				return errors.Join(err, back)
			}

			return err
		}

		return nil
	}
}

// rewindsIndex zegt of het terugdraaien van kind `git reset --merge` gebruikt.
func rewindsIndex(kind UndoKind) bool {
	switch kind {
	case UndoMerge, UndoRebase, UndoPull, UndoCherryPick, UndoRevert:
		return true
	default:
		return false
	}
}

// hasTrackedChanges zegt of er gestagede of ongestagede wijzigingen zijn in gevolgde bestanden.
func (w *Workspace) hasTrackedChanges(ctx context.Context, root string) (bool, error) {
	status, err := w.git.Status(ctx, root)
	if err != nil {
		return false, err
	}

	return slices.ContainsFunc(status.Files, func(f git.FileStatus) bool {
		return f.Staged != git.ChangeNone || (f.Unstaged != git.ChangeNone && f.Unstaged != git.ChangeUntracked)
	}), nil
}

// restoreFiles zet bestanden terug zoals ze voor het weggooien waren.
func (s *UndoService) restoreFiles(ctx context.Context, root string, files []undoFile) error {
	for _, f := range files {
		full, err := joinInRoot(root, f.Path)
		if err != nil {
			return err
		}

		if f.Before == "" {
			if err := os.Remove(full); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}

			continue
		}

		content, err := s.workspace.git.Blob(ctx, root, f.Before)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			return err
		}
		// Een symlink als bestand: WriteFile zou hem volgen naar wat daarachter staat.
		if info, err := os.Lstat(full); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return invalidArgument("path is a symlink: " + f.Path)
		}
		mode := f.Mode
		if mode == 0 {
			mode = 0o644
		}
		if err := os.WriteFile(full, content, mode); err != nil {
			return err
		}
	}

	return nil
}

// subject is de eerste regel van een commitbericht, ingekort voor een titel.
func subject(message string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(message), "\n")
	line = strings.TrimSpace(line)
	if len([]rune(line)) > 60 {
		line = string([]rune(line)[:59]) + "…"
	}

	return line
}

// sparseDirs splitst de bewaarde lijst mappen op regels; een lege tekst geeft geen mappen.
func sparseDirs(text string) []string {
	if text == "" {
		return nil
	}

	return strings.Split(text, "\n")
}
