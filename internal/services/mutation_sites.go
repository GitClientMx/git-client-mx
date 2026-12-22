package services

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"sort"
	"strconv"
	"strings"
)

// De bouwstenen van de mutatiecheck (nice 69): welke regels de branch veranderde, en op welke
// plaatsen daarin iets staat dat we kunnen omdraaien. Beide zijn zuivere
// functies, zonder git en zonder processen, zodat ze los te testen zijn.

// flippedOperators zegt waarmee elke vergelijkingsoperator wordt vervangen. Het is steeds de
// logische negatie, zodat de mutant altijd compileert als het origineel compileert.
var flippedOperators = map[token.Token]string{
	token.LSS: ">=",
	token.LEQ: ">",
	token.GTR: "<=",
	token.GEQ: "<",
	token.EQL: "!=",
	token.NEQ: "==",
}

// mutationSite is een plaats waar een operator in een bestand omgedraaid kan worden.
type mutationSite struct {
	File string
	// Line en Column zijn 1-gebaseerd; Column telt bytes, zoals go/token.
	Line   int
	Column int
	// Offset is de plaats van de operator in het bestand.
	Offset      int
	Original    string
	Replacement string
	// Kind is de soort mutatie (zie de mutation-constanten).
	Kind string
	// Snippet is de regel met de operator, ingekort.
	Snippet string
}

// branchChangedLines geeft per bestand de regelnummers (nieuwe versie) die een diff met --unified=0 toevoegde
// of veranderde. Bestanden zonder nieuwe regels (alleen verwijderd) ontbreken. Een pad met
// aanhalingstekens (vreemde tekens) slaat het over: het is dan niet veilig te gebruiken.
func branchChangedLines(diff string) map[string]map[int]bool {
	result := map[string]map[int]bool{}
	var current map[int]bool

	for _, line := range strings.Split(diff, "\n") {
		line = strings.TrimSuffix(line, "\r")
		switch {
		case strings.HasPrefix(line, "+++ "):
			current = nil
			name := strings.TrimPrefix(line, "+++ ")
			if name == "/dev/null" || strings.HasPrefix(name, `"`) || !strings.HasPrefix(name, "b/") {
				continue
			}
			// Git zet een tab achter een pad met een spatie.
			name = strings.TrimSuffix(strings.TrimPrefix(name, "b/"), "\t")
			if result[name] == nil {
				result[name] = map[int]bool{}
			}
			current = result[name]
		case strings.HasPrefix(line, "@@ ") && current != nil:
			start, count, ok := hunkNewRange(line)
			if !ok {
				continue
			}
			for n := start; n < start+count; n++ {
				current[n] = true
			}
		}
	}
	for name, lines := range result {
		if len(lines) == 0 {
			delete(result, name)
		}
	}

	return result
}

// hunkNewRange leest "+c,d" uit "@@ -a,b +c,d @@": de eerste regel en het aantal in de nieuwe versie.
func hunkNewRange(header string) (start, count int, ok bool) {
	_, rest, found := strings.Cut(header, " +")
	if !found {
		return 0, 0, false
	}
	rest, _, _ = strings.Cut(rest, " ")
	first, length, hasLength := strings.Cut(rest, ",")
	start, err := strconv.Atoi(first)
	if err != nil {
		return 0, 0, false
	}
	count = 1
	if hasLength {
		if count, err = strconv.Atoi(length); err != nil {
			return 0, 0, false
		}
	}

	return start, count, true
}

// isGeneratedGo zegt of de bron als gegenereerd is gemarkeerd (een regel "Code generated ... DO NOT
// EDIT." vóór de package-regel). Daarin muteren heeft geen zin: de tests horen bij de generator.
func isGeneratedGo(file *ast.File) bool {
	for _, group := range file.Comments {
		if group.Pos() >= file.Package {
			break
		}
		for _, comment := range group.List {
			text := comment.Text
			if strings.HasPrefix(text, "// Code generated") && strings.HasSuffix(text, "DO NOT EDIT.") {
				return true
			}
		}
	}

	return false
}

// De soorten mutaties. Elke soort draait iets om dat een test hoort op te merken.
const (
	// mutationComparison draait een vergelijking om (`<` wordt `>=`, `==` wordt `!=`).
	mutationComparison = "comparison"
	// mutationLogical wisselt `&&` en `||`.
	mutationLogical = "logical"
	// mutationBoundary verschuift een geheel getal in een vergelijking met 1 (`n < 3` wordt `n < 4`).
	mutationBoundary = "boundary"
	// mutationReturn vervangt de waarde van een `return` door de nulwaarde van het type.
	mutationReturn = "return"
)

// logicalOperators zegt waarmee `&&` en `||` worden vervangen; het compileert altijd.
var logicalOperators = map[token.Token]string{
	token.LAND: "||",
	token.LOR:  "&&",
}

// survivalWeight is hoe groot de kans is dat een mutatie van deze soort ongemerkt blijft, naar
// ervaring: grenzen worden zelden getest, een omgedraaide `==` valt meestal meteen op. Het is een
// rangorde voor pickMutations, geen meting.
var survivalWeight = map[string]float64{
	mutationBoundary:   3,
	mutationLogical:    2,
	mutationReturn:     1.5,
	mutationComparison: 1,
	mutationBoolean:    1.5,
}

// addMutation voegt een plaats toe voor de tekst tussen twee posities.
type addMutation func(from, to token.Pos, kind, replacement string)

// findMutationSites zoekt in de Go-bron src (van bestand name) de plaatsen waar een mutatie kan, op
// een van de regels in lines, op volgorde van plaats. Een bestand dat niet parset of gegenereerd is,
// geeft niets: dat is geen fout van de check.
func findMutationSites(name string, src []byte, lines map[int]bool) []mutationSite {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil || isGeneratedGo(file) {
		return nil
	}
	text := strings.Split(string(src), "\n")

	var sites []mutationSite
	add := func(from, to token.Pos, kind, replacement string) {
		start, end := fset.Position(from), fset.Position(to)
		if !lines[start.Line] || start.Offset < 0 || end.Offset > len(src) || end.Offset <= start.Offset {
			return
		}
		original := string(src[start.Offset:end.Offset])
		// Een expressie over meer regels is geen goede mutatie om te tonen, en laat de regel-check hierboven kloppen.
		if original == replacement || strings.ContainsAny(original, "\r\n") {
			return
		}
		snippet := ""
		if start.Line-1 < len(text) {
			snippet = strings.TrimSpace(strings.TrimSuffix(text[start.Line-1], "\r"))
		}
		if len(snippet) > 120 {
			snippet = snippet[:120] + "…"
		}
		sites = append(sites, mutationSite{
			File: name, Line: start.Line, Column: start.Column, Offset: start.Offset,
			Original: original, Replacement: replacement, Kind: kind, Snippet: snippet,
		})
	}

	ast.Inspect(file, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.BinaryExpr:
			opEnd := n.OpPos + token.Pos(len(n.Op.String()))
			if replacement, ok := flippedOperators[n.Op]; ok {
				add(n.OpPos, opEnd, mutationComparison, replacement)
				addBoundary(n, add)
			} else if replacement, ok := logicalOperators[n.Op]; ok {
				add(n.OpPos, opEnd, mutationLogical, replacement)
			}
		case *ast.FuncDecl:
			if n.Body != nil {
				addReturns(n.Type, n.Body, add)
			}
		case *ast.FuncLit:
			addReturns(n.Type, n.Body, add)
		}

		return true
	})
	sort.SliceStable(sites, func(i, j int) bool { return sites[i].Offset < sites[j].Offset })

	return sites
}

// addBoundary maakt van een geheel getal naast een vergelijkingsoperator een grensmutatie: n wordt n+1.
func addBoundary(expr *ast.BinaryExpr, add addMutation) {
	for _, side := range []ast.Expr{expr.X, expr.Y} {
		lit, ok := side.(*ast.BasicLit)
		if !ok || lit.Kind != token.INT {
			continue
		}
		// Alleen gewone decimale getallen: 0x1f of 1_000 laten we met rust.
		value, err := strconv.ParseInt(lit.Value, 10, 64)
		if err != nil || value < 0 || value == math.MaxInt64 {
			continue
		}
		add(lit.Pos(), lit.End(), mutationBoundary, strconv.FormatInt(value+1, 10))
	}
}

// addReturns maakt van elke `return x` in een functie met één resultaat een mutatie naar de nulwaarde
// van dat type. Geneste functies krijgen hun eigen aanroep; benoemde resultaten (kale return) en
// types waarvan de nulwaarde niet zeker is, slaat het over.
func addReturns(signature *ast.FuncType, body *ast.BlockStmt, add addMutation) {
	zero, ok := singleResultZero(signature)
	if !ok {
		return
	}
	ast.Inspect(body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(n.Results) == 1 {
				add(n.Results[0].Pos(), n.Results[0].End(), mutationReturn, zero)
			}
		}

		return true
	})
}

// singleResultZero geeft de nulwaarde van het enige, onbenoemde resultaat van een functie.
func singleResultZero(signature *ast.FuncType) (string, bool) {
	if signature.Results == nil || len(signature.Results.List) != 1 || len(signature.Results.List[0].Names) != 0 {
		return "", false
	}

	switch typ := signature.Results.List[0].Type.(type) {
	case *ast.Ident:
		switch typ.Name {
		case "bool":
			return "false", true
		case "string":
			return `""`, true
		case "error", "any":
			return "nil", true
		case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64",
			"uintptr", "float32", "float64", "byte", "rune":
			return "0", true
		}
	case *ast.StarExpr, *ast.ArrayType, *ast.MapType, *ast.ChanType:
		return "nil", true
	}

	return "", false
}

// pickMutations kiest hoogstens limit plaatsen: eerst die met de grootste kans te overleven, en
// verspreid over bestanden en regels, zodat tien mutaties niet allemaal op dezelfde regel zitten. De
// uitkomst staat weer op volgorde van bestand en plaats, zodat de tests van een pakket achter elkaar
// draaien (de uitgangstoets wordt per pakket onthouden).
func pickMutations(sites []mutationSite, limit int) []mutationSite {
	if limit >= len(sites) {
		return sites
	}

	perFile, perLine := map[string]int{}, map[string]int{}
	taken := make([]bool, len(sites))
	picked := make([]mutationSite, 0, limit)
	for len(picked) < limit {
		best, bestScore := -1, 0.0
		for i, site := range sites {
			if taken[i] {
				continue
			}
			score := survivalWeight[site.Kind] - 0.25*float64(perFile[site.File]) - 1.5*float64(perLine[lineKey(site)])
			if best < 0 || score > bestScore {
				best, bestScore = i, score
			}
		}
		site := sites[best]
		taken[best] = true
		perFile[site.File]++
		perLine[lineKey(site)]++
		picked = append(picked, site)
	}

	sort.SliceStable(picked, func(i, j int) bool {
		if picked[i].File != picked[j].File {
			return picked[i].File < picked[j].File
		}

		return picked[i].Offset < picked[j].Offset
	})

	return picked
}

func lineKey(site mutationSite) string {
	return site.File + ":" + strconv.Itoa(site.Line)
}

// applyMutation geeft src met de operator van site omgedraaid. Het controleert de bytes op die
// plaats nog eens: staat daar niet de verwachte operator, dan is er een fout.
func applyMutation(src []byte, site mutationSite) ([]byte, error) {
	end := site.Offset + len(site.Original)
	if site.Offset < 0 || end > len(src) || !bytes.Equal(src[site.Offset:end], []byte(site.Original)) {
		return nil, fmt.Errorf("the source no longer matches %s:%d", site.File, site.Line)
	}

	out := make([]byte, 0, len(src)+len(site.Replacement))
	out = append(out, src[:site.Offset]...)
	out = append(out, site.Replacement...)
	out = append(out, src[end:]...)

	return out, nil
}
