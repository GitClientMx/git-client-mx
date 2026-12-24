// Package scaffold kent de recepten van de wizard New project: hoe je met de officiële generator van een ecosysteem
// (ng new, dotnet new, uv init, gradle init, composer create-project, wails3 init, ...) een nieuw project begint, en welke
// bestanden de app daar zelf bij zet (README, .editorconfig, CI per forge, Dockerfile, dev container, agent-instructies).
//
// Het package draait niets en schrijft niets: Plan maakt van de keuzes van de gebruiker een lijst stappen met de
// commando's en de bestanden, die de gebruiker ziet voordat er iets gebeurt. De service in package services voert het
// plan uit. Zo blijft de kennis per ecosysteem op één plek, en is elk commando te testen zonder het te draaien.
//
// Wat van buiten komt (de naam van het project, de gekozen variant) komt alleen in een commando nadat het gecontroleerd
// is: een naam bestaat uit letters, cijfers, punt, streep en liggend streepje, en een variant is er een van het recept.
// Zo kan de shell er niets anders in lezen dan bedoeld.
package scaffold

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Goal is wat de gebruiker wil maken: de eerste vraag van de wizard.
type Goal string

// De doelen van de wizard, in de volgorde waarin hij ze toont.
const (
	GoalDesktop Goal = "desktop"
	GoalWeb     Goal = "web"
	GoalAPI     Goal = "api"
	GoalCLI     Goal = "cli"
	GoalLibrary Goal = "library"
)

// Goals zijn alle doelen, in volgorde.
var Goals = []Goal{GoalDesktop, GoalWeb, GoalAPI, GoalCLI, GoalLibrary}

// Family is het ecosysteem van een recept: het bepaalt de .gitignore, de image van CI en dev container en de inspringing.
type Family string

// De ecosystemen van de recepten.
const (
	FamilyGo     Family = "go"
	FamilyNode   Family = "node"
	FamilyDotNet Family = "dotnet"
	FamilyJava   Family = "java"
	FamilyPython Family = "python"
	FamilyPHP    Family = "php"
)

// Choice is een variant van een recept, zoals de versie van .NET of het sjabloon van Vite. De eerste is de standaard.
type Choice struct {
	// ID is wat de gebruiker kiest en wat in het commando komt; Label staat in de lijst.
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Params zijn de gecontroleerde keuzes waarmee een recept zijn commando's en bestanden maakt.
type Params struct {
	// Name is de naam van de map, zoals de gebruiker hem typte.
	Name string
	// Package is Name in kleine letters, geschikt als naam van een npm- of Python-pakket of een Maven-artifact.
	Package string
	// Module is Package met alleen letters, cijfers en liggende streepjes: een Python-module of een Java-package.
	Module string
	// Choice is het ID van de gekozen variant; leeg als het recept er geen heeft.
	Choice string
	// Windows zegt of de commando's op Windows draaien (gradlew.bat in plaats van ./gradlew).
	Windows bool
	// Source is het adres van een sjabloon-repository, bij een recept met NeedsSource; gecontroleerd met CheckSource.
	Source string
}

// Recipe is één manier om een project te beginnen.
type Recipe struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Language string `json:"language"`
	Summary  string `json:"summary"`
	Goals    []Goal `json:"goals"`
	Family   Family `json:"family"`
	// Tools zijn de programma's die op de computer moeten staan, als ID's uit Tools.
	Tools []string `json:"tools"`
	// ChoiceLabel zegt wat de varianten zijn ("Version", "Template"); leeg als er geen zijn.
	ChoiceLabel string   `json:"choiceLabel"`
	Choices     []Choice `json:"choices"`
	// Tests en Lint zeggen in woorden wat het project voor tests en controles meekrijgt.
	Tests string `json:"tests"`
	Lint  string `json:"lint"`
	// CreatesFolder zegt dat de generator de map zelf maakt: hij draait in de bovenliggende map, en de map mag er nog
	// niet zijn. Anders maakt de app een lege map en draait de generator daarin.
	CreatesFolder bool `json:"createsFolder"`
	// LowercaseName zegt dat de naam in kleine letters moet, omdat de generator hem als pakketnaam gebruikt.
	LowercaseName bool `json:"lowercaseName"`
	// Preview zijn de belangrijkste bestanden en mappen die de generator maakt, voor de boom in de wizard.
	Preview []string `json:"preview"`
	// Container zegt of er een Dockerfile bij dit recept past.
	Container bool `json:"container"`
	// NeedsSource zegt dat het recept een adres van een sjabloon-repository nodig heeft (Params.Source). De generator
	// kloont het; de app haalt daarna de geschiedenis van het sjabloon weg, zodat het project met een eigen eerste commit
	// begint.
	NeedsSource bool `json:"needsSource"`
	// OnlyExtras zijn de extra's die bij dit recept passen; leeg is alle (een Dockerfile alleen met Container).
	OnlyExtras []string `json:"onlyExtras"`

	generate func(p Params) []string
	files    func(p Params) map[string]string
	// filesFirst zegt dat de bestanden van de app er al moeten staan voordat de generator draait: de generator leest
	// ze (pip install -e leest pyproject.toml) of vult ze aan (npm install --save-dev schrijft in package.json).
	filesFirst bool
	// executables zijn scripts van de generator die in de commit uitvoerbaar moeten zijn (./gradlew, ./mvnw).
	executables []string
	build       func(p Params) string
	test        func(p Params) string
	ci          ciScript
	container   string
	// setup is wat een ontwikkelaar na het klonen eerst draait, voor README en AGENTS.md; leeg als er niets nodig is.
	setup string
}

// ciScript is wat CI op Linux doet: dependencies installeren, bouwen en testen. Image is de container waarin het draait.
type ciScript struct {
	Image, Install, Build, Test string
}

// Tool is een programma dat een recept nodig heeft.
type Tool struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Probe is het commando dat de versie geeft; de eerste regel van de uitvoer is de versie.
	Probe string `json:"probe"`
	// Install zegt hoe je het installeert: een winget-ID of een adres.
	Install string `json:"install"`
}

// Tools zijn de programma's die de recepten kunnen vragen.
var Tools = []Tool{
	{ID: "go", Name: "Go", Probe: "go version", Install: "winget install GoLang.Go"},
	{ID: "node", Name: "Node.js", Probe: "node --version", Install: "winget install OpenJS.NodeJS.LTS"},
	{ID: "wails3", Name: "Wails 3", Probe: "wails3 version", Install: "go install github.com/wailsapp/wails/v3/cmd/wails3@latest"},
	{ID: "dotnet", Name: ".NET SDK", Probe: "dotnet --version", Install: "winget install Microsoft.DotNet.SDK.10"},
	{ID: "java", Name: "JDK", Probe: "java --version", Install: "winget install EclipseAdoptium.Temurin.21.JDK"},
	{ID: "gradle", Name: "Gradle", Probe: "gradle --version --quiet", Install: "https://gradle.org/install/"},
	{ID: "curl", Name: "curl", Probe: "curl --version", Install: "winget install cURL.cURL"},
	{ID: "tar", Name: "tar", Probe: "tar --version", Install: "https://www.libarchive.org/"},
	{ID: "php", Name: "PHP", Probe: "php --version", Install: "https://windows.php.net/download/"},
	{ID: "composer", Name: "Composer", Probe: "composer --version", Install: "https://getcomposer.org/download/"},
	{ID: "uv", Name: "uv", Probe: "uv --version", Install: "winget install astral-sh.uv"},
	{ID: "python", Name: "Python", Probe: "python --version", Install: "winget install Python.Python.3.13"},
	{ID: "git", Name: "Git", Probe: "git --version", Install: "winget install Git.Git"},
}

// ToolByID geeft het programma met id.
func ToolByID(id string) (Tool, bool) {
	i := slices.IndexFunc(Tools, func(t Tool) bool { return t.ID == id })
	if i < 0 {
		return Tool{}, false
	}

	return Tools[i], true
}

// Recipes geeft alle recepten, in de volgorde waarin de wizard ze toont.
func Recipes() []Recipe {
	return recipes
}

// RecipeByID geeft het recept met id.
func RecipeByID(id string) (Recipe, bool) {
	i := slices.IndexFunc(recipes, func(r Recipe) bool { return r.ID == id })
	if i < 0 {
		return Recipe{}, false
	}

	return recipes[i], true
}

// ErrInvalid is de fout van een keuze die niet past: een onbekend recept, een variant die het recept niet kent of een
// naam die niet in een commando mag.
var ErrInvalid = errors.New("invalid project choice")

var nameRule = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// CheckName zegt of name als naam van een project mag bij recipe. Het geeft een zin voor de gebruiker, of "".
func CheckName(recipe Recipe, name string) string {
	switch {
	case name == "":
		return "Fill in a name."
	case !nameRule.MatchString(name):
		return "Use letters, digits, dots, dashes and underscores, starting with a letter or digit."
	case strings.HasSuffix(name, "."):
		return "A name cannot end with a dot."
	case recipe.LowercaseName && strings.ToLower(name) != name:
		return recipe.Name + " uses the name as a package name, which must be in lower case."
	}

	return ""
}

var sourceRule = regexp.MustCompile(`^(https://|ssh://|git@)[A-Za-z0-9._~:/@%+=-]+$`)

// CheckSource zegt of source als adres van een sjabloon-repository mag: HTTPS, ssh:// of git@host:pad, met alleen tekens
// die in een commando niets anders kunnen betekenen. Het geeft een zin voor de gebruiker, of "".
func CheckSource(source string) string {
	switch {
	case source == "":
		return "Fill in the address of the template repository."
	case !sourceRule.MatchString(source) || strings.Contains(source, "::"):
		return "Use an https://, ssh:// or git@ address of a repository."
	}

	return ""
}

// WithSource geeft p met het adres van een sjabloon-repository, als het mag.
func (p Params) WithSource(source string) (Params, error) {
	if problem := CheckSource(source); problem != "" {
		return Params{}, fmt.Errorf("%w: %s", ErrInvalid, problem)
	}
	p.Source = source

	return p, nil
}

// NewParams controleert de keuzes en maakt er Params van.
func NewParams(recipe Recipe, name, choice string, windows bool) (Params, error) {
	if problem := CheckName(recipe, name); problem != "" {
		return Params{}, fmt.Errorf("%w: %s", ErrInvalid, problem)
	}
	switch {
	case len(recipe.Choices) == 0:
		choice = ""
	case choice == "":
		choice = recipe.Choices[0].ID
	case !slices.ContainsFunc(recipe.Choices, func(c Choice) bool { return c.ID == choice }):
		return Params{}, fmt.Errorf("%w: %s has no variant %q", ErrInvalid, recipe.Name, choice)
	}

	pkg := strings.ToLower(name)
	module := strings.Map(func(r rune) rune {
		if r == '-' || r == '.' {
			return '_'
		}

		return r
	}, pkg)
	if module[0] >= '0' && module[0] <= '9' {
		module = "app_" + module
	}

	return Params{Name: name, Package: pkg, Module: module, Choice: choice, Windows: windows}, nil
}

// Commands zijn de commando's van de generator, in volgorde. Het eerste draait in de bovenliggende map als het recept
// de map zelf maakt (CreatesFolder), de rest in de map van het project.
func (r Recipe) Commands(p Params) []string {
	if r.generate == nil {
		return nil
	}

	return r.generate(p)
}

// Files zijn de bestanden die de app voor het recept schrijft, na de generator: pad (met /) en inhoud. Ze vervangen
// wat de generator op dat pad zette.
func (r Recipe) Files(p Params) map[string]string {
	if r.files == nil {
		return nil
	}

	return r.files(p)
}

// FilesFirst zegt of de app zijn bestanden schrijft voordat de generator draait, in plaats van erna.
func (r Recipe) FilesFirst() bool {
	return r.filesFirst
}

// Executables zijn de scripts die in de eerste commit uitvoerbaar moeten zijn, ook als het project op Windows ontstaat.
func (r Recipe) Executables() []string {
	return r.executables
}

// Build is het commando dat het project bouwt, op deze computer; leeg als er niets te bouwen is.
func (r Recipe) Build(p Params) string {
	if r.build == nil {
		return ""
	}

	return r.build(p)
}

// Test is het commando dat de tests draait, op deze computer; leeg als het project geen tests heeft.
func (r Recipe) Test(p Params) string {
	if r.test == nil {
		return ""
	}

	return r.test(p)
}

// Smoke is de rooktest na het maken: bouwen en daarna testen.
func (r Recipe) Smoke(p Params) string {
	var parts []string
	for _, command := range []string{r.Build(p), r.Test(p)} {
		if command != "" {
			parts = append(parts, command)
		}
	}

	return strings.Join(parts, " && ")
}

// fixed geeft een functie die altijd command geeft.
func fixed(command string) func(Params) string {
	return func(Params) string { return command }
}

// wrapper kiest het script van een Gradle- of Maven-wrapper voor het platform: ./gradlew of gradlew.bat.
func wrapper(p Params, name, windowsName string) string {
	if p.Windows {
		return windowsName
	}

	return "./" + name
}
