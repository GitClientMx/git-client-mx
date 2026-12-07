package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// Dekking van de diff (nice 103): welke nieuwe of gewijzigde regels van een branch voert geen test
// uit? Het testcommando van de wachtrij is van de gebruiker; hij zegt in de app (niet in de
// repository) waar dat commando zijn rapporten schrijft. De wachtrij haalt die bestanden vóór de
// run weg, leest ze na de run uit de proef-merge, en legt ze naast de regels die de proef-merge aan
// de basis toevoegt. De uitslag hoort bij precies die commit (QueueCoverage.Commit). Het blokkeert
// niets: Land kijkt er niet naar.

const (
	// maxCoverageReports is hoeveel rapporten een repository kan opgeven, maxCoveragePath hoe lang
	// zo'n pad mag zijn.
	maxCoverageReports = 8
	maxCoveragePath    = 200
	// maxCoverageBytes is hoe groot een rapport mag zijn.
	maxCoverageBytes = 16 << 20
	// maxCoverageSource: een groter bronbestand telt niet mee.
	maxCoverageSource = 2 << 20
	// maxCoverageFiles en maxCoverageLines: zoveel bestanden en regels zonder test komen hoogstens in
	// de uitslag; de tellers tellen alles.
	maxCoverageFiles = 100
	maxCoverageLines = 500
)

// CoverageSettings bewaart per repository waar het testcommando zijn dekkingsrapporten schrijft; in
// de desktop-app de instellingen.
type CoverageSettings interface {
	CoverageReports(repository string) ([]string, error)
	SetCoverageReports(repository string, reports []string) error
}

// QueueCoverage is de dekking van de regels die een proef-merge aan de basis toevoegt.
type QueueCoverage struct {
	// Commit is de proef-merge waarop getest is. Wijkt hij af van QueueItem.Merge, dan hoort de
	// uitslag niet bij wat er nu klaarstaat.
	Commit string `json:"commit"`
	// Reports zijn de rapporten die gelezen zijn; leeg betekent: geen dekkingsrapport.
	Reports []string `json:"reports"`
	// Problems zegt per rapport dat niet gelezen is waarom niet.
	Problems []string `json:"problems"`
	// Measured is hoeveel veranderde regels de rapporten als uitvoerbaar kennen, Uncovered hoeveel
	// daarvan geen test uitvoerde.
	Measured  int `json:"measured"`
	Uncovered int `json:"uncovered"`
	// Files zijn de bestanden met regels zonder test.
	Files []CoverageFile `json:"files"`
	// Unmeasured zijn veranderde bronbestanden die in geen rapport staan.
	Unmeasured []string `json:"unmeasured"`
}

// CoverageFile zijn de veranderde regels van één bestand die geen test uitvoert.
type CoverageFile struct {
	Path string `json:"path"`
	// Lines zijn regelnummers in de proef-merge, oplopend.
	Lines []int `json:"lines"`
}

// CoverageReports zijn de paden, vanaf de wortel van de repository, waar het testcommando zijn
// dekkingsrapporten schrijft; leeg als de gebruiker er geen opgaf.
func (q *MergeQueue) CoverageReports(ctx context.Context, root string) ([]string, error) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return []string{}, err
	}

	return q.coverageReports(rq.main), nil
}

// SetCoverageReports bewaart die paden; een lege lijst zet de dekking uit. Het geldt vanaf de
// volgende testronde van een item.
func (q *MergeQueue) SetCoverageReports(ctx context.Context, root string, reports []string) error {
	cleaned, err := cleanCoverageReports(reports)
	if err != nil {
		return err
	}
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}
	settings, ok := q.tests.(CoverageSettings)
	if !ok {
		return &Error{Code: CodeUnsupported, Detail: "coverage reports are only possible in the desktop app"}
	}
	if err := settings.SetCoverageReports(rq.main, cleaned); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	q.changed(rq)

	return nil
}

// coverageReports zijn de opgegeven paden voor de repository met hoofdwerkmap main; zonder
// instellingen geen.
func (q *MergeQueue) coverageReports(main string) []string {
	settings, ok := q.tests.(CoverageSettings)
	if !ok {
		return []string{}
	}
	reports, err := settings.CoverageReports(main)
	if err != nil {
		return []string{}
	}
	// Ook wat al bewaard is nog eens nakijken: het instellingenbestand kan met de hand veranderd zijn.
	cleaned, err := cleanCoverageReports(reports)
	if err != nil {
		return []string{}
	}

	return cleaned
}

// cleanCoverageReports maakt van de invoer paden met schuine strepen binnen de repository. Mappen die
// de blijvende proef-worktree bewaart (trialKeep) kunnen niet: een rapport daar zou van een vorige
// ronde kunnen zijn.
func cleanCoverageReports(reports []string) ([]string, error) {
	cleaned := []string{}
	for _, report := range reports {
		report = strings.TrimSpace(strings.ReplaceAll(report, `\`, "/"))
		if report == "" {
			continue
		}
		report = path.Clean(report)
		if len(report) > maxCoveragePath || strings.ContainsFunc(report, unicode.IsControl) {
			return nil, invalidArgument("not a usable path for a coverage report")
		}
		if report == "." || !filepath.IsLocal(filepath.FromSlash(report)) || strings.Contains(report, ":") {
			return nil, invalidArgument("a coverage report is a file inside the repository, as a relative path: " + report)
		}
		for part := range strings.SplitSeq(report, "/") {
			if strings.EqualFold(part, ".git") || slices.Contains(trialKeep, part) {
				return nil, invalidArgument("a coverage report cannot be inside " + part)
			}
		}
		if !slices.Contains(cleaned, report) {
			cleaned = append(cleaned, report)
		}
	}
	if len(cleaned) > maxCoverageReports {
		return nil, invalidArgument(fmt.Sprintf("at most %d coverage reports", maxCoverageReports))
	}

	return cleaned, nil
}

// coverageRun vraagt runTests om na de run de rapporten uit de proef-map te lezen.
type coverageRun struct {
	reports []string
	// Gevuld door runTests: de inhoud per rapport, waarom een rapport er niet is, en de mappen waarin
	// het commando draaide.
	content  map[string][]byte
	problems []string
	roots    []string
}

// prepare haalt rapporten die er al staan weg, zodat wat er na de run staat van deze run is. os.Root
// houdt een symlink uit de branch binnen de proef-map.
func (c *coverageRun) prepare(dir string) {
	c.roots = []string{filepath.ToSlash(dir)}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil && resolved != dir {
		c.roots = append(c.roots, filepath.ToSlash(resolved))
	}
	if linux, err := wslPath(dir); err == nil {
		c.roots = append(c.roots, linux)
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return
	}
	defer func() { _ = root.Close() }() //nolint:errcheck // Alleen een geopende map.

	for _, report := range c.reports {
		if err := root.Remove(report); err != nil && !errors.Is(err, fs.ErrNotExist) {
			c.problems = append(c.problems, report+": an older file could not be removed, so it was not read")
		}
	}
}

// read leest de rapporten na de run, alleen binnen de proef-map en hoogstens maxCoverageBytes.
func (c *coverageRun) read(dir string) {
	c.content = map[string][]byte{}
	root, err := os.OpenRoot(dir)
	if err != nil {
		c.problems = append(c.problems, "the trial merge could not be opened")

		return
	}
	defer func() { _ = root.Close() }() //nolint:errcheck // Alleen een geopende map.

	for _, report := range c.reports {
		if slices.ContainsFunc(c.problems, func(problem string) bool { return strings.HasPrefix(problem, report+":") }) {
			continue
		}
		content, problem := readReport(root, report)
		if problem != "" {
			c.problems = append(c.problems, report+": "+problem)

			continue
		}
		c.content[report] = content
	}
}

func readReport(root *os.Root, report string) (content []byte, problem string) {
	// Eerst kijken wat het is: een named pipe openen zou blijven wachten.
	info, err := root.Stat(report)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, "the test command did not write this file"
	case err != nil:
		return nil, "cannot be read inside the trial merge"
	case !info.Mode().IsRegular():
		return nil, "not a regular file"
	case info.Size() > maxCoverageBytes:
		return nil, fmt.Sprintf("larger than %d MB", maxCoverageBytes>>20)
	}

	file, err := root.Open(report)
	if err != nil {
		return nil, "cannot be read inside the trial merge"
	}
	defer func() { _ = file.Close() }() //nolint:errcheck // Alleen gelezen.

	content, err = io.ReadAll(io.LimitReader(file, maxCoverageBytes+1))
	if err != nil || len(content) > maxCoverageBytes {
		return nil, "cannot be read inside the trial merge"
	}

	return content, ""
}

// coverageOf is de dekking na een run; nil als er niet om gevraagd is, het commando niet liep (er is dan
// niets gelezen) of git hier faalt. De uitslag van de tests geldt hoe dan ook.
func (q *MergeQueue) coverageOf(ctx context.Context, root, base, merge string, run *coverageRun) *QueueCoverage {
	if run == nil || run.content == nil {
		return nil
	}
	coverage, err := q.measureCoverage(ctx, root, base, merge, run)
	if err != nil {
		return nil
	}

	return coverage
}

// measureCoverage legt de gelezen rapporten naast de regels die merge aan base toevoegt of verandert.
func (q *MergeQueue) measureCoverage(ctx context.Context, root, base, merge string, run *coverageRun) (*QueueCoverage, error) {
	result := &QueueCoverage{Commit: merge, Reports: []string{}, Problems: []string{}, Files: []CoverageFile{}, Unmeasured: []string{}}
	result.Problems = append(result.Problems, run.problems...)

	runner := q.workspace.git
	diff, err := runner.Read(ctx, root, "-c", "core.quotePath=false", "diff", "--unified=0", "--no-color", "--no-ext-diff",
		"--find-renames", "--diff-filter=AMR", "--src-prefix=a/", "--dst-prefix=b/", base, merge)
	if err != nil {
		return nil, err
	}
	changed := branchChangedLines(string(diff))
	names := []string{}
	for name := range changed {
		if isCoverable(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)

	sources := map[string][]string{}
	for _, name := range names {
		content, err := runner.BlobAt(ctx, root, merge+":"+name, maxCoverageSource)
		if err == nil && content != nil {
			sources[name] = strings.Split(string(content), "\n")
		}
	}
	modules := q.goModuleNames(ctx, root, merge, names)

	spans := map[string][]coverageSpan{}
	for _, report := range run.reports {
		content, ok := run.content[report]
		if !ok {
			continue
		}
		data, err := parseCoverage(content)
		if err != nil {
			result.Problems = append(result.Problems, report+": "+err.Error())

			continue
		}
		found := map[string][]coverageSpan{}
		for name, list := range data.files {
			var file string
			if data.format == coverageGo {
				file = modules[name]
			} else {
				file = coverageFileName(name, report, run.roots, func(candidate string) bool { return sources[candidate] != nil })
			}
			if sources[file] != nil {
				found[file] = append(found[file], list...)
			}
		}
		if stale := staleCoverage(found, sources); stale != "" {
			result.Problems = append(result.Problems, report+": does not match the tested commit ("+stale+" is shorter than the report says)")

			continue
		}
		result.Reports = append(result.Reports, report)
		for file, list := range found {
			spans[file] = append(spans[file], list...)
		}
	}
	if len(result.Reports) == 0 {
		return result, nil
	}

	for _, name := range names {
		list, ok := spans[name]
		if !ok {
			result.Unmeasured = append(result.Unmeasured, name)

			continue
		}
		measured, uncovered := uncoveredLines(sources[name], changed[name], list)
		result.Measured += measured
		result.Uncovered += len(uncovered)
		if len(uncovered) > 0 && len(result.Files) < maxCoverageFiles {
			result.Files = append(result.Files, CoverageFile{Path: name, Lines: uncovered[:min(len(uncovered), maxCoverageLines)]})
		}
	}

	return result, nil
}

// goModuleNames geeft per naam zoals een Go coverprofile die schrijft (module + pad) het bestand,
// met de go.mod die in de proef-merge het dichtst boven het bestand staat.
func (q *MergeQueue) goModuleNames(ctx context.Context, root, merge string, names []string) map[string]string {
	result := map[string]string{}
	modules := map[string]string{}
	moduleAt := func(dir string) string {
		if module, ok := modules[dir]; ok {
			return module
		}
		module := ""
		content, err := q.workspace.git.BlobAt(ctx, root, merge+":"+path.Join(dir, "go.mod"), maxManifestBytes)
		if err == nil {
			for line := range strings.SplitSeq(string(content), "\n") {
				if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
					module = strings.Trim(strings.TrimSpace(rest), `"`)

					break
				}
			}
		}
		modules[dir] = module

		return module
	}

	for _, name := range names {
		if !isGo(name) {
			continue
		}
		for dir := path.Dir(name); ; dir = path.Dir(dir) {
			if module := moduleAt(dir); module != "" {
				inside := name
				if dir != "." {
					inside = strings.TrimPrefix(name, dir+"/")
				}
				result[module+"/"+inside] = name

				break
			}
			if dir == "." {
				break
			}
		}
	}

	return result
}

// isCoverable zegt of een bestand code is waarvan Go of Vitest de dekking meet.
func isCoverable(name string) bool {
	if strings.HasPrefix(name, "vendor/") || strings.Contains(name, "node_modules/") {
		return false
	}
	if isGo(name) {
		return !isGoTest(name)
	}
	switch path.Ext(name) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts", ".vue", ".svelte":
		return !isTestFile(name) && !strings.HasSuffix(name, ".d.ts")
	}

	return false
}

// staleCoverage geeft een bestand waarvoor het rapport regels noemt die er niet zijn, of leeg.
func staleCoverage(found map[string][]coverageSpan, sources map[string][]string) string {
	for file, spans := range found {
		for _, span := range spans {
			// Eén regel speling: een blok kan eindigen aan het begin van de regel na de laatste.
			if span.to > len(sources[file])+1 {
				return file
			}
		}
	}

	return ""
}

// uncoveredLines telt van de veranderde regels welke het rapport kent, en geeft die geen test
// uitvoerde. Een regel telt als uitgevoerd zodra één stuk dat erover gaat liep. Lege regels,
// commentaar en losse haakjes tellen niet mee: een blok van Go loopt daar ook overheen.
func uncoveredLines(source []string, changed map[int]bool, spans []coverageSpan) (measured int, uncovered []int) {
	numbers := make([]int, 0, len(changed))
	for line := range changed {
		numbers = append(numbers, line)
	}
	slices.Sort(numbers)

	uncovered = []int{}
	for _, line := range numbers {
		if line > len(source) || !isCodeLine(source[line-1]) {
			continue
		}
		known, hit := false, false
		for _, span := range spans {
			if line >= span.from && line <= span.to {
				known = true
				hit = hit || span.hit
			}
		}
		if !known {
			continue
		}
		measured++
		if !hit {
			uncovered = append(uncovered, line)
		}
	}

	return measured, uncovered
}

func isCodeLine(line string) bool {
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "//") || strings.HasPrefix(line, "/*") || strings.HasPrefix(line, "* ") || line == "*" {
		return false
	}

	return strings.Trim(line, "{}()[];, \t\r*/") != ""
}

// SendCoverage geeft de agent in de worktree op path de opdracht tests te schrijven voor de
// veranderde regels die geen test uitvoert, zoals Send to agent van de wachtrij.
func (q *MergeQueue) SendCoverage(ctx context.Context, root, path string) (FeedbackDelivery, error) {
	list, err := q.List(ctx, root)
	if err != nil {
		return FeedbackDelivery{}, err
	}
	item, ok := findItem(list.Items, path)
	if !ok {
		return FeedbackDelivery{}, &Error{Code: CodeNotFound, Detail: path}
	}
	coverage := item.Coverage
	if coverage == nil || coverage.Commit != item.Merge || len(coverage.Files) == 0 {
		return FeedbackDelivery{}, &Error{Code: CodeNoQueueFeedback, Detail: item.Branch}
	}

	return q.worktrees.agentTerminals().deliver(item.Path, "request", func(id string) string {
		return coveragePrompt(item.Branch, list.Base, id, *coverage)
	}), nil
}

// coveragePrompt is de opdracht: precies deze regels, en niets aan de lat veranderen.
func coveragePrompt(branch, base, id string, coverage QueueCoverage) string {
	header := "Git Client MX coverage"
	if id != "" {
		header += " (request " + id + ")"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s: no test executes %d of the lines your branch %s adds or changes.\n", header, coverage.Uncovered, branch)
	fmt.Fprintf(&b, "The line numbers are those of the trial merge into %s that the merge queue tested.\n\n", base)
	listed := 0
	writeList(&b, coverage.Files, maxFeedbackFiles, func(file CoverageFile) string {
		listed += len(file.Lines)

		return literalLine(file.Path, 300) + ": " + lineRanges(file.Lines)
	})
	if listed < coverage.Uncovered {
		fmt.Fprintf(&b, "(%d more lines are not listed.)\n", coverage.Uncovered-listed)
	}
	b.WriteString("\nWrite tests that execute these lines and check what they do, not tests that only touch them. " +
		"Do not exclude files from coverage or add ignore comments. If a line cannot reasonably be tested, say why. " +
		"Commit, then call the git-client-mx tool report_status with state done.")

	return b.String()
}

// lineRanges maakt van oplopende regelnummers "3-5, 9".
func lineRanges(lines []int) string {
	parts := []string{}
	for i := 0; i < len(lines); {
		j := i
		for j+1 < len(lines) && lines[j+1] == lines[j]+1 {
			j++
		}
		if j == i {
			parts = append(parts, fmt.Sprint(lines[i]))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", lines[i], lines[j]))
		}
		i = j + 1
	}

	return strings.Join(parts, ", ")
}
