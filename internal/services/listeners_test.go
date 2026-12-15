package services

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// De lijsten met luisteraars tussen de services (listeners[F]) hebben geen centrale plek: elke service meldt zich aan waar hij
// gemaakt of gestart wordt. Deze test leest de broncode van dit package en houdt twee dingen in de hand:
//
//   - een lijst wordt alleen aangeraakt door zijn eigenaar: aanmelden gaat via een methode van de eigenaar (zoals onLanded), en
//     alleen de eigenaar roept de luisteraars aan;
//   - de tabel in docs/events.md die zegt wie op welke lijst luistert, klopt met de code.
//
// De tabel bijwerken: UPDATE_DOCS=1 go test -run TestListenersTable ./internal/services/

const (
	listenersDoc   = "../../docs/events.md"
	listenersBegin = "<!-- listeners:begin (gegenereerd door TestListenersTable in internal/services; niet met de hand wijzigen) -->"
	listenersEnd   = "<!-- listeners:end -->"
)

// listenerList is één lijst listeners[F] van een service.
type listenerList struct {
	owner, field, signature string
	// subscribe is de methode van de eigenaar waarmee een ander zich aanmeldt.
	subscribe string
	// fired zijn de functies van de eigenaar die de luisteraars aanroepen, subscribers wie zich aanmeldt.
	fired, subscribers []string
}

// listenerSource is wat de test uit de broncode haalt.
type listenerSource struct {
	lists map[string]*listenerList
	// problems zijn de plekken waar iemand anders dan de eigenaar een lijst aanraakt.
	problems []string
}

// receiver geeft de naam van de ontvanger van een methode en zijn type, zonder ster; leeg voor een gewone functie.
func receiver(fn *ast.FuncDecl) (name, typ string) {
	if fn == nil || fn.Recv == nil || len(fn.Recv.List) != 1 {
		return "", ""
	}

	field := fn.Recv.List[0]
	if len(field.Names) == 1 {
		name = field.Names[0].Name
	}

	expr := field.Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if ident, ok := expr.(*ast.Ident); ok {
		typ = ident.Name
	}

	return name, typ
}

// where zegt in welke functie van welk bestand iets staat, zoals "AgentAttention.Watch (agent_attention.go)".
func where(file string, fn *ast.FuncDecl) string {
	if fn == nil {
		return file
	}

	if _, typ := receiver(fn); typ != "" {
		return fmt.Sprintf("`%s.%s` (`%s`)", typ, fn.Name.Name, file)
	}

	return fmt.Sprintf("`%s` (`%s`)", fn.Name.Name, file)
}

// readListeners leest de lijsten, wie ze aanraakt en wie zich aanmeldt uit de broncode van dit package, zonder de tests.
func readListeners(t *testing.T) listenerSource {
	t.Helper()

	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}

	files := map[string]*ast.File{}

	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}

		files[path] = file
	}

	source := listenerSource{lists: map[string]*listenerList{}}

	// 1. De lijsten: velden van het type listeners[F].
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			spec, ok := node.(*ast.TypeSpec)
			if !ok {
				return true
			}

			structure, ok := spec.Type.(*ast.StructType)
			if !ok {
				return true
			}

			for _, field := range structure.Fields.List {
				index, ok := field.Type.(*ast.IndexExpr)
				if !ok {
					continue
				}

				if generic, ok := index.X.(*ast.Ident); !ok || generic.Name != "listeners" {
					continue
				}

				for _, name := range field.Names {
					if _, double := source.lists[name.Name]; double {
						source.problems = append(source.problems, fmt.Sprintf("twee lijsten heten %s: geef ze een eigen naam, anders is niet te zien welke bedoeld is", name.Name))
					}

					source.lists[name.Name] = &listenerList{owner: spec.Name.Name, field: name.Name, signature: types.ExprString(index.Index)}
				}
			}

			return true
		})
	}

	// 2. Wie een lijst aanraakt: x.lijst.add(...) en x.lijst.all(). Dat hoort de eigenaar zelf te zijn.
	for path, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}

			self, typ := receiver(fn)

			ast.Inspect(fn.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}

				method, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || (method.Sel.Name != "add" && method.Sel.Name != "all") {
					return true
				}

				field, ok := method.X.(*ast.SelectorExpr)
				if !ok {
					return true
				}

				list, ok := source.lists[field.Sel.Name]
				if !ok {
					return true
				}

				holder, direct := field.X.(*ast.Ident)
				if typ != list.owner || !direct || holder.Name != self {
					source.problems = append(source.problems, fmt.Sprintf(
						"%s raakt de lijst %s van %s aan met .%s: meld aan via een methode van %s, en laat alleen %s de luisteraars aanroepen",
						where(path, fn), list.field, list.owner, method.Sel.Name, list.owner, list.owner,
					))

					return true
				}

				if method.Sel.Name == "all" {
					list.fired = append(list.fired, where(path, fn))

					return true
				}

				if list.subscribe != "" && list.subscribe != fn.Name.Name {
					source.problems = append(source.problems, fmt.Sprintf("de lijst %s heeft twee methodes om aan te melden: %s en %s", list.field, list.subscribe, fn.Name.Name))
				}

				list.subscribe = fn.Name.Name

				return true
			})
		}
	}

	// 3. Wie zich aanmeldt: een aanroep van de methode om aan te melden, met één argument.
	bySubscribe := map[string]*listenerList{}

	for _, list := range source.lists {
		if list.subscribe == "" {
			source.problems = append(source.problems, fmt.Sprintf("de lijst %s van %s heeft geen methode om aan te melden", list.field, list.owner))

			continue
		}

		if other, double := bySubscribe[list.subscribe]; double {
			source.problems = append(source.problems, fmt.Sprintf("%s en %s hebben allebei een methode %s om aan te melden: geef ze een eigen naam", other.owner, list.owner, list.subscribe))
		}

		bySubscribe[list.subscribe] = list
	}

	for path, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}

			ast.Inspect(fn.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok || len(call.Args) != 1 {
					return true
				}

				method, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}

				list, ok := bySubscribe[method.Sel.Name]
				if !ok {
					return true
				}

				handler := "een functie ter plekke"
				if _, literal := call.Args[0].(*ast.FuncLit); !literal {
					handler = "`" + types.ExprString(call.Args[0]) + "`"
				}

				list.subscribers = append(list.subscribers, fmt.Sprintf("%s in %s", handler, where(path, fn)))

				return true
			})
		}
	}

	for _, list := range source.lists {
		sort.Strings(list.fired)
		sort.Strings(list.subscribers)
	}

	sort.Strings(source.problems)

	return source
}

// listenersTable maakt de tabel voor docs/events.md.
func listenersTable(source listenerSource) string {
	lists := make([]*listenerList, 0, len(source.lists))
	for _, list := range source.lists {
		lists = append(lists, list)
	}

	sort.Slice(lists, func(i, j int) bool {
		if lists[i].owner != lists[j].owner {
			return lists[i].owner < lists[j].owner
		}

		return lists[i].field < lists[j].field
	})

	var table strings.Builder

	table.WriteString("| Eigenaar | Lijst | Signatuur | Aanmelden via | Luisteraars | Wordt aangeroepen in |\n")
	table.WriteString("|---|---|---|---|---|---|\n")

	for _, list := range lists {
		subscribers := "niemand"
		if len(list.subscribers) > 0 {
			subscribers = strings.Join(list.subscribers, "<br>")
		}

		fmt.Fprintf(&table, "| `%s` | `%s` | `%s` | `%s` | %s | %s |\n",
			list.owner, list.field, list.signature, list.subscribe, subscribers, strings.Join(list.fired, "<br>"))
	}

	return table.String()
}

func TestListenersAreOnlyTouchedByTheirOwner(t *testing.T) {
	t.Parallel()

	source := readListeners(t)

	if len(source.lists) == 0 {
		t.Fatal("geen lijsten gevonden: zoekt de test nog naar het goede type?")
	}

	for _, problem := range source.problems {
		t.Error(problem)
	}

	for _, list := range source.lists {
		if len(list.fired) == 0 {
			t.Errorf("de lijst %s van %s wordt nergens aangeroepen", list.field, list.owner)
		}
	}
}

func TestListenersTable(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(listenersDoc)
	if err != nil {
		t.Fatal(err)
	}

	// De werkkopie kan CRLF hebben; de tabel wordt met LF gemaakt en bij het schrijven weer omgezet.
	crlf := strings.Contains(string(raw), "\r\n")
	doc := strings.ReplaceAll(string(raw), "\r\n", "\n")

	begin := strings.Index(doc, listenersBegin)
	end := strings.Index(doc, listenersEnd)

	if begin < 0 || end < begin {
		t.Fatalf("%s mist de markeringen %q en %q", listenersDoc, listenersBegin, listenersEnd)
	}

	want := listenersTable(readListeners(t))
	got := doc[begin+len(listenersBegin) : end]

	if strings.TrimSpace(got) == strings.TrimSpace(want) {
		return
	}

	if os.Getenv("UPDATE_DOCS") == "" {
		t.Fatalf("de tabel van de interne luisteraars in %s klopt niet meer met de code.\nWerk hem bij met: UPDATE_DOCS=1 go test -run TestListenersTable ./internal/services/\n\nverwacht:\n%s", listenersDoc, want)
	}

	updated := doc[:begin] + listenersBegin + "\n" + want + doc[end:]
	if crlf {
		updated = strings.ReplaceAll(updated, "\n", "\r\n")
	}

	if err := os.WriteFile(listenersDoc, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Logf("%s bijgewerkt", listenersDoc)
}
