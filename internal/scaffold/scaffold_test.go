package scaffold

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestRecipesAreComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, recipe := range Recipes() {
		if seen[recipe.ID] {
			t.Errorf("recipe %s twice", recipe.ID)
		}
		seen[recipe.ID] = true

		if recipe.Name == "" || recipe.Summary == "" || recipe.Language == "" || len(recipe.Goals) == 0 || len(recipe.Preview) == 0 {
			t.Errorf("%s misses a name, summary, language, goal or preview", recipe.ID)
		}
		for _, goal := range recipe.Goals {
			if !slices.Contains(Goals, goal) {
				t.Errorf("%s has unknown goal %s", recipe.ID, goal)
			}
		}
		for _, tool := range recipe.Tools {
			if _, ok := ToolByID(tool); !ok {
				t.Errorf("%s needs unknown tool %s", recipe.ID, tool)
			}
		}
		if len(recipe.Choices) > 0 && recipe.ChoiceLabel == "" {
			t.Errorf("%s has choices without a label", recipe.ID)
		}

		p, err := NewParams(recipe, "demo-app", "", false)
		if err != nil {
			t.Fatalf("%s: %v", recipe.ID, err)
		}
		if recipe.NeedsSource {
			if p, err = p.WithSource("https://forge.example/team/template.git"); err != nil {
				t.Fatal(err)
			}
		}
		if len(recipe.Commands(p)) == 0 {
			t.Errorf("%s runs nothing", recipe.ID)
		}
		if recipe.Smoke(p) == "" && !recipe.NeedsSource {
			t.Errorf("%s has no smoke test", recipe.ID)
		}
		plan, err := MakePlan(recipe, p, extraIDs(recipe), "github")
		if err != nil {
			t.Fatalf("%s: %v", recipe.ID, err)
		}
		for _, command := range plan.Commands {
			if strings.ContainsAny(command, "<>") {
				t.Errorf("%s: placeholder left in %q", recipe.ID, command)
			}
		}
		for _, file := range plan.Files {
			if strings.Contains(file.Path, "<") || strings.Contains(file.Content, "<package>") || strings.Contains(file.Content, "<module>") {
				t.Errorf("%s: placeholder left in %s", recipe.ID, file.Path)
			}
		}
	}
}

func TestEveryGoalHasRecipes(t *testing.T) {
	for _, goal := range Goals {
		if !slices.ContainsFunc(Recipes(), func(r Recipe) bool { return slices.Contains(r.Goals, goal) }) {
			t.Errorf("no recipe for %s", goal)
		}
	}
	for _, family := range []Family{FamilyPython, FamilyNode, FamilyJava, FamilyDotNet, FamilyGo, FamilyPHP} {
		if !slices.ContainsFunc(Recipes(), func(r Recipe) bool { return r.Family == family }) {
			t.Errorf("no recipe for %s", family)
		}
	}
}

func extraIDs(recipe Recipe) []string {
	var ids []string
	for _, extra := range Extras {
		if len(recipe.OnlyExtras) > 0 && !slices.Contains(recipe.OnlyExtras, extra.ID) {
			continue
		}
		if extra.ID != ExtraDocker || recipe.Container {
			ids = append(ids, extra.ID)
		}
	}

	return ids
}

func TestCheckName(t *testing.T) {
	plain, _ := RecipeByID("go")
	lower, _ := RecipeByID("fastapi")

	for _, tc := range []struct {
		recipe Recipe
		name   string
		ok     bool
	}{
		{plain, "InvoiceDesk", true},
		{plain, "invoice-desk.v2", true},
		{plain, "", false},
		{plain, "-rm", false},
		{plain, "a b", false},
		{plain, "a&b", false},
		{plain, `a"b`, false},
		{plain, "name.", false},
		{lower, "invoice-desk", true},
		{lower, "InvoiceDesk", false},
	} {
		if got := CheckName(tc.recipe, tc.name) == ""; got != tc.ok {
			t.Errorf("CheckName(%s, %q) ok = %v, want %v", tc.recipe.ID, tc.name, got, tc.ok)
		}
	}
}

func TestNewParams(t *testing.T) {
	recipe, _ := RecipeByID("go")

	p, err := NewParams(recipe, "2Fast.Api-x", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if p.Package != "2fast.api-x" || p.Module != "app_2fast_api_x" || p.Choice != "program" {
		t.Errorf("params = %+v", p)
	}

	if _, err := NewParams(recipe, "demo", "rm -rf", false); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown choice: err = %v", err)
	}
	if _, err := NewParams(recipe, "demo & calc", "", false); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad name: err = %v", err)
	}
}

func TestDotNetCommands(t *testing.T) {
	recipe, _ := RecipeByID("webapi")
	p, _ := NewParams(recipe, "Shop", "net9.0", true)

	want := []string{
		"dotnet new sln -n Shop",
		"dotnet new webapi --use-controllers -n Shop -o src/Shop -f net9.0",
		"dotnet new xunit -n Shop.Tests -o tests/Shop.Tests -f net9.0",
		"dotnet sln add src/Shop tests/Shop.Tests",
		"dotnet add tests/Shop.Tests reference src/Shop",
	}
	if got := recipe.Commands(p); !slices.Equal(got, want) {
		t.Errorf("commands =\n%q\nwant\n%q", got, want)
	}

	wpf, _ := RecipeByID("wpf")
	for _, command := range wpf.Commands(p) {
		if strings.Contains(command, "reference") {
			t.Errorf("WPF tests cannot reference the Windows-only project: %q", command)
		}
	}
}

func TestWPFBuildsOutsideWindowsWithWindowsTargeting(t *testing.T) {
	wpf, _ := RecipeByID("wpf")
	windows, _ := NewParams(wpf, "Shop", "", true)
	linux, _ := NewParams(wpf, "Shop", "", false)

	if got := wpf.Smoke(windows); got != "dotnet build && dotnet test" {
		t.Errorf("windows smoke = %q", got)
	}
	// Zonder de vlag weigert de SDK op Linux en macOS een project voor Windows (NETSDK1100).
	if got := wpf.Smoke(linux); got != "dotnet build -p:EnableWindowsTargeting=true && dotnet test -p:EnableWindowsTargeting=true" {
		t.Errorf("linux smoke = %q", got)
	}

	console, _ := RecipeByID("console")
	if got := console.Smoke(linux); got != "dotnet build && dotnet test" {
		t.Errorf("console smoke = %q", got)
	}
}

func TestDockerfileUsesTheChosenVersion(t *testing.T) {
	// Een app voor .NET 8 draait niet op de runtime van .NET 10, en javac 21 bouwt geen code voor Java 25.
	for _, c := range []struct{ recipe, choice, want string }{
		{"webapi", "net8.0", "FROM mcr.microsoft.com/dotnet/aspnet:8.0\n"},
		{"webapi", "net10.0", "FROM mcr.microsoft.com/dotnet/sdk:10.0 AS build\n"},
		{"spring", "25", "FROM eclipse-temurin:25-jre\n"},
	} {
		recipe, _ := RecipeByID(c.recipe)
		p, _ := NewParams(recipe, "shop", c.choice, false)
		plan, err := MakePlan(recipe, p, []string{ExtraDocker}, "")
		if err != nil {
			t.Fatal(err)
		}
		if docker := plan.Files[len(plan.Files)-2]; docker.Path != "Dockerfile" || !strings.Contains(docker.Content, c.want) {
			t.Errorf("%s %s: %s = %q", c.recipe, c.choice, docker.Path, docker.Content)
		}
	}
}

func TestWrappersAreExecutable(t *testing.T) {
	for id, want := range map[string]string{"spring": "mvnw", "gradle-app": "gradlew", "gradle-lib": "gradlew"} {
		recipe, _ := RecipeByID(id)
		if !slices.Equal(recipe.Executables(), []string{want}) {
			t.Errorf("%s: executables = %q", id, recipe.Executables())
		}
	}
}

func TestFilesFirst(t *testing.T) {
	// pip install -e leest pyproject.toml van de app, en npm install --save-dev schrijft in package.json van de app:
	// die bestanden moeten er al staan. De rest vervangt bestanden van de generator, dus erna.
	for _, recipe := range Recipes() {
		want := recipe.ID == "venv" || recipe.ID == "node"
		if recipe.FilesFirst() != want {
			t.Errorf("%s: FilesFirst = %v", recipe.ID, recipe.FilesFirst())
		}
	}
}

func TestPlatformCommands(t *testing.T) {
	gradle, _ := RecipeByID("gradle-app")
	windows, _ := NewParams(gradle, "tool", "25", true)
	linux, _ := NewParams(gradle, "tool", "25", false)

	if got := gradle.Smoke(windows); got != "gradlew.bat build" {
		t.Errorf("windows smoke = %q", got)
	}
	if got := gradle.Smoke(linux); got != "./gradlew build" {
		t.Errorf("linux smoke = %q", got)
	}
	if got := gradle.Commands(windows)[0]; !strings.Contains(got, "--java-version 25") || !strings.Contains(got, "--package tool") {
		t.Errorf("gradle init = %q", got)
	}

	venv, _ := RecipeByID("venv")
	vp, _ := NewParams(venv, "tool", "", true)
	if got := venv.Smoke(vp); got != `.venv\Scripts\python -m pytest` {
		t.Errorf("venv smoke = %q", got)
	}
}

func TestPlanFiles(t *testing.T) {
	recipe, _ := RecipeByID("node")
	p, _ := NewParams(recipe, "cli-tool", "", true)

	plan, err := MakePlan(recipe, p, []string{ExtraReadme, ExtraCI, ExtraAgents}, "gitlab")
	if err != nil {
		t.Fatal(err)
	}

	files := map[string]File{}
	for _, file := range plan.Files {
		files[file.Path] = file
	}
	if !files["package.json"].Replace || !strings.Contains(files["package.json"].Content, `"name": "cli-tool"`) {
		t.Errorf("package.json = %+v", files["package.json"])
	}
	if files["README.md"].Replace {
		t.Error("an extra must not replace what the generator made")
	}
	if !strings.Contains(files["README.md"].Content, "npm run build") || !strings.Contains(files["AGENTS.md"].Content, "`npm test`") {
		t.Errorf("README or AGENTS.md misses the commands:\n%s\n%s", files["README.md"].Content, files["AGENTS.md"].Content)
	}
	if files["CLAUDE.md"].Content != "@AGENTS.md\n" {
		t.Errorf("CLAUDE.md = %q", files["CLAUDE.md"].Content)
	}
	if ci := files[".gitlab-ci.yml"].Content; !strings.Contains(ci, "image: node:22") || !strings.Contains(ci, "    - npm test") {
		t.Errorf(".gitlab-ci.yml =\n%s", ci)
	}
}

func TestCIFollowsForgeAndVersion(t *testing.T) {
	recipe, _ := RecipeByID("spring")
	p, _ := NewParams(recipe, "orders", "25", true)

	for _, forge := range Forges {
		plan, err := MakePlan(recipe, p, []string{ExtraCI}, forge.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.Files) != 1 || plan.Files[0].Path != forge.Path {
			t.Fatalf("%s: files = %+v", forge.ID, plan.Files)
		}
		content := plan.Files[0].Content
		if !strings.Contains(content, "eclipse-temurin:25") || !strings.Contains(content, "./mvnw -B verify") {
			t.Errorf("%s:\n%s", forge.ID, content)
		}
	}

	if _, err := MakePlan(recipe, p, []string{ExtraCI}, "sourceforge"); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown forge: err = %v", err)
	}
	if _, err := MakePlan(recipe, p, []string{"virus"}, "github"); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown extra: err = %v", err)
	}

	library, _ := RecipeByID("classlib")
	lp, _ := NewParams(library, "Lib", "", false)
	if _, err := MakePlan(library, lp, []string{ExtraDocker}, "github"); !errors.Is(err, ErrInvalid) {
		t.Errorf("Dockerfile for a library: err = %v", err)
	}
}

func TestDevContainer(t *testing.T) {
	recipe, _ := RecipeByID("console")
	p, _ := NewParams(recipe, "Tool", "net8.0", false)

	plan, err := MakePlan(recipe, p, []string{ExtraDevContainer}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.Files[0].Content; !strings.Contains(got, `"ghcr.io/devcontainers/features/dotnet:2": { "version": "8.0" }`) {
		t.Errorf("devcontainer.json =\n%s", got)
	}
}

func TestTemplateRecipe(t *testing.T) {
	recipe, _ := RecipeByID(TemplateRecipe)
	p, _ := NewParams(recipe, "shop", "", true)

	if _, err := MakePlan(recipe, p, nil, ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("without a source: err = %v", err)
	}

	for _, bad := range []string{"", "-uhack", "file:///etc", "ext::sh -c calc", "https://host/a b", "https://host/a&calc", `https://host/"x"`, "C:\\repo"} {
		if _, err := p.WithSource(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("WithSource(%q) err = %v", bad, err)
		}
	}

	p, err := p.WithSource("git@codeberg.org:team/go-template.git")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := MakePlan(recipe, p, []string{ExtraReadme}, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"git clone --depth 1 -- git@codeberg.org:team/go-template.git ."}; !slices.Equal(plan.Commands, want) {
		t.Errorf("commands = %q", plan.Commands)
	}
	if _, err := MakePlan(recipe, p, []string{ExtraCI}, "github"); !errors.Is(err, ErrInvalid) {
		t.Errorf("CI for a template: err = %v", err)
	}
}
