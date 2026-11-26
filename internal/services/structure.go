package services

import (
	"context"
	"errors"

	"git-client-mx/internal/git"
)

// De structuur van een diff (roadmap 84, eerste stap): wat git zelf herkent zonder parser. Zie
// git.Structure voor wat wel en niet betrouwbaar is.

// StructureMove is een bestand dat alleen van plek veranderde, of werd gekopieerd, zonder andere wijziging.
type StructureMove struct {
	OldPath string `json:"oldPath"`
	NewPath string `json:"newPath"`
	// Copy is true als het oude bestand bleef staan.
	Copy bool `json:"copy"`
}

// StructureSpan is een reeks opeenvolgende regels, 1-gebaseerd en inclusief.
type StructureSpan struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// StructureLines zijn de regels van één bestand die git als verplaatst markeerde, aan de oude en aan de nieuwe kant.
type StructureLines struct {
	Path string          `json:"path"`
	Old  []StructureSpan `json:"old"`
	New  []StructureSpan `json:"new"`
}

// StructureBlock is een blok regels dat aan beide kanten regel voor regel gelijk terugkomt.
type StructureBlock struct {
	FromPath  string `json:"fromPath"`
	FromStart int    `json:"fromStart"`
	ToPath    string `json:"toPath"`
	ToStart   int    `json:"toStart"`
	Lines     int    `json:"lines"`
}

// StructureFunction is een Go-functie die alleen van naam of van bestand veranderde.
type StructureFunction struct {
	// Kind is "renamed", "moved" of "moved and renamed".
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	OldName string `json:"oldName"`
	OldPath string `json:"oldPath"`
	NewPath string `json:"newPath"`
}

// Structure is wat git aan een reeks wijzigingen herkent.
type Structure struct {
	// Moved zijn de bestanden die alleen verplaatst of gekopieerd zijn.
	Moved []StructureMove `json:"moved"`
	// Reformatted zijn de bestanden waarvan alleen witruimte veranderde.
	Reformatted []string `json:"reformatted"`
	// Blocks zijn de verplaatste blokken waarvan de herkomst bekend is.
	Blocks []StructureBlock `json:"blocks"`
	// Lines zijn per bestand alle regels die git als verplaatst markeerde, om te dempen in de diff.
	Lines []StructureLines `json:"lines"`
	// MovedLines is het aantal verplaatste regels aan de nieuwe kant.
	MovedLines int `json:"movedLines"`
	// Functions zijn de Go-functies die alleen van naam of van bestand veranderden.
	Functions []StructureFunction `json:"functions"`
	// TooLarge: de diff was te groot om op verplaatste blokken te onderzoeken.
	TooLarge bool `json:"tooLarge"`
}

// StructureService geeft de structuur van wijzigingen: verplaatste bestanden, verplaatste blokken en bestanden
// waarvan alleen witruimte veranderde. Alles is read-only.
type StructureService struct {
	workspace *Workspace
}

// NewStructureService maakt een StructureService.
func NewStructureService(workspace *Workspace) *StructureService {
	return &StructureService{workspace: workspace}
}

// Worktree geeft de structuur van de gestagede (staged) of ongestagede wijzigingen.
func (s *StructureService) Worktree(ctx context.Context, root string, staged bool) (Structure, error) {
	if err := s.workspace.require(root); err != nil {
		return Structure{}, err
	}

	structure, err := s.workspace.git.StructureWorktree(ctx, root, staged)
	if err != nil {
		return Structure{}, toError(err)
	}

	return toStructure(structure), nil
}

// Range geeft de structuur van de wijzigingen tussen de commits from en to (From en B.Hash uit Compare).
func (s *StructureService) Range(ctx context.Context, root, from, to string) (Structure, error) {
	if err := s.workspace.require(root); err != nil {
		return Structure{}, err
	}

	structure, err := s.workspace.git.StructureRange(ctx, root, from, to)
	if err != nil {
		return Structure{}, toError(err)
	}

	return toStructure(structure), nil
}

// Commit geeft de structuur van een commit ten opzichte van zijn eerste ouder, zoals de bestandenlijst van de
// commit.
func (s *StructureService) Commit(ctx context.Context, root, hash string) (Structure, error) {
	if err := s.workspace.require(root); err != nil {
		return Structure{}, err
	}
	if !git.ValidHash(hash) {
		return Structure{}, toError(errors.New("not a commit hash"))
	}

	parents, err := s.workspace.git.Parents(ctx, root, hash)
	if err != nil {
		return Structure{}, toError(err)
	}

	structure, err := s.workspace.git.StructureCommit(ctx, root, hash, parents)
	if err != nil {
		return Structure{}, toError(err)
	}

	return toStructure(structure), nil
}

func toStructure(in git.Structure) Structure {
	out := Structure{
		Moved:       make([]StructureMove, 0, len(in.Moved)),
		Reformatted: nonNil(in.Reformatted),
		Blocks:      make([]StructureBlock, 0, len(in.Blocks)),
		Lines:       make([]StructureLines, 0, len(in.Lines)),
		Functions:   make([]StructureFunction, 0, len(in.Functions)),
		MovedLines:  in.MovedLines,
		TooLarge:    in.TooLarge,
	}

	for _, move := range in.Moved {
		out.Moved = append(out.Moved, StructureMove(move))
	}
	for _, block := range in.Blocks {
		out.Blocks = append(out.Blocks, StructureBlock(block))
	}
	for _, fn := range in.Functions {
		out.Functions = append(out.Functions, StructureFunction(fn))
	}
	for _, file := range in.Lines {
		out.Lines = append(out.Lines, StructureLines{Path: file.Path, Old: toSpans(file.Old), New: toSpans(file.New)})
	}

	return out
}

func toSpans(in []git.StructureRange) []StructureSpan {
	out := make([]StructureSpan, 0, len(in))
	for _, span := range in {
		out = append(out, StructureSpan(span))
	}

	return out
}
