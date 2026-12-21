// Package toolchain herkent in een map welke ecosystemen een project gebruikt (PHP, Node, Go, .NET,
// Maven, Gradle, Python, Rust) en hoe je daar de tests draait. Het leest alleen bestanden in de map
// zelf, nooit in submappen, en draait niets: wat het geeft is een voorstel dat de gebruiker ziet
// voordat het ergens draait. Zo blijft de kennis per taal op één plek, voor elke functie die tests
// moet vinden of draaien.
package toolchain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Ecosystem is de naam van een taal met zijn bouwgereedschap.
type Ecosystem string

// De ecosystemen die Detect kent, in de volgorde waarin het ze geeft.
const (
	PHP    Ecosystem = "php"
	Node   Ecosystem = "node"
	Go     Ecosystem = "go"
	DotNet Ecosystem = "dotnet"
	Maven  Ecosystem = "maven"
	Gradle Ecosystem = "gradle"
	Python Ecosystem = "python"
	Rust   Ecosystem = "rust"
)

// Project is één ecosysteem dat in een map is herkend.
type Project struct {
	Ecosystem Ecosystem
	// Manifest is het bestand waarop de herkenning steunt, zoals "package.json" of "Shop.sln".
	Manifest string
	// Test is het commando dat de tests draait, in de map zelf. Leeg als het project er wel is maar
	// er geen tests te herkennen zijn, of als niet eenduidig is welk commando het moet zijn.
	Test string
}

// Detect geeft de ecosystemen in dir, in de volgorde van de constanten. Op Windows draait een
// commando in cmd.exe, en daar is een "/" in een programmapad een optie en ./ onbekend: daarom
// schrijft windows de wrappers en paden anders.
func Detect(dir string, windows bool) []Project {
	names := entries(dir)
	var found []Project
	for _, detect := range []func(string, map[string]bool, bool) (Project, bool){php, node, golang, dotnet, maven, gradle, python, rust} {
		if project, ok := detect(dir, names, windows); ok {
			found = append(found, project)
		}
	}

	return found
}

// entries zijn de namen van de gewone bestanden in dir; leeg als de map niet te lezen is.
func entries(dir string) map[string]bool {
	names := map[string]bool{}
	list, err := os.ReadDir(dir)
	if err != nil {
		return names
	}
	for _, entry := range list {
		if !entry.IsDir() {
			names[entry.Name()] = true
		}
	}

	return names
}

// php: het test-script van Composer als dat er is, anders Pest of PHPUnit uit vendor.
func php(dir string, names map[string]bool, windows bool) (Project, bool) {
	if !names["composer.json"] {
		return Project{}, false
	}
	project := Project{Ecosystem: PHP, Manifest: "composer.json"}
	var composer map[string]json.RawMessage
	if !readJSON(filepath.Join(dir, "composer.json"), &composer) {
		return project, true
	}
	// Los gelezen: PHP schrijft een leeg object soms als [], en dan blijft alleen dat veld leeg.
	var scripts, requireDev map[string]json.RawMessage
	_ = json.Unmarshal(composer["scripts"], &scripts)
	_ = json.Unmarshal(composer["require-dev"], &requireDev)

	requires := func(name string) bool {
		_, ok := requireDev[name]

		return ok
	}
	bin := func(name string) string {
		if windows {
			return `vendor\bin\` + name
		}

		return "vendor/bin/" + name
	}

	switch {
	case scripts["test"] != nil:
		project.Test = "composer install && composer test"
	case requires("pestphp/pest"):
		project.Test = "composer install && " + bin("pest")
	case requires("phpunit/phpunit") || names["phpunit.xml"] || names["phpunit.xml.dist"]:
		project.Test = "composer install && " + bin("phpunit")
	}

	return project, true
}

// node: installeren met de package manager van de lockfile, dan het test-script. Met CI=true
// installeren pnpm en Yarn al strikt volgens de lockfile; npm doet dat met npm ci.
func node(dir string, names map[string]bool, _ bool) (Project, bool) {
	if !names["package.json"] {
		return Project{}, false
	}
	project := Project{Ecosystem: Node, Manifest: "package.json"}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	// npm init zet er een test-script in dat alleen faalt: dat telt niet als tests.
	if !readJSON(filepath.Join(dir, "package.json"), &pkg) || pkg.Scripts["test"] == "" || strings.Contains(pkg.Scripts["test"], "no test specified") {
		return project, true
	}

	switch {
	case names["pnpm-lock.yaml"]:
		project.Test = "pnpm install && pnpm test"
	case names["yarn.lock"]:
		project.Test = "yarn install && yarn test"
	case names["package-lock.json"], names["npm-shrinkwrap.json"]:
		project.Test = "npm ci && npm test"
	default:
		project.Test = "npm install && npm test"
	}

	return project, true
}

func golang(_ string, names map[string]bool, _ bool) (Project, bool) {
	if !names["go.mod"] {
		return Project{}, false
	}

	return Project{Ecosystem: Go, Manifest: "go.mod", Test: "go test ./..."}, true
}

// dotnet: `dotnet test` zoekt zelf de ene solution of het ene project in de map. Staan er meer,
// dan weigert het; dan is het commando leeg en kiest de gebruiker.
func dotnet(_ string, names map[string]bool, _ bool) (Project, bool) {
	solutions := withExtension(names, ".sln", ".slnx")
	projects := withExtension(names, ".csproj", ".fsproj", ".vbproj")
	candidates := solutions
	if len(candidates) == 0 {
		candidates = projects
	}
	if len(candidates) == 0 {
		return Project{}, false
	}
	project := Project{Ecosystem: DotNet, Manifest: candidates[0]}
	if len(candidates) == 1 {
		project.Test = "dotnet test"
	}

	return project, true
}

// maven en gradle geven het commando ook zonder src/test in de map: in een project met modules
// staan de tests in de modules, en zonder tests slaagt het commando gewoon. De wrapper van het
// project gaat voor, want die legt de versie vast.
func maven(_ string, names map[string]bool, windows bool) (Project, bool) {
	if !names["pom.xml"] {
		return Project{}, false
	}

	return Project{Ecosystem: Maven, Manifest: "pom.xml", Test: wrapper(names, windows, "mvnw", "mvn") + " test"}, true
}

func gradle(_ string, names map[string]bool, windows bool) (Project, bool) {
	manifest := firstOf(names, "build.gradle.kts", "build.gradle", "settings.gradle.kts", "settings.gradle")
	if manifest == "" {
		return Project{}, false
	}

	return Project{Ecosystem: Gradle, Manifest: manifest, Test: wrapper(names, windows, "gradlew", "gradle") + " test"}, true
}

// wrapper is de wrapper in de map (mvnw, gradlew) als die er is, anders het programma van het pad.
func wrapper(names map[string]bool, windows bool, script, program string) string {
	switch {
	case windows && names[script+".cmd"]:
		return script + ".cmd"
	case windows && names[script+".bat"]:
		return script + ".bat"
	case !windows && names[script]:
		return "./" + script
	default:
		return program
	}
}

// pytestRequirement herkent pytest als regel in een requirements-bestand of als dependency in
// pyproject.toml ("pytest", "pytest>=8", "pytest = ..."), maar niet pytest-cov alleen.
var pytestRequirement = regexp.MustCompile(`(?mi)(^|["'\s])pytest\s*($|[=<>!~;\[,"'])`)

// python: alleen pytest telt als tests. Het commando gaat via de omgevingsbeheerder van de
// lockfile (uv, Poetry), anders via de python op het pad.
func python(dir string, names map[string]bool, _ bool) (Project, bool) {
	requirements := requirementFiles(names)
	manifest := firstOf(names, "pyproject.toml", "setup.cfg", "setup.py", "pytest.ini", "tox.ini")
	if manifest == "" && len(requirements) > 0 {
		manifest = requirements[0]
	}
	if manifest == "" {
		return Project{}, false
	}
	project := Project{Ecosystem: Python, Manifest: manifest}

	contains := func(name, text string) bool {
		data, err := os.ReadFile(filepath.Join(dir, name))

		return err == nil && strings.Contains(string(data), text)
	}
	mentions := func(name string) bool {
		data, err := os.ReadFile(filepath.Join(dir, name))

		return err == nil && pytestRequirement.Match(data)
	}
	pytest := names["pytest.ini"] || names["conftest.py"] ||
		contains("pyproject.toml", "[tool.pytest") || contains("setup.cfg", "[tool:pytest]") || contains("tox.ini", "[pytest]") ||
		mentions("pyproject.toml") || slices.ContainsFunc(requirements, mentions)
	if !pytest {
		return project, true
	}

	switch {
	case names["uv.lock"]:
		project.Test = "uv run pytest"
	case names["poetry.lock"]:
		project.Test = "poetry install && poetry run pytest"
	default:
		project.Test = "python -m pytest"
	}

	return project, true
}

// requirementFiles zijn requirements.txt, requirements-dev.txt, dev-requirements.txt en dergelijke,
// gesorteerd.
func requirementFiles(names map[string]bool) []string {
	var found []string
	for name := range names {
		lower := strings.ToLower(name)
		if strings.HasSuffix(lower, ".txt") && strings.Contains(lower, "requirements") {
			found = append(found, name)
		}
	}
	slices.Sort(found)

	return found
}

func rust(_ string, names map[string]bool, _ bool) (Project, bool) {
	if !names["Cargo.toml"] {
		return Project{}, false
	}

	return Project{Ecosystem: Rust, Manifest: "Cargo.toml", Test: "cargo test"}, true
}

// withExtension zijn de namen met een van de extensies (hoofdletters tellen niet), gesorteerd.
func withExtension(names map[string]bool, extensions ...string) []string {
	var found []string
	for name := range names {
		if slices.Contains(extensions, strings.ToLower(filepath.Ext(name))) {
			found = append(found, name)
		}
	}
	slices.Sort(found)

	return found
}

// firstOf is de eerste naam uit candidates die in names staat; leeg als er geen is.
func firstOf(names map[string]bool, candidates ...string) string {
	for _, name := range candidates {
		if names[name] {
			return name
		}
	}

	return ""
}

// readJSON leest path in v; false als het bestand er niet is of geen geldige JSON bevat.
func readJSON(path string, v any) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}

	return json.Unmarshal(data, v) == nil
}
