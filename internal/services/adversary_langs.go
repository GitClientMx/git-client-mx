package services

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"git-client-mx/internal/toolchain"
)

// De tegenspeler voor meer talen dan Go (nice 68). Een toegevoegde test moet op de branch falen en op de basis slagen, in twee
// wegwerp-worktrees, en dat vraagt per taal een commando en een manier om te zien dat de test niet eens startte.
//
//   - Go: `go test -run` met de namen van de nieuwe tests, per pakket (goTestsOf).
//   - JavaScript en TypeScript: het `test`-script van het package.json erboven, met de nieuwe bestanden erachter (Angular, Vitest of
//     Jest; dezelfde herkenning als "Run these" in dossier_related_tests.go).
//   - PHP: PHPUnit, als composer.json in de root het vraagt.
//
// Python en alles wat dit niet herkent, blijft "unverified", zoals bij "Run these".
//
// Het probleem met JavaScript en PHP is dat een verse checkout geen node_modules of vendor heeft. De wegwerp-worktrees lenen die daarom
// van de worktree van de agent, met een koppeling (symlink, op Windows een junction). Staan ze daar niet, dan is de uitkomst "unverified"
// met de vraag ze daar te installeren. De koppeling wordt altijd eerst weggehaald (os.Remove) en pas daarna de worktree: zou git de
// worktree verwijderen terwijl de koppeling er nog in zit, dan zou het de map van de agent kunnen ingaan.

// jsBuildFailed herkent uitvoer van een JavaScript-testrunner die zegt dat de tests niet eens liepen: een syntaxfout, een module die
// niet te vinden is, een typefout, een runner die er niet is, of niets om te draaien. Dan zegt een mislukking niets over de branch.
var jsBuildFailed = regexp.MustCompile(`(?i)(SyntaxError|Cannot find module|Failed to resolve (import|entry)|ERR_MODULE_NOT_FOUND|error TS\d+|Transform failed|` +
	`Unexpected token|Test suite failed to run|No test files found|No tests found|command not found|is not recognized as an internal or external command|` +
	`ReferenceError: (describe|it|test|expect|jest|vi) is not defined)`)

// phpBuildFailed is hetzelfde voor PHPUnit.
var phpBuildFailed = regexp.MustCompile(`(?i)(PHP Parse error|PHP Fatal error|Parse error:|Fatal error:|Class "[^"]+" not found|Cannot open file|Could not read|` +
	`No tests executed|No tests found|command not found|is not recognized as an internal or external command|Could not open input file)`)

// adversaryPlan is hoe de toegevoegde tests van één ronde gedraaid worden.
type adversaryPlan struct {
	// command draait de nieuwe tests; leeg als er niets te draaien valt.
	command string
	// links zijn mappen, relatief aan de repository, die de wegwerp-worktrees van de worktree van de agent lenen.
	links []string
	// buildFailed herkent uitvoer van tests die niet eens startten.
	buildFailed *regexp.Regexp
	// skipped is hoeveel toegevoegde testbestanden het plan niet kan draaien: een taal die de app niet kent.
	skipped int
}

// plan bepaalt hoe de toegevoegde tests gedraaid worden, voor alle talen die de app kent. Is er niets te draaien, dan is command leeg en
// zegt note waarom, voor de gebruiker.
func (s *AdversaryService) plan(ctx context.Context, run *adversaryRun, added []addedFile) (plan adversaryPlan, note string) {
	runner := s.workspace.git

	var commands []string
	var expressions []string
	names, dirs := goTestsOf(ctx, runner, run, added)
	goFiles := 0
	for _, file := range added {
		if isGoTest(file.path) {
			goFiles++
		}
	}
	if len(names) > 0 && len(dirs) > 0 {
		commands = append(commands, "go test -count=1 -run \"^("+strings.Join(names, "|")+")$\" "+strings.Join(dirs, " "))
		expressions = append(expressions, goBuildFailed.String())
	}

	other, otherNote := s.otherPlan(ctx, run, added)
	if other.command != "" {
		commands = append(commands, other.command)
		expressions = append(expressions, other.buildFailed.String())
		plan.links = other.links
	}

	// Testbestanden die geen plan kan draaien, zonder testdata ernaast.
	tests, planned := 0, other.files
	for _, file := range added {
		if isTestFile(file.path) {
			tests++
		}
	}
	if len(names) > 0 && len(dirs) > 0 {
		planned += goFiles
	}
	plan.skipped = tests - planned

	if len(commands) == 0 {
		switch {
		case otherNote != "":
			return adversaryPlan{}, otherNote
		case len(names) > 0:
			return adversaryPlan{}, "The tests could not be run from here (no Go module in the root), so this was not checked."
		default:
			return adversaryPlan{}, "Only new tests in a language the app knows how to run can be checked automatically here (Go, and JavaScript or " +
				"PHP when the project has a test script or PHPUnit), so this was not checked. Run the added tests yourself: they should fail on the " +
				"branch and pass on the base."
		}
	}

	plan.command = strings.Join(commands, " && ")
	plan.buildFailed = regexp.MustCompile("(?:" + strings.Join(expressions, ")|(?:") + ")")

	return plan, ""
}

// otherResult is het plan voor JavaScript, TypeScript en PHP, en hoeveel testbestanden erin zitten.
type otherResult struct {
	adversaryPlan
	files int
}

// otherPlan is plan voor JavaScript, TypeScript en PHP. note zegt waarom het niet kan, als er tests waren die het wel hadden gekund (de
// afhankelijkheden ontbreken); bij tests in een taal die de app niet kent, is het leeg en blijft de uitkomst "unverified".
func (s *AdversaryService) otherPlan(ctx context.Context, run *adversaryRun, added []addedFile) (result otherResult, note string) {
	var candidates []addedFile
	for _, file := range added {
		if !isGoTest(file.path) && isTestFile(file.path) {
			candidates = append(candidates, file)
		}
	}
	if len(candidates) == 0 {
		return otherResult{}, ""
	}

	runner := s.workspace.git
	listing, err := runner.Read(ctx, run.root, "ls-tree", "-r", "--name-only", "-z", run.head)
	if err != nil {
		return otherResult{}, ""
	}
	tree := strings.Split(strings.TrimRight(string(listing), "\x00"), "\x00")

	finder := newTestFinder(tree, func(file string) []byte {
		out, err := runner.Read(ctx, run.root, "show", run.head+":"+file)
		if err != nil {
			return nil
		}

		return out
	}).tree

	scripts := map[string][]string{}
	var php []string
	for _, file := range candidates {
		if dir, rel, script := finder.Script(file.path); script != "" {
			scripts[dir] = append(scripts[dir], rel)
		} else if finder.PHPUnit(file.path) {
			php = append(php, file.path)
		}
	}
	if len(scripts) == 0 && len(php) == 0 {
		return otherResult{}, ""
	}

	dirs := make([]string, 0, len(scripts))
	for dir := range scripts {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)

	var commands, expressions, links []string
	for _, dir := range dirs {
		commands = append(commands, finder.ScriptCommand(dir, scripts[dir]))
		expressions = append(expressions, jsBuildFailed.String())
		result.files += len(scripts[dir])

		have := s.existingLinks(run, path.Join(dir, "node_modules"), "node_modules")
		if len(have) == 0 {
			return otherResult{}, "The JavaScript tests cannot run here: there is no node_modules in the worktree of the agent, and the checkouts " +
				"borrow it from there. Install the dependencies in that worktree and try again."
		}
		links = append(links, have...)
	}
	if len(php) > 0 {
		commands = append(commands, strings.Join(toolchain.PHPUnitCommands(php), " && "))
		expressions = append(expressions, phpBuildFailed.String())
		result.files += len(php)

		have := s.existingLinks(run, "vendor")
		if len(have) == 0 {
			return otherResult{}, "The PHP tests cannot run here: there is no vendor folder in the worktree of the agent, and the checkouts " +
				"borrow it from there. Run composer install in that worktree and try again."
		}
		links = append(links, have...)
	}

	result.command = strings.Join(commands, " && ")
	result.buildFailed = regexp.MustCompile("(?:" + strings.Join(expressions, ")|(?:") + ")")
	result.links = uniqueSorted(links)

	return result, ""
}

// existingLinks geeft van de mappen (relatief aan de repository) die er zijn in de worktree van de agent. Een pad met vreemde tekens of
// dat uit de repository wijst, valt af.
func (s *AdversaryService) existingLinks(run *adversaryRun, candidates ...string) []string {
	var have []string
	for _, rel := range candidates {
		if rel == "" || strings.ContainsAny(rel, "\x00\\") || !filepath.IsLocal(filepath.FromSlash(rel)) || slices.Contains(have, rel) {
			continue
		}
		// Stat volgt een koppeling: een node_modules die zelf een koppeling is (pnpm), telt ook.
		if info, err := os.Stat(filepath.Join(run.target, filepath.FromSlash(rel))); err == nil && info.IsDir() {
			have = append(have, rel)
		}
	}

	return have
}

func uniqueSorted(values []string) []string {
	sorted := slices.Clone(values)
	sort.Strings(sorted)

	return slices.Compact(sorted)
}

// linkDependencies koppelt de mappen in links van de worktree van de agent aan de wegwerp-worktree dir. Het geeft de koppelingen die er
// nu zijn, ook bij een fout, zodat unlinkAll ze kan weghalen. Een pad dat in de checkout al bestaat (iets dat de repository zelf
// bijhoudt) blijft zoals het is en wordt niet vervangen.
func linkDependencies(from, dir string, links []string) (made []string, err error) {
	for _, rel := range links {
		target := filepath.Join(from, filepath.FromSlash(rel))
		link := filepath.Join(dir, filepath.FromSlash(rel))

		if _, statErr := os.Lstat(link); statErr == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(link), 0o750); err != nil {
			return made, fmt.Errorf("could not place %s: %w", rel, err)
		}
		if err := linkDirectory(target, link); err != nil {
			return made, fmt.Errorf("could not link %s: %w", rel, err)
		}
		made = append(made, link)
	}

	return made, nil
}

// cacheDirs zijn mappen die testrunners in node_modules aanmaken. Alleen die, en alleen als ze er voor de run nog niet waren, worden
// na afloop weggehaald.
var cacheDirs = []string{".vite", ".vite-temp", ".vitest", ".cache"}

// entriesOf geeft per koppeling de namen die er nu bovenin staan.
func entriesOf(links []string) map[string][]string {
	out := make(map[string][]string, len(links))
	for _, link := range links {
		entries, err := os.ReadDir(link)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			out[link] = append(out[link], entry.Name())
		}
	}

	return out
}

// removeNewCaches haalt uit de gekoppelde mappen de cachemappen weg die tijdens de run zijn ontstaan, zodat de map van de agent
// onveranderd blijft. Het raakt niets wat er al was en niets buiten cacheDirs, en volgt geen koppeling: een cachemap die zelf een
// koppeling is, blijft staan.
func removeNewCaches(links []string, before map[string][]string) {
	for _, link := range links {
		for _, name := range cacheDirs {
			if slices.Contains(before[link], name) {
				continue
			}
			target := filepath.Join(link, name)
			if info, err := os.Lstat(target); err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
				if err := os.RemoveAll(target); err != nil {
					slog.Warn("tegenspeler: cache niet weggehaald", "path", target, "error", err)
				}
			}
		}
	}
}

// unlinkAll haalt de koppelingen weg, met os.Remove en nooit os.RemoveAll: dat verwijdert de koppeling zelf en laat de map van de agent
// met rust. Het zegt of ze allemaal weg zijn; zo niet, dan mag de worktree niet verwijderd worden.
func unlinkAll(links []string) bool {
	clean := true
	for _, link := range links {
		if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
			slog.Warn("tegenspeler: koppeling niet weggehaald; de wegwerp-worktree blijft staan", "link", link, "error", err)
			clean = false
		}
	}

	return clean
}
