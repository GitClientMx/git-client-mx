package wails

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"git-client-mx/internal/doctable"
)

// De tabel van de events naar de frontend in docs/events.md komt uit de code: de namen uit package events, het type uit de
// registratie hier, wie verstuurt uit de aanroepen van Emit, en wie luistert uit de broncode van de frontend. Deze tests houden
// ook de afspraken over de namen in de hand, en dat elk event een zender en een luisteraar heeft.
//
// De tabel bijwerken: wails3 task docs:events

const (
	// repositoryRoot is de root van de repository, gezien vanuit dit package.
	repositoryRoot = "../../.."
	eventsDoc      = repositoryRoot + "/docs/events.md"
	bindingsIndex  = repositoryRoot + "/frontend/bindings/events/index.ts"
	frontendApp    = repositoryRoot + "/frontend/src/app"
	updateHint     = "wails3 task docs:events"
)

// wirePattern is de vorm van een naam: domein:gebeurtenis, in kleine letters, met een streepje tussen woorden.
var wirePattern = regexp.MustCompile(`^[a-z]+(-[a-z]+)*:[a-z]+(-[a-z]+)*$`)

// frontendHelpers zijn de functies in de frontend die zelf naar een event luisteren en het doorgeven: wie zo'n functie
// aanroept, luistert naar dat event. event is de naam in BackendEvent, file het bestand onder frontend/src/app.
var frontendHelpers = []struct{ event, function, file string }{
	// Decodeert de uitvoer uit base64.
	{"TerminalOutput", "onTerminalOutput", "core/wails/backend.ts"},
	// Laat alleen de meldingen door van de repository die de store volgt.
	{"RepositoryChanged", "whenRepositoryChanged", "core/state/when-repository-changed.ts"},
}

// withoutListener noemt de events waar de frontend bewust niet naar luistert, met de reden. Een event zonder luisteraar dat
// hier niet staat, laat de test falen: dan is het een vergeten aanmelding of een event dat weg kan.
var withoutListener = map[string]string{}

// goSources zijn de plekken waar Go-code een event kan versturen, als patroon vanaf de root van de repository.
var goSources = []string{"*.go", "internal/*/*.go", "internal/*/*/*.go"}

// definition is een definitie (events.Define of events.DefineSignal): de variabele waarmee je het event verstuurt.
type definition struct{ pkg, variable string }

// definitions geeft per constante zijn definitie, uit alle packages waar een definitie mag staan.
func definitions(t *testing.T) map[string]definition {
	t.Helper()

	found := map[string]definition{}

	for _, source := range definitionSources {
		files, err := filepath.Glob(source.pattern)
		if err != nil {
			t.Fatal(err)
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
				spec, ok := node.(*ast.ValueSpec)
				if !ok || len(spec.Names) != len(spec.Values) {
					return true
				}

				for i, value := range spec.Values {
					call, ok := value.(*ast.CallExpr)
					if !ok {
						continue
					}

					function, _ := calledFunction(call)
					if function != "Define" && function != "DefineSignal" {
						continue
					}

					if name, ok := constantName(call); ok {
						found[name] = definition{pkg: source.pkg, variable: spec.Names[i].Name}
					}
				}

				return true
			})
		}
	}

	return found
}

// functionName zegt hoe een functie heet, met het type van zijn ontvanger ervoor als het een methode is.
func functionName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) != 1 {
		return fn.Name.Name
	}

	expr := fn.Recv.List[0].Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}

	if index, ok := expr.(*ast.IndexExpr); ok {
		expr = index.X
	}

	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name + "." + fn.Name.Name
	}

	return fn.Name.Name
}

// senders geeft per definitie ("package.Variabele") de functies die het event versturen, als "`functie` (`bestand`)".
func senders(t *testing.T) map[string][]string {
	t.Helper()

	sent := map[string][]string{}

	for _, pattern := range goSources {
		files, err := filepath.Glob(filepath.Join(repositoryRoot, pattern))
		if err != nil {
			t.Fatal(err)
		}

		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}

			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}

			relative, err := filepath.Rel(repositoryRoot, path)
			if err != nil {
				t.Fatal(err)
			}

			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}

				place := fmt.Sprintf("`%s` (`%s`)", functionName(fn), filepath.ToSlash(relative))

				ast.Inspect(fn.Body, func(node ast.Node) bool {
					call, ok := node.(*ast.CallExpr)
					if !ok {
						return true
					}

					method, ok := call.Fun.(*ast.SelectorExpr)
					if !ok || method.Sel.Name != "Emit" {
						return true
					}

					var key string

					switch event := method.X.(type) {
					case *ast.Ident:
						key = file.Name.Name + "." + event.Name
					case *ast.SelectorExpr:
						if owner, ok := event.X.(*ast.Ident); ok {
							key = owner.Name + "." + event.Sel.Name
						}
					}

					if key != "" && !contains(sent[key], place) {
						sent[key] = append(sent[key], place)
					}

					return true
				})
			}
		}
	}

	for _, places := range sent {
		sort.Strings(places)
	}

	return sent
}

func contains(list []string, item string) bool {
	for _, one := range list {
		if one == item {
			return true
		}
	}

	return false
}

// frontendNames geeft per naam van een event de constante die de bindings-generator van Wails ervoor maakte (BackendEvent.X).
func frontendNames(t *testing.T) map[string]string {
	t.Helper()

	raw, err := os.ReadFile(bindingsIndex)
	if err != nil {
		t.Fatal(err)
	}

	names := map[string]string{}

	for _, match := range regexp.MustCompile(`export const (\w+) = "([^"]+)";`).FindAllStringSubmatch(string(raw), -1) {
		names[match[2]] = match[1]
	}

	return names
}

// frontendListeners geeft per naam in BackendEvent de bestanden van de frontend die ernaar luisteren, zonder de specs en de
// testhulp. Wie via een functie uit frontendHelpers luistert, staat er met die functie bij.
func frontendListeners(t *testing.T) map[string][]string {
	t.Helper()

	direct := regexp.MustCompile(`\.on\(\s*BackendEvent\.(\w+)`)
	sources := map[string]string{}

	err := filepath.WalkDir(frontendApp, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() {
			if entry.Name() == "testing" {
				return filepath.SkipDir
			}

			return nil
		}

		if !strings.HasSuffix(path, ".ts") || strings.HasSuffix(path, ".spec.ts") {
			return nil
		}

		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		relative, err := filepath.Rel(frontendApp, path)
		if err != nil {
			return err
		}

		sources[filepath.ToSlash(relative)] = string(raw)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	helperFiles := map[string]bool{}

	for _, helper := range frontendHelpers {
		helperFiles[helper.file] = true

		if !strings.Contains(sources[helper.file], helper.function+"(") {
			t.Errorf("frontendHelpers noemt %s in %s, maar die functie staat daar niet", helper.function, helper.file)
		}
	}

	listeners := map[string][]string{}

	for file, text := range sources {
		if !helperFiles[file] {
			seen := map[string]bool{}

			for _, match := range direct.FindAllStringSubmatch(text, -1) {
				if !seen[match[1]] {
					seen[match[1]] = true
					listeners[match[1]] = append(listeners[match[1]], "`"+file+"`")
				}
			}
		}

		for _, helper := range frontendHelpers {
			if file == helper.file {
				continue
			}

			if regexp.MustCompile(`\b` + helper.function + `\(`).MatchString(text) {
				listeners[helper.event] = append(listeners[helper.event], fmt.Sprintf("`%s` (via `%s`)", file, helper.function))
			}
		}
	}

	for _, files := range listeners {
		sort.Strings(files)
	}

	return listeners
}

// compact haalt de scheidingstekens uit een naam en maakt er kleine letters van, om hem met een naam in Go te vergelijken.
func compact(text string) string {
	return strings.ToLower(strings.NewReplacer(":", "", "-", "").Replace(text))
}

func TestNamesFollowTheConvention(t *testing.T) {
	definitions := definitions(t)

	for constant, wire := range declaredNames(t) {
		if !wirePattern.MatchString(wire) {
			t.Errorf("events.%s: de naam %q heeft niet de vorm domein:gebeurtenis (kleine letters, een streepje tussen woorden)", constant, wire)
		}

		// De constante volgt uit de naam: repository:changed hoort bij NameRepositoryChanged. Wails maakt de naam in de frontend
		// op dezelfde manier (BackendEvent.RepositoryChanged), zodat één naam in Go, op de draad en in TypeScript herkenbaar is.
		if compact(strings.TrimPrefix(constant, "Name")) != compact(wire) {
			t.Errorf("events.%s hoort bij de naam %q te passen: Name gevolgd door de woorden van de naam", constant, wire)
		}

		// Een definitie in package events heet naar zijn constante. Die van een service of de assistent staat bij zijn domein
		// en mag daar een eigen naam hebben.
		if defined, ok := definitions[constant]; ok && defined.pkg == "events" {
			if want := strings.TrimPrefix(constant, "Name") + "Event"; defined.variable != want {
				t.Errorf("de definitie van events.%s heet %s, verwacht %s", constant, defined.variable, want)
			}
		}
	}
}

func TestEveryEventHasASenderAndAListener(t *testing.T) {
	definitions := definitions(t)
	sent := senders(t)
	inFrontend := frontendNames(t)
	listeners := frontendListeners(t)

	for constant, wire := range declaredNames(t) {
		defined, ok := definitions[constant]
		if !ok {
			continue
		}

		if len(sent[defined.pkg+"."+defined.variable]) == 0 {
			t.Errorf("%s (%s.%s) wordt nergens verstuurd: het event kan weg, of de zender ontbreekt", wire, defined.pkg, defined.variable)
		}

		name, ok := inFrontend[wire]
		if !ok {
			t.Errorf("%s staat niet in frontend/bindings/events: genereer de bindings opnieuw (wails3 generate bindings)", wire)

			continue
		}

		reason, excused := withoutListener[wire]

		switch {
		case len(listeners[name]) == 0 && !excused:
			t.Errorf("naar %s (BackendEvent.%s) luistert niemand in de frontend: meld een luisteraar aan, haal het event weg, of zet het met de reden in withoutListener", wire, name)
		case len(listeners[name]) > 0 && excused:
			t.Errorf("%s staat in withoutListener (%s), maar heeft een luisteraar: haal het daar weg", wire, reason)
		}
	}

	for wire := range inFrontend {
		if !contains(values(declaredNames(t)), wire) {
			t.Errorf("frontend/bindings/events noemt %s, maar die naam staat niet in package events: genereer de bindings opnieuw", wire)
		}
	}
}

func values(names map[string]string) []string {
	list := make([]string, 0, len(names))
	for _, value := range names {
		list = append(list, value)
	}

	return list
}

func TestEventsTable(t *testing.T) {
	names := declaredNames(t)
	registered := registeredTypes(t)
	definitions := definitions(t)
	sent := senders(t)
	inFrontend := frontendNames(t)
	listeners := frontendListeners(t)

	constants := make([]string, 0, len(names))
	for constant := range names {
		constants = append(constants, constant)
	}

	sort.Slice(constants, func(i, j int) bool { return names[constants[i]] < names[constants[j]] })

	var table strings.Builder

	table.WriteString("| Event | Constante | Definitie | Data | Verstuurd in | In de frontend | Luisteraars in Angular |\n")
	table.WriteString("|---|---|---|---|---|---|---|\n")

	for _, constant := range constants {
		wire := names[constant]
		defined := definitions[constant]

		data := "`" + strings.Join(registered[constant], ", ") + "`"
		if data == "`"+voidType+"`" {
			data = "geen"
		}

		heard := "niemand: " + withoutListener[wire]
		if files := listeners[inFrontend[wire]]; len(files) > 0 {
			heard = strings.Join(files, "<br>")
		}

		fmt.Fprintf(&table, "| `%s` | `events.%s` | `%s.%s` | %s | %s | `BackendEvent.%s` | %s |\n",
			wire, constant, defined.pkg, defined.variable, data,
			strings.Join(sent[defined.pkg+"."+defined.variable], "<br>"), inFrontend[wire], heard)
	}

	doctable.Check(t, eventsDoc, "events", table.String(), updateHint)
}
