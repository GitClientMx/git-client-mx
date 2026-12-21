package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/toolchain"
)

// Welke tests raakt deze diff? (nice 76): het dossier stelt bij de diff van een branch een lijst
// tests voor, uit twee bronnen zonder Claude. (a) De naamconventie van de taal: x.go bij x_test.go,
// x.ts bij x.spec.ts, Foo.php bij FooTest.php, a.py bij test_a.py, Cart.java bij CartTest.java, Cart.cs bij CartTests.cs. (b) Co-change uit de geschiedenis:
// testbestanden die in veel commits samen met het gewijzigde bestand voorkomen.
//
// Het is een versnelling en geen vervanging: de lijst is nooit de enige controle, en de volledige
// set tests blijft de laatste poort. Een test die niet in de lijst staat maar wél breekt, is precies
// het risico. Daarom draait "Run these" apart van de wachtrij en meldt het zelf wat het niet draaide.

// Redenen waarom een test in de lijst staat.
const (
	// TestReasonChanged is: het testbestand zit zelf in de diff.
	TestReasonChanged = "changed"
	// TestReasonName is: de naam hoort bij een gewijzigd bestand (x.go bij x_test.go).
	TestReasonName = "name"
	// TestReasonCoChange is: de test veranderde in veel commits samen met een gewijzigd bestand.
	TestReasonCoChange = "co-change"
	// TestReasonLineChange is: de test veranderde in commits die dezelfde regels raakten als de branch, niet alleen hetzelfde bestand.
	// Dat is sterker bewijs dan TestReasonCoChange, en staat in de lijst erboven.
	TestReasonLineChange = "line-change"
)

const (
	// MaxRelatedTests is hoeveel tests de lijst hoogstens toont; de rest telt als More.
	MaxRelatedTests = 40
	// coChangeFiles is voor hoeveel gewijzigde bestanden de geschiedenis wordt doorzocht.
	coChangeFiles = 25
	// coChangeCommits is hoeveel commits per bestand worden bekeken.
	coChangeCommits = 300
	// coChangeBulk: een commit met meer bestanden is een grote opruiming en zegt niets over wat bij
	// elkaar hoort.
	coChangeBulk = 40
	// coChangeMin is hoeveel commits een test minstens samen met het bestand moet voorkomen.
	coChangeMin = 2
	// coChangePerFile is hoeveel co-change-tests één bestand hoogstens oplevert.
	coChangePerFile = 3
	// sameStemLimit: staan er meer tests met dezelfde stam buiten de map van het bestand, dan is de
	// naam te algemeen ("index") en laat de naamregel het afweten.
	sameStemLimit = 3
)

// TestReason is een reden waarom een test bij de diff hoort.
type TestReason struct {
	// Kind is een van de TestReason-constanten.
	Kind string `json:"kind"`
	// Source is het gewijzigde bestand waar de reden naar wijst; leeg bij TestReasonChanged.
	Source string `json:"source"`
	// Commits is bij co-change en line-change het aantal commits waarin test en Source (die regels) samen veranderden.
	Commits int `json:"commits"`
}

// RelatedTest is een testbestand dat bij de diff hoort, met zijn redenen.
type RelatedTest struct {
	Path    string       `json:"path"`
	Reasons []TestReason `json:"reasons"`
	// Runnable zegt of "Run these" dit bestand kan draaien: Go via zijn pakket (ook als de module in een
	// submap staat), JavaScript en TypeScript via het `test`-script van het package.json erboven (Angular,
	// Vitest of Jest), PHP met PHPUnit als composer.json in de root het vraagt, en .NET, Maven, Gradle,
	// pytest en Cargo als de root daar een eenduidig testcommando voor heeft (internal/toolchain).
	Runnable bool `json:"runnable"`
}

// RelatedTests is de lijst tests bij de diff van een branch.
type RelatedTests struct {
	Tests []RelatedTest `json:"tests"`
	// More is hoeveel tests er boven MaxRelatedTests nog waren.
	More int `json:"more"`
	// Command is wat "Run these" zou draaien; leeg als er niets te draaien valt.
	Command string `json:"command"`
	// Unrunnable is hoeveel tests niet in Command zitten.
	Unrunnable int `json:"unrunnable"`
	// goCommand is het deel van Command met alleen de Go-tests: wat de snelle ronde van de wachtrij draait (queue_quick_round.go).
	// Niet voor de frontend.
	goCommand string
}

// RelatedTestRun is de uitslag van "Run these".
type RelatedTestRun struct {
	Command    string `json:"command"`
	ExitCode   int    `json:"exitCode"`
	Passed     bool   `json:"passed"`
	TimedOut   bool   `json:"timedOut"`
	DurationMs int64  `json:"durationMs"`
	Output     string `json:"output"`
	// Unrunnable is hoeveel tests uit de lijst niet gedraaid zijn.
	Unrunnable int `json:"unrunnable"`
}

// RelatedTests stelt voor de diff van de worktree op worktree een lijst tests voor, met per test
// de reden. Zie ook RunRelatedTests.
func (s *DossierService) RelatedTests(ctx context.Context, root, worktree string) (RelatedTests, error) {
	dossier, err := s.Dossier(ctx, root, worktree)
	if err != nil {
		return RelatedTests{}, err
	}

	return s.relatedTests(ctx, root, dossier)
}

// RunRelatedTests draait de tests uit RelatedTests die betrouwbaar te draaien zijn: de Go-tests met `go test`
// over hun pakketten, de JavaScript-tests met `npm test`, de PHP-tests met PHPUnit en die van .NET, Maven, Gradle,
// pytest en Cargo met een filter op hun klassen of bestanden, in de worktree zelf. Dat is de snelle ronde. Het draait niet
// via de wachtrij en op de proef-merge, en komt niet in de uitslag van de wachtrij: de volledige
// ronde van de wachtrij blijft de laatste poort.
func (s *DossierService) RunRelatedTests(ctx context.Context, root, worktree string) (RelatedTestRun, error) {
	if s.queue == nil || s.queue.run == nil {
		return RelatedTestRun{}, &Error{Code: CodeUnsupported, Detail: "running tests is not available here"}
	}
	dossier, err := s.Dossier(ctx, root, worktree)
	if err != nil {
		return RelatedTestRun{}, err
	}
	related, err := s.relatedTests(ctx, root, dossier)
	if err != nil {
		return RelatedTestRun{}, err
	}
	if related.Command == "" {
		return RelatedTestRun{}, invalidArgument("none of the related tests can be run from here")
	}

	out := &tailWriter{limit: maxTestOutput}
	runCtx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()

	start := time.Now()
	code, err := s.queue.run(runCtx, dossier.Path, related.Command, out)
	run := RelatedTestRun{
		Command:    related.Command,
		ExitCode:   code,
		DurationMs: time.Since(start).Milliseconds(),
		TimedOut:   errors.Is(runCtx.Err(), context.DeadlineExceeded),
		Passed:     err == nil && code == 0,
		Unrunnable: related.Unrunnable,
	}
	if err != nil && !run.TimedOut {
		fmt.Fprintf(out, "\n%s\n", err)
	}
	if run.TimedOut {
		fmt.Fprintf(out, "\nStopped after %s.\n", testTimeout)
	}
	run.Output = out.String()

	return run, nil
}

func (s *DossierService) relatedTests(ctx context.Context, root string, dossier MergeDossier) (RelatedTests, error) {
	runner := s.workspace.git
	files, err := runner.RangeFiles(ctx, root, dossier.BaseCommit, dossier.Head)
	if err != nil {
		return RelatedTests{}, toError(err)
	}
	listing, err := runner.Read(ctx, root, "ls-tree", "-r", "--name-only", "-z", dossier.Head)
	if err != nil {
		return RelatedTests{}, toError(err)
	}
	tree := strings.Split(strings.TrimRight(string(listing), "\x00"), "\x00")

	var sources []string
	var changed []string
	for _, file := range files {
		switch {
		case file.Change == git.ChangeDeleted:
		case isTestFile(file.Path):
			changed = append(changed, file.Path)
		case hasTestLanguage(file.Path):
			sources = append(sources, file.Path)
		}
	}

	found := newTestFinder(tree)
	found.read = func(file string) []byte {
		out, err := runner.Read(ctx, root, "show", dossier.Head+":"+file)
		if err != nil {
			return nil
		}

		return out
	}
	for _, test := range changed {
		found.add(test, TestReason{Kind: TestReasonChanged})
	}
	for _, source := range sources {
		for _, test := range namedTests(source, tree) {
			found.add(test, TestReason{Kind: TestReasonName, Source: source})
		}
	}
	// De geschiedenis loopt vanaf de basis: de commits van de branch zelf zeggen niets over wat
	// bij elkaar hoort.
	for _, source := range sources[:min(len(sources), coChangeFiles)] {
		// Eerst per regel: de commits die dezelfde regels raakten als de branch. Wat daar al uitkomt, hoeft niet nog eens als
		// co-change van het hele bestand.
		byLines := map[string]bool{}
		for _, hit := range s.lineCoChange(ctx, root, dossier.BaseCommit, dossier.Head, source, found.exists) {
			byLines[hit.test] = true
			found.add(hit.test, TestReason{Kind: TestReasonLineChange, Source: source, Commits: hit.commits})
		}
		for _, hit := range s.coChange(ctx, root, dossier.BaseCommit, source, found.exists) {
			if !byLines[hit.test] {
				found.add(hit.test, TestReason{Kind: TestReasonCoChange, Source: source, Commits: hit.commits})
			}
		}
	}

	return found.result(), nil
}

// quickCommand is de opdracht voor de snelle ronde van de wachtrij: de Go-tests die bij de wijziging van head tegenover base horen,
// zoals RelatedTests ze kiest. Leeg als er geen zijn, of als er iets niet te lezen was: dan draait de wachtrij alleen de volledige
// ronde.
func (s *DossierService) quickCommand(ctx context.Context, root, base, head string) string {
	mergeBase, err := s.workspace.git.MergeBase(ctx, root, base, head)
	if err != nil {
		return ""
	}
	related, err := s.relatedTests(ctx, root, MergeDossier{BaseCommit: mergeBase, Head: head})
	if err != nil {
		return ""
	}

	return related.goCommand
}

// hasTestLanguage zegt of we de tests van dit bestand kunnen vinden: de talen van isTestFile.
func hasTestLanguage(file string) bool {
	switch ext := path.Ext(file); {
	case ext == ".go", ext == ".php", ext == ".py", ext == ".rs", slices.Contains(scriptExts, ext), slices.Contains(classTestExts, ext):
		return true
	}

	return false
}

// testFinder verzamelt de tests met hun redenen.
type testFinder struct {
	paths map[string]bool
	tests map[string]*RelatedTest
	order []string
	// read geeft de inhoud van een bestand op de tip van de branch (voor package.json en composer.json); nil of
	// een lege uitkomst betekent: niet te lezen.
	read func(file string) []byte
	// scripts en composers onthouden per map wat er in het package.json of composer.json staat.
	scripts   map[string]string
	composers map[string]bool
	// projects zijn de ecosystemen in de root met hun testcommando, voor de talen die toolchain draait; pas gelezen als
	// een test ze nodig heeft (loaded).
	projects []toolchain.Project
	loaded   bool
	windows  bool
}

func newTestFinder(tree []string) *testFinder {
	paths := make(map[string]bool, len(tree))
	for _, p := range tree {
		paths[p] = true
	}

	return &testFinder{
		paths: paths, tests: map[string]*RelatedTest{}, scripts: map[string]string{}, composers: map[string]bool{},
		windows: runtime.GOOS == "windows",
	}
}

func (f *testFinder) exists(test string) bool { return f.paths[test] }

func (f *testFinder) add(test string, reason TestReason) {
	entry, ok := f.tests[test]
	if !ok {
		_, pkg := goTestPackage(test, f.paths)
		_, _, script := f.scriptTest(test)
		entry = &RelatedTest{Path: test, Reasons: []TestReason{}, Runnable: pkg != "" || script != "" || f.phpTest(test) || f.project(test) >= 0}
		f.tests[test] = entry
		f.order = append(f.order, test)
	}
	for _, have := range entry.Reasons {
		if have.Kind == reason.Kind && have.Source == reason.Source {
			return
		}
	}
	entry.Reasons = append(entry.Reasons, reason)
}

// strength ordent de tests: eerst wat zelf veranderde, dan een naam, dan co-change met de meeste
// commits.
func strength(test *RelatedTest) int {
	best := 0
	for _, reason := range test.Reasons {
		switch reason.Kind {
		case TestReasonChanged:
			best = max(best, 1<<20)
		case TestReasonName:
			best = max(best, 1<<10)
		case TestReasonLineChange:
			// Boven elke co-change (hoogstens coChangeCommits), onder een naam.
			best = max(best, 1<<9+reason.Commits)
		default:
			best = max(best, reason.Commits)
		}
	}

	return best
}

func (f *testFinder) result() RelatedTests {
	list := make([]*RelatedTest, 0, len(f.order))
	for _, p := range f.order {
		list = append(list, f.tests[p])
	}
	sort.SliceStable(list, func(i, j int) bool { return strength(list[i]) > strength(list[j]) })

	result := RelatedTests{Tests: []RelatedTest{}}
	// De pakketten per module: elke module krijgt zijn eigen `go test`, want go draait per module. De
	// JavaScript-tests staan per package.json-map, de PHP-tests per bestand.
	packages := map[string][]string{}
	scripts := map[string][]string{}
	byProject := map[int][]string{}
	var php []string
	for _, test := range list {
		if !test.Runnable {
			result.Unrunnable++

			continue
		}
		if module, pkg := goTestPackage(test.Path, f.paths); pkg != "" {
			if !slices.Contains(packages[module], pkg) {
				packages[module] = append(packages[module], pkg)
			}

			continue
		}
		if dir, rel, script := f.scriptTest(test.Path); script != "" {
			scripts[dir] = append(scripts[dir], rel)

			continue
		}
		if f.phpTest(test.Path) {
			php = append(php, test.Path)

			continue
		}
		index := f.project(test.Path)
		byProject[index] = append(byProject[index], test.Path)
	}

	commands := []string{}
	if command := goTestCommand(packages); command != "" {
		commands = append(commands, command)
		result.goCommand = command
	}
	dirs := make([]string, 0, len(scripts))
	for dir := range scripts {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		commands = append(commands, scriptTestCommand(dir, f.scripts[dir], scripts[dir]))
	}
	commands = append(commands, phpTestCommands(php)...)
	for index, project := range f.projects {
		if command := project.RunTests(byProject[index]); command != "" {
			commands = append(commands, command)
		}
	}
	result.Command = strings.Join(commands, " && ")

	if len(list) > MaxRelatedTests {
		result.More = len(list) - MaxRelatedTests
		list = list[:MaxRelatedTests]
	}
	for _, test := range list {
		result.Tests = append(result.Tests, *test)
	}

	return result
}

// safeGoDir zijn de tekens die zonder aanhalingstekens veilig door elke shell gaan.
var safeGoDir = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*$`)

// goTestDir is het pakket van een Go-test als argument van `go test` ("./internal/x", of "." in de
// root); leeg als dat niet betrouwbaar kan: geen Go-test, geen go.mod in de root (een module in een
// submap heeft een andere werkmap nodig), of een pad met vreemde tekens.
func goTestDir(test string, paths map[string]bool) string {
	if !isGoTest(test) || !paths["go.mod"] {
		return ""
	}
	dir := path.Dir(test)
	if dir == "." {
		return "."
	}
	if !safeGoDir.MatchString(dir) || strings.Contains(dir, "..") {
		return ""
	}

	return "./" + dir
}

// goTestPackage zegt bij een Go-test in welke module hij zit en welk pakket dat is, als argument van
// `go test`: module is de map van de dichtstbijzijnde go.mod ("." voor de root), pkg het pakket
// daarin ("." of "./sub"). Beide zijn leeg als dat niet betrouwbaar kan: geen Go-test, geen go.mod
// boven de test, of een pad met vreemde tekens.
func goTestPackage(test string, paths map[string]bool) (module, pkg string) {
	if !isGoTest(test) {
		return "", ""
	}

	dir := path.Dir(test)
	for module = dir; ; module = path.Dir(module) {
		if paths[path.Join(module, "go.mod")] {
			break
		}
		if module == "." {
			return "", ""
		}
	}

	// Het pakket is de map van de test, gezien vanuit de module.
	rel := dir
	if module != "." {
		rel = strings.TrimPrefix(strings.TrimPrefix(dir, module), "/")
	}
	pkg = "."
	if rel != "." && rel != "" {
		pkg = "./" + rel
	}
	for _, part := range []string{module, pkg} {
		if part != "." && (!safeGoDir.MatchString(strings.TrimPrefix(part, "./")) || strings.Contains(part, "..")) {
			return "", ""
		}
	}

	return module, pkg
}

// scriptTest zegt of een JavaScript- of TypeScript-test via `npm test` te draaien is: dir is de map van het
// package.json erboven ("." voor de root), rel het pad van de test daarin, en script het `test`-script. Alle drie
// zijn leeg als dat niet betrouwbaar kan: geen test in een script-taal, geen package.json erboven, geen
// `test`-script dat we kennen (zie scriptTestKind), of een pad met vreemde tekens.
func (f *testFinder) scriptTest(test string) (dir, rel, script string) {
	if !isTestFile(test) || !isScript(test) {
		return "", "", ""
	}

	for dir = path.Dir(test); ; dir = path.Dir(dir) {
		if f.paths[path.Join(dir, "package.json")] {
			break
		}
		if dir == "." {
			return "", "", ""
		}
	}

	script, ok := f.scripts[dir]
	if !ok {
		var manifest struct {
			Scripts map[string]string `json:"scripts"`
		}
		if f.read != nil {
			_ = json.Unmarshal(f.read(path.Join(dir, "package.json")), &manifest)
		}
		script = manifest.Scripts["test"]
		f.scripts[dir] = script
	}
	if scriptTestKind(script) == "" {
		return "", "", ""
	}

	rel = path.Clean(strings.TrimPrefix(strings.TrimPrefix(test, dir), "/"))
	for _, part := range []string{dir, rel} {
		if part != "." && (!safeGoDir.MatchString(part) || strings.Contains(part, "..")) {
			return "", "", ""
		}
	}

	return dir, rel, script
}

// scriptTestKind herkent de testrunner in het `test`-script van een package.json: "angular" (`ng test`), "vitest"
// of "jest". Alles anders, ook een script dat alleen iets meldt, is leeg: dan weten we niet hoe één bestand
// gedraaid wordt.
func scriptTestKind(script string) string {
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

// scriptTestCommand is de opdracht die de tests in één package.json-map draait: het eigen `test`-script, met de
// bestanden erachter. `npm --prefix <map> test` draait in die map en blijft dus ook in een submap goed werken, in
// elke shell en zonder `cd`. Een script dat op de kijkstand staat (`vitest`, `ng test`) krijgt het argument dat hem
// eenmalig laat draaien.
func scriptTestCommand(dir, script string, files []string) string {
	sort.Strings(files)

	prefix := "npm test --"
	if dir != "." {
		prefix = "npm --prefix " + dir + " test --"
	}

	switch scriptTestKind(script) {
	case "angular":
		args := []string{"--watch=false"}
		for _, file := range files {
			args = append(args, "--include", file)
		}

		return prefix + " " + strings.Join(args, " ")
	case "vitest":
		if !strings.Contains(script, "vitest run") && !strings.Contains(script, "--run") {
			files = append([]string{"run"}, files...)
		}
	}

	return prefix + " " + strings.Join(files, " ")
}

// phpTest zegt of een PHP-test met PHPUnit te draaien is: composer.json in de root vraagt phpunit/phpunit, en het
// pad heeft geen vreemde tekens. Een composer.json in een submap telt niet mee: PHPUnit zoekt zijn configuratie
// vanuit de werkmap, en een opdracht zonder `cd` kan die niet verzetten.
func (f *testFinder) phpTest(test string) bool {
	if !isTestFile(test) || path.Ext(test) != ".php" || !f.paths["composer.json"] || !safeGoDir.MatchString(test) || strings.Contains(test, "..") {
		return false
	}

	have, ok := f.composers["."]
	if !ok {
		var manifest struct {
			Require    map[string]string `json:"require"`
			RequireDev map[string]string `json:"require-dev"`
		}
		if f.read != nil {
			_ = json.Unmarshal(f.read("composer.json"), &manifest)
		}
		_, inRequire := manifest.Require["phpunit/phpunit"]
		_, inDev := manifest.RequireDev["phpunit/phpunit"]
		have = inRequire || inDev
		f.composers["."] = have
	}

	return have
}

// phpTestCommands geeft per PHP-test een `php vendor/bin/phpunit <bestand>`: PHPUnit draait één pad per aanroep.
// `php` en een pad met / werken ook in cmd.exe, waar `vendor/bin/phpunit` zelf een schakelaar zou lijken.
func phpTestCommands(tests []string) []string {
	sorted := slices.Clone(tests)
	sort.Strings(sorted)

	commands := make([]string, 0, len(sorted))
	for _, test := range sorted {
		commands = append(commands, "php vendor/bin/phpunit "+test)
	}

	return commands
}

// project is de index in f.projects van het ecosysteem dat test kan draaien, of -1. Go, JavaScript en PHP vallen hier
// buiten: die kiest de finder zelf, per module of package.json.
func (f *testFinder) project(test string) int {
	if !isTestFile(test) || isGo(test) || isScript(test) || path.Ext(test) == ".php" {
		return -1
	}
	if !f.loaded {
		f.loaded = true
		names := map[string]bool{}
		for p := range f.paths {
			if !strings.Contains(p, "/") {
				names[p] = true
			}
		}
		read := f.read
		if read == nil {
			read = func(string) []byte { return nil }
		}
		f.projects = toolchain.DetectFiles(toolchain.Files{Names: names, Read: read}, f.windows)
	}

	return slices.IndexFunc(f.projects, func(project toolchain.Project) bool { return project.Runs(test) })
}

// goTestCommand is de opdracht die de pakketten per module draait: de root-module met `go test`, elke
// andere met `go -C <map> test`, zodat de opdracht in dezelfde werkmap draait (en in elke shell, ook
// cmd.exe) zonder `cd`. De modules staan achter elkaar met &&: de eerste fout stopt de snelle ronde. Leeg
// als er niets te draaien valt.
func goTestCommand(packages map[string][]string) string {
	modules := make([]string, 0, len(packages))
	for module := range packages {
		modules = append(modules, module)
	}
	// De root eerst, dan op naam: dezelfde lijst geeft altijd dezelfde opdracht.
	sort.Slice(modules, func(i, j int) bool {
		if (modules[i] == ".") != (modules[j] == ".") {
			return modules[i] == "."
		}

		return modules[i] < modules[j]
	})

	commands := make([]string, 0, len(modules))
	for _, module := range modules {
		pkgs := slices.Clone(packages[module])
		sort.Strings(pkgs)

		prefix := "go test "
		if module != "." {
			prefix = "go -C " + module + " test "
		}
		commands = append(commands, prefix+strings.Join(pkgs, " "))
	}

	return strings.Join(commands, " && ")
}

// testStem is de stam van het bronbestand waar een testbestand bij hoort ("lex" voor lex_test.go,
// lex.spec.ts, LexTest.php, test_lex.py, LexTests.cs, LexTest.java en tests/lex.rs).
func testStem(test string) string {
	base := path.Base(test)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)

	switch ext {
	case ".go":
		return strings.TrimSuffix(stem, "_test")
	case ".php":
		return strings.TrimSuffix(stem, "Test")
	case ".py":
		return strings.TrimSuffix(strings.TrimPrefix(stem, "test_"), "_test")
	case ".rs":
		return stem
	}
	if slices.Contains(classTestExts, ext) {
		return classTestStem(stem)
	}

	return strings.TrimSuffix(strings.TrimSuffix(stem, ".spec"), ".test")
}

// sameLanguage zegt of twee bestanden bij dezelfde taal horen: dezelfde extensie, of beide
// JavaScript of TypeScript.
func sameLanguage(a, b string) bool {
	extA, extB := path.Ext(a), path.Ext(b)

	return extA == extB || (slices.Contains(scriptExts, extA) && slices.Contains(scriptExts, extB))
}

// namedTests zijn de tests in tree die bij source horen om hun naam. Eerst die in dezelfde map;
// alleen als die er niet zijn, die elders met dezelfde stam (tests/Foo.php-spiegels), en dan niet
// meer dan sameStemLimit: een stam als "index" past op te veel.
func namedTests(source string, tree []string) []string {
	stem := strings.TrimSuffix(path.Base(source), path.Ext(source))
	dir := path.Dir(source)

	var near, far []string
	for _, candidate := range tree {
		if !isTestFile(candidate) || !sameLanguage(source, candidate) || testStem(candidate) != stem {
			continue
		}
		if path.Dir(candidate) == dir || (inDirOf(candidate, "__tests__") && path.Dir(path.Dir(candidate)) == dir) {
			near = append(near, candidate)
		} else {
			far = append(far, candidate)
		}
	}
	if len(near) > 0 {
		return near
	}
	if len(far) <= sameStemLimit && !isGo(source) {
		return far
	}

	return nil
}

// inDirOf zegt of file direct in een map met de naam dir ligt.
func inDirOf(file, dir string) bool { return path.Base(path.Dir(file)) == dir }

type coChangeHit struct {
	test    string
	commits int
}

// coChange zoekt de tests die in de geschiedenis van source (tot en met rev) in minstens
// coChangeMin commits samen met source veranderden, en nu nog bestaan; de meeste commits eerst.
// Een fout laat het resultaat leeg: de lijst hoort er niet door te falen.
func (s *DossierService) coChange(ctx context.Context, root, rev, source string, exists func(string) bool) []coChangeHit {
	// Eerst de commits die source raakten, dan alle bestanden van die commits: met een pad achter
	// `log --name-only` toont git alleen dat pad.
	hashes, err := s.workspace.git.Read(ctx, root, "log", "-n", fmt.Sprint(coChangeCommits), "--no-merges", "--format=%H", rev, "--", source)
	if err != nil || len(bytes.TrimSpace(hashes)) == 0 {
		return nil
	}

	return s.coChangeTests(ctx, root, hashes, source, exists)
}

// lineCoChange zoekt de tests die veranderden in commits die dezelfde regels van source raakten als de branch (base tot head), in
// minstens coChangeMin commits, en nu nog bestaan; de meeste commits eerst. Dat is `git log -L` over de regels van base die de
// branch veranderde of verving. Is source nieuw, hernoemd of alleen uitgebreid, dan zijn er geen oude regels en is de uitkomst leeg;
// coChange doet dan nog zijn werk. Een fout laat het resultaat leeg.
func (s *DossierService) lineCoChange(ctx context.Context, root, base, head, source string, exists func(string) bool) []coChangeHit {
	runner := s.workspace.git

	ranges, err := runner.ChangedRanges(ctx, root, base, head, source)
	if err != nil || len(ranges) == 0 {
		return nil
	}
	hashes, err := runner.LineLogHashes(ctx, root, source, base, ranges, coChangeCommits)
	if err != nil || len(hashes) == 0 {
		return nil
	}

	return s.coChangeTests(ctx, root, []byte(strings.Join(hashes, "\n")+"\n"), source, exists)
}

// coChangeTests telt de testbestanden in de commits van hashes (één hash per regel): wat in minstens coChangeMin commits samen met
// source veranderde en nog bestaat. Een commit met meer dan coChangeBulk bestanden is een opruiming en telt niet mee.
func (s *DossierService) coChangeTests(ctx context.Context, root string, hashes []byte, source string, exists func(string) bool) []coChangeHit {
	out, err := s.workspace.git.RunInput(ctx, root, hashes, "log", "--no-walk=unsorted", "--stdin", "--name-only", "-z", "--format=%x01")
	if err != nil {
		return nil
	}

	counts := map[string]int{}
	for _, commit := range bytes.Split(out, []byte{1}) {
		var names []string
		for _, name := range strings.Split(string(commit), "\x00") {
			if name = strings.Trim(name, "\n"); name != "" {
				names = append(names, name)
			}
		}
		if len(names) > coChangeBulk {
			continue
		}
		for _, name := range names {
			if isTestFile(name) && name != source {
				counts[name]++
			}
		}
	}

	var hits []coChangeHit
	for test, n := range counts {
		if n >= coChangeMin && exists(test) {
			hits = append(hits, coChangeHit{test: test, commits: n})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].commits != hits[j].commits {
			return hits[i].commits > hits[j].commits
		}

		return hits[i].test < hits[j].test
	})
	if len(hits) > coChangePerFile {
		hits = hits[:coChangePerFile]
	}

	return hits
}

// TestsForFile geeft de tests die bij één bestand van de repository horen, voor het Get it back-dossier: wat raakt het
// bestand dat je terugzet. Alleen op naam (zoals `namedTests`), zonder de geschiedenis te doorzoeken: dat blijft snel, en het
// zegt eerlijk welke tests er naast het bestand staan, niet welke het ooit samen veranderden. Is het bestand zelf een test, dan
// is dat de enige uitkomst. Een bestand in een taal waarvan we de tests niet kennen, geeft een lege lijst.
func (s *DossierService) TestsForFile(ctx context.Context, root, file string) (RelatedTests, error) {
	if err := s.workspace.require(root); err != nil {
		return RelatedTests{}, err
	}
	if err := validPath(file); err != nil {
		return RelatedTests{}, err
	}

	runner := s.workspace.git
	listing, err := runner.Read(ctx, root, "ls-tree", "-r", "--name-only", "-z", "HEAD")
	if err != nil {
		return RelatedTests{}, toError(err)
	}
	tree := strings.Split(strings.TrimRight(string(listing), "\x00"), "\x00")

	found := newTestFinder(tree)
	switch {
	case isTestFile(file):
		found.add(file, TestReason{Kind: TestReasonChanged})
	case hasTestLanguage(file):
		for _, test := range namedTests(file, tree) {
			found.add(test, TestReason{Kind: TestReasonName, Source: file})
		}
	}

	return found.result(), nil
}
