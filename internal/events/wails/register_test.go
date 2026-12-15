package wails

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// De namen in package events, de definities (events.Define) en de registraties hier horen bij elkaar: elke naam heeft één
// definitie en één registratie, met hetzelfde type voor de data. Wails weigert bij het versturen data van een ander type dan
// het geregistreerde; deze test laat dat zien voordat de app draait. Hij leest de broncode, net als de bindings-generator
// van Wails.

// voidType is hoe een event zonder data geregistreerd hoort te zijn (events.DefineSignal).
const voidType = "application.Void"

// definitionSources zijn de plekken waar een definitie mag staan, met het package waarin een type zonder voorvoegsel thuishoort.
var definitionSources = []struct{ pattern, pkg string }{
	{"../*.go", "events"},
	{"../../services/*.go", "services"},
	{"../../assistant/*.go", "assistant"},
}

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

// typeName schrijft het type van de data voluit, met zijn package: een type zonder voorvoegsel hoort bij pkg. Een ingebouwd
// type (string) blijft zoals het is.
func typeName(expr ast.Expr, pkg string) string {
	switch typ := expr.(type) {
	case *ast.Ident:
		if ast.IsExported(typ.Name) {
			return pkg + "." + typ.Name
		}

		return typ.Name
	case *ast.SelectorExpr:
		if owner, ok := typ.X.(*ast.Ident); ok {
			return owner.Name + "." + typ.Sel.Name
		}
	}

	return "?"
}

// constantName geeft de naam van de constante Name… die een aanroep als eerste argument krijgt, met of zonder `events.` ervoor.
func constantName(call *ast.CallExpr) (string, bool) {
	if len(call.Args) != 1 {
		return "", false
	}

	switch arg := call.Args[0].(type) {
	case *ast.Ident:
		return arg.Name, strings.HasPrefix(arg.Name, "Name")
	case *ast.SelectorExpr:
		if owner, ok := arg.X.(*ast.Ident); ok && owner.Name == "events" {
			return arg.Sel.Name, true
		}
	}

	return "", false
}

// calledFunction geeft de naam van de functie die call aanroept, zonder package, en het type tussen de blokhaken als dat er is.
func calledFunction(call *ast.CallExpr) (string, ast.Expr) {
	fun := call.Fun

	var typ ast.Expr

	if index, ok := fun.(*ast.IndexExpr); ok {
		fun, typ = index.X, index.Index
	}

	switch name := fun.(type) {
	case *ast.Ident:
		return name.Name, typ
	case *ast.SelectorExpr:
		return name.Sel.Name, typ
	}

	return "", nil
}

// registeredTypes geeft per constante de types waarmee register.go hem aan application.RegisterEvent geeft. Een aanroep met
// iets anders dan een constante uit package events laat de test falen.
func registeredTypes(t *testing.T) map[string][]string {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), "register.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	registered := map[string][]string{}

	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}

		function, typ := calledFunction(call)
		if function != "RegisterEvent" {
			return true
		}

		name, ok := constantName(call)
		if !ok || typ == nil {
			t.Errorf("RegisterEvent hoort een concreet type en een naam uit package events te krijgen")

			return true
		}

		registered[name] = append(registered[name], typeName(typ, "wails"))

		return true
	})

	return registered
}

// definedTypes geeft per constante de types van zijn definities (events.Define en events.DefineSignal), uit alle packages
// waar een definitie mag staan.
func definedTypes(t *testing.T) map[string][]string {
	t.Helper()

	defined := map[string][]string{}

	for _, source := range definitionSources {
		files, err := filepath.Glob(source.pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("geen bestanden voor %s (%v)", source.pattern, err)
		}

		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}

			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}

			ast.Inspect(file, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}

				function, typ := calledFunction(call)

				name, ok := constantName(call)
				if !ok {
					return true
				}

				switch {
				case function == "Define" && typ != nil:
					defined[name] = append(defined[name], typeName(typ, source.pkg))
				case function == "DefineSignal":
					defined[name] = append(defined[name], voidType)
				}

				return true
			})
		}
	}

	return defined
}

func TestEveryNameIsRegisteredOnce(t *testing.T) {
	names := declaredNames(t)
	registered := registeredTypes(t)

	if len(names) == 0 {
		t.Fatal("geen namen gevonden in package events")
	}

	for name := range names {
		if len(registered[name]) != 1 {
			t.Errorf("events.%s is %d keer geregistreerd in register.go, verwacht 1", name, len(registered[name]))
		}
	}

	for name := range registered {
		if _, ok := names[name]; !ok {
			t.Errorf("register.go registreert events.%s, maar die naam staat niet in package events", name)
		}
	}
}

func TestEveryNameHasOneDefinitionWithTheRegisteredType(t *testing.T) {
	names := declaredNames(t)
	registered := registeredTypes(t)
	defined := definedTypes(t)

	for name := range names {
		if len(defined[name]) != 1 {
			t.Errorf("events.%s heeft %d definities (events.Define of events.DefineSignal), verwacht 1", name, len(defined[name]))

			continue
		}

		if len(registered[name]) != 1 {
			continue
		}

		if defined[name][0] != registered[name][0] {
			t.Errorf("events.%s: de definitie heeft data van type %s, maar register.go registreert %s", name, defined[name][0], registered[name][0])
		}
	}

	for name := range defined {
		if _, ok := names[name]; !ok {
			t.Errorf("er is een definitie voor events.%s, maar die naam staat niet in package events", name)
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
