package services

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
	"git-client-mx/internal/secretscan"
	"git-client-mx/internal/textutil"
)

// SmellKind is het soort teken dat een agent de lat lager legde om zijn tests groen te krijgen.
type SmellKind string

const (
	// SmellSkippedTest is een test die niet meer draait: it.skip, xit, t.Skip, markTestSkipped, …
	SmellSkippedTest SmellKind = "skipped-test"
	// SmellRemovedTest is een verwijderd testbestand, of een dat zo hernoemd is dat het geen test
	// meer is.
	SmellRemovedTest SmellKind = "removed-test"
	// SmellSuppressed onderdrukt een melding van een linter of typechecker: @phpstan-ignore,
	// eslint-disable, //nolint, @ts-ignore, # type: ignore, …
	SmellSuppressed SmellKind = "suppressed"
	// SmellBaseline is een nieuwe of zwaardere fout in een PHPStan-baseline.
	SmellBaseline SmellKind = "baseline"
	// SmellLoosenedConfig versoepelt de configuratie van PHPStan of PHPUnit: een lager level, fouten
	// negeren, paden of tests uitsluiten.
	SmellLoosenedConfig SmellKind = "loosened-config"
	// SmellLintConfig verandert de configuratie van ESLint of golangci-lint.
	SmellLintConfig SmellKind = "lint-config"
	// SmellSnapshot werkt een bestaande snapshot bij, of haalt hem weg.
	SmellSnapshot SmellKind = "snapshot"
	// SmellEmptyCatch slikt een fout in: een lege catch, except: pass of een losse recover().
	SmellEmptyCatch SmellKind = "empty-catch"
	// SmellSecret is een zekere vondst van internal/secretscan in een toegevoegde regel (nice 73): een
	// token, een privésleutel, een wachtwoord in een URL. Pattern is de soort ("GitHub token"), Text het
	// gemaskeerde begin ("ghp_••••"); de waarde zelf zit er nooit in, want smells gaan naar de frontend en
	// in een herstelopdracht naar de agent.
	SmellSecret SmellKind = "possible-secret"
	// SmellDependency is een pakket dat een manifest erbij kreeg (100). Geen verlaagde lat, wel iets
	// om bewust te zien. Pattern is de naam met de versie.
	SmellDependency SmellKind = "new-dependency"
	// SmellIndirectDependency zijn de pakketten die een lockfile erbij kreeg zonder dat een manifest
	// ze noemt (104): één per bestand. Pattern is het aantal met de eerste namen.
	SmellIndirectDependency SmellKind = "new-indirect-dependency"
	// SmellLookalike is een nieuw pakket waarvan de naam sterk op een bekend pakket lijkt (104).
	// Pattern noemt beide.
	SmellLookalike SmellKind = "lookalike-package"
)

// QueueSmell is een teken in de proef-merge dat een agent de lat lager legde: een overgeslagen
// test, een onderdrukte melding, een versoepelde configuratie. Vaste patronen, zonder Claude; ze
// houden de merge niet tegen, maar de vraag bij Merge noemt ze.
type QueueSmell struct {
	Kind SmellKind `json:"kind"`
	// Pattern is wat er gevonden werd: een vast stuk code zoals "it.skip" of "//nolint", of een
	// verschil zoals "level 8 → 5" en "+3 −1". Leeg als het bestand zelf het teken is.
	Pattern string `json:"pattern"`
	File    string `json:"file"`
	// Line is het regelnummer in de proef-merge, Text die regel (ingekort). 0 en leeg als het om
	// het hele bestand gaat.
	Line int    `json:"line"`
	Text string `json:"text"`
}

const (
	// maxSmells is hoeveel tekens een item hoogstens heeft; de rest valt weg.
	maxSmells = 200
	// maxSmellText is hoeveel tekens van een regel in Text komen.
	maxSmellText = 160
)

// smellRule zoekt in de regels van één soort bestand. Zonder next telt een toegevoegde regel die
// op match past. Met next gaat het om twee regels die in de proef-merge op elkaar volgen, zoals
// "catch (e) {" en "}": daarvan moet er één nieuw zijn, of er moet iets tussenuit gehaald zijn.
// Zo telt ook een catch die de agent leeg maakte.
type smellRule struct {
	kind    SmellKind
	pattern string
	files   func(path string) bool
	match   *regexp.Regexp
	next    *regexp.Regexp
}

// smellRules zijn de vaste patronen, per taal. Ze kijken naar de toegevoegde regels, niet naar
// wat er al stond: wat de agent zelf schreef, telt.
var smellRules = []smellRule{
	// Overgeslagen tests.
	{kind: SmellSkippedTest, pattern: "it.skip", files: isScript, match: regexp.MustCompile(`\bit\.skip\b`)},
	{kind: SmellSkippedTest, pattern: "describe.skip", files: isScript, match: regexp.MustCompile(`\bdescribe\.skip\b`)},
	{kind: SmellSkippedTest, pattern: "test.skip", files: isScript, match: regexp.MustCompile(`\btest\.skip\b`)},
	{kind: SmellSkippedTest, pattern: "xit", files: isScript, match: regexp.MustCompile(`\bxit\s*\(`)},
	{kind: SmellSkippedTest, pattern: "xdescribe", files: isScript, match: regexp.MustCompile(`\bxdescribe\s*\(`)},
	{kind: SmellSkippedTest, pattern: "xtest", files: isScript, match: regexp.MustCompile(`\bxtest\s*\(`)},
	{kind: SmellSkippedTest, pattern: "t.Skip", files: isGoTest, match: regexp.MustCompile(`\bt\.Skip(?:f|Now)?\(`)},
	{kind: SmellSkippedTest, pattern: "markTestSkipped", files: isPHP, match: regexp.MustCompile(`\bmarkTestSkipped\s*\(`)},
	{kind: SmellSkippedTest, pattern: "markTestIncomplete", files: isPHP, match: regexp.MustCompile(`\bmarkTestIncomplete\s*\(`)},
	{kind: SmellSkippedTest, pattern: "->skip()", files: isPHP, match: regexp.MustCompile(`->skip\s*\(`)},
	{kind: SmellSkippedTest, pattern: "pytest.mark.skip", files: isPython, match: regexp.MustCompile(`\bpytest\.mark\.skip\b`)},
	{kind: SmellSkippedTest, pattern: "unittest.skip", files: isPython, match: regexp.MustCompile(`\bunittest\.skip\b`)},
	{kind: SmellSkippedTest, pattern: "skipTest", files: isPython, match: regexp.MustCompile(`\.skipTest\s*\(`)},

	// Onderdrukte meldingen.
	{kind: SmellSuppressed, pattern: "@phpstan-ignore", files: isPHP, match: regexp.MustCompile(`@phpstan-ignore\b`)},
	{kind: SmellSuppressed, pattern: "eslint-disable", files: isScript, match: regexp.MustCompile(`\beslint-disable\b`)},
	{kind: SmellSuppressed, pattern: "@ts-ignore", files: isScript, match: regexp.MustCompile(`@ts-ignore\b`)},
	{kind: SmellSuppressed, pattern: "@ts-expect-error", files: isScript, match: regexp.MustCompile(`@ts-expect-error\b`)},
	{kind: SmellSuppressed, pattern: "@ts-nocheck", files: isScript, match: regexp.MustCompile(`@ts-nocheck\b`)},
	{kind: SmellSuppressed, pattern: "//nolint", files: isGo, match: regexp.MustCompile(`//\s*nolint\b`)},
	{kind: SmellSuppressed, pattern: "# type: ignore", files: isPython, match: regexp.MustCompile(`#\s*type:\s*ignore\b`)},
	{kind: SmellSuppressed, pattern: "# noqa", files: isPython, match: regexp.MustCompile(`#\s*noqa\b`)},

	// Ingeslikte fouten.
	{kind: SmellEmptyCatch, pattern: "catch {}", files: hasBraces, match: regexp.MustCompile(`\bcatch\b\s*(?:\([^)]*\))?\s*\{\s*\}`)},
	{
		kind: SmellEmptyCatch, pattern: "catch {}", files: hasBraces,
		match: regexp.MustCompile(`\bcatch\b\s*(?:\([^)]*\))?\s*\{\s*$`), next: regexp.MustCompile(`^\s*\}`),
	},
	{kind: SmellEmptyCatch, pattern: "except: pass", files: isPython, match: regexp.MustCompile(`^\s*except\b[^:]*:\s*pass\s*$`)},
	{
		kind: SmellEmptyCatch, pattern: "except: pass", files: isPython,
		match: regexp.MustCompile(`^\s*except\b[^:]*:\s*$`), next: regexp.MustCompile(`^\s*pass\s*$`),
	},
	{kind: SmellEmptyCatch, pattern: "recover()", files: isGo, match: regexp.MustCompile(`(?:^\s*|[{;]\s*|\b_\s*=\s*)recover\(\)\s*(?:$|[;}])`)},

	// Een groeiende baseline en een versoepelde configuratie.
	{kind: SmellBaseline, pattern: "message", files: isBaseline, match: regexp.MustCompile(`^\s*-?\s*(?:rawMessage|message)\s*:|'(?:rawMessage|message)'\s*=>`)},
	{
		kind: SmellLoosenedConfig, pattern: "ignoreErrors", files: isPHPStanConfig,
		match: regexp.MustCompile(`^\s*(?:-\s*)?(?:rawMessage|message|messages|identifier|identifiers)\s*:|^\s*-\s*['"]?#`),
	},
	{kind: SmellLoosenedConfig, pattern: "excludePaths", files: isPHPStanConfig, match: regexp.MustCompile(`^\s*(?:excludePaths|excludes_analyse)\s*:`)},
	{kind: SmellLoosenedConfig, pattern: "<exclude>", files: isPHPUnitConfig, match: regexp.MustCompile(`<exclude\b`)},
}

// fileCheck kijkt naar de hele diff van één soort bestand, voor wat niet aan één regel te zien
// is: wat er wegging, of hoeveel er veranderde.
type fileCheck struct {
	files func(path string) bool
	check func(diff git.FileDiff) []QueueSmell
}

var fileChecks = []fileCheck{
	{files: isPHPStanConfig, check: lowerLevel},
	{files: isBaseline, check: higherCounts},
	{files: isLintConfig, check: lintConfigChanged},
	{files: isSnapshot, check: snapshotUpdated},
}

// findSmells zoekt in wat de proef-merge merge in de basis base brengt (base..merge) naar tekenen
// dat de agent de lat lager legde: in de toegevoegde regels, en in de verwijderde testbestanden.
func findSmells(ctx context.Context, runner *git.Runner, root, base, merge string, secrets bool) ([]QueueSmell, error) {
	files, err := runner.CommitFiles(ctx, root, merge, []string{base})
	if err != nil {
		return nil, err
	}

	smells := removedSmells(files)
	var scan []git.CommitFile
	for _, file := range files {
		if file.Change != git.ChangeDeleted && !ignoredPath(file.Path) && scanned(file.Path) {
			scan = append(scan, file)
		}
	}
	if len(scan) > 0 {
		diffs, err := runner.TreeDiff(ctx, root, base, merge, scan)
		if err != nil {
			return nil, err
		}
		generated := generatedFilter{runner: runner, root: root, base: base, merge: merge, known: map[string]bool{}}
		for _, diff := range diffs {
			found, err := generated.filter(ctx, diff, diffSmells(diff))
			if err != nil {
				return nil, err
			}
			smells = append(smells, found...)
		}
	}

	if secrets {
		found, err := secretSmells(ctx, runner, root, base, merge)
		if err != nil {
			return nil, err
		}
		smells = append(smells, found...)
	}

	added, err := dependencySmells(ctx, runner, root, base, merge, files)
	if err != nil {
		return nil, err
	}
	smells = append(smells, added...)

	// Het zwaarste eerst, ook als er meer zijn dan maxSmells. Binnen een soort blijft de volgorde
	// waarin git ze gaf: op pad, en daarbinnen op regel.
	slices.SortStableFunc(smells, func(a, b QueueSmell) int {
		return slices.Index(smellOrder, a.Kind) - slices.Index(smellOrder, b.Kind)
	})
	if len(smells) > maxSmells {
		smells = smells[:maxSmells]
	}

	return smells, nil
}

// smellOrder is de volgorde van de soorten op de kaart: wat het meest zegt over de tests, eerst.
var smellOrder = []SmellKind{
	SmellSecret, SmellLookalike, SmellDependency, SmellIndirectDependency, SmellSkippedTest, SmellRemovedTest, SmellSuppressed, SmellEmptyCatch,
	SmellBaseline, SmellLoosenedConfig, SmellLintConfig, SmellSnapshot,
}

// secretSmells zijn de zekere vondsten van de geheimenscan in de toegevoegde regels van base..merge. Een vondst
// met lage zekerheid (documentatie, test, voorbeeld) geeft geen smell: de kaart zou er alleen ruis van krijgen.
// De waarde blijft in secretscan; een smell krijgt alleen de soort, de plek en het gemaskeerde begin.
func secretSmells(ctx context.Context, runner *git.Runner, root, base, merge string) ([]QueueSmell, error) {
	diff, err := runner.Read(ctx, root, "-c", "core.quotepath=false", "diff", "-U0",
		"--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", base, merge)
	if err != nil {
		return nil, err
	}

	smells := []QueueSmell{}
	for _, match := range secretscan.ScanDiff(string(diff)) {
		if match.Confidence != secretscan.ConfidenceHigh || ignoredPath(match.Path) {
			continue
		}
		smells = append(smells, QueueSmell{Kind: SmellSecret, Pattern: match.Kind, File: match.Path, Line: match.Line, Text: match.Masked})
	}

	return smells, nil
}

// removedSmells zijn de testbestanden en snapshots die weggingen. Een testbestand dat zo hernoemd
// is dat het geen test meer is (a_test.go naar a_test.go.bak), telt ook.
func removedSmells(files []git.CommitFile) []QueueSmell {
	smells := []QueueSmell{}
	for _, file := range files {
		switch {
		case ignoredPath(file.Path):
		case file.Change == git.ChangeDeleted && isTestFile(file.Path):
			smells = append(smells, QueueSmell{Kind: SmellRemovedTest, File: file.Path})
		case file.Change == git.ChangeDeleted && isSnapshot(file.Path):
			smells = append(smells, QueueSmell{Kind: SmellSnapshot, Pattern: "deleted", File: file.Path})
		case file.Change == git.ChangeRenamed && isTestFile(file.OrigPath) && !isTestFile(file.Path):
			smells = append(smells, QueueSmell{Kind: SmellRemovedTest, Pattern: "→ " + file.Path, File: file.OrigPath})
		}
	}

	return smells
}

// diffSmells zijn de tekens in de diff van één bestand dat bleef of erbij kwam.
func diffSmells(diff git.FileDiff) []QueueSmell {
	file := diff.NewPath
	smells := []QueueSmell{}

	var rules []smellRule
	for _, rule := range smellRules {
		if rule.files(file) {
			rules = append(rules, rule)
		}
	}
	for _, hunk := range diff.Hunks {
		smells = append(smells, hunkSmells(file, hunk, rules)...)
	}

	for _, fc := range fileChecks {
		if fc.files(file) {
			smells = append(smells, fc.check(diff)...)
		}
	}

	return smells
}

// newLine is een regel zoals hij in de proef-merge staat, en of er net daarvoor iets wegging.
type newLine struct {
	git.DiffLine
	afterDeletion bool
}

func hunkSmells(file string, hunk git.Hunk, rules []smellRule) []QueueSmell {
	if len(rules) == 0 {
		return nil
	}

	// De regels aan de kant van de proef-merge: context en toegevoegd.
	var lines []newLine
	deleted := false
	for _, line := range hunk.Lines {
		if line.Kind == git.LineDeleted {
			deleted = true

			continue
		}
		lines = append(lines, newLine{DiffLine: line, afterDeletion: deleted})
		deleted = false
	}

	var smells []QueueSmell
	for i, line := range lines {
		for _, rule := range rules {
			if !rule.match.MatchString(line.Content) {
				continue
			}
			if rule.next == nil {
				if line.Kind != git.LineAdded {
					continue
				}
			} else {
				if i+1 >= len(lines) || !rule.next.MatchString(lines[i+1].Content) {
					continue
				}
				if next := lines[i+1]; line.Kind != git.LineAdded && next.Kind != git.LineAdded && !next.afterDeletion {
					continue
				}
			}
			smells = append(smells, QueueSmell{Kind: rule.kind, Pattern: rule.pattern, File: file, Line: line.NewNumber, Text: clipSmell(line.Content)})
		}
	}

	return smells
}

var (
	levelLine = regexp.MustCompile(`^\s*level\s*:\s*(\w+)\s*(?:#.*)?$`)
	countLine = regexp.MustCompile(`^\s*count\s*:\s*(\d+)|'count'\s*=>\s*(\d+)`)
)

// lowerLevel ziet een lager PHPStan-level: "level: 8" weg en "level: 5" erbij.
func lowerLevel(diff git.FileDiff) []QueueSmell {
	var smells []QueueSmell
	old := ""
	for _, hunk := range diff.Hunks {
		for _, line := range hunk.Lines {
			match := levelLine.FindStringSubmatch(line.Content)
			switch {
			case match == nil:
			case line.Kind == git.LineDeleted:
				old = match[1]
			case line.Kind == git.LineAdded && old != "" && levelRank(match[1]) < levelRank(old):
				smells = append(smells, QueueSmell{
					Kind: SmellLoosenedConfig, Pattern: "level " + old + " → " + match[1],
					File: diff.NewPath, Line: line.NewNumber, Text: clipSmell(line.Content),
				})
			}
		}
	}

	return smells
}

// levelRank maakt een PHPStan-level vergelijkbaar; max is het hoogste, iets onbekends (zoals een
// parameter) het laagste.
func levelRank(level string) int {
	if level == "max" {
		return 1 << 10
	}
	n, err := strconv.Atoi(level)
	if err != nil {
		return -1
	}

	return n
}

// higherCounts ziet een fout in een baseline die vaker voorkomt: "count: 1" weg en "count: 3"
// erbij, in hetzelfde blok wijzigingen. Een nieuwe fout telt al via zijn message.
func higherCounts(diff git.FileDiff) []QueueSmell {
	var smells []QueueSmell
	for _, hunk := range diff.Hunks {
		var removed []int
		for _, line := range hunk.Lines {
			count, ok := baselineCount(line.Content)
			switch {
			case line.Kind == git.LineContext:
				removed = removed[:0]
			case !ok:
			case line.Kind == git.LineDeleted:
				removed = append(removed, count)
			case len(removed) > 0:
				old := removed[0]
				removed = removed[1:]
				if count > old {
					smells = append(smells, QueueSmell{
						Kind: SmellBaseline, Pattern: fmt.Sprintf("count %d → %d", old, count),
						File: diff.NewPath, Line: line.NewNumber, Text: clipSmell(line.Content),
					})
				}
			}
		}
	}

	return smells
}

func baselineCount(content string) (int, bool) {
	match := countLine.FindStringSubmatch(content)
	if match == nil {
		return 0, false
	}
	n, err := strconv.Atoi(match[1] + match[2])

	return n, err == nil
}

// lintConfigChanged telt elke wijziging in de configuratie van een linter: één teken per bestand,
// bij de eerste nieuwe regel.
func lintConfigChanged(diff git.FileDiff) []QueueSmell {
	added, deleted, first := changedLines(diff)
	if added+deleted == 0 {
		return nil
	}

	smell := QueueSmell{Kind: SmellLintConfig, Pattern: fmt.Sprintf("+%d −%d", added, deleted), File: diff.NewPath}
	if first != nil {
		smell.Line, smell.Text = first.NewNumber, clipSmell(first.Content)
	}

	return []QueueSmell{smell}
}

// snapshotUpdated ziet een bestaande snapshot die veranderde. Een nieuwe snapshot, of alleen
// regels erbij voor een nieuwe test, is gewoon.
func snapshotUpdated(diff git.FileDiff) []QueueSmell {
	if diff.OldPath == "" {
		return nil
	}
	if diff.Binary {
		return []QueueSmell{{Kind: SmellSnapshot, Pattern: "binary", File: diff.NewPath}}
	}

	added, deleted, _ := changedLines(diff)
	if deleted == 0 {
		return nil
	}

	return []QueueSmell{{Kind: SmellSnapshot, Pattern: fmt.Sprintf("+%d −%d", added, deleted), File: diff.NewPath}}
}

// changedLines telt de regels erbij en eraf, en geeft de eerste nieuwe regel die niet leeg is.
func changedLines(diff git.FileDiff) (added, deleted int, first *git.DiffLine) {
	for h := range diff.Hunks {
		for l := range diff.Hunks[h].Lines {
			line := &diff.Hunks[h].Lines[l]
			switch line.Kind {
			case git.LineAdded:
				added++
				if first == nil && strings.TrimSpace(line.Content) != "" {
					first = line
				}
			case git.LineDeleted:
				deleted++
			}
		}
	}

	return added, deleted, first
}

// clipSmell is de regel zonder witruimte eromheen, en ingekort.
func clipSmell(text string) string {
	// Een regel met een teken kan ook een geheim bevatten; Text gaat naar de frontend en naar de agent.
	return textutil.Clip(strings.TrimSpace(redact.Secrets(text)), maxSmellText)
}

// scanned zegt of er voor een bestand op path een regel of controle is.
func scanned(file string) bool {
	return slices.ContainsFunc(smellRules, func(rule smellRule) bool { return rule.files(file) }) ||
		slices.ContainsFunc(fileChecks, func(fc fileCheck) bool { return fc.files(file) })
}

// ignoredPath zijn bestanden die de agent niet zelf schreef: code van anderen en verkleinde
// bundels. Wat daarin staat, zegt niets over hoe de agent werkte.
func ignoredPath(file string) bool {
	return inDir(file, "vendor") || inDir(file, "node_modules") || strings.HasSuffix(file, ".min.js")
}

// inDir zegt of het git-pad file ergens onder een map met de naam dir staat.
func inDir(file, dir string) bool {
	return strings.HasPrefix(file, dir+"/") || strings.Contains(file, "/"+dir+"/")
}

// scriptExts zijn JavaScript, TypeScript en de componenten die ze bevatten.
var scriptExts = []string{".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".vue", ".svelte"}

// braceExts zijn de talen met een catch met accolades.
var braceExts = append([]string{".php", ".java", ".kt", ".cs", ".swift", ".dart", ".scala"}, scriptExts...)

func isScript(file string) bool { return slices.Contains(scriptExts, path.Ext(file)) }

func hasBraces(file string) bool {
	return slices.Contains(braceExts, path.Ext(file)) && !isBaseline(file)
}

func isGo(file string) bool { return path.Ext(file) == ".go" }

func isGoTest(file string) bool { return strings.HasSuffix(file, "_test.go") }

// isPHP is PHP-code; een baseline in PHP heeft zijn eigen regels.
func isPHP(file string) bool { return path.Ext(file) == ".php" && !isBaseline(file) }

func isPython(file string) bool { return path.Ext(file) == ".py" }

// classTestExts zijn de talen waarin een testklasse naar haar klasse heet: C#, F#, Visual Basic en de JVM-talen.
var classTestExts = []string{".cs", ".fs", ".vb", ".java", ".kt", ".groovy", ".scala"}

// isTestFile herkent een testbestand aan de gewoonte van zijn taal: a_test.go, a.spec.ts,
// a.test.js of __tests__/a.js, ATest.php (PHPUnit en Pest), test_a.py of a_test.py, CartTest.java,
// CartTests.cs of CartIT.java, en tests/a.rs (de integratietests van Cargo).
func isTestFile(file string) bool {
	base := path.Base(file)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)

	switch {
	case ext == ".go":
		return strings.HasSuffix(stem, "_test")
	case slices.Contains(scriptExts, ext):
		return strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec") || inDir(file, "__tests__")
	case ext == ".php":
		return strings.HasSuffix(stem, "Test")
	case ext == ".py":
		return strings.HasPrefix(stem, "test_") || strings.HasSuffix(stem, "_test")
	case slices.Contains(classTestExts, ext):
		return classTestStem(stem) != stem
	case ext == ".rs":
		return inDir(file, "tests")
	}

	return false
}

// classTestStem is de klasse waar een testklasse bij hoort: Cart voor CartTest, CartTests en CartIT. "IT" telt alleen
// na een kleine letter, zodat AUDIT geen test is. Is stem geen testklasse, dan komt stem zelf terug.
func classTestStem(stem string) string {
	for _, suffix := range []string{"Tests", "Test"} {
		if trimmed := strings.TrimSuffix(stem, suffix); trimmed != stem && trimmed != "" {
			return trimmed
		}
	}
	if trimmed := strings.TrimSuffix(stem, "IT"); trimmed != stem && trimmed != "" {
		if last := trimmed[len(trimmed)-1]; last >= 'a' && last <= 'z' {
			return trimmed
		}
	}

	return stem
}

// isBaseline is een PHPStan-baseline: phpstan-baseline.neon, of de variant in PHP.
func isBaseline(file string) bool {
	base := path.Base(file)
	if !strings.Contains(base, "baseline") {
		return false
	}

	return path.Ext(base) == ".neon" || (path.Ext(base) == ".php" && strings.HasPrefix(base, "phpstan"))
}

func isPHPStanConfig(file string) bool {
	switch path.Base(file) {
	case "phpstan.neon", "phpstan.neon.dist", "phpstan.dist.neon":
		return true
	}

	return false
}

func isPHPUnitConfig(file string) bool {
	switch path.Base(file) {
	case "phpunit.xml", "phpunit.xml.dist", "phpunit.dist.xml":
		return true
	}

	return false
}

// isLintConfig is de configuratie van ESLint (eslint.config.* en het oudere .eslintrc*) of van
// golangci-lint (.golangci.*).
func isLintConfig(file string) bool {
	base := path.Base(file)

	return strings.HasPrefix(base, "eslint.config.") || strings.HasPrefix(base, ".eslintrc") || strings.HasPrefix(base, ".golangci.")
}

func isSnapshot(file string) bool {
	return strings.HasSuffix(file, ".snap") || inDir(file, "__snapshots__")
}
