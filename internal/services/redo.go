package services

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"git-client-mx/internal/git"
)

// Opnieuw doen. Na Ongedaan maken van een actie die HEAD verplaatste, komt die in
// <git-dir>/git-client-mx/redo.json; undo.json houdt zijn vorm. Opnieuw doen zet HEAD weer op de
// commit van na de actie, en alleen als daarmee niets van de gebruiker verloren gaat. Een nieuwe
// actie maakt de lijst leeg (zie Workspace.record).

// Waarom opnieuw doen niet kan, naast BlockedOperation, BlockedHeadMoved en BlockedWorktreeChanged.
const (
	// BlockedIndexChanged: wat gestaged is, is sinds het ongedaan maken veranderd.
	BlockedIndexChanged = "index_changed"
	// BlockedCommitGone: de commit van na de actie bestaat niet meer (opgeruimd door git).
	BlockedCommitGone = "commit_gone"
	// BlockedFileInWay: een bestand dat git niet volgt (of negeert) zou overschreven worden.
	BlockedFileInWay = "file_in_way"
)

// CodeRedoBlocked betekent: opnieuw doen kan niet; Detail is een van de Blocked-redenen.
const CodeRedoBlocked = "redo_blocked"

func redoPath(gitDir string) string {
	return filepath.Join(gitDir, "git-client-mx", "redo.json")
}

func readRedo(gitDir string) []undoRecord {
	// Net als bij undo.json: een onleesbaar bestand is een lege lijst.
	records, err := readJSONState(redoPath(gitDir), func() []undoRecord { return nil })
	if err != nil {
		slog.Warn("redo log", "error", err)
	}

	return records
}

func writeRedo(gitDir string, records []undoRecord) error {
	return writeJSONState(redoPath(gitDir), records)
}

// clearRedo vergeet wat opnieuw gedaan kon worden. De aanroeper houdt undo.mu vast.
func clearRedo(gitDir string) {
	if err := os.Remove(redoPath(gitDir)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("redo log", "error", err)
	}
}

// redoable zegt of rec na het ongedaan maken opnieuw gedaan kan worden. Alleen acties die HEAD
// verplaatsten; van een harde reset alleen die zonder wijzigingen om weg te gooien, want die staan
// na het ongedaan maken weer in de werkmap.
func redoable(rec undoRecord) bool {
	if rec.After == "" {
		return false
	}

	switch rec.Kind {
	case UndoCommit, UndoAmend, UndoFixup, UndoSplit:
		return true
	case UndoMerge, UndoRebase, UndoPull, UndoCherryPick, UndoRevert:
		return rec.Before != ""
	case UndoReset:
		return rec.Before != "" && (ResetMode(rec.Mode) != ResetHard || rec.Hash == "")
	default:
		return false
	}
}

// keepsFiles zegt of opnieuw doen de werkmap niet aanraakt: een soft of mixed reset.
func keepsFiles(rec undoRecord) bool {
	switch rec.Kind {
	case UndoCommit, UndoAmend, UndoFixup, UndoSplit:
		return true
	case UndoReset:
		return ResetMode(rec.Mode) != ResetHard
	default:
		return false
	}
}

// offerRedo zet een net ongedaan gemaakte actie in de lijst van Opnieuw doen. Lukt dat niet, dan is
// er alleen geen Redo.
func (w *Workspace) offerRedo(ctx context.Context, root, gitDir string, rec undoRecord) {
	if !redoable(rec) {
		return
	}
	if keepsFiles(rec) {
		// De index van nu is het ijkpunt: verandert hij, dan zou opnieuw doen daar doorheen gaan.
		tree, err := w.git.IndexTree(ctx, root)
		if err != nil {
			return
		}
		rec.Index = tree
	}

	w.undo.mu.Lock()
	defer w.undo.mu.Unlock()

	records := append([]undoRecord{rec}, readRedo(gitDir)...)
	if len(records) > maxUndo {
		records = records[:maxUndo]
	}
	_ = writeRedo(gitDir, records)
}

// RedoList geeft de ongedaan gemaakte acties die opnieuw gedaan kunnen worden, de laatst ongedaan
// gemaakte eerst, met bij elke actie of het nu kan.
func (s *UndoService) RedoList(ctx context.Context, root string) ([]UndoItem, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	gitDir, err := s.workspace.gitDir(ctx, root)
	if err != nil {
		return nil, toError(err)
	}

	s.workspace.undo.mu.Lock()
	records := readRedo(gitDir)
	s.workspace.undo.mu.Unlock()

	items := make([]UndoItem, 0, len(records))
	for _, rec := range records {
		if redoable(rec) {
			items = append(items, UndoItem{ID: rec.ID, Kind: rec.Kind, Title: rec.Title, At: rec.At, Blocked: s.redoBlocked(ctx, root, rec)})
		}
	}

	return items, nil
}

// Redo doet de ongedaan gemaakte actie id opnieuw. Kan dat niet, dan is de fout redo_blocked met de
// reden. De actie staat daarna weer bovenaan Ongedaan maken.
func (s *UndoService) Redo(ctx context.Context, root, id string) error {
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
	records := readRedo(gitDir)
	s.workspace.undo.mu.Unlock()

	i := slices.IndexFunc(records, func(rec undoRecord) bool { return rec.ID == id && redoable(rec) })
	if i < 0 {
		return &Error{Code: CodeNotFound, Detail: id}
	}
	rec := records[i]

	if reason := s.redoBlocked(ctx, root, rec); reason != "" {
		return &Error{Code: CodeRedoBlocked, Detail: reason}
	}
	if err := s.reapply(ctx, root, rec); err != nil {
		return toError(err)
	}

	s.workspace.undo.mu.Lock()
	defer s.workspace.undo.mu.Unlock()

	_ = writeRedo(gitDir, slices.DeleteFunc(readRedo(gitDir), func(other undoRecord) bool { return other.ID == id }))

	// Niet via record: dat zou de rest van de Redo-lijst weggooien.
	rec.Index = ""
	undo := append([]undoRecord{rec}, readUndo(gitDir)...)
	if len(undo) > maxUndo {
		undo = undo[:maxUndo]
	}
	_ = writeUndo(gitDir, undo)

	return nil
}

// redoBlocked zegt waarom rec nu niet opnieuw kan, of leeg als het kan.
func (s *UndoService) redoBlocked(ctx context.Context, root string, rec undoRecord) string {
	if op, err := s.workspace.operation(ctx, root); err != nil || op.Kind != git.OperationNone {
		return BlockedOperation
	}
	head, err := s.workspace.git.Head(ctx, root)
	if err != nil || head.Commit != rec.Before || head.Branch != rec.Branch {
		return BlockedHeadMoved
	}
	if !s.workspace.refsAt(ctx, root, rec.Refs, func(ref undoRef) string { return ref.Before }) {
		return BlockedHeadMoved
	}
	if !s.workspace.git.CommitExists(ctx, root, rec.After) {
		return BlockedCommitGone
	}

	if keepsFiles(rec) {
		if tree, err := s.workspace.git.IndexTree(ctx, root); err != nil || tree != rec.Index {
			return BlockedIndexChanged
		}

		return ""
	}

	if dirty, err := s.workspace.hasTrackedChanges(ctx, root); err != nil || dirty {
		return BlockedWorktreeChanged
	}
	// Git overschrijft een genegeerd bestand zonder iets te zeggen, dus dat kijkt de app zelf na.
	added, deleted, err := s.workspace.git.AddedAndDeleted(ctx, root, rec.Before, rec.After)
	if err != nil || fileInWay(root, added, deleted) {
		return BlockedFileInWay
	}

	return ""
}

// fileInWay zegt of op de plek van een van de nieuwe bestanden iets staat dat niet door de actie
// zelf verdwijnt. Wat in deleted staat is gevolgd en (na hasTrackedChanges) ongewijzigd.
func fileInWay(root string, added, deleted []string) bool {
	var goes []fs.FileInfo
	for _, path := range deleted {
		if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(path))); err == nil {
			goes = append(goes, info)
		}
	}
	// SameFile en niet de naam: op een bestandssysteem zonder hoofdlettergevoel is een hernoeming van
	// alleen hoofdletters hetzelfde bestand.
	leaves := func(info fs.FileInfo) bool {
		return slices.ContainsFunc(goes, func(other fs.FileInfo) bool { return os.SameFile(info, other) })
	}

	return slices.ContainsFunc(added, func(path string) bool { return occupied(root, path, leaves) })
}

// occupied zegt of er op de weg naar path, of op path zelf, een bestand staat dat niet verdwijnt.
func occupied(root, path string, leaves func(fs.FileInfo) bool) bool {
	parts := strings.Split(path, "/")
	full := root
	for _, part := range parts {
		full = filepath.Join(full, part)
		info, err := os.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) {
			return false
		}
		if err != nil {
			return true
		}
		if !info.IsDir() {
			return !leaves(info)
		}
	}

	// Op de plek van het bestand staat een map: alles erin moet verdwijnen.
	return holdsOther(full, leaves)
}

// holdsOther zegt of in dir een bestand staat dat niet verdwijnt.
func holdsOther(dir string, leaves func(fs.FileInfo) bool) bool {
	err := filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !leaves(info) {
			return fs.ErrExist
		}

		return nil
	})

	return err != nil
}

// reapply doet rec opnieuw; redoBlocked heeft al gezegd dat het kan.
func (s *UndoService) reapply(ctx context.Context, root string, rec undoRecord) error {
	runner := s.workspace.git

	if keepsFiles(rec) {
		if rec.Kind == UndoReset && ResetMode(rec.Mode) == ResetMixed {
			return runner.Reset(ctx, root, git.ResetMixed, rec.After)
		}

		return runner.ResetSoft(ctx, root, rec.After)
	}

	// De werkmap is schoon, dus ook na een harde reset geeft `reset --merge` hetzelfde resultaat.
	if err := runner.ResetMerge(ctx, root, rec.After); err != nil {
		return err
	}
	for _, ref := range rec.Refs {
		if err := runner.MoveBranch(ctx, root, ref.Name, ref.After, ref.Before, "redo: "+rec.Title); err != nil {
			return err
		}
	}

	return nil
}
