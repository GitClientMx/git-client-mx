package wails

import (
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// De namen in package events en de registraties hier horen bij elkaar: elke naam één keer geregistreerd, en niets
// geregistreerd wat geen naam uit package events is. De test leest de broncode, net als de bindings-generator van Wails.

// declaredNames geeft de constanten Name… uit package events, met hun waarde.
func declaredNames(t *testing.T) map[string]string {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), "../events.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	names := map[string]string{}

	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}

		for _, spec := range gen.Specs {
			value := spec.(*ast.ValueSpec)

			for i, ident := range value.Names {
				if !strings.HasPrefix(ident.Name, "Name") {
					continue
				}

				lit, ok := value.Values[i].(*ast.BasicLit)
				if !ok {
					t.Fatalf("%s: de naam van een event hoort een letterlijke tekst te zijn", ident.Name)
				}

				text, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatal(err)
				}

				names[ident.Name] = text
			}
		}
	}

	return names
}

// registeredNames telt per constante hoe vaak register.go hem aan application.RegisterEvent geeft. Een aanroep met iets
// anders dan een constante uit package events laat de test falen.
func registeredNames(t *testing.T) map[string]int {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), "register.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	registered := map[string]int{}

	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}

		index, ok := call.Fun.(*ast.IndexExpr)
		if !ok {
			return true
		}

		fun, ok := index.X.(*ast.SelectorExpr)
		if !ok || fun.Sel.Name != "RegisterEvent" {
			return true
		}

		arg, ok := call.Args[0].(*ast.SelectorExpr)
		if !ok {
			t.Errorf("RegisterEvent krijgt iets anders dan een naam uit package events")

			return true
		}

		if pkg, ok := arg.X.(*ast.Ident); !ok || pkg.Name != "events" {
			t.Errorf("RegisterEvent krijgt %s, geen naam uit package events", arg.Sel.Name)

			return true
		}

		registered[arg.Sel.Name]++

		return true
	})

	return registered
}

func TestEveryNameIsRegisteredOnce(t *testing.T) {
	names := declaredNames(t)
	registered := registeredNames(t)

	if len(names) == 0 {
		t.Fatal("geen namen gevonden in package events")
	}

	for name := range names {
		if registered[name] != 1 {
			t.Errorf("events.%s is %d keer geregistreerd in register.go, verwacht 1", name, registered[name])
		}
	}

	for name := range registered {
		if _, ok := names[name]; !ok {
			t.Errorf("register.go registreert events.%s, maar die naam staat niet in package events", name)
		}
	}
}

func TestNamesAreUnique(t *testing.T) {
	names := declaredNames(t)
	byText := map[string][]string{}

	for name, text := range names {
		byText[text] = append(byText[text], name)
	}

	for text, constants := range byText {
		if len(constants) > 1 {
			sort.Strings(constants)
			t.Errorf("de naam %q staat bij meer dan één constante: %s", text, strings.Join(constants, ", "))
		}
	}
}
