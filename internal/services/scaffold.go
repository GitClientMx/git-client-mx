package services

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/events"
	"git-client-mx/internal/git"
	"git-client-mx/internal/scaffold"
)

// De wizard New project: van "wat wil je maken" naar een repository met een skelet dat bouwt, getest is en gecommit.
// De kennis per ecosysteem staat in package scaffold; deze service controleert de keuzes, laat het plan zien en voert het
// uit: de generator, de bestanden van de app, git init, een rooktest en de eerste commit.

// toolProbeTimeout is hoe lang de versie van één programma mag duren; java en gradle starten traag.
const toolProbeTimeout = 20 * time.Second

// toolCacheAge is hoe lang een gevonden versie geldt. Wie net iets installeerde, vraagt met fresh opnieuw.
const toolCacheAge = 10 * time.Minute

// outputTail is hoeveel van het einde van de uitvoer van een commando de service bewaart voor een foutmelding.
const outputTail = 4000

// ScaffoldService maakt nieuwe projecten met de recepten van package scaffold.
type ScaffoldService struct {
	git      *git.Runner
	notifier Notifier
	run      CommandRunner
	windows  bool

	mu    sync.Mutex
	busy  map[string]bool
	tools map[string]cachedTool
}

type cachedTool struct {
	status ToolStatus
	at     time.Time
}

// NewScaffoldService maakt een ScaffoldService. run is nil voor de standaardshell; de desktop-app geeft desktop.RunShell
// mee, zodat annuleren ook stopt wat een generator startte (npm, gradle).
func NewScaffoldService(runner *git.Runner, run CommandRunner, notifier Notifier) *ScaffoldService {
	if run == nil {
		run = runShell
	}

	return &ScaffoldService{
		git: runner, run: run, notifier: notifierOrSilent(notifier), windows: runtime.GOOS == "windows",
		busy: map[string]bool{}, tools: map[string]cachedTool{},
	}
}

// ProjectCatalog is alles wat de wizard kan aanbieden.
type ProjectCatalog struct {
	Goals   []scaffold.Goal   `json:"goals"`
	Recipes []scaffold.Recipe `json:"recipes"`
	Tools   []scaffold.Tool   `json:"tools"`
	Extras  []scaffold.Extra  `json:"extras"`
	Forges  []scaffold.Forge  `json:"forges"`
}

// Catalog geeft de recepten, programma's, extra's en forges van de wizard.
func (s *ScaffoldService) Catalog() ProjectCatalog {
	return ProjectCatalog{Goals: scaffold.Goals, Recipes: scaffold.Recipes(), Tools: scaffold.Tools, Extras: scaffold.Extras, Forges: scaffold.Forges}
}

// ToolStatus zegt of een programma op deze computer staat.
type ToolStatus struct {
	ID    string `json:"id"`
	Found bool   `json:"found"`
	// Version is de eerste regel die het programma over zijn versie gaf; leeg als het niet gevonden is.
	Version string `json:"version"`
}

// CheckTools kijkt welke van de programma's ids op deze computer staan, tegelijk. Een uitkomst geldt een paar minuten;
// fresh vraagt het opnieuw, na een installatie. Een onbekend id is een ongeldig argument.
func (s *ScaffoldService) CheckTools(ctx context.Context, ids []string, fresh bool) ([]ToolStatus, error) {
	tools := make([]scaffold.Tool, 0, len(ids))
	for _, id := range ids {
		tool, ok := scaffold.ToolByID(id)
		if !ok {
			return nil, invalidArgument("unknown tool " + id)
		}
		tools = append(tools, tool)
	}

	out := make([]ToolStatus, len(tools))
	var wg sync.WaitGroup
	for i, tool := range tools {
		if status, ok := s.cachedTool(tool.ID, fresh); ok {
			out[i] = status

			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = s.probe(ctx, tool)
		}()
	}
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return nil, &Error{Code: CodeCancelled}
	}

	return out, nil
}

func (s *ScaffoldService) cachedTool(id string, fresh bool) (ToolStatus, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cached, ok := s.tools[id]
	if !ok || fresh || time.Since(cached.at) > toolCacheAge {
		return ToolStatus{}, false
	}

	return cached.status, true
}

// probe draait het versiecommando van tool. Het programma is er als dat met exitcode 0 eindigt: zo telt ook de
// Python-stub van de Microsoft Store, die wel op het pad staat, als niet gevonden.
func (s *ScaffoldService) probe(ctx context.Context, tool scaffold.Tool) ToolStatus {
	ctx, cancel := context.WithTimeout(ctx, toolProbeTimeout)
	defer cancel()

	home, err := os.UserHomeDir()
	if err != nil {
		home = os.TempDir()
	}

	var out tailBuffer
	code, err := s.run(ctx, home, tool.Probe, &out)
	status := ToolStatus{ID: tool.ID, Found: err == nil && code == 0}
	if status.Found {
		status.Version = versionLine(out.String())
	}
	if ctx.Err() == nil {
		s.mu.Lock()
		s.tools[tool.ID] = cachedTool{status: status, at: time.Now()}
		s.mu.Unlock()
	}

	return status
}

func versionLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			if len(line) > 120 {
				line = line[:120]
			}

			return line
		}
	}

	return ""
}

// ProjectRequest zijn de keuzes van de gebruiker in de wizard.
type ProjectRequest struct {
	Recipe string `json:"recipe"`
	// Choice is de variant van het recept; leeg is de standaard.
	Choice string `json:"choice"`
	// Source is het adres van de sjabloon-repository, bij een recept dat er een nodig heeft (scaffold.TemplateRecipe).
	Source string `json:"source"`
	Parent string `json:"parent"`
	Name   string `json:"name"`
	// Branch is de eerste branch; leeg is init.defaultBranch of main.
	Branch string `json:"branch"`
	// Extras zijn de ID's van de gekozen scaffold.Extras; Forge is de forge van het CI-bestand.
	Extras []string `json:"extras"`
	Forge  string   `json:"forge"`
	// Gitignore zet de .gitignore van de app voor het ecosysteem erbij, als de generator er geen maakte.
	Gitignore bool `json:"gitignore"`
	// License, Holder en Year zijn een licentie uit de sjablonen van de app, zoals bij New repository.
	License string `json:"license"`
	Holder  string `json:"holder"`
	Year    int    `json:"year"`
}

// ProjectStepKind is de soort van een stap.
type ProjectStepKind string

// De soorten stappen, in de volgorde waarin ze draaien. Alle waarden staan in dit blok.
const (
	StepGenerate ProjectStepKind = "generate"
	StepFiles    ProjectStepKind = "files"
	StepGitInit  ProjectStepKind = "git-init"
	StepSmoke    ProjectStepKind = "smoke"
	StepCommit   ProjectStepKind = "commit"
)

// ProjectStep is één stap van het plan.
type ProjectStep struct {
	Kind  ProjectStepKind `json:"kind"`
	Title string          `json:"title"`
	// Command is wat er draait, of bij StepFiles de bestanden.
	Command string `json:"command"`
	// Dir is de map waarin het commando draait.
	Dir string `json:"dir"`
}

// ProjectEntry is een bestand of map in de boom van het nieuwe project.
type ProjectEntry struct {
	Path string `json:"path"`
	// App zegt dat de app het schrijft; anders komt het van de generator.
	App bool `json:"app"`
}

// ProjectPlan is wat de wizard laat zien voordat er iets gebeurt.
type ProjectPlan struct {
	Dest  string         `json:"dest"`
	Steps []ProjectStep  `json:"steps"`
	Tree  []ProjectEntry `json:"tree"`
}

// prepared is een gecontroleerd verzoek met alles wat uitvoeren nodig heeft.
type prepared struct {
	recipe scaffold.Recipe
	params scaffold.Params
	plan   scaffold.Plan
	dest   string
	parent string
	branch string
	steps  []ProjectStep
	// starter zijn de .gitignore en de licentie: bestanden die een bestand van de generator niet vervangen.
	starter map[string]string
}

// PlanProject controleert de keuzes en geeft het plan: de stappen met hun commando's en de boom van het project. Er
// gebeurt nog niets. Een naam of keuze die niet past, is een ongeldig argument met de reden.
func (s *ScaffoldService) PlanProject(ctx context.Context, request ProjectRequest) (ProjectPlan, error) {
	prep, err := s.prepare(ctx, request)
	if err != nil {
		return ProjectPlan{}, err
	}

	tree := make([]ProjectEntry, 0, len(prep.recipe.Preview)+len(prep.plan.Files)+len(prep.starter))
	seen := map[string]bool{}
	add := func(path string, app bool) {
		if !seen[path] {
			seen[path] = true
			tree = append(tree, ProjectEntry{Path: path, App: app})
		}
	}
	for _, path := range prep.recipe.Preview {
		path = strings.NewReplacer("<Name>", prep.params.Name, "<module>", prep.params.Module).Replace(path)
		add(s.solutionFile(path), false)
	}
	for _, name := range sortedNames(prep.starter) {
		add(name, true)
	}
	for _, file := range prep.plan.Files {
		add(file.Path, true)
	}

	return ProjectPlan{Dest: prep.dest, Steps: prep.steps, Tree: tree}, nil
}

func (s *ScaffoldService) prepare(ctx context.Context, request ProjectRequest) (prepared, error) {
	recipe, ok := scaffold.RecipeByID(request.Recipe)
	if !ok {
		return prepared{}, invalidArgument("unknown recipe")
	}
	if problem := scaffold.CheckName(recipe, request.Name); problem != "" {
		return prepared{}, &Error{Code: CodeInvalidFolderName, Detail: problem}
	}
	dest, err := destination(request.Parent, request.Name)
	if err != nil {
		return prepared{}, err
	}
	params, err := scaffold.NewParams(recipe, request.Name, request.Choice, s.windows)
	if err != nil {
		return prepared{}, invalidArgument(err.Error())
	}
	if recipe.NeedsSource {
		if params, err = params.WithSource(strings.TrimSpace(request.Source)); err != nil {
			return prepared{}, invalidArgument(err.Error())
		}
	}
	plan, err := scaffold.MakePlan(recipe, params, request.Extras, request.Forge)
	if err != nil {
		return prepared{}, invalidArgument(err.Error())
	}

	starter, err := starterOutput(StarterFiles{Gitignore: gitignoreFor(recipe, request.Gitignore), License: request.License, Holder: request.Holder, Year: request.Year})
	if err != nil {
		return prepared{}, err
	}

	branch := request.Branch
	if branch == "" {
		if branch, err = defaultBranch(ctx, s.git); err != nil {
			return prepared{}, err
		}
	}

	parent := filepath.Clean(request.Parent)
	prep := prepared{recipe: recipe, params: params, plan: plan, dest: dest, parent: parent, branch: branch, starter: starter}
	var generate []ProjectStep
	for i, command := range plan.Commands {
		dir := dest
		if i == 0 && recipe.CreatesFolder {
			dir = parent
		}
		generate = append(generate, ProjectStep{Kind: StepGenerate, Title: "Run " + firstWord(command), Command: command, Dir: dir})
	}
	var files []ProjectStep
	if names := fileNames(prep); len(names) > 0 {
		files = append(files, ProjectStep{Kind: StepFiles, Title: "Add the files of the app", Command: strings.Join(names, "  "), Dir: dest})
	}
	if recipe.FilesFirst() {
		prep.steps = slices.Concat(files, generate)
	} else {
		prep.steps = slices.Concat(generate, files)
	}
	prep.steps = append(prep.steps, ProjectStep{Kind: StepGitInit, Title: "Start the repository", Command: "git init -b " + branch, Dir: dest})
	if plan.Smoke != "" {
		prep.steps = append(prep.steps, ProjectStep{Kind: StepSmoke, Title: "Build and test once", Command: plan.Smoke, Dir: dest})
	}
	prep.steps = append(prep.steps, ProjectStep{Kind: StepCommit, Title: "Make the first commit", Command: `git commit -m "` + commitMessage(recipe) + `"`, Dir: dest})

	return prep, nil
}

// gitignoreFor is het .gitignore-sjabloon van de app bij het ecosysteem van recipe, of "" als de gebruiker er geen wil.
func gitignoreFor(recipe scaffold.Recipe, wanted bool) string {
	if !wanted {
		return ""
	}

	return map[scaffold.Family]string{
		scaffold.FamilyGo: "Go", scaffold.FamilyNode: "Node", scaffold.FamilyDotNet: "DotNet",
		scaffold.FamilyJava: "Java", scaffold.FamilyPython: "Python", scaffold.FamilyPHP: "PHP",
	}[recipe.Family]
}

// solutionFile past de oplossing in de voorbeeldboom aan de .NET SDK aan: voor versie 10 maakt dotnet new sln een .sln
// in plaats van een .slnx. Zonder bekende versie blijft het .slnx, wat de SDK van winget en CI maakt.
func (s *ScaffoldService) solutionFile(path string) string {
	if !strings.HasSuffix(path, ".slnx") {
		return path
	}
	s.mu.Lock()
	cached, ok := s.tools["dotnet"]
	s.mu.Unlock()
	if !ok || !cached.status.Found {
		return path
	}
	major, _, _ := strings.Cut(cached.status.Version, ".")
	if n, err := strconv.Atoi(major); err == nil && n < 10 {
		return strings.TrimSuffix(path, "x")
	}

	return path
}

func commitMessage(recipe scaffold.Recipe) string {
	if recipe.NeedsSource {
		return "Start the project from a template"
	}

	article := "a"
	if strings.ContainsRune("AEIOU", rune(recipe.Name[0])) {
		article = "an"
	}

	return "Start " + article + " " + recipe.Name + " project"
}

func firstWord(command string) string {
	word, _, _ := strings.Cut(command, " ")

	return word
}

func fileNames(prep prepared) []string {
	names := sortedNames(prep.starter)
	for _, file := range prep.plan.Files {
		names = append(names, file.Path)
	}

	return names
}

func sortedNames(files map[string]string) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)

	return names
}

// ProjectResult is hoe het maken afliep. Het project staat er; Warnings zeggen wat niet lukte zonder dat het project
// daarom weg moest, zoals een rooktest die faalde of een commit zonder user.name.
type ProjectResult struct {
	Dest     string   `json:"dest"`
	Warnings []string `json:"warnings"`
	// Kept zijn de bestanden van de app die niet geschreven zijn, omdat de generator er al een maakte.
	Kept []string `json:"kept"`
}

// CreateProject maakt het project zoals PlanProject het liet zien. De voortgang komt als events.NameScaffoldProgress,
// met de index van de stap. Faalt de generator, of wordt het afgebroken (via de context), dan haalt de app weg wat hij
// maakte en is de fout generator_failed of cancelled. Een rooktest die faalt of een commit die niet lukt, laat het
// project staan, met een waarschuwing in het resultaat.
func (s *ScaffoldService) CreateProject(ctx context.Context, request ProjectRequest) (ProjectResult, error) {
	prep, err := s.prepare(ctx, request)
	if err != nil {
		return ProjectResult{}, err
	}
	if _, err := s.git.CheckBranchName(ctx, prep.parent, prep.branch); err != nil {
		return ProjectResult{}, toError(err)
	}

	release, err := s.claim(prep.dest)
	if err != nil {
		return ProjectResult{}, err
	}
	defer release()

	created, err := s.makeProjectFolder(prep)
	if err != nil {
		return ProjectResult{}, err
	}

	result := ProjectResult{Dest: prep.dest}
	for i, step := range prep.steps {
		if err := s.runStep(ctx, prep, i, step, &result); err != nil {
			if ctx.Err() != nil {
				err = &Error{Code: CodeCancelled}
			}

			return ProjectResult{}, withCleanup(err, prep.dest, func() error { return removeAttempt(prep.dest, created) })
		}
	}

	return result, nil
}

// makeProjectFolder maakt de lege map van het project, of laat hem aan de generator als die hem zelf maakt. Een map
// die er al is, mag alleen als hij leeg is en de generator hem niet zelf maakt. created zegt of de map na afloop
// helemaal weg mag.
func (s *ScaffoldService) makeProjectFolder(prep prepared) (created bool, err error) {
	if prep.recipe.CreatesFolder {
		if _, err := os.Lstat(prep.dest); err == nil {
			return false, &Error{Code: CodeDestinationExists, Detail: prep.dest}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return false, toError(err)
		}

		return true, nil
	}

	created, err = makeDestination(prep.dest)
	if err != nil || created {
		return created, err
	}
	empty, err := isEmptyDir(prep.dest)
	if err != nil {
		return false, toError(err)
	}
	if !empty {
		return false, &Error{Code: CodeDestinationExists, Detail: prep.dest}
	}

	return false, nil
}

// runStep voert één stap uit. Een fout van de rooktest of de commit komt als waarschuwing in result; alleen afbreken
// maakt daar een fout van.
func (s *ScaffoldService) runStep(ctx context.Context, prep prepared, index int, step ProjectStep, result *ProjectResult) error {
	report := func(state events.ScaffoldState, detail string) {
		events.ScaffoldProgressEvent.Emit(s.notifier, events.ScaffoldProgress{Dest: prep.dest, Step: index, State: state, Detail: detail})
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	report(events.ScaffoldRunning, "")

	switch step.Kind {
	case StepGenerate, StepSmoke:
		out := &progressWriter{emit: func(chunk string) {
			events.ScaffoldProgressEvent.Emit(s.notifier, events.ScaffoldProgress{Dest: prep.dest, Step: index, State: events.ScaffoldOutput, Output: chunk})
		}}
		code, err := s.run(ctx, step.Dir, step.Command, out)
		if err == nil && code == 0 {
			// Een sjabloon begint zonder zijn eigen geschiedenis: het project krijgt straks een eigen eerste commit.
			if step.Kind == StepGenerate && prep.recipe.NeedsSource {
				if err := removeWithRetry(func() error { return os.RemoveAll(filepath.Join(prep.dest, ".git")) }); err != nil {
					report(events.ScaffoldFailed, err.Error())

					return toError(err)
				}
			}
			report(events.ScaffoldDone, "")

			return nil
		}
		if ctx.Err() != nil {
			report(events.ScaffoldFailed, "Canceled")

			return ctx.Err()
		}
		detail := fmt.Sprintf("exit code %d", code)
		if err != nil {
			detail = err.Error()
		}
		report(events.ScaffoldFailed, detail)
		if step.Kind == StepSmoke {
			result.Warnings = append(result.Warnings, "The first build and test failed ("+detail+"). The project is there; the output shows what to fix.")

			return nil
		}

		return &Error{Code: CodeGeneratorFailed, Detail: strings.TrimSpace(step.Command + " ended with " + detail + "\n\n" + out.tail.String())}
	case StepFiles:
		kept, err := writeProjectFiles(prep)
		if err != nil {
			report(events.ScaffoldFailed, err.Error())

			return toError(err)
		}
		result.Kept = kept
		detail := ""
		if len(kept) > 0 {
			detail = "Kept from the generator: " + strings.Join(kept, ", ")
		}
		report(events.ScaffoldDone, detail)
	case StepGitInit:
		if _, err := os.Lstat(filepath.Join(prep.dest, ".git")); err == nil {
			report(events.ScaffoldSkipped, "The generator already made a repository")

			return nil
		}
		if err := s.git.Init(ctx, prep.dest, prep.branch); err != nil {
			report(events.ScaffoldFailed, err.Error())

			return toError(err)
		}
		report(events.ScaffoldDone, "")
	case StepCommit:
		if err := s.commitAll(ctx, prep); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			message := describeCommitError(err)
			report(events.ScaffoldFailed, message)
			result.Warnings = append(result.Warnings, message)

			return nil
		}
		report(events.ScaffoldDone, "")
	}

	return nil
}

func (s *ScaffoldService) commitAll(ctx context.Context, prep prepared) error {
	if err := s.git.Stage(ctx, prep.dest, []string{"."}); err != nil {
		return err
	}
	if err := s.git.StageExecutable(ctx, prep.dest, prep.recipe.Executables()); err != nil {
		return err
	}

	return s.git.Commit(ctx, prep.dest, commitMessage(prep.recipe), false)
}

func describeCommitError(err error) string {
	var serviceErr *Error
	if errors.As(toError(err), &serviceErr) && serviceErr.Code == CodeNoIdentity {
		return "The first commit was not made: git needs your name and email (user.name and user.email). The files are staged."
	}

	return "The first commit was not made: " + err.Error()
}

// writeProjectFiles schrijft de bestanden van het recept (die vervangen wat de generator op die plek zette) en daarna
// de extra's, de .gitignore en de licentie (die een bestand van de generator laten staan). Het geeft de namen van die
// laatste die er al waren.
func writeProjectFiles(prep prepared) (kept []string, err error) {
	for _, file := range prep.plan.Files {
		target, err := projectPath(prep.dest, file.Path)
		if err != nil {
			return kept, err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return kept, err
		}
		if file.Replace {
			if err := os.WriteFile(target, []byte(file.Content), 0o644); err != nil {
				return kept, err
			}

			continue
		}
		skipped, err := writeStarterFiles(filepath.Dir(target), map[string]string{filepath.Base(target): file.Content})
		if err != nil {
			return kept, err
		}
		if len(skipped) > 0 {
			kept = append(kept, file.Path)
		}
	}

	skipped, err := writeStarterFiles(prep.dest, prep.starter)
	slices.Sort(skipped)

	return append(kept, skipped...), err
}

// projectPath is path (met /) in de map dest. Een pad dat eruit zou lopen is een fout; de paden komen uit de recepten,
// maar een naam zit erin.
func projectPath(dest, path string) (string, error) {
	target := filepath.Join(dest, filepath.FromSlash(path))
	rel, err := filepath.Rel(dest, target)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", invalidArgument("a file of the project would land outside its folder: " + path)
	}

	return target, nil
}

// claim zorgt dat er per map maar één project tegelijk gemaakt wordt.
func (s *ScaffoldService) claim(dest string) (func(), error) {
	key := dest
	if runtime.GOOS != "linux" {
		key = strings.ToLower(key)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[key] {
		return nil, &Error{Code: CodeBusy, Detail: dest}
	}
	s.busy[key] = true

	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.busy, key)
	}, nil
}

// progressWriter stuurt wat een commando schrijft als stukken naar de weergave en houdt het einde bij voor een
// foutmelding.
type progressWriter struct {
	emit func(string)
	tail tailBuffer
}

func (w *progressWriter) Write(p []byte) (int, error) {
	if len(p) > 0 {
		w.emit(string(p))
		_, _ = w.tail.Write(p)
	}

	return len(p), nil
}

// tailBuffer bewaart de laatste outputTail bytes van wat erin geschreven is.
type tailBuffer struct {
	mu   sync.Mutex
	data []byte
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.data = append(b.data, p...)
	if extra := len(b.data) - outputTail; extra > 0 {
		b.data = b.data[extra:]
	}

	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return string(b.data)
}
