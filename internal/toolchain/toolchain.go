// Package toolchain herkent in een map welke ecosystemen een project gebruikt (PHP, Node, Go, .NET,
// Maven, Gradle, Python, Rust) en hoe je daar de tests draait. Het leest alleen bestanden in de map
// zelf, nooit in submappen, en draait niets: wat het geeft is een voorstel dat de gebruiker ziet
// voordat het ergens draait. Zo blijft de kennis per taal op één plek, voor elke functie die tests
// moet vinden of draaien.
package toolchain

import (
	"bytes"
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

// Files is wat Detect van een map ziet: de namen van de bestanden in de map zelf en hun inhoud. Zo
// kan de map op schijf staan of in een commit.
type Files struct {
	// Names zijn de gewone bestanden in de map, zonder submappen.
	Names map[string]bool
	// Read geeft de inhoud van een bestand uit Names; nil als het niet te lezen is.
	Read func(name string) []byte
}

// Dir zijn de bestanden van een map op schijf; leeg als de map niet te lezen is.
func Dir(dir string) Files {
	names := map[string]bool{}
	if list, err := os.ReadDir(dir); err == nil {
		for _, entry := range list {
			if !entry.IsDir() {
				names[entry.Name()] = true
			}
		}
	}

	return Files{Names: names, Read: func(name string) []byte {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil
		}

		return data
	}}
}

// Detect geeft de ecosystemen in de map dir op schijf. Zie DetectFiles.
func Detect(dir string, windows bool) []Project {
	return DetectFiles(Dir(dir), windows)
}

// DetectFiles geeft de ecosystemen in files, in de volgorde van de constanten. Op Windows draait een
// commando in cmd.exe, en daar is een "/" in een programmapad een optie en ./ onbekend: daarom
// schrijft windows de wrappers en paden anders.
func DetectFiles(files Files, windows bool) []Project {
	if files.Read == nil {
		files.Read = func(string) []byte { return nil }
	}
	var found []Project
	for _, detect := range []func(Files, bool) (Project, bool){php, node, golang, dotnet, maven, gradle, python, rust} {
		if project, ok := detect(files, windows); ok {
			found = append(found, project)
		}
	}

	return found
}

// php: het test-script van Composer als dat er is, anders Pest of PHPUnit uit vendor.
func php(files Files, windows bool) (Project, bool) {
	if !files.Names["composer.json"] {
		return Project{}, false
	}
	project := Project{Ecosystem: PHP, Manifest: "composer.json"}
	var composer map[string]json.RawMessage
	if json.Unmarshal(files.Read("composer.json"), &composer) != nil {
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
	case requires("phpunit/phpunit") || files.Names["phpunit.xml"] || files.Names["phpunit.xml.dist"]:
		project.Test = "composer install && " + bin("phpunit")
	}

	return project, true
}

// node: installeren met de package manager van de lockfile, dan het test-script. Met CI=true
// installeren pnpm en Yarn al strikt volgens de lockfile; npm doet dat met npm ci.
func node(files Files, _ bool) (Project, bool) {
	if !files.Names["package.json"] {
		return Project{}, false
	}
	project := Project{Ecosystem: Node, Manifest: "package.json"}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	// npm init zet er een test-script in dat alleen faalt: dat telt niet als tests.
	if json.Unmarshal(files.Read("package.json"), &pkg) != nil || pkg.Scripts["test"] == "" || strings.Contains(pkg.Scripts["test"], "no test specified") {
		return project, true
	}

	switch {
	case files.Names["pnpm-lock.yaml"]:
		project.Test = "pnpm install && pnpm test"
	case files.Names["yarn.lock"]:
		project.Test = "yarn install && yarn test"
	case files.Names["package-lock.json"], files.Names["npm-shrinkwrap.json"]:
		project.Test = "npm ci && npm test"
	default:
		project.Test = "npm install && npm test"
	}

	return project, true
}

// cleanInstall is de stap van npm die node_modules eerst helemaal weghaalt; de andere package managers werken bij.
const cleanInstall = "npm ci && "

// KeepInstalled is command voor een map waar iemand in werkt: zonder npm ci vooraan als node_modules er al staat. Een
// draaiende app en de agent gebruiken die map ook. In een schone map blijft command zoals het is.
func KeepInstalled(command, dir string) string {
	rest, found := strings.CutPrefix(strings.TrimSpace(command), cleanInstall)
	if !found {
		return command
	}
	if info, err := os.Stat(filepath.Join(dir, "node_modules")); err != nil || !info.IsDir() {
		return command
	}

	return strings.TrimSpace(rest)
}

func golang(files Files, _ bool) (Project, bool) {
	if !files.Names["go.mod"] {
		return Project{}, false
	}

	return Project{Ecosystem: Go, Manifest: "go.mod", Test: "go test ./..."}, true
}

// dotnet: `dotnet test` zoekt zelf de ene solution of het ene project in de map. Staan er meer,
// dan weigert het; dan is het commando leeg en kiest de gebruiker.
func dotnet(files Files, _ bool) (Project, bool) {
	solutions := withExtension(files.Names, ".sln", ".slnx")
	projects := withExtension(files.Names, ".csproj", ".fsproj", ".vbproj")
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
func maven(files Files, windows bool) (Project, bool) {
	if !files.Names["pom.xml"] {
		return Project{}, false
	}

	return Project{Ecosystem: Maven, Manifest: "pom.xml", Test: wrapper(files.Names, windows, "mvnw", "mvn") + " test"}, true
}

func gradle(files Files, windows bool) (Project, bool) {
	manifest := firstOf(files.Names, "build.gradle.kts", "build.gradle", "settings.gradle.kts", "settings.gradle")
	if manifest == "" {
		return Project{}, false
	}

	return Project{Ecosystem: Gradle, Manifest: manifest, Test: wrapper(files.Names, windows, "gradlew", "gradle") + " test"}, true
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
func python(files Files, _ bool) (Project, bool) {
	requirements := requirementFiles(files.Names)
	manifest := firstOf(files.Names, "pyproject.toml", "setup.cfg", "setup.py", "pytest.ini", "tox.ini")
	if manifest == "" && len(requirements) > 0 {
		manifest = requirements[0]
	}
	if manifest == "" {
		return Project{}, false
	}
	project := Project{Ecosystem: Python, Manifest: manifest}

	contains := func(name, text string) bool {
		return files.Names[name] && bytes.Contains(files.Read(name), []byte(text))
	}
	mentions := func(name string) bool {
		return files.Names[name] && pytestRequirement.Match(files.Read(name))
	}
	pytest := files.Names["pytest.ini"] || files.Names["conftest.py"] ||
		contains("pyproject.toml", "[tool.pytest") || contains("setup.cfg", "[tool:pytest]") || contains("tox.ini", "[pytest]") ||
		mentions("pyproject.toml") || slices.ContainsFunc(requirements, mentions)
	if !pytest {
		return project, true
	}

	switch {
	case files.Names["uv.lock"]:
		project.Test = "uv run pytest"
	case files.Names["poetry.lock"]:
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

func rust(files Files, _ bool) (Project, bool) {
	if !files.Names["Cargo.toml"] {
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
