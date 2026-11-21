package services

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

// De bouwstenen van de mutatiecheck (nice 69): welke regels de branch veranderde, en op welke
// plaatsen daarin een vergelijkingsoperator staat die we kunnen omdraaien. Beide zijn zuivere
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
			name = strings.TrimPrefix(name, "b/")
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

// findMutationSites zoekt in de Go-bron src (van bestand name) de vergelijkingen waarvan de
// operator op een van de regels in lines staat, op volgorde van plaats. Een bestand dat niet
// parset of gegenereerd is, geeft niets: dat is geen fout van de check.
func findMutationSites(name string, src []byte, lines map[int]bool) []mutationSite {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil || isGeneratedGo(file) {
		return nil
	}
	text := strings.Split(string(src), "\n")

	var sites []mutationSite
	ast.Inspect(file, func(node ast.Node) bool {
		expr, ok := node.(*ast.BinaryExpr)
		if !ok {
			return true
		}
		replacement, ok := flippedOperators[expr.Op]
		if !ok {
			return true
		}
		position := fset.Position(expr.OpPos)
		if !lines[position.Line] || position.Offset+len(expr.Op.String()) > len(src) {
			return true
		}
		// De positie moet echt de operator zijn; anders liever niets dan een verkeerde mutatie.
		if string(src[position.Offset:position.Offset+len(expr.Op.String())]) != expr.Op.String() {
			return true
		}

		snippet := ""
		if position.Line-1 < len(text) {
			snippet = strings.TrimSpace(strings.TrimSuffix(text[position.Line-1], "\r"))
		}
		if len(snippet) > 120 {
			snippet = snippet[:120] + "…"
		}
		sites = append(sites, mutationSite{
			File: name, Line: position.Line, Column: position.Column, Offset: position.Offset,
			Original: expr.Op.String(), Replacement: replacement, Snippet: snippet,
		})

		return true
	})
	sort.SliceStable(sites, func(i, j int) bool { return sites[i].Offset < sites[j].Offset })

	return sites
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
