package services

import (
	"context"
	"crypto/sha1" //nolint:gosec // Geen beveiliging: alleen een kort kenmerk voor een bestandsnaam.
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"git-client-mx/internal/git"
)

// Een leesvolgorde voor grote diffs (nice 70), eerste stap, zonder Claude: de bestanden van een
// agent-branch in een vaste volgorde (productiecode, dan tests, dan lockfiles, dan wat alleen
// herformatteerd is), met een vinkje "gelezen" per bestand.
//
// Het vinkje hoort bij de versie van het bestand die de gebruiker zag: bij een vinkje bewaren we de
// blob van de nieuwe kant. Verandert het bestand daarna (een volgende ronde van de agent), dan
// klopt de blob niet meer en staat het weer als ongelezen, met de aantekening dat je het eerder las.
// Wat niet veranderde, blijft gelezen.
//
// De vinkjes staan niet in de repository maar in de .git-map, zodat ze nooit in een commit of een
// push terechtkomen, net als de lokale review (local_review.go):
// <gemeenschappelijke .git>/git-client-mx/read/<branch>.json.
//
// De classificatie hergebruikt die van de dossier-scope (lockfiles, herformattering) en van de
// wachtrij-smells (isTestFile); er is geen eigen lijst bijgekomen.

// ReadGroup is de soort van een bestand in de leesvolgorde; de waarden staan in de volgorde van lezen.
type ReadGroup string

// De groepen van de leesvolgorde.
const (
	// ReadProduction is productiecode: alles wat geen test, lockfile of herformattering is.
	ReadProduction ReadGroup = "production"
	// ReadTest is een testbestand, volgens isTestFile.
	ReadTest ReadGroup = "test"
	// ReadLockfile is een lockfile van een pakketbeheerder.
	ReadLockfile ReadGroup = "lockfile"
	// ReadReformat is een bestand waarvan alleen witruimte veranderde.
	ReadReformat ReadGroup = "reformat"
)

// readRank is de plaats van een groep in de volgorde.
func readRank(group ReadGroup) int {
	return slices.Index([]ReadGroup{ReadProduction, ReadTest, ReadLockfile, ReadReformat}, group)
}

// maxReadMarks is hoeveel vinkjes één branch hoogstens bewaart.
const maxReadMarks = 5000

// ReadEntry is een bestand in de leesvolgorde.
type ReadEntry struct {
	Path     string         `json:"path"`
	OrigPath string         `json:"origPath"`
	Change   git.ChangeKind `json:"change"`
	Group    ReadGroup      `json:"group"`
	// Added en Deleted zijn de regels van het bestand; Binary zegt dat git ze niet telt.
	Added   int  `json:"added"`
	Deleted int  `json:"deleted"`
	Binary  bool `json:"binary"`
	// Blob is de versie van het bestand die de gebruiker nu zou lezen; SetRead krijgt hem terug.
	Blob string `json:"blob"`
	// Read: de gebruiker las precies deze versie. Changed: hij las een eerdere versie, en het bestand
	// veranderde sindsdien; het staat dan als ongelezen.
	Read    bool `json:"read"`
	Changed bool `json:"changed"`
}

// ReadOrder is de bestanden van een branch in de volgorde van lezen.
type ReadOrder struct {
	Entries []ReadEntry `json:"entries"`
	// Unread telt de bestanden die nog gelezen moeten worden, ook die sinds de vorige lezing veranderden.
	Unread int `json:"unread"`
}

// readFile is wat er in het bestand van een branch staat: per pad de blob die gelezen is.
type readFile struct {
	Marks map[string]string `json:"marks"`
}

// ReadOrderService geeft de leesvolgorde van een branch en onthoudt wat de gebruiker las.
type ReadOrderService struct {
	workspace *Workspace

	// mu serialiseert het lezen en schrijven van de bestanden.
	mu sync.Mutex
}

// NewReadOrderService maakt een ReadOrderService.
func NewReadOrderService(workspace *Workspace) *ReadOrderService {
	return &ReadOrderService{workspace: workspace}
}

// RangeOrder geeft de leesvolgorde van wat head veranderde sinds het afsplitspunt met base (zoals
// het merge-dossier), met de vinkjes van branch.
func (s *ReadOrderService) RangeOrder(ctx context.Context, root, branch, base, head string) (ReadOrder, error) {
	if err := s.workspace.require(root); err != nil {
		return ReadOrder{}, err
	}
	from, err := s.workspace.git.MergeBase(ctx, root, base, head)
	if err != nil {
		return ReadOrder{}, toError(err)
	}

	return s.order(ctx, root, branch, base, from, head)
}

// TreeOrder geeft de leesvolgorde van het verschil tussen de commits from en to (zoals Compare), met
// de vinkjes van branch.
func (s *ReadOrderService) TreeOrder(ctx context.Context, root, branch, from, to string) (ReadOrder, error) {
	if err := s.workspace.require(root); err != nil {
		return ReadOrder{}, err
	}

	return s.order(ctx, root, branch, "", from, to)
}

// order bouwt de lijst. whitespaceBase is de base waarvoor RangeContentFiles de herformatteringen
// zoekt; leeg als het verschil niet van een afsplitspunt komt, dan is er geen herformattering.
func (s *ReadOrderService) order(ctx context.Context, root, branch, whitespaceBase, from, to string) (ReadOrder, error) {
	runner := s.workspace.git
	if _, err := runner.CheckBranchName(ctx, root, branch); err != nil {
		return ReadOrder{}, toError(err)
	}

	tree, err := runner.ReadChanges(ctx, root, from, to)
	if err != nil {
		return ReadOrder{}, toError(err)
	}

	var content map[string]bool
	if whitespaceBase != "" {
		content, err = runner.RangeContentFiles(ctx, root, whitespaceBase, to)
		if err != nil {
			content = nil
		}
	}

	s.mu.Lock()
	file, _, err := s.readLocked(ctx, root, branch)
	s.mu.Unlock()
	if err != nil {
		return ReadOrder{}, err
	}

	return buildReadOrder(tree, content, file.Marks), nil
}

// buildReadOrder classificeert, sorteert en legt de vinkjes erover.
func buildReadOrder(tree []git.ReadChange, content map[string]bool, marks map[string]string) ReadOrder {
	order := ReadOrder{Entries: make([]ReadEntry, 0, len(tree))}

	for _, item := range tree {
		entry := ReadEntry{
			Path: item.Path, OrigPath: item.OrigPath, Change: item.Change, Group: readGroupOf(item, content),
			Added: item.Added, Deleted: item.Deleted, Binary: item.Binary, Blob: item.Blob,
		}
		if blob, ok := marks[item.Path]; ok {
			entry.Read = blob == item.Blob
			entry.Changed = !entry.Read
		}
		if !entry.Read {
			order.Unread++
		}
		order.Entries = append(order.Entries, entry)
	}

	slices.SortStableFunc(order.Entries, func(a, b ReadEntry) int {
		if rank := readRank(a.Group) - readRank(b.Group); rank != 0 {
			return rank
		}

		return strings.Compare(a.Path, b.Path)
	})

	return order
}

// readGroupOf zegt in welke groep een bestand valt. Een lockfile en een testbestand gaan voor
// herformattering: dat zijn ze in de eerste plaats. content zijn de bestanden met meer dan witruimte
// als verschil; nil als dat niet bekend is.
func readGroupOf(item git.ReadChange, content map[string]bool) ReadGroup {
	switch {
	case slices.Contains(lockfiles, path.Base(item.Path)):
		return ReadLockfile
	case content != nil && !content[item.Path] && (item.Change == git.ChangeModified || item.Change == git.ChangeRenamed):
		return ReadReformat
	case isTestFile(item.Path):
		return ReadTest
	default:
		return ReadProduction
	}
}

// SetRead zet het vinkje van path bij branch aan of uit. blob is de versie die de gebruiker zag
// (ReadEntry.Blob): verandert het bestand daarna, dan staat het weer als ongelezen.
func (s *ReadOrderService) SetRead(ctx context.Context, root, branch, filePath, blob string, read bool) error {
	switch {
	case filePath == "" || len(filePath) > maxLocalPath:
		return invalidArgument("the file is missing")
	case read && !git.ValidHash(blob):
		return invalidArgument("the version of the file is missing")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	file, place, err := s.readLocked(ctx, root, branch)
	if err != nil {
		return err
	}

	if read {
		if _, known := file.Marks[filePath]; !known && len(file.Marks) >= maxReadMarks {
			return invalidArgument("a branch has at most 5000 files marked as read")
		}
		file.Marks[filePath] = blob
	} else {
		if _, known := file.Marks[filePath]; !known {
			return nil
		}
		delete(file.Marks, filePath)
	}

	return writeJSONFile(place, file)
}

// readLocked leest het bestand van branch; een branch zonder bestand heeft geen vinkjes. s.mu is al genomen.
func (s *ReadOrderService) readLocked(ctx context.Context, root, branch string) (readFile, reviewPlace, error) {
	if err := s.workspace.require(root); err != nil {
		return readFile{}, reviewPlace{}, err
	}
	if _, err := s.workspace.git.CheckBranchName(ctx, root, branch); err != nil {
		return readFile{}, reviewPlace{}, toError(err)
	}

	_, common, err := s.workspace.git.GitDirs(ctx, root)
	if err != nil {
		return readFile{}, reviewPlace{}, toError(err)
	}

	// De naam: zoals bij de lokale review, met een kenmerk van de echte naam tegen botsingen.
	sum := sha1.Sum([]byte(branch)) //nolint:gosec // Zie de import.
	name := unsafeFileChars.ReplaceAllString(branch, "-") + "-" + hex.EncodeToString(sum[:4]) + ".json"
	place := reviewPlace{path: filepath.Join(common, "git-client-mx", "read", name)}

	file := readFile{Marks: map[string]string{}}
	data, err := os.ReadFile(place.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return file, place, nil
	case err != nil:
		return file, place, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if err := json.Unmarshal(data, &file); err != nil {
		// Een stuk bestand is geen reden de branch onbruikbaar te maken; de gebruiker begint opnieuw.
		return readFile{Marks: map[string]string{}}, place, nil //nolint:nilerr // Zie hierboven.
	}
	if file.Marks == nil {
		file.Marks = map[string]string{}
	}

	return file, place, nil
}

// writeJSONFile schrijft het bestand in één keer weg, zodat een afgebroken schrijfactie het oude laat staan. Ook de
// lijst van kept_out.go gebruikt het.
func writeJSONFile(place reviewPlace, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if err := os.MkdirAll(filepath.Dir(place.path), 0o700); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	temp := place.path + ".tmp"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if err := os.Rename(temp, place.path); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}
