package services

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"git-client-mx/internal/toolchain"
)

// Testvangnet aanleggen (roadmap 119). Wie vibe codet in een repository zonder tests, heeft niets dat zegt of het nog werkt.
// De app ziet dat (een ecosysteem van de toolchain, maar geen enkel testbestand) en biedt een agent-taak aan die een runner,
// tests voor de logica, een rooktest, één testcommando en een dekkingsrapport aanlegt.
//
// Zo'n worktree mag alleen tests, testconfiguratie en de manifesten van het bouwgereedschap veranderen: tests die de app
// eerst aanpassen, beschermen niets. De app weigert in de hook (PreToolUse) elke andere bewerking, en zet zo'n bestand bij de
// grensbestanden van de worktree, zodat de lijst en het merge-dossier het tonen. Is het echt nodig, dan vraagt de agent het
// met report_status en kan de gebruiker app-code toestaan (AllowAppCode); daarna gelden de gewone grenzen.

// De stand van een testvangnet-worktree (WorktreeInfo.SafetyNet).
const (
	// SafetyNetTests: alleen tests mogen veranderen.
	SafetyNetTests = "tests"
	// SafetyNetAllowed: de gebruiker stond ook app-code toe.
	SafetyNetAllowed = "allowed"
)

const (
	// safetyNetPattern staat als grens bij een bestand buiten de tests.
	safetyNetPattern = "safety net: tests only"
	safetyNetReason  = "this worktree lays a test safety net and only changes tests"
	// maxRustScan is hoeveel .rs-bestanden de herkenning op #[test] doorleest.
	maxRustScan = 200
)

// SafetyNetOffer zegt of de repository een testvangnet nodig heeft, met de opdracht voor de agent.
type SafetyNetOffer struct {
	// Needed: de toolchain herkent een project in de hoofdmap, en er is geen enkel testbestand.
	Needed bool `json:"needed"`
	// Ecosystems zijn de namen van de herkende ecosystemen, zoals "Go" of ".NET".
	Ecosystems []string `json:"ecosystems"`
	// Task is de opdracht voor de agent; de gebruiker kan hem nog aanpassen.
	Task string `json:"task"`
}

// SafetyNet zegt of de repository in root een testvangnet nodig heeft.
func (s *WorktreeService) SafetyNet(ctx context.Context, root string) (SafetyNetOffer, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return SafetyNetOffer{}, err
	}
	offer := SafetyNetOffer{Ecosystems: []string{}}
	projects := toolchain.Detect(main, runtime.GOOS == "windows")
	if len(projects) == 0 {
		return offer, nil
	}
	files, err := s.workspace.git.FilesUnder(ctx, main, "")
	if err != nil {
		return SafetyNetOffer{}, err
	}
	if hasTests(main, files) {
		return offer, nil
	}

	offer.Needed = true
	for _, project := range projects {
		offer.Ecosystems = append(offer.Ecosystems, ecosystemName(project.Ecosystem))
	}
	offer.Task = safetyNetTask(projects, webApp(main))

	return offer, nil
}

// hasTests is of er tussen files een testbestand staat. Rust zet unit-tests in de code zelf (#[test]); die zoekt het in
// de .rs-bestanden onder dir.
func hasTests(dir string, files []string) bool {
	if slices.ContainsFunc(files, isTestFile) {
		return true
	}
	root := os.DirFS(dir)
	scanned := 0
	for _, file := range files {
		if path.Ext(file) != ".rs" || scanned >= maxRustScan {
			continue
		}
		scanned++
		data, err := fs.ReadFile(root, file)
		if err == nil && strings.Contains(string(data), "#[test]") {
			return true
		}
	}

	return false
}

// webDependencies zijn pakketten in package.json die een web-app maken.
var webDependencies = []string{`"vite"`, `"react"`, `"vue"`, `"svelte"`, `"@angular/core"`, `"next"`, `"nuxt"`, `"astro"`, `"solid-js"`, `"preact"`, `"@remix-run/react"`}

// webApp is of de app in dir een web-app is: een web-framework in package.json, of een index.html in de hoofdmap.
func webApp(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err == nil {
		return true
	}
	data, err := fs.ReadFile(os.DirFS(dir), "package.json")
	if err != nil {
		return false
	}

	return slices.ContainsFunc(webDependencies, func(name string) bool { return strings.Contains(string(data), name) })
}

func ecosystemName(e toolchain.Ecosystem) string {
	switch e {
	case toolchain.PHP:
		return "PHP"
	case toolchain.Node:
		return "JavaScript/TypeScript"
	case toolchain.Go:
		return "Go"
	case toolchain.DotNet:
		return ".NET"
	case toolchain.Maven:
		return "Java (Maven)"
	case toolchain.Gradle:
		return "JVM (Gradle)"
	case toolchain.Python:
		return "Python"
	case toolchain.Rust:
		return "Rust"
	}

	return string(e)
}

// safetyNetRunner is per ecosysteem de gewone testrunner.
func safetyNetRunner(e toolchain.Ecosystem) string {
	switch e {
	case toolchain.PHP:
		return "PHPUnit (or Pest if the project already uses it) under tests/"
	case toolchain.Node:
		return "Vitest, with *.test.ts or *.test.js files next to the code"
	case toolchain.Go:
		return "go test, with table-driven *_test.go files next to the code"
	case toolchain.DotNet:
		return "xUnit in a separate test project under tests/, added to the solution"
	case toolchain.Maven:
		return "JUnit 5 (junit-jupiter) in src/test/java"
	case toolchain.Gradle:
		return "JUnit 5 (useJUnitPlatform) in src/test"
	case toolchain.Python:
		return "pytest under tests/"
	case toolchain.Rust:
		return "cargo test, with unit tests in #[cfg(test)] modules and integration tests in tests/"
	}

	return "the usual test runner of the project"
}

// netCoverage is per ecosysteem waar het dekkingsrapport komt, in een formaat dat de app leest (coverage_report.go), en
// hoe de runner het schrijft. command is het testcommando dat het rapport schrijft, als het gewone dat niet doet; leeg
// betekent dat de configuratie van de runner het regelt.
type netCoverage struct {
	report, how, command string
}

// lookCargoLlvmCov zoekt cargo-llvm-cov; een test zet een andere.
var lookCargoLlvmCov = func() bool {
	_, err := exec.LookPath("cargo-llvm-cov")

	return err == nil
}

func safetyNetCoverage(e toolchain.Ecosystem) netCoverage {
	switch e {
	case toolchain.PHP:
		return netCoverage{report: "coverage/clover.xml", how: "a <coverage> section in phpunit.xml with a Clover report at coverage/clover.xml (needs Xdebug or PCOV)"}
	case toolchain.Node:
		return netCoverage{report: "coverage/lcov.info", how: "coverage switched on in the runner configuration with the lcov reporter " +
			"(Vitest: coverage.enabled with @vitest/coverage-v8; Jest: collectCoverage), so the normal test command writes it"}
	case toolchain.Go:
		return netCoverage{report: "coverage.out", how: "go test -coverprofile=coverage.out ./...", command: "go test -coverprofile=coverage.out ./..."}
	case toolchain.DotNet:
		return netCoverage{report: "coverage/lcov.info", how: "coverlet.msbuild in the test project with CollectCoverage, CoverletOutputFormat lcov " +
			"and CoverletOutput set to coverage/lcov.info in the repository root"}
	case toolchain.Maven:
		return netCoverage{report: "target/site/jacoco/jacoco.xml", how: "the jacoco-maven-plugin with prepare-agent, and report bound to the test phase"}
	case toolchain.Gradle:
		return netCoverage{report: "build/reports/jacoco/test/jacocoTestReport.xml", how: "the jacoco plugin, with test finalizedBy jacocoTestReport and an XML report"}
	case toolchain.Python:
		return netCoverage{report: "coverage/lcov.info", how: "pytest-cov with --cov --cov-report=lcov:coverage/lcov.info in the addopts of pytest.ini or pyproject.toml"}
	case toolchain.Rust:
		c := netCoverage{report: "coverage/lcov.info", how: "cargo llvm-cov --lcov --output-path coverage/lcov.info (install it with cargo install cargo-llvm-cov)"}
		if lookCargoLlvmCov() {
			c.command = "cargo llvm-cov --lcov --output-path coverage/lcov.info"
		}

		return c
	}

	return netCoverage{}
}

// safetyNetTask is de opdracht voor de agent die het testvangnet aanlegt.
func safetyNetTask(projects []toolchain.Project, web bool) string {
	var names, runners, reports []string
	for _, project := range projects {
		name := ecosystemName(project.Ecosystem)
		names = append(names, name)
		runners = append(runners, "   - "+name+": "+safetyNetRunner(project.Ecosystem))
		if c := safetyNetCoverage(project.Ecosystem); c.report != "" {
			reports = append(reports, "   - "+name+": "+c.report+", with "+c.how)
		}
	}

	var b strings.Builder
	b.WriteString("Lay a test safety net for this repository. It has " + strings.Join(names, " and ") + " code but no tests yet.\n\n")
	b.WriteString("Rules:\n")
	b.WriteString("- Change only tests, test configuration and build manifests (such as package.json, go.mod or the project file of a test project). " +
		"The app refuses edits to app code in this worktree.\n")
	b.WriteString("- If a test truly cannot be written without a change in the app code, call report_status with state waiting, " +
		"name the file and why, and wait: the user can allow it.\n")
	b.WriteString("- Test what the code does now, also where it looks wrong. Do not fix bugs; list the ones you suspect in your final report.\n")
	b.WriteString("- Keep the tests fast and deterministic: no network, no sleeps, no real credentials (use clearly fake values).\n\n")
	b.WriteString("Steps:\n")
	b.WriteString("1. Set up the test runner:\n" + strings.Join(runners, "\n") + "\n")
	b.WriteString("2. Write tests for the logic: calculations, parsing, validation and state changes. Start with the code that changes most often (git log).\n")
	if web {
		b.WriteString("3. Add one Playwright smoke test that opens the start page and checks that it loads without console errors.\n")
	} else {
		b.WriteString("3. Add one smoke test that starts the app or its main entry point and checks that it comes up.\n")
	}
	b.WriteString("4. Make the whole suite run with one command from the repository root, and give it in your final report as \"Test command: <command>\".\n")
	if len(reports) > 0 {
		b.WriteString("5. Let that test command write a coverage report at this path, so the merge queue reads it:\n" + strings.Join(reports, "\n") + "\n")
		b.WriteString("   Keep the report out of git (.gitignore).")
	} else {
		b.WriteString("5. Let the runner write a coverage report and give its path in your final report.")
	}

	return b.String()
}

// safetyNetMark is wat bij een testvangnet-branch bewaard is.
type safetyNetMark struct {
	Allowed bool `json:"allowed"`
}

func safetyNetKey(branch string) string { return "net:" + branch }

// saveSafetyNet bewaart bij elke branch dat hij een testvangnet aanlegt. Lukt het niet, dan werkt de agent gewoon, zonder
// de grens.
func (w *Workspace) saveSafetyNet(ctx context.Context, root string, branches []string, mark safetyNetMark) {
	path, err := resultsPath(ctx, w, root, "safety-nets")
	if err != nil {
		return
	}
	for _, branch := range branches {
		if err := saveResult(path, safetyNetKey(branch), mark); err != nil {
			return
		}
	}
}

// markSafetyNet zet bij elke branch of hij een testvangnet aanlegt (on), of vergeet een oude keuze: een branchnaam kan
// opnieuw gebruikt worden.
func (w *Workspace) markSafetyNet(ctx context.Context, root string, on bool, branches []string) {
	if on {
		w.saveSafetyNet(ctx, root, branches, safetyNetMark{})

		return
	}
	path, err := resultsPath(ctx, w, root, "safety-nets")
	if err != nil {
		return
	}
	for _, branch := range branches {
		deleteResult(path, safetyNetKey(branch))
	}
}

// safetyNetOf geeft de stand van branch: SafetyNetTests, SafetyNetAllowed of leeg.
func (w *Workspace) safetyNetOf(ctx context.Context, root, branch string) string {
	if branch == "" {
		return ""
	}
	path, err := resultsPath(ctx, w, root, "safety-nets")
	if err != nil {
		return ""
	}
	var mark safetyNetMark
	if _, found := loadResult(path, safetyNetKey(branch), &mark); !found {
		return ""
	}
	if mark.Allowed {
		return SafetyNetAllowed
	}

	return SafetyNetTests
}

// AllowAppCode laat de testvangnet-agent in de worktree op path ook app-code veranderen; daarna gelden de gewone grenzen.
func (s *WorktreeService) AllowAppCode(ctx context.Context, root, path string) error {
	wt, err := s.find(ctx, root, path)
	if err != nil {
		return err
	}
	if s.workspace.safetyNetOf(ctx, root, wt.Branch) == "" {
		return invalidArgument("this worktree does not lay a safety net")
	}
	s.workspace.saveSafetyNet(ctx, root, []string{wt.Branch}, safetyNetMark{Allowed: true})

	return nil
}

// SafetyNetSetup is wat het merge-dossier van een testvangnet voorstelt voor de wachtrij: het testcommando, waar het vandaan
// komt, en de dekkingsrapporten die het schrijft.
type SafetyNetSetup struct {
	Command string   `json:"command"`
	From    []string `json:"from"`
	Reports []string `json:"reports"`
}

// SafetyNetCommand geeft het testcommando dat de worktree op path nu heeft, met de dekkingsrapporten die de opdracht van
// het testvangnet vroeg. Schrijft het gewone commando van één ecosysteem geen rapport (Go, Rust), dan komt het commando
// dat dat wel doet.
func (s *WorktreeService) SafetyNetCommand(ctx context.Context, root, path string) (SafetyNetSetup, error) {
	wt, err := s.find(ctx, root, path)
	if err != nil {
		return SafetyNetSetup{}, err
	}
	windows := runtime.GOOS == "windows"
	suggestion := suggestTestCommand(wt.Path, windows)
	setup := SafetyNetSetup{Command: suggestion.Command, From: suggestion.From, Reports: []string{}}
	projects := toolchain.Detect(wt.Path, windows)
	for _, project := range projects {
		if c := safetyNetCoverage(project.Ecosystem); c.report != "" && !slices.Contains(setup.Reports, c.report) {
			setup.Reports = append(setup.Reports, c.report)
		}
	}
	if len(projects) == 1 && setup.Command != "" {
		if c := safetyNetCoverage(projects[0].Ecosystem); c.command != "" {
			setup.Command = c.command
		}
	}

	return setup, nil
}

// testDirs zijn mappen waarin alles bij de tests hoort.
var testDirs = []string{"test", "tests", "__tests__", "spec", "e2e", "testdata", "fixtures"}

// testManifests zijn bestanden buiten de tests die een testrunner nodig kan hebben: manifesten, lockfiles en de configuratie
// van runners en dekking.
var testManifests = []string{
	"package.json", "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lockb", "bun.lock", "tsconfig.spec.json",
	"composer.json", "composer.lock", "phpunit.xml", "phpunit.xml.dist", "go.mod", "go.sum", "Cargo.toml", "Cargo.lock",
	"pyproject.toml", "pytest.ini", "setup.cfg", "tox.ini", "conftest.py", "requirements-dev.txt", "requirements-test.txt",
	".coveragerc", "uv.lock", "poetry.lock", "pom.xml", "build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts",
	"Directory.Packages.props", "Directory.Build.props", ".gitignore",
}

// testConfigPrefixes zijn configuratiebestanden van testrunners, met elke extensie.
var testConfigPrefixes = []string{"vitest.config.", "vitest.workspace.", "jest.config.", "playwright.config.", "karma.conf.", "cypress.config."}

// testSupport is of file bij de tests hoort: een testbestand, iets in een testmap, of een manifest of configuratie die een
// testrunner nodig kan hebben. file is een pad vanaf de hoofdmap, met /.
func testSupport(file string) bool {
	if isTestFile(file) {
		return true
	}
	for _, dir := range testDirs {
		if inDir(file, dir) {
			return true
		}
	}
	if strings.Contains("/"+file, "/src/test/") {
		return true
	}
	base := path.Base(file)
	if slices.Contains(testManifests, base) || strings.HasSuffix(base, ".runsettings") {
		return true
	}
	ext := path.Ext(base)
	if ext == ".sln" || ext == ".slnx" {
		return true
	}
	if slices.Contains([]string{".csproj", ".fsproj", ".vbproj"}, ext) && classTestStem(strings.TrimSuffix(base, ext)) != strings.TrimSuffix(base, ext) {
		return true
	}

	return slices.ContainsFunc(testConfigPrefixes, func(prefix string) bool { return strings.HasPrefix(base, prefix) })
}

// markSafetyNets zet bij elke testvangnet-worktree die alleen tests mag veranderen, de bestanden buiten de tests bij zijn
// grensbestanden.
func markSafetyNets(list []WorktreeInfo) {
	for i := range list {
		info := &list[i]
		if info.SafetyNet != SafetyNetTests {
			continue
		}
		byFile := map[string]*BoundaryFile{}
		for _, existing := range info.Boundaries {
			byFile[existing.File] = &existing
		}
		add := func(file string, uncommitted bool) {
			if testSupport(file) {
				return
			}
			hit, ok := byFile[file]
			if !ok {
				hit = &BoundaryFile{File: file, Pattern: safetyNetPattern, Reason: safetyNetReason}
				byFile[file] = hit
			}
			if uncommitted {
				hit.Uncommitted = true
			} else {
				hit.Committed = true
			}
		}
		for _, file := range info.uncommitted {
			add(file, true)
		}
		for _, file := range info.committed {
			add(file, false)
		}
		files := make([]BoundaryFile, 0, len(byFile))
		for _, hit := range byFile {
			files = append(files, *hit)
		}
		slices.SortFunc(files, func(a, b BoundaryFile) int { return strings.Compare(a.File, b.File) })
		info.Boundaries = files
	}
}
