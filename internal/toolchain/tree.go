package toolchain

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Tests kiezen en draaien in een hele repository, niet alleen in de hoofdmap: Go per module, JavaScript per package.json en PHP
// met PHPUnit; de andere ecosystemen via Project.RunTests (run.go). Elk commando draait in de hoofdmap van de repository, zonder
// `cd`, in elke shell (ook cmd.exe).

// ScriptExtensions zijn de extensies van JavaScript, TypeScript en de componentbestanden die daarbij horen.
var ScriptExtensions = []string{".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".vue", ".svelte"}

// maxFreshCommand is hoe lang het commando van RunFresh mag zijn: cmd.exe neemt hoogstens 8191 tekens aan.
const maxFreshCommand = 7000

// Tree is een repository op één commit of op schijf: alle paden vanaf de hoofdmap, met /, en de inhoud van een bestand.
type Tree struct {
	paths   map[string]bool
	read    func(file string) []byte
	windows bool

	// contents onthoudt wat er gelezen is: voor een commit kost elke keer een git-proces.
	contents map[string][]byte
	projects []Project
	detected bool
}

// NewTree maakt een Tree. read geeft nil voor een bestand dat niet te lezen is, en mag zelf nil zijn. windows is zoals bij
// DetectFiles.
func NewTree(paths []string, read func(file string) []byte, windows bool) *Tree {
	set := make(map[string]bool, len(paths))
	for _, p := range paths {
		set[p] = true
	}

	return &Tree{paths: set, read: read, windows: windows, contents: map[string][]byte{}}
}

// Has zegt of file bestaat.
func (t *Tree) Has(file string) bool { return t.paths[file] }

func (t *Tree) content(file string) []byte {
	if t.read == nil || !t.paths[file] {
		return nil
	}
	data, ok := t.contents[file]
	if !ok {
		data = t.read(file)
		t.contents[file] = data
	}

	return data
}

// selection is een stel tests, verdeeld over wie ze draait.
type selection struct {
	// packages zijn de Go-pakketten per module; scripts de JavaScript-tests per map met een package.json.
	packages map[string][]string
	scripts  map[string][]string
	php      []string
	// projects zijn de tests per index in Tree.projects.
	projects map[int][]string
}

// Runs zegt of RunTests het testbestand test kan draaien. De aanroeper herkende het al als test.
func (t *Tree) Runs(test string) bool {
	if _, pkg := t.GoPackage(test); pkg != "" {
		return true
	}
	if _, _, script := t.Script(test); script != "" {
		return true
	}

	return t.PHPUnit(test) || t.project(test) >= 0
}

func (t *Tree) selectTests(tests []string) selection {
	s := selection{packages: map[string][]string{}, scripts: map[string][]string{}, projects: map[int][]string{}}
	for _, test := range tests {
		if module, pkg := t.GoPackage(test); pkg != "" {
			if !slices.Contains(s.packages[module], pkg) {
				s.packages[module] = append(s.packages[module], pkg)
			}
		} else if dir, rel, script := t.Script(test); script != "" {
			s.scripts[dir] = append(s.scripts[dir], rel)
		} else if t.PHPUnit(test) {
			s.php = append(s.php, test)
		} else if index := t.project(test); index >= 0 {
			s.projects[index] = append(s.projects[index], test)
		}
	}

	return s
}

// RunTests is het commando dat alleen tests draait, waar de dependencies al staan; leeg als er geen bij zit die Runs kan.
func (t *Tree) RunTests(tests []string) string {
	s := t.selectTests(tests)

	var commands []string
	if command := goCommand(s.packages); command != "" {
		commands = append(commands, command)
	}
	for _, dir := range sortedKeys(s.scripts) {
		commands = append(commands, t.ScriptCommand(dir, s.scripts[dir]))
	}
	commands = append(commands, PHPUnitCommands(s.php)...)
	commands = append(commands, t.projectCommands(s.projects)...)

	return strings.Join(commands, " && ")
}

// RunFresh is RunTests voor een verse uitcheck: JavaScript en PHP installeren eerst hun dependencies, want zonder node_modules
// of vendor draait daar niets. De andere ecosystemen halen zelf op wat ze missen, en gaan daarom voor: ze falen sneller.
//
// Een fout van dit commando telt als een fout van de branch. Daarom laat het weg wat ook kan falen als de tests goed zijn (zie
// freshRuns), en is het leeg als het te lang wordt voor de shell.
func (t *Tree) RunFresh(tests []string) string {
	s := t.selectTests(slices.DeleteFunc(slices.Clone(tests), func(test string) bool { return !t.freshRuns(test) }))

	var commands []string
	if command := goCommand(s.packages); command != "" {
		commands = append(commands, command)
	}
	commands = append(commands, t.projectCommands(s.projects)...)
	for _, dir := range sortedKeys(s.scripts) {
		// Packages in een workspace delen één installatie.
		if install := t.nodeInstall(dir); !slices.Contains(commands, install) {
			commands = append(commands, install)
		}
		command := t.ScriptCommand(dir, s.scripts[dir])
		if _, script := t.testScript(dir); scriptKind(script) == "vitest" || scriptKind(script) == "jest" {
			// Sluit de configuratie van de runner een bestand uit, dan is dat geen falende test.
			command += " --passWithNoTests"
		}
		commands = append(commands, command)
	}
	if len(s.php) > 0 {
		commands = append(commands, "composer install")
		commands = append(commands, PHPUnitCommands(s.php)...)
	}

	command := strings.Join(commands, " && ")
	if len(command) > maxFreshCommand {
		return ""
	}

	return command
}

var (
	pytestFunction = regexp.MustCompile(`(?m)^\s*(async\s+)?def\s+test`)
	abstractClass  = regexp.MustCompile(`\babstract\s+(\w+\s+)*class\b`)
	cargoTargets   = regexp.MustCompile(`(?m)^\s*(\[\[test\]\]|autotests\s*=)`)
)

// freshRuns zegt of een fout bij het draaien van test alleen aan de test of de code kan liggen. Veel runners falen ook als een
// filter niets vindt: een hulpbestand zonder tests, een abstracte testklasse, of een project dat zijn tests anders indeelt.
func (t *Tree) freshRuns(test string) bool {
	if dir, rel, script := t.Script(test); script != "" {
		// ng test kent alleen de bestanden onder de bronmap van een project.
		_, runner := t.testScript(dir)

		return scriptKind(runner) != "angular" || strings.HasPrefix(rel, "src/") || strings.HasPrefix(rel, "projects/")
	}
	if t.PHPUnit(test) {
		return !abstractClass.Match(t.content(test))
	}
	index := t.project(test)
	if index < 0 {
		return true
	}

	switch t.projects[index].Ecosystem {
	case Python:
		return pytestFunction.Match(t.content(test))
	case Rust:
		return !cargoTargets.Match(t.content("Cargo.toml"))
	case Gradle:
		return t.gradleFinds(test)
	}

	return true
}

// gradleFinds zegt of `<project>:test --tests <klasse>` de test zeker vindt: de klasse heet als haar bestand en is niet abstract,
// het project heet als zijn map, en het is geen Android-project (daar neemt de taak test geen --tests aan).
func (t *Tree) gradleFinds(test string) bool {
	source := t.content(test)
	class := regexp.MustCompile(`\bclass\s+` + regexp.QuoteMeta(className(test)) + `\b`)
	if !class.Match(source) || abstractClass.Match(source) {
		return false
	}
	for _, settings := range []string{"settings.gradle.kts", "settings.gradle"} {
		if strings.Contains(string(t.content(settings)), "projectDir") {
			return false
		}
	}
	dir := strings.Trim(test[:strings.Index("/"+test, "/src/test/")], "/")
	for _, build := range []string{"build.gradle.kts", "build.gradle"} {
		if strings.Contains(string(t.content(path.Join(dir, build))), "android") {
			return false
		}
	}

	return true
}

// GoPackage zegt bij een Go-test in welke module hij zit en welk pakket dat is, als argument van
// `go test`: module is de map van de dichtstbijzijnde go.mod ("." voor de root), pkg het pakket
// daarin ("." of "./sub"). Beide zijn leeg als dat niet betrouwbaar kan: geen Go-test, geen go.mod
// boven de test, of een pad met vreemde tekens.
func (t *Tree) GoPackage(test string) (module, pkg string) {
	if !strings.HasSuffix(test, "_test.go") {
		return "", ""
	}
	dir := path.Dir(test)
	module, ok := t.nearest(dir, "go.mod")
	if !ok {
		return "", ""
	}

	// Het pakket is de map van de test, gezien vanuit de module.
	rel := within(module, dir)
	if !SafePath(module) || !SafePath(rel) {
		return "", ""
	}
	if rel == "." {
		return module, "."
	}

	return module, "./" + rel
}

// nearest is de dichtstbijzijnde map vanaf dir omhoog waarin een van names staat.
func (t *Tree) nearest(dir string, names ...string) (string, bool) {
	for ; ; dir = path.Dir(dir) {
		if slices.ContainsFunc(names, func(name string) bool { return t.paths[path.Join(dir, name)] }) {
			return dir, true
		}
		if dir == "." || dir == "/" {
			return "", false
		}
	}
}

// within is p gezien vanuit dir, dat er gelijk aan is of erboven ligt.
func within(dir, p string) string {
	if dir == "." {
		return p
	}
	if p == dir {
		return "."
	}

	return strings.TrimPrefix(p, dir+"/")
}

// SafePath zegt of een pad zonder aanhalingstekens in een commando mag.
func SafePath(p string) bool {
	return p == "." || (safePath.MatchString(p) && !strings.Contains(p, ".."))
}

// goCommand is de opdracht die de pakketten per module draait: de root-module met `go test`, elke
// andere met `go -C <map> test`. De modules staan achter elkaar met &&: de eerste fout stopt de ronde.
func goCommand(packages map[string][]string) string {
	var commands []string
	for _, module := range sortedKeys(packages) {
		pkgs := slices.Sorted(slices.Values(packages[module]))
		prefix := "go test "
		if module != "." {
			prefix = "go -C " + module + " test "
		}
		commands = append(commands, prefix+strings.Join(pkgs, " "))
	}

	return strings.Join(commands, " && ")
}

// sortedKeys zijn de mappen van groups op naam, de root eerst: hetzelfde stel tests geeft hetzelfde commando.
func sortedKeys(groups map[string][]string) []string {
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if (a == ".") != (b == ".") {
			if a == "." {
				return -1
			}

			return 1
		}

		return strings.Compare(a, b)
	})

	return keys
}

// Script zegt of een JavaScript- of TypeScript-test via `npm test` te draaien is: dir is de map van het
// package.json erboven ("." voor de root), rel het pad van de test daarin, en script het `test`-script. Alle drie
// zijn leeg als dat niet betrouwbaar kan: geen script-taal, geen package.json erboven, geen `test`-script dat we
// kennen (zie scriptKind), of een pad met vreemde tekens.
func (t *Tree) Script(test string) (dir, rel, script string) {
	if !slices.Contains(ScriptExtensions, path.Ext(test)) {
		return "", "", ""
	}
	dir, ok := t.nearest(path.Dir(test), "package.json")
	if !ok {
		return "", "", ""
	}
	_, script = t.testScript(dir)
	rel = within(dir, test)
	if scriptKind(script) == "" || !SafePath(dir) || !SafePath(rel) {
		return "", "", ""
	}

	return dir, rel, script
}

// npmRun vindt de scripts die een script via `npm run <naam>` aanroept.
var npmRun = regexp.MustCompile(`\bnpm run ([\w:.-]+)`)

// testScript is het script van het package.json in dir dat de unit-tests draait, met zijn naam: het `test`-script, of als dat
// alleen andere scripts aanroept (`npm run test:unit && npm run test:e2e`) het eerste daarvan met een runner die losse bestanden
// kan draaien. Leeg als er geen `test`-script is.
func (t *Tree) testScript(dir string) (name, script string) {
	var manifest struct {
		Scripts map[string]string `json:"scripts"`
	}
	if json.Unmarshal(t.content(path.Join(dir, "package.json")), &manifest) != nil {
		return "", ""
	}

	test := manifest.Scripts["test"]
	if scriptKind(test) != "" {
		return "test", test
	}
	for _, match := range npmRun.FindAllStringSubmatch(test, -1) {
		if called := manifest.Scripts[match[1]]; scriptKind(called) != "" {
			return match[1], called
		}
	}

	return "test", test
}

// scriptKind herkent de testrunner in het `test`-script van een package.json: "angular" (`ng test`), "vitest"
// of "jest". Alles anders, ook een script dat alleen iets meldt, is leeg: dan weten we niet hoe één bestand
// gedraaid wordt.
func scriptKind(script string) string {
	script = strings.TrimSpace(script)

	switch {
	case strings.HasPrefix(script, "ng test"):
		return "angular"
	case strings.Contains(script, "vitest"):
		return "vitest"
	case strings.Contains(script, "jest"):
		return "jest"
	}

	return ""
}

// ScriptCommand is de opdracht die files draait in de map dir met een package.json (zie Script).
func (t *Tree) ScriptCommand(dir string, files []string) string {
	name, script := t.testScript(dir)

	return scriptCommand(dir, name, script, files)
}

// scriptCommand draait het script name (meestal `test`), met de bestanden erachter. `npm --prefix <map> test` draait in die map
// en blijft dus ook in een submap goed werken, in elke shell en zonder `cd`. Een script dat op de kijkstand staat
// (`vitest`, `ng test`) krijgt het argument dat hem eenmalig laat draaien.
func scriptCommand(dir, name, script string, files []string) string {
	args := slices.Sorted(slices.Values(files))

	switch scriptKind(script) {
	case "angular":
		include := []string{"--watch=false"}
		for _, file := range args {
			include = append(include, "--include", file)
		}
		args = include
	case "vitest":
		if !strings.Contains(script, "vitest run") && !strings.Contains(script, "--run") {
			args = append([]string{"run"}, args...)
		}
	}

	run := " test -- "
	if name != "test" {
		run = " run " + name + " -- "
	}

	return inDir("npm", "--prefix", dir) + run + strings.Join(args, " ")
}

// nodeInstall installeert de dependencies van de package in dir, met de package manager van de lockfile zoals node in
// toolchain.go. In een workspace staat de lockfile hoger, en dan wordt daar geïnstalleerd.
func (t *Tree) nodeInstall(dir string) string {
	root, ok := t.nearest(dir, "pnpm-lock.yaml", "yarn.lock", "package-lock.json", "npm-shrinkwrap.json")
	if !ok || !SafePath(root) {
		return inDir("npm", "--prefix", dir) + " install"
	}

	switch {
	case t.paths[path.Join(root, "pnpm-lock.yaml")]:
		return inDir("pnpm", "--dir", root) + " install"
	case t.paths[path.Join(root, "yarn.lock")]:
		return inDir("yarn", "--cwd", root) + " install"
	}

	return inDir("npm", "--prefix", root) + " ci"
}

// inDir laat program in dir werken met zijn eigen vlag; in de root is die niet nodig.
func inDir(program, flag, dir string) string {
	if dir == "." {
		return program
	}

	return program + " " + flag + " " + dir
}

// PHPUnit zegt of een PHP-test met PHPUnit te draaien is: composer.json in de root vraagt phpunit/phpunit, en het
// pad heeft geen vreemde tekens. Een composer.json in een submap telt niet mee: PHPUnit zoekt zijn configuratie
// vanuit de werkmap, en een opdracht zonder `cd` kan die niet verzetten.
func (t *Tree) PHPUnit(test string) bool {
	if path.Ext(test) != ".php" || !SafePath(test) {
		return false
	}
	var composer map[string]json.RawMessage
	if json.Unmarshal(t.content("composer.json"), &composer) != nil {
		return false
	}
	for _, field := range []string{"require", "require-dev"} {
		var packages map[string]json.RawMessage
		if json.Unmarshal(composer[field], &packages) == nil && packages["phpunit/phpunit"] != nil {
			return true
		}
	}

	return false
}

// PHPUnitCommands geeft per PHP-test een `php vendor/bin/phpunit <bestand>`: PHPUnit draait één pad per aanroep.
// `php` en een pad met / werken ook in cmd.exe, waar `vendor/bin/phpunit` zelf een schakelaar zou lijken.
func PHPUnitCommands(tests []string) []string {
	commands := make([]string, 0, len(tests))
	for _, test := range slices.Sorted(slices.Values(tests)) {
		commands = append(commands, "php vendor/bin/phpunit "+test)
	}

	return commands
}

// project is de index in t.projects van het ecosysteem in de hoofdmap dat test kan draaien (Project.Runs), of -1.
func (t *Tree) project(test string) int {
	if !t.detected {
		t.detected = true
		names := map[string]bool{}
		for p := range t.paths {
			if !strings.Contains(p, "/") {
				names[p] = true
			}
		}
		t.projects = DetectFiles(Files{Names: names, Read: t.content}, t.windows)
	}

	return slices.IndexFunc(t.projects, func(project Project) bool { return project.Runs(test) })
}

func (t *Tree) projectCommands(tests map[int][]string) []string {
	var commands []string
	for index, project := range t.projects {
		if command := project.RunTests(tests[index]); command != "" {
			commands = append(commands, command)
		}
	}

	return commands
}
