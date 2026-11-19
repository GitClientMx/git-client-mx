package services

import (
	"context"
	"path/filepath"
	"strconv"

	"git-client-mx/internal/git"
)

// ChangeKind is wat er met een bestand gebeurd is, in de index of in de werkmap.
type ChangeKind string

// De soorten wijzigingen. ChangeNone betekent: geen wijziging aan deze kant.
const (
	ChangeNone       ChangeKind = ""
	ChangeModified   ChangeKind = "modified"
	ChangeTypeChange ChangeKind = "typechange"
	ChangeAdded      ChangeKind = "added"
	ChangeDeleted    ChangeKind = "deleted"
	ChangeRenamed    ChangeKind = "renamed"
	ChangeCopied     ChangeKind = "copied"
	ChangeUntracked  ChangeKind = "untracked"
)

// ConflictKind beschrijft een conflict tijdens een merge of rebase.
type ConflictKind string

// De soorten conflicten.
const (
	ConflictNone          ConflictKind = ""
	ConflictBothDeleted   ConflictKind = "both-deleted"
	ConflictAddedByUs     ConflictKind = "added-by-us"
	ConflictDeletedByThem ConflictKind = "deleted-by-them"
	ConflictAddedByThem   ConflictKind = "added-by-them"
	ConflictDeletedByUs   ConflictKind = "deleted-by-us"
	ConflictBothAdded     ConflictKind = "both-added"
	ConflictBothModified  ConflictKind = "both-modified"
)

// FileStatus is één bestand met wijzigingen. Een bestand kan zowel gestagede als ongestagede
// wijzigingen hebben.
type FileStatus struct {
	// Path is relatief aan de root, met / als scheidingsteken.
	Path string `json:"path"`
	// OrigPath is het oude pad van een hernoemd of gekopieerd bestand.
	OrigPath  string       `json:"origPath"`
	Staged    ChangeKind   `json:"staged"`
	Unstaged  ChangeKind   `json:"unstaged"`
	Conflict  ConflictKind `json:"conflict"`
	Submodule bool         `json:"submodule"`
	// Bij een submodule: SubmoduleCommit als hij op een andere commit staat dan de index
	// vastlegt, SubmoduleModified bij eigen wijzigingen, SubmoduleUntracked bij nieuwe bestanden.
	SubmoduleCommit    bool `json:"submoduleCommit"`
	SubmoduleModified  bool `json:"submoduleModified"`
	SubmoduleUntracked bool `json:"submoduleUntracked"`
}

// Status is de toestand van de werkmap.
type Status struct {
	Head     Head         `json:"head"`
	Upstream string       `json:"upstream"`
	Ahead    int          `json:"ahead"`
	Behind   int          `json:"behind"`
	Files    []FileStatus `json:"files"`
	// Operation is de merge, rebase, cherry-pick of revert die bezig is; Kind is leeg als er niets loopt.
	Operation OperationState `json:"operation"`
}

// DiffArea zegt welke wijzigingen van een bestand een diff toont.
type DiffArea string

// De gebieden van een diff.
const (
	// AreaStaged is index tegenover HEAD.
	AreaStaged DiffArea = "staged"
	// AreaUnstaged is werkmap tegenover index.
	AreaUnstaged DiffArea = "unstaged"
	// AreaUntracked toont een niet-gevolgd bestand als volledig nieuw.
	AreaUntracked DiffArea = "untracked"
)

// LineKind is het soort regel in een hunk.
type LineKind string

// De soorten regels.
const (
	LineContext LineKind = "context"
	LineAdded   LineKind = "added"
	LineDeleted LineKind = "deleted"
)

// DiffLine is één regel van een hunk.
type DiffLine struct {
	Kind    LineKind `json:"kind"`
	Content string   `json:"content"`
	// OldNumber en NewNumber zijn 0 waar de regel aan die kant niet bestaat.
	OldNumber int  `json:"oldNumber"`
	NewNumber int  `json:"newNumber"`
	NoNewline bool `json:"noNewline"`
}

// Hunk is een blok wijzigingen met wat context eromheen.
type Hunk struct {
	Header   string     `json:"header"`
	OldStart int        `json:"oldStart"`
	OldLines int        `json:"oldLines"`
	NewStart int        `json:"newStart"`
	NewLines int        `json:"newLines"`
	Lines    []DiffLine `json:"lines"`
}

// FileDiff is de diff van één bestand. Zonder hunks, binair en te groot betekent: er is
// inhoudelijk niets te tonen, hooguit een andere modus of naam.
//
// Bij een submodule is Submodule gezet (en Hunks leeg): de commit ervoor en erna. Bij een bestand
// in Git LFS is LFS gezet: de pointers ervoor en erna; Hunks bevat dan nog de tekst ervan.
type FileDiff struct {
	OldPath   string         `json:"oldPath"`
	NewPath   string         `json:"newPath"`
	Binary    bool           `json:"binary"`
	TooLarge  bool           `json:"tooLarge"`
	OldMode   string         `json:"oldMode"`
	NewMode   string         `json:"newMode"`
	Hunks     []Hunk         `json:"hunks"`
	Submodule *SubmoduleDiff `json:"submodule"`
	LFS       *LFSDiff       `json:"lfs"`
}

// SubmoduleDiff is de wijziging van een submodule: de vastgelegde commit ervoor en erna. Old is
// leeg bij een nieuwe submodule, New bij een verwijderde. Dirty: de werkmap van de submodule heeft
// eigen wijzigingen.
type SubmoduleDiff struct {
	Old   string `json:"old"`
	New   string `json:"new"`
	Dirty bool   `json:"dirty"`
}

// LFSDiff is de wijziging van een bestand in Git LFS. Old is nil bij een nieuw bestand, New bij
// een verwijderd bestand.
type LFSDiff struct {
	Old *LFSObject `json:"old"`
	New *LFSObject `json:"new"`
}

// LFSObject is een bestand in Git LFS: de SHA-256 en de grootte van het echte bestand.
type LFSObject struct {
	Oid  string `json:"oid"`
	Size int64  `json:"size"`
}

// ChangesService toont en bewerkt de wijzigingen in een werkmap.
type ChangesService struct {
	workspace *Workspace
	// trash verplaatst bestanden naar de prullenbak; zie trash.Move.
	trash func(paths []string) error
}

// NewChangesService maakt een ChangesService.
func NewChangesService(workspace *Workspace, trash func(paths []string) error) *ChangesService {
	return &ChangesService{workspace: workspace, trash: trash}
}

// Status geeft de status van de werkmap in root.
func (s *ChangesService) Status(ctx context.Context, root string) (Status, error) {
	if err := s.workspace.require(root); err != nil {
		return Status{}, err
	}

	status, err := s.workspace.git.Status(ctx, root)
	if err != nil {
		return Status{}, toError(err)
	}

	files := make([]FileStatus, 0, len(status.Files))
	for _, f := range status.Files {
		files = append(files, FileStatus{
			Path:      f.Path,
			OrigPath:  f.OrigPath,
			Staged:    ChangeKind(f.Staged),
			Unstaged:  ChangeKind(f.Unstaged),
			Conflict:  ConflictKind(f.Conflict),
			Submodule: f.Submodule,

			SubmoduleCommit:    f.SubmoduleCommit,
			SubmoduleModified:  f.SubmoduleModified,
			SubmoduleUntracked: f.SubmoduleUntracked,
		})
	}

	operation, err := s.workspace.operationState(ctx, root, status.Head)
	if err != nil {
		return Status{}, toError(err)
	}

	return Status{Head: toHead(status.Head), Upstream: status.Upstream, Ahead: status.Ahead, Behind: status.Behind, Files: files, Operation: operation}, nil
}

// Stage zet de wijzigingen in paths in de index.
func (s *ChangesService) Stage(ctx context.Context, root string, paths []string) error {
	if err := s.check(root, paths); err != nil {
		return err
	}

	return toError(s.workspace.git.Stage(ctx, root, paths))
}

// Unstage haalt paths uit de index. Bij een hernoemd bestand gaat het oude pad automatisch mee,
// anders blijft de verwijdering van het oude pad gestaged.
func (s *ChangesService) Unstage(ctx context.Context, root string, paths []string) error {
	if err := s.check(root, paths); err != nil {
		return err
	}

	status, err := s.workspace.git.Status(ctx, root)
	if err != nil {
		return toError(err)
	}

	requested := make(map[string]bool, len(paths))
	for _, p := range paths {
		requested[p] = true
	}
	all := append([]string(nil), paths...)
	for _, f := range status.Files {
		if requested[f.Path] && f.OrigPath != "" && !requested[f.OrigPath] {
			all = append(all, f.OrigPath)
		}
	}

	return toError(s.workspace.git.Unstage(ctx, root, all))
}

// Discard gooit de ongestagede wijzigingen in paths weg: de werkmap gaat terug naar de stand in
// de index, en niet-gevolgde bestanden verdwijnen. Wat er in de werkmap stond, gaat eerst naar
// de prullenbak; lukt dat niet, dan verandert er niets.
func (s *ChangesService) Discard(ctx context.Context, root string, paths []string) error {
	if err := s.check(root, paths); err != nil {
		return err
	}

	status, err := s.workspace.git.Status(ctx, root)
	if err != nil {
		return toError(err)
	}
	byPath := make(map[string]git.FileStatus, len(status.Files))
	for _, f := range status.Files {
		byPath[f.Path] = f
	}

	var toTrash, toRestore []string
	for _, path := range paths {
		f, ok := byPath[path]
		if !ok || f.Unstaged == git.ChangeNone {
			return invalidArgument("no unstaged changes: " + path)
		}
		if f.Submodule {
			return invalidArgument("cannot discard a submodule: " + path)
		}

		// Een bestand dat in de werkmap verwijderd is, heeft niets voor de prullenbak.
		if f.Unstaged != git.ChangeDeleted {
			toTrash = append(toTrash, filepath.Join(root, filepath.FromSlash(path)))
		}
		if f.Unstaged != git.ChangeUntracked {
			toRestore = append(toRestore, path)
		}
	}

	// Om ongedaan te kunnen maken: de inhoud ervoor. Lukt dat niet, dan toch weggooien. Het
	// vangnet bewaart daarnaast de hele werkmap, een week lang.
	files, snapErr := s.workspace.snapshot(ctx, root, paths)
	s.workspace.safetySnapshot(ctx, root, SnapshotDiscard)

	if err := s.trash(toTrash); err != nil {
		return toError(err)
	}
	if err := s.workspace.git.RestoreWorktree(ctx, root, toRestore); err != nil {
		return toError(err)
	}

	if snapErr == nil {
		s.workspace.afterSnapshot(ctx, root, files)
		title := "Discarded " + strconv.Itoa(len(paths)) + " files"
		if len(paths) == 1 {
			title = "Discarded \"" + paths[0] + "\""
		}
		s.workspace.record(ctx, root, undoRecord{Kind: UndoDiscard, Title: title, Files: files})
	}

	return nil
}

// Diff geeft de diff van path in het gegeven gebied. origPath hoort erbij voor een gestaged
// hernoemd bestand.
//
// Met ignoreWhitespace vallen verschillen in witruimte weg; zo'n diff is alleen om te lezen, niet
// om regels uit te stagen.
func (s *ChangesService) Diff(ctx context.Context, root, path, origPath string, area DiffArea, ignoreWhitespace bool) (FileDiff, error) {
	if err := s.check(root, []string{path}); err != nil {
		return FileDiff{}, err
	}
	if origPath != "" {
		if err := validPath(origPath); err != nil {
			return FileDiff{}, err
		}
	}

	var (
		diff git.FileDiff
		err  error
	)
	opts := git.DiffOptions{IgnoreWhitespace: ignoreWhitespace}
	switch area {
	case AreaStaged:
		diff, err = s.workspace.git.DiffIndexWith(ctx, root, path, origPath, opts)
	case AreaUnstaged:
		diff, err = s.workspace.git.DiffWorktreeWith(ctx, root, path, opts)
	case AreaUntracked:
		diff, err = s.workspace.git.DiffUntracked(ctx, root, path)
	default:
		return FileDiff{}, invalidArgument("unknown area: " + string(area))
	}
	if err != nil {
		return FileDiff{}, toError(err)
	}

	return toFileDiff(diff), nil
}

func (s *ChangesService) check(root string, paths []string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	return validPaths(paths)
}

func toFileDiff(d git.FileDiff) FileDiff {
	hunks := make([]Hunk, 0, len(d.Hunks))
	for _, h := range d.Hunks {
		lines := make([]DiffLine, 0, len(h.Lines))
		for _, l := range h.Lines {
			lines = append(lines, DiffLine{Kind: LineKind(l.Kind), Content: l.Content, OldNumber: l.OldNumber, NewNumber: l.NewNumber, NoNewline: l.NoNewline})
		}
		hunks = append(hunks, Hunk{Header: h.Header, OldStart: h.OldStart, OldLines: h.OldLines, NewStart: h.NewStart, NewLines: h.NewLines, Lines: lines})
	}

	diff := FileDiff{
		OldPath:  d.OldPath,
		NewPath:  d.NewPath,
		Binary:   d.Binary,
		TooLarge: d.TooLarge,
		OldMode:  d.OldMode,
		NewMode:  d.NewMode,
		Hunks:    hunks,
	}
	if d.Submodule != nil {
		// De regels "Subproject commit …" zijn geen tekst om te stagen of te lezen.
		diff.Hunks = []Hunk{}
		diff.Submodule = &SubmoduleDiff{Old: d.Submodule.Old, New: d.Submodule.New, Dirty: d.Submodule.Dirty}
	}
	if d.LFS != nil {
		diff.LFS = &LFSDiff{Old: lfsObject(d.LFS.Old), New: lfsObject(d.LFS.New)}
	}

	return diff
}

func lfsObject(p *git.LFSPointer) *LFSObject {
	if p == nil {
		return nil
	}

	return &LFSObject{Oid: p.Oid, Size: p.Size}
}
