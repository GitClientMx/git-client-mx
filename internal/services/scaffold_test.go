package services

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"git-client-mx/internal/events"
	"git-client-mx/internal/git"
	"git-client-mx/internal/scaffold"
)

// scriptedRunner speelt de generators na: per begin van een commando wat het in de map doet en met welke exitcode het
// eindigt. Zo test de service zijn stappen zonder npm, dotnet of uv.
type scriptedRunner struct {
	mu    sync.Mutex
	calls [][2]string
	steps map[string]func(ctx context.Context, dir string, out io.Writer) int
}

func (r *scriptedRunner) run(ctx context.Context, dir, command string, out io.Writer) (int, error) {
	r.mu.Lock()
	r.calls = append(r.calls, [2]string{dir, command})
	r.mu.Unlock()

	for prefix, step := range r.steps {
		if strings.HasPrefix(command, prefix) {
			code := step(ctx, dir, out)
			if err := ctx.Err(); err != nil {
				return -1, err
			}

			return code, nil
		}
	}

	return 0, nil
}

func (r *scriptedRunner) commands() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	var commands []string
	for _, call := range r.calls {
		commands = append(commands, call[1])
	}

	return commands
}

func newScaffold(t *testing.T, steps map[string]func(ctx context.Context, dir string, out io.Writer) int) (*ScaffoldService, *scriptedRunner, *fakeNotifier, string) {
	t.Helper()

	newEnv(t) // slaat de test over zonder git
	runner := &scriptedRunner{steps: steps}
	notifier := &fakeNotifier{}

	return NewScaffoldService(git.NewRunner(), runner.run, notifier), runner, notifier, t.TempDir()
}

func goModInit(t *testing.T) func(context.Context, string, io.Writer) int {
	return func(_ context.Context, dir string, out io.Writer) int {
		writeIn(t, dir, "go.mod", "module example.com/shop\n")
		_, _ = io.WriteString(out, "go: creating new go.mod\n")

		return 0
	}
}

func scaffoldStates(notifier *fakeNotifier) []string {
	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	var states []string
	for _, event := range notifier.events {
		if p, ok := event.(events.ScaffoldProgress); ok && p.State != events.ScaffoldOutput {
			states = append(states, string(p.State))
		}
	}

	return states
}

func TestCreateProjectRunsThePlan(t *testing.T) {
	scaffolds, runner, notifier, parent := newScaffold(t, map[string]func(context.Context, string, io.Writer) int{"go mod init": goModInit(t)})

	request := ProjectRequest{
		Recipe: "go", Parent: parent, Name: "shop", Branch: "trunk", Extras: []string{"readme", "ci", "agents"}, Forge: "gitlab",
		Gitignore: true, License: "MIT", Holder: "Ann Example", Year: 2026,
	}
	plan, err := scaffolds.PlanProject(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(parent, "shop")
	if plan.Dest != dest || len(plan.Steps) != 5 {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.Steps[0].Command != "go mod init example.com/shop" || plan.Steps[2].Command != "git init -b trunk" {
		t.Errorf("steps = %+v", plan.Steps)
	}

	result, err := scaffolds.CreateProject(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if result.Dest != dest || len(result.Warnings) != 0 {
		t.Errorf("result = %+v", result)
	}

	for _, name := range []string{"go.mod", "main.go", "main_test.go", "README.md", ".gitlab-ci.yml", "AGENTS.md", "CLAUDE.md", ".gitignore", "LICENSE"} {
		if _, err := os.Stat(filepath.Join(dest, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	license, _ := os.ReadFile(filepath.Join(dest, "LICENSE"))
	if !strings.Contains(string(license), "2026 Ann Example") {
		t.Errorf("LICENSE = %.80s", license)
	}

	if got := runInOut(t, dest, "log", "--format=%s", "trunk"); strings.TrimSpace(got) != "Start a Go module project" {
		t.Errorf("log = %q", got)
	}
	if got := runInOut(t, dest, "status", "--porcelain"); got != "" {
		t.Errorf("not everything was committed: %q", got)
	}

	if got := runner.commands(); !slices.Equal(got, []string{"go mod init example.com/shop", "go build ./... && go test ./..."}) {
		t.Errorf("commands = %q", got)
	}
	want := []string{"running", "done", "running", "done", "running", "done", "running", "done", "running", "done"}
	if got := scaffoldStates(notifier); !slices.Equal(got, want) {
		t.Errorf("states = %q", got)
	}
}

func TestCreateProjectCleansUpAfterAFailingGenerator(t *testing.T) {
	scaffolds, _, _, parent := newScaffold(t, map[string]func(context.Context, string, io.Writer) int{
		"go mod init": func(_ context.Context, dir string, out io.Writer) int {
			writeIn(t, dir, "half.txt", "x")
			_, _ = io.WriteString(out, "go: invalid module path\n")

			return 1
		},
	})

	_, err := scaffolds.CreateProject(context.Background(), ProjectRequest{Recipe: "go", Parent: parent, Name: "shop"})
	assertCode(t, err, CodeGeneratorFailed)
	if !strings.Contains(err.Error(), "invalid module path") {
		t.Errorf("err = %v", err)
	}
	assertEntries(t, filepath.Join(parent, "shop"), nil)
}

func TestCreateProjectKeepsTheProjectWhenTheSmokeTestFails(t *testing.T) {
	scaffolds, _, notifier, parent := newScaffold(t, map[string]func(context.Context, string, io.Writer) int{
		"go mod init": goModInit(t),
		"go build":    func(context.Context, string, io.Writer) int { return 2 },
	})

	result, err := scaffolds.CreateProject(context.Background(), ProjectRequest{Recipe: "go", Parent: parent, Name: "shop"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "exit code 2") {
		t.Errorf("warnings = %q", result.Warnings)
	}
	if got := scaffoldStates(notifier); !slices.Contains(got, "failed") || got[len(got)-1] != "done" {
		t.Errorf("states = %q", got)
	}
	if got := runInOut(t, result.Dest, "log", "--oneline"); got == "" {
		t.Error("the first commit is missing")
	}
}

func TestCreateProjectKeepsWhatTheGeneratorMade(t *testing.T) {
	scaffolds, _, _, parent := newScaffold(t, map[string]func(context.Context, string, io.Writer) int{
		"go mod init": func(ctx context.Context, dir string, out io.Writer) int {
			writeIn(t, dir, "README.md", "# Mine\n")

			return goModInit(t)(ctx, dir, out)
		},
	})

	result, err := scaffolds.CreateProject(context.Background(), ProjectRequest{Recipe: "go", Parent: parent, Name: "shop", Extras: []string{"readme"}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(result.Kept, []string{"README.md"}) {
		t.Errorf("kept = %q", result.Kept)
	}
	if got, _ := os.ReadFile(filepath.Join(result.Dest, "README.md")); string(got) != "# Mine\n" {
		t.Errorf("README.md = %q", got)
	}
}

func TestCreateProjectRefusesAFolderInUse(t *testing.T) {
	scaffolds, runner, _, parent := newScaffold(t, nil)
	writeIn(t, parent, "shop/notes.txt", "mine")

	_, err := scaffolds.CreateProject(context.Background(), ProjectRequest{Recipe: "go", Parent: parent, Name: "shop"})
	assertCode(t, err, CodeDestinationExists)

	if err := os.Mkdir(filepath.Join(parent, "desk"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Wails maakt de map zelf: ook een lege map die er al is, is dan in de weg.
	_, err = scaffolds.CreateProject(context.Background(), ProjectRequest{Recipe: "wails", Parent: parent, Name: "desk"})
	assertCode(t, err, CodeDestinationExists)

	if len(runner.commands()) != 0 {
		t.Errorf("ran %q", runner.commands())
	}
	if got, _ := os.ReadFile(filepath.Join(parent, "shop", "notes.txt")); string(got) != "mine" {
		t.Error("a file of the user was touched")
	}
}

func TestCreateProjectRunsAFolderMakingGeneratorInTheParent(t *testing.T) {
	scaffolds, runner, _, parent := newScaffold(t, map[string]func(context.Context, string, io.Writer) int{
		"wails3 init": func(_ context.Context, dir string, _ io.Writer) int {
			writeIn(t, filepath.Join(dir, "desk"), "main.go", "package main\n")

			return 0
		},
	})

	result, err := scaffolds.CreateProject(context.Background(), ProjectRequest{Recipe: "wails", Choice: "react", Parent: parent, Name: "desk"})
	if err != nil {
		t.Fatal(err)
	}
	runner.mu.Lock()
	first := runner.calls[0]
	runner.mu.Unlock()
	if first[0] != parent || first[1] != "wails3 init -n desk -d . -t react -templatefromdefaults=false -q" {
		t.Errorf("first call = %q", first)
	}
	if _, err := os.Stat(filepath.Join(result.Dest, ".git")); err != nil {
		t.Error(err)
	}
}

func TestCreateProjectCancelRemovesTheFolder(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	scaffolds, _, _, parent := newScaffold(t, map[string]func(context.Context, string, io.Writer) int{
		"go mod init": func(ctx context.Context, dir string, _ io.Writer) int {
			writeIn(t, dir, "go.mod", "module x\n")
			cancel()
			<-ctx.Done()

			return -1
		},
	})

	_, err := scaffolds.CreateProject(ctx, ProjectRequest{Recipe: "go", Parent: parent, Name: "shop"})
	assertCode(t, err, CodeCancelled)
	assertEntries(t, filepath.Join(parent, "shop"), nil)
}

func TestCreateProjectFromATemplateStartsAFreshHistory(t *testing.T) {
	scaffolds, runner, _, parent := newScaffold(t, map[string]func(context.Context, string, io.Writer) int{
		"git clone": func(_ context.Context, dir string, _ io.Writer) int {
			runIn(t, dir, "init", "--quiet")
			writeIn(t, dir, "template.txt", "from the team\n")
			runIn(t, dir, "add", ".")
			runIn(t, dir, "commit", "--quiet", "-m", "history of the template")

			return 0
		},
	})

	request := ProjectRequest{Recipe: "template", Source: "https://forge.example/team/template.git", Parent: parent, Name: "shop"}
	result, err := scaffolds.CreateProject(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if got := runner.commands()[0]; got != "git clone --depth 1 -- https://forge.example/team/template.git ." {
		t.Errorf("clone = %q", got)
	}
	if got := strings.TrimSpace(runInOut(t, result.Dest, "log", "--format=%s")); got != "Start the project from a template" {
		t.Errorf("log = %q", got)
	}

	request.Source = "ext::sh -c calc"
	request.Name = "other"
	_, err = scaffolds.PlanProject(context.Background(), request)
	assertCode(t, err, CodeInvalidArgument)
}

func TestPlanProjectChecksTheChoices(t *testing.T) {
	scaffolds, _, _, parent := newScaffold(t, nil)

	for _, tc := range []struct {
		request ProjectRequest
		code    string
	}{
		{ProjectRequest{Recipe: "nope", Parent: parent, Name: "a"}, CodeInvalidArgument},
		{ProjectRequest{Recipe: "fastapi", Parent: parent, Name: "Orders"}, CodeInvalidFolderName},
		{ProjectRequest{Recipe: "go", Parent: parent, Name: "a&b"}, CodeInvalidFolderName},
		{ProjectRequest{Recipe: "go", Parent: "relative", Name: "a"}, CodeInvalidArgument},
		{ProjectRequest{Recipe: "go", Parent: parent, Name: "a", Choice: "evil"}, CodeInvalidArgument},
		{ProjectRequest{Recipe: "classlib", Parent: parent, Name: "a", Extras: []string{"docker"}}, CodeInvalidArgument},
		{ProjectRequest{Recipe: "go", Parent: parent, Name: "a", License: "WTFPL"}, CodeInvalidArgument},
	} {
		_, err := scaffolds.PlanProject(context.Background(), tc.request)
		assertCode(t, err, tc.code)
	}
}

func TestCheckTools(t *testing.T) {
	scaffolds, runner, _, _ := newScaffold(t, map[string]func(context.Context, string, io.Writer) int{
		"go version": func(_ context.Context, _ string, out io.Writer) int {
			_, _ = io.WriteString(out, "\ngo version go1.25.4 windows/amd64\n")

			return 0
		},
		"python --version": func(_ context.Context, _ string, out io.Writer) int {
			_, _ = io.WriteString(out, "Python was not found; run without arguments to install from the Microsoft Store\n")

			return 9009
		},
	})

	got, err := scaffolds.CheckTools(context.Background(), []string{"go", "python"}, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []ToolStatus{{ID: "go", Found: true, Version: "go version go1.25.4 windows/amd64"}, {ID: "python"}}
	if !slices.Equal(got, want) {
		t.Errorf("tools = %+v", got)
	}

	if _, err := scaffolds.CheckTools(context.Background(), []string{"go"}, false); err != nil || len(runner.commands()) != 2 {
		t.Errorf("a second check within minutes asks again: %q", runner.commands())
	}
	if _, err := scaffolds.CheckTools(context.Background(), []string{"go"}, true); err != nil || len(runner.commands()) != 3 {
		t.Errorf("fresh did not ask again: %q", runner.commands())
	}

	_, err = scaffolds.CheckTools(context.Background(), []string{"rm -rf /"}, false)
	assertCode(t, err, CodeInvalidArgument)
}

func TestCreateProjectWritesTheFilesFirstWhenTheGeneratorReadsThem(t *testing.T) {
	scaffolds, runner, _, parent := newScaffold(t, map[string]func(context.Context, string, io.Writer) int{
		"npm install": func(_ context.Context, dir string, _ io.Writer) int {
			// npm install --save-dev vult de package.json van de app aan; zonder package.json maakt het een eigen.
			if _, err := os.Stat(filepath.Join(dir, "package.json")); err != nil {
				return 1
			}

			return 0
		},
	})

	request := ProjectRequest{Recipe: "node", Parent: parent, Name: "shop", Extras: []string{"readme"}}
	plan, err := scaffolds.PlanProject(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Steps[0].Kind != StepFiles || plan.Steps[1].Kind != StepGenerate {
		t.Errorf("steps = %+v", plan.Steps)
	}

	result, err := scaffolds.CreateProject(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Warnings) != 0 {
		t.Errorf("warnings = %q", result.Warnings)
	}
	if got := runner.commands(); len(got) == 0 || !strings.HasPrefix(got[0], "npm install --save-dev") {
		t.Errorf("commands = %q", got)
	}
	if got := runInOut(t, result.Dest, "log", "--format=%s"); strings.TrimSpace(got) != "Start a Node.js with TypeScript project" {
		t.Errorf("log = %q", got)
	}
}

func TestCreateProjectCommitsTheWrapperAsExecutable(t *testing.T) {
	scaffolds, _, _, parent := newScaffold(t, map[string]func(context.Context, string, io.Writer) int{
		"gradle init": func(_ context.Context, dir string, _ io.Writer) int {
			// Zoals op Windows: het script heeft geen uitvoerbit in de werkmap.
			writeIn(t, dir, "gradlew", "#!/bin/sh\n")

			return 0
		},
	})

	result, err := scaffolds.CreateProject(context.Background(), ProjectRequest{Recipe: "gradle-app", Parent: parent, Name: "tool"})
	if err != nil {
		t.Fatal(err)
	}
	if got := runInOut(t, result.Dest, "ls-files", "--stage", "gradlew"); !strings.HasPrefix(got, "100755 ") {
		t.Errorf("gradlew in the first commit: %q", got)
	}
}

func TestCommitMessageArticle(t *testing.T) {
	for id, want := range map[string]string{
		"angular": "Start an Angular project", "webapi": "Start an ASP.NET Core Web API project", "vite": "Start a Vite project",
		"wpf": "Start a WPF project", "template": "Start the project from a template",
	} {
		recipe, _ := scaffold.RecipeByID(id)
		if got := commitMessage(recipe); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}

func TestPlanProjectShowsTheSolutionFormatOfTheSDK(t *testing.T) {
	var version string
	scaffolds, _, _, parent := newScaffold(t, map[string]func(context.Context, string, io.Writer) int{
		"dotnet --version": func(_ context.Context, _ string, out io.Writer) int {
			_, _ = io.WriteString(out, version+"\n")

			return 0
		},
	})
	solution := func() string {
		t.Helper()
		plan, err := scaffolds.PlanProject(context.Background(), ProjectRequest{Recipe: "console", Parent: parent, Name: "Shop"})
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range plan.Tree {
			if strings.HasPrefix(entry.Path, "Shop.sln") {
				return entry.Path
			}
		}

		return ""
	}

	if got := solution(); got != "Shop.slnx" {
		t.Errorf("without a known SDK: %q", got)
	}
	// Tot .NET SDK 10 maakt dotnet new sln een .sln.
	for _, c := range []struct{ version, want string }{{"8.0.416", "Shop.sln"}, {"10.0.405", "Shop.slnx"}} {
		version = c.version
		if _, err := scaffolds.CheckTools(context.Background(), []string{"dotnet"}, true); err != nil {
			t.Fatal(err)
		}
		if got := solution(); got != c.want {
			t.Errorf("SDK %s: %q, want %q", c.version, got, c.want)
		}
	}
}
