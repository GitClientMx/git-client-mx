package git

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
)

// Structuur van een diff (roadmap 84, eerste stap): wat git zelf aan een diff kan zien zonder
// parser. Drie dingen, elk met een eigen betrouwbaarheid:
//
//   - Een bestand dat alleen verplaatst is: git meldt R100 (of C100 bij een kopie) met gelijke
//     modus. Dat is exact: de inhoud is byte voor byte gelijk.
//   - Een bestand waarvan alleen witruimte veranderde: de wijziging verdwijnt met `-w`. Exact
//     voor wat git witruimte noemt, maar niet altijd "alleen opmaak": inspringing betekent iets
//     in Python en YAML, en een spatie in een tekenreeks ook. Zulke bestanden (whitespaceSensitive)
//     laten we in de gewone diff.
//   - Verplaatste blokken: `--color-moved=blocks`. Een heuristiek van git: een blok telt pas vanaf
//     20 letters en cijfers over opeenvolgende regels, en de witruimte moet gelijk zijn. Kleine
//     verplaatsingen ziet git niet; wat hij wel markeert, is wel regel voor regel gelijk aan de
//     overkant.
//
// Alles is read-only en gebruikt alleen de diff-opties van git.

// MaxStructureBytes is de grootste diff waar we verplaatste blokken in zoeken; groter slaat die stap over.
const MaxStructureBytes = 16 << 20

// maxStructureBlocks is hoeveel verplaatste blokken we hoogstens als paar noemen.
const maxStructureBlocks = 200

// De kleuren waarmee verplaatste regels in de uitvoer van git herkenbaar zijn. We zetten ze zelf, zodat de
// configuratie van de gebruiker de herkenning niet raakt.
const (
	movedNewColor = "35"
	movedOldColor = "36"
)

// FileMove is een bestand dat alleen van plek veranderde (of werd gekopieerd), zonder andere wijziging.
type FileMove struct {
	OldPath string
	NewPath string
	// Copy is true als het oude bestand bleef staan.
	Copy bool
}

// StructureRange is een reeks opeenvolgende regels, 1-gebaseerd en inclusief.
type StructureRange struct {
	Start int
	End   int
}

// MovedLines zijn de regels van één bestand die git als verplaatst markeerde: aan de oude kant (verwijderd
// elders teruggezet) en aan de nieuwe kant.
type MovedLines struct {
	Path string
	Old  []StructureRange
	New  []StructureRange
}

// MovedBlock is een blok regels dat we aan beide kanten terugvonden, regel voor regel gelijk.
type MovedBlock struct {
	FromPath  string
	FromStart int
	ToPath    string
	ToStart   int
	Lines     int
}

// Structure is wat git aan een diff herkent.
type Structure struct {
	// Moved zijn de bestanden die alleen verplaatst of gekopieerd zijn.
	Moved []FileMove
	// Reformatted zijn de bestanden waarvan alleen witruimte veranderde, zonder de bestanden waar
	// witruimte zelf betekenis heeft.
	Reformatted []string
	// Blocks zijn de verplaatste blokken waarvan we de herkomst kennen, in de volgorde van de diff.
	Blocks []MovedBlock
	// Lines zijn per bestand alle regels die git als verplaatst markeerde, ook zonder bekend paar.
	Lines []MovedLines
	// MovedLines is het aantal verplaatste regels aan de nieuwe kant.
	MovedLines int
	// Functions zijn de Go-functies die alleen van naam of van bestand veranderden (herkend met go/parser).
	Functions []FunctionChange
	// TooLarge: de diff was te groot om op verplaatste blokken te onderzoeken; Blocks en Lines zijn dan leeg.
	TooLarge bool
}

// StructureWorktree geeft de structuur van de ongestagede (staged=false) of gestagede wijzigingen.
func (r *Runner) StructureWorktree(ctx context.Context, root string, staged bool) (Structure, error) {
	prefix := []string{"diff"}
	if staged {
		prefix = append(prefix, "--cached")
	}

	oldSide := r.blobSide(root, ":")
	if staged {
		oldSide = r.blobSide(root, "HEAD:")
	}
	newSide := diskSide(root)
	if staged {
		newSide = r.blobSide(root, ":")
	}

	return r.structure(ctx, root, prefix, nil, nil, oldSide, newSide)
}

// StructureRange geeft de structuur van de wijzigingen tussen de commits from en to.
func (r *Runner) StructureRange(ctx context.Context, root, from, to string) (Structure, error) {
	if !ValidHash(from) || !ValidHash(to) {
		return Structure{}, ErrInvalidRevision
	}

	return r.structure(ctx, root, []string{"diff-tree", "-r", "--no-commit-id"}, nil, []string{from, to}, r.blobSide(root, from+":"), r.blobSide(root, to+":"))
}

// StructureCommit geeft de structuur van de wijzigingen van een commit ten opzichte van zijn eerste ouder.
func (r *Runner) StructureCommit(ctx context.Context, root, hash string, parents []string) (Structure, error) {
	options, revisions, err := commitRange(hash, parents)
	if err != nil {
		return Structure{}, err
	}

	oldSide := goSide(func(context.Context, string) ([]byte, error) { return nil, nil })
	if len(parents) > 0 {
		oldSide = r.blobSide(root, parents[0]+":")
	}

	return r.structure(ctx, root, []string{"diff-tree", "-r", "--no-commit-id"}, options, revisions, oldSide, r.blobSide(root, hash+":"))
}

// structure draait drie keer git over dezelfde wijzigingen: de statussen, de tellingen met en zonder
// witruimte, en de patch met gemarkeerde verplaatsingen. prefix is het commando, options komt erna en revisions
// na --end-of-options (alleen bij diff-tree).
func (r *Runner) structure(ctx context.Context, root string, prefix, options, revisions []string, oldSide, newSide goSide) (Structure, error) {
	build := func(extra ...string) []string {
		args := append([]string(nil), prefix...)
		args = append(args, "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", "--find-renames", "--find-copies")
		args = append(args, options...)
		args = append(args, extra...)
		if len(revisions) > 0 {
			args = append(args, "--end-of-options")
			args = append(args, revisions...)
		}
		if prefix[0] == "diff" {
			args = append(args, "--")
		}

		return args
	}

	rawOut, err := r.Read(ctx, root, build("--raw", "-z")...)
	if err != nil {
		return Structure{}, err
	}
	changedOut, err := r.Read(ctx, root, build("--numstat", "-z")...)
	if err != nil {
		return Structure{}, err
	}
	contentOut, err := r.Read(ctx, root, build("--numstat", "-z", "--ignore-all-space")...)
	if err != nil {
		return Structure{}, err
	}

	moves, err := parseFileMoves(rawOut)
	if err != nil {
		return Structure{}, err
	}
	changed, err := parseContentFiles(changedOut)
	if err != nil {
		return Structure{}, err
	}
	content, err := parseContentFiles(contentOut)
	if err != nil {
		return Structure{}, err
	}

	result := Structure{Moved: moves, Reformatted: reformattedFiles(changed, content)}
	result.Functions = functionChanges(ctx, parseGoChanges(rawOut), oldSide, newSide)

	// De kleuren staan vóór het subcommando, als opties van git zelf.
	patch, err := r.Read(ctx, root, append(colorConfig(), build("-p", "--color=always", "--color-moved=blocks")...)...)
	if err != nil {
		return Structure{}, err
	}
	if len(patch) > MaxStructureBytes {
		result.TooLarge = true

		return result, nil
	}

	lines, blocks, count, err := parseMovedBlocks(patch)
	if err != nil {
		return Structure{}, err
	}
	result.Lines, result.Blocks, result.MovedLines = lines, blocks, count

	return result, nil
}

// colorConfig zet elke kleur van git die de herkenning raakt op een vaste waarde: gewone regels groen en rood,
// verplaatste regels magenta en cyaan, de rest zonder kleur.
func colorConfig() []string {
	colors := [][2]string{
		{"context", "normal"}, {"meta", "normal"}, {"frag", "normal"}, {"func", "normal"}, {"commit", "normal"},
		{"old", "red"}, {"new", "green"}, {"oldMoved", "cyan"}, {"newMoved", "magenta"},
	}

	args := make([]string, 0, len(colors)*2)
	for _, color := range colors {
		args = append(args, "-c", "color.diff."+color[0]+"="+color[1])
	}

	return args
}

// parseFileMoves leest `--raw -z` en geeft de bestanden die alleen verplaatst of gekopieerd zijn: gelijkenis
// 100% en dezelfde modus.
func parseFileMoves(out []byte) ([]FileMove, error) {
	var moves []FileMove

	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	for i := 0; i < len(fields); i++ {
		meta := fields[i]
		if meta == "" {
			continue
		}
		if meta[0] != ':' {
			return nil, fmt.Errorf("git: unexpected raw entry %q", meta)
		}

		tokens := strings.Fields(meta[1:])
		if len(tokens) < 5 {
			return nil, fmt.Errorf("git: unexpected raw entry %q", meta)
		}
		status := tokens[4]

		if status[0] != 'R' && status[0] != 'C' {
			i++

			continue
		}
		if i+2 >= len(fields) {
			return nil, fmt.Errorf("git: raw entry without both paths: %q", meta)
		}

		if status[1:] == "100" && tokens[0] == tokens[1] {
			moves = append(moves, FileMove{OldPath: fields[i+1], NewPath: fields[i+2], Copy: status[0] == 'C'})
		}
		i += 2
	}

	return moves, nil
}

// reformattedFiles zijn de paden die in changed staan maar niet in content: alleen witruimte veranderde. Bestanden
// waar witruimte betekenis heeft, tellen niet mee.
func reformattedFiles(changed, content map[string]bool) []string {
	files := []string{}
	for file := range changed {
		if !content[file] && !whitespaceSensitive(file) {
			files = append(files, file)
		}
	}
	slices.Sort(files)

	return files
}

// whitespaceSensitive zegt of witruimte in dit soort bestand de betekenis kan veranderen: inspringing in
// Python en YAML, tabs in een Makefile, twee spaties aan het eind van een regel in Markdown. Zulke bestanden
// noemen we nooit "alleen opmaak".
func whitespaceSensitive(file string) bool {
	switch strings.ToLower(path.Ext(file)) {
	case ".py", ".pyi", ".yml", ".yaml", ".mk", ".haml", ".pug", ".jade", ".slim", ".sass", ".styl", ".coffee", ".nim", ".hs", ".md", ".markdown", ".rst":
		return true
	}

	switch strings.ToLower(path.Base(file)) {
	case "makefile", "gnumakefile", "dockerfile":
		return true
	}

	return false
}
