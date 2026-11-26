package git

import (
	"bytes"
	"context"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Hernoemde en verplaatste functies in Go-bestanden (roadmap 84, vervolg). Dit is de eerste stap met een
// parser: go/parser uit de standaardbibliotheek, dus geen nieuwe afhankelijkheid. Een functie telt als
// dezelfde functie als haar genormaliseerde tekst gelijk is: zonder naam, zonder commentaar en met de vaste
// opmaak van go/printer. Andere talen vallen terug op wat git zelf herkent.

// maxFunctionBytes is het grootste Go-bestand dat we parsen.
const maxFunctionBytes = 1 << 20

// maxFunctionFiles is hoeveel gewijzigde Go-bestanden we hoogstens parsen.
const maxFunctionFiles = 200

// maxFunctionChanges is hoeveel functies we hoogstens noemen.
const maxFunctionChanges = 200

// minFunctionBody is de kortste genormaliseerde functie die we durven te koppelen: kortere functies
// (een getter, een lege methode) zijn te gewoon om aan elkaar te herkennen.
const minFunctionBody = 60

// FunctionChange is een functie die van naam of van bestand veranderde, zonder andere wijziging.
type FunctionChange struct {
	// Kind is "renamed" (andere naam), "moved" (ander bestand) of "moved and renamed".
	Kind    string
	Name    string
	OldName string
	OldPath string
	NewPath string
}

// goChange is een gewijzigd Go-bestand: oud pad (leeg bij nieuw) en nieuw pad (leeg bij verwijderd).
type goChange struct {
	oldPath string
	newPath string
}

// goSide levert de inhoud van een bestand aan de oude of de nieuwe kant van de wijziging, of nil als het er niet is.
type goSide func(ctx context.Context, path string) ([]byte, error)

// parseGoChanges leest `--raw -z` en geeft de gewijzigde Go-bestanden.
func parseGoChanges(out []byte) []goChange {
	var changes []goChange

	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	for i := 0; i < len(fields); i++ {
		meta := fields[i]
		if meta == "" || meta[0] != ':' {
			continue
		}

		tokens := strings.Fields(meta[1:])
		if len(tokens) < 5 || i+1 >= len(fields) {
			break
		}

		status := tokens[4][0]
		first := fields[i+1]
		i++

		switch status {
		case 'R', 'C':
			if i+1 >= len(fields) {
				return changes
			}
			second := fields[i+1]
			i++
			if strings.HasSuffix(second, ".go") && strings.HasSuffix(first, ".go") {
				change := goChange{oldPath: first, newPath: second}
				if status == 'C' {
					// Een kopie laat het oude bestand staan: aan de oude kant is er niets weg.
					change.oldPath = ""
				}
				changes = append(changes, change)
			}
		case 'A':
			if strings.HasSuffix(first, ".go") {
				changes = append(changes, goChange{newPath: first})
			}
		case 'D':
			if strings.HasSuffix(first, ".go") {
				changes = append(changes, goChange{oldPath: first})
			}
		default:
			if strings.HasSuffix(first, ".go") {
				changes = append(changes, goChange{oldPath: first, newPath: first})
			}
		}
	}

	return changes
}

// goFunction is een functie of methode uit één bestand.
type goFunction struct {
	name string
	path string
	// body is de genormaliseerde tekst zonder naam, commentaar en opmaak.
	body string
}

// functionChanges vergelijkt de functies van de gewijzigde Go-bestanden en geeft de hernoemde en verplaatste.
func functionChanges(ctx context.Context, changes []goChange, oldSide, newSide goSide) []FunctionChange {
	if len(changes) == 0 || len(changes) > maxFunctionFiles {
		return nil
	}

	var removed, added []goFunction

	for _, change := range changes {
		var oldFuncs, newFuncs []goFunction

		if change.oldPath != "" {
			oldFuncs = parseFunctions(ctx, oldSide, change.oldPath)
		}
		if change.newPath != "" {
			newFuncs = parseFunctions(ctx, newSide, change.newPath)
		}

		// Wat aan beide kanten (naam en tekst) hetzelfde is, is niet veranderd.
		for _, f := range oldFuncs {
			if !containsFunction(newFuncs, f) {
				removed = append(removed, f)
			}
		}
		for _, f := range newFuncs {
			if !containsFunction(oldFuncs, f) {
				added = append(added, f)
			}
		}
	}

	var result []FunctionChange

	for _, a := range added {
		if len(a.body) < minFunctionBody {
			continue
		}

		match := -1
		for i, r := range removed {
			if r.body != a.body {
				continue
			}
			if match >= 0 {
				// Twee kandidaten: niet zeker welke het is.
				match = -2

				break
			}
			match = i
		}
		if match < 0 || sameBodyCount(added, a.body) != 1 {
			continue
		}

		r := removed[match]
		kind := "renamed"
		switch {
		case r.name == a.name && r.path != a.path:
			kind = "moved"
		case r.name != a.name && r.path != a.path:
			kind = "moved and renamed"
		case r.name == a.name:
			continue
		}

		result = append(result, FunctionChange{Kind: kind, Name: a.name, OldName: r.name, OldPath: r.path, NewPath: a.path})
		if len(result) >= maxFunctionChanges {
			break
		}
	}

	return result
}

// containsFunction zegt of list een functie met dezelfde naam en tekst heeft; het pad telt niet mee, want de
// lijsten komen uit het oude en het nieuwe bestand van één wijziging.
func containsFunction(list []goFunction, f goFunction) bool {
	return slices.ContainsFunc(list, func(o goFunction) bool { return o.name == f.name && o.body == f.body })
}

func sameBodyCount(list []goFunction, body string) int {
	count := 0
	for _, f := range list {
		if f.body == body {
			count++
		}
	}

	return count
}

// parseFunctions leest alle functies en methoden van één bestand. Een bestand dat niet te lezen of te
// parsen is, geeft niets: de regel-diff blijft dan de enige weergave.
func parseFunctions(ctx context.Context, side goSide, path string) []goFunction {
	data, err := side(ctx, path)
	if err != nil || len(data) == 0 || len(data) > maxFunctionBytes {
		return nil
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, data, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}

	var funcs []goFunction

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}

		name := fn.Name.Name
		if fn.Recv != nil && len(fn.Recv.List) > 0 {
			name = receiverName(fn.Recv.List[0].Type) + "." + name
		}

		// Naam en commentaar weg, zodat alleen signatuur en body overblijven.
		clone := *fn
		clone.Name = ast.NewIdent("_")
		clone.Doc = nil

		var buf bytes.Buffer
		if err := printer.Fprint(&buf, token.NewFileSet(), &clone); err != nil {
			continue
		}

		funcs = append(funcs, goFunction{name: name, path: path, body: buf.String()})
	}

	return funcs
}

// receiverName is het type van een methode zonder ster en typeparameters: "Runner" voor `r *Runner`.
func receiverName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return receiverName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return receiverName(t.X)
	case *ast.IndexListExpr:
		return receiverName(t.X)
	case *ast.ParenExpr:
		return receiverName(t.X)
	}

	return ""
}

// blobSide leest een bestand uit een revisie of uit de index: spec is "<rev>:" of ":" gevolgd door het pad.
func (r *Runner) blobSide(root, prefix string) goSide {
	return func(ctx context.Context, path string) ([]byte, error) {
		return r.BlobAt(ctx, root, prefix+path, maxFunctionBytes)
	}
}

// diskSide leest een bestand uit de werkmap.
func diskSide(root string) goSide {
	return func(_ context.Context, path string) ([]byte, error) {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if os.IsNotExist(err) {
			return nil, nil
		}

		return data, err
	}
}
