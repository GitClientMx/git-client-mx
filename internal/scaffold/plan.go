package scaffold

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Extra is een bestand (of een paar) dat de app over elk recept heen kan leggen.
type Extra struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	// Default zegt of de wizard het al aanzet.
	Default bool `json:"default"`
}

// De extra's die de app kent, met hun ID.
const (
	ExtraReadme       = "readme"
	ExtraEditorConfig = "editorconfig"
	ExtraCI           = "ci"
	ExtraAgents       = "agents"
	ExtraDocker       = "docker"
	ExtraDevContainer = "devcontainer"
)

// Extras zijn de extra's in de volgorde van de wizard.
var Extras = []Extra{
	{ID: ExtraReadme, Label: "README", Description: "How to build and test, filled in from the recipe", Default: true},
	{ID: ExtraEditorConfig, Label: ".editorconfig", Description: "Indentation and line endings per file type", Default: true},
	{ID: ExtraCI, Label: "CI pipeline", Description: "Build and test on every push, for the forge you choose", Default: true},
	{ID: ExtraAgents, Label: "Agent instructions", Description: "AGENTS.md and CLAUDE.md with the build and test commands", Default: true},
	{ID: ExtraDocker, Label: "Dockerfile", Description: "A multi-stage build for services and web apps"},
	{ID: ExtraDevContainer, Label: "Dev container", Description: "The toolchain in a container, for VS Code and JetBrains"},
}

// Forge is een forge waarvoor de app een CI-bestand kan schrijven.
type Forge struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// Forges zijn de forges voor het CI-bestand; de eerste is de standaard.
var Forges = []Forge{
	{ID: "forgejo", Name: "Forgejo", Path: ".forgejo/workflows/ci.yml"},
	{ID: "github", Name: "GitHub", Path: ".github/workflows/ci.yml"},
	{ID: "gitea", Name: "Gitea", Path: ".gitea/workflows/ci.yml"},
	{ID: "gitlab", Name: "GitLab", Path: ".gitlab-ci.yml"},
	{ID: "bitbucket", Name: "Bitbucket", Path: "bitbucket-pipelines.yml"},
	{ID: "azure", Name: "Azure DevOps", Path: "azure-pipelines.yml"},
}

// File is een bestand dat de app schrijft.
type File struct {
	// Path is relatief aan de map van het project, met /.
	Path    string
	Content string
	// Replace zegt dat het bestand vervangt wat de generator op die plek zette. Anders blijft een bestand dat er al
	// staat zoals het is: de generator weet het beter.
	Replace bool
}

// Plan is wat er voor een project gebeurt, zonder git: de commando's van de generator, de bestanden van de app en de
// rooktest.
type Plan struct {
	Commands []string
	Files    []File
	Smoke    string
}

// MakePlan maakt het plan voor recipe met p, de gekozen extra's en de forge van het CI-bestand. Een onbekende extra of
// forge is ErrInvalid; een Dockerfile bij een recept zonder container ook.
func MakePlan(recipe Recipe, p Params, extras []string, forge string) (Plan, error) {
	plan := Plan{Commands: recipe.Commands(p), Smoke: recipe.Smoke(p)}

	for _, path := range sortedKeys(recipe.Files(p)) {
		plan.Files = append(plan.Files, File{Path: path, Content: recipe.Files(p)[path], Replace: true})
	}

	// De teksten voor mensen en voor CI noemen de commando's zoals op Linux en macOS.
	posix := p
	posix.Windows = false

	if recipe.NeedsSource && p.Source == "" {
		return Plan{}, fmt.Errorf("%w: %s needs the address of a template repository", ErrInvalid, recipe.Name)
	}

	for _, id := range extras {
		if len(recipe.OnlyExtras) > 0 && !slices.Contains(recipe.OnlyExtras, id) {
			return Plan{}, fmt.Errorf("%w: %s does not fit %s", ErrInvalid, id, recipe.Name)
		}
		files, err := extraFiles(id, recipe, posix, forge)
		if err != nil {
			return Plan{}, err
		}
		plan.Files = append(plan.Files, files...)
	}

	return plan, nil
}

func extraFiles(id string, recipe Recipe, p Params, forge string) ([]File, error) {
	switch id {
	case ExtraReadme:
		return []File{{Path: "README.md", Content: readme(recipe, p)}}, nil
	case ExtraEditorConfig:
		return []File{{Path: ".editorconfig", Content: editorConfig(recipe.Family)}}, nil
	case ExtraCI:
		i := slices.IndexFunc(Forges, func(f Forge) bool { return f.ID == forge })
		if i < 0 {
			return nil, fmt.Errorf("%w: unknown forge %q", ErrInvalid, forge)
		}

		return []File{{Path: Forges[i].Path, Content: ciFile(Forges[i].ID, recipe, p)}}, nil
	case ExtraAgents:
		return []File{{Path: "AGENTS.md", Content: agents(recipe, p)}, {Path: "CLAUDE.md", Content: "@AGENTS.md\n"}}, nil
	case ExtraDocker:
		if !recipe.Container {
			return nil, fmt.Errorf("%w: %s has no Dockerfile", ErrInvalid, recipe.Name)
		}

		return []File{{Path: "Dockerfile", Content: expand(recipe.container, p)}, {Path: ".dockerignore", Content: dockerIgnore}}, nil
	case ExtraDevContainer:
		return []File{{Path: ".devcontainer/devcontainer.json", Content: devContainer(recipe, p)}}, nil
	}

	return nil, fmt.Errorf("%w: unknown extra %q", ErrInvalid, id)
}

func readme(recipe Recipe, p Params) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n\nStarted with %s (%s).\n", p.Name, recipe.Summary, recipe.Name, recipe.Language)
	if recipe.setup != "" {
		fmt.Fprintf(&b, "\n## Install\n\n```sh\n%s\n```\n", recipe.setup)
	}
	if build := recipe.Build(p); build != "" {
		fmt.Fprintf(&b, "\n## Build\n\n```sh\n%s\n```\n", build)
	}
	if test := recipe.Test(p); test != "" {
		fmt.Fprintf(&b, "\n## Test\n\n```sh\n%s\n```\n", test)
	}

	return b.String()
}

func agents(recipe Recipe, p Params) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Instructions for coding agents\n\n%s is %s It was started with %s (%s).\n\n## Commands\n\n",
		p.Name, lowerFirst(recipe.Summary), recipe.Name, recipe.Language)
	if recipe.setup != "" {
		fmt.Fprintf(&b, "- Install dependencies: `%s`\n", recipe.setup)
	}
	if build := recipe.Build(p); build != "" {
		fmt.Fprintf(&b, "- Build: `%s`\n", build)
	}
	if test := recipe.Test(p); test != "" {
		fmt.Fprintf(&b, "- Test: `%s`\n", test)
	}
	b.WriteString("\n## Rules\n\n- Run the tests before you say a change is done, and fix what fails instead of skipping it.\n" +
		"- Keep changes small and in the style of the code around them.\n" +
		"- Never put real secrets in the code, the tests or the fixtures.\n")

	return b.String()
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}

	return strings.ToLower(s[:1]) + s[1:]
}

func editorConfig(family Family) string {
	indent := "4"
	if family == FamilyNode {
		indent = "2"
	}

	return `root = true

[*]
charset = utf-8
end_of_line = lf
insert_final_newline = true
trim_trailing_whitespace = true
indent_style = space
indent_size = ` + indent + `

[*.go]
indent_style = tab

[*.{json,yml,yaml}]
indent_size = 2

[*.{cmd,bat}]
end_of_line = crlf

[*.md]
trim_trailing_whitespace = false
`
}

const dockerIgnore = `.git
node_modules
dist
bin
obj
target
build
.venv
__pycache__
`

// ciImage is de image van CI, met de versie die de gebruiker koos voor Java en .NET.
func ciImage(recipe Recipe, p Params) string {
	switch {
	case recipe.Family == FamilyJava && p.Choice != "":
		return "eclipse-temurin:" + p.Choice
	case recipe.Family == FamilyDotNet && p.Choice != "":
		return "mcr.microsoft.com/dotnet/sdk:" + strings.TrimPrefix(p.Choice, "net")
	}

	return recipe.ci.Image
}

// ciSteps zijn de stappen van CI met hun naam, zonder de lege.
func ciSteps(recipe Recipe) [][2]string {
	var steps [][2]string
	for _, step := range [][2]string{{"Install", recipe.ci.Install}, {"Build", recipe.ci.Build}, {"Test", recipe.ci.Test}} {
		if step[1] != "" {
			steps = append(steps, step)
		}
	}

	return steps
}

func ciFile(forge string, recipe Recipe, p Params) string {
	image := ciImage(recipe, p)
	steps := ciSteps(recipe)

	var b strings.Builder
	switch forge {
	case "gitlab":
		fmt.Fprintf(&b, "image: %s\n\nbuild:\n  script:\n", image)
		for _, step := range steps {
			fmt.Fprintf(&b, "    - %s\n", step[1])
		}
	case "bitbucket":
		fmt.Fprintf(&b, "image: %s\n\npipelines:\n  default:\n    - step:\n        name: Build and test\n        script:\n", image)
		for _, step := range steps {
			fmt.Fprintf(&b, "          - %s\n", step[1])
		}
	case "azure":
		fmt.Fprintf(&b, "trigger:\n  - '*'\n\npool:\n  vmImage: ubuntu-latest\n\ncontainer: %s\n\nsteps:\n", image)
		for _, step := range steps {
			fmt.Fprintf(&b, "  - script: %s\n    displayName: %s\n", step[1], step[0])
		}
	default:
		// GitHub Actions, en Forgejo en Gitea die dezelfde workflows lezen. Hier in een container, zoals bij de andere
		// forges, zodat de stappen overal in dezelfde omgeving draaien.
		runsOn := "ubuntu-latest"
		if forge == "forgejo" {
			runsOn = "docker # the label of your runner"
		}
		fmt.Fprintf(&b, "name: CI\n\non:\n  push:\n  pull_request:\n\njobs:\n  build:\n    runs-on: %s\n    container: %s\n    steps:\n      - uses: actions/checkout@v4\n", runsOn, image)
		for _, step := range steps {
			fmt.Fprintf(&b, "      - name: %s\n        run: %s\n", step[0], step[1])
		}
	}

	return b.String()
}

// devContainer is een dev container op de basis-image met de features van het ecosysteem.
func devContainer(recipe Recipe, p Params) string {
	features := map[Family][]string{
		FamilyGo:     {`"ghcr.io/devcontainers/features/go:1": {}`},
		FamilyNode:   {`"ghcr.io/devcontainers/features/node:1": { "version": "22" }`},
		FamilyDotNet: {`"ghcr.io/devcontainers/features/dotnet:2": { "version": "` + strings.TrimPrefix(p.Choice, "net") + `" }`},
		FamilyJava:   {`"ghcr.io/devcontainers/features/java:1": { "version": "` + p.Choice + `" }`},
		FamilyPython: {`"ghcr.io/devcontainers/features/python:1": { "version": "3.13" }`},
		FamilyPHP:    {`"ghcr.io/devcontainers/features/php:1": { "version": "8.4" }`},
	}[recipe.Family]
	if recipe.ID == "wails" {
		features = append(features, `"ghcr.io/devcontainers/features/node:1": { "version": "22" }`)
	}

	post := ""
	if slices.Contains(recipe.Tools, "uv") {
		post = ",\n  \"postCreateCommand\": \"pip install uv && uv sync\""
	}

	return "{\n  \"name\": \"" + p.Name + "\",\n  \"image\": \"mcr.microsoft.com/devcontainers/base:bookworm\",\n  \"features\": {\n    " +
		strings.Join(features, ",\n    ") + "\n  }" + post + "\n}\n"
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	return keys
}
