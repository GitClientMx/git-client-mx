package scaffold

import "strings"

// De recepten. Elk recept draait de generator van zijn ecosysteem zoals de documentatie van dat ecosysteem het
// voorschrijft, zonder vragen (het proces heeft geen terminal): met --defaults, --no-interaction of de opties die anders
// gevraagd worden. Wat de generator niet geeft (een eerste test, een tsconfig) schrijft de app erbij.

var dotnetVersions = []Choice{{ID: "net10.0", Label: ".NET 10 (LTS)"}, {ID: "net9.0", Label: ".NET 9"}, {ID: "net8.0", Label: ".NET 8 (LTS)"}}

var javaVersions = []Choice{{ID: "21", Label: "Java 21 (LTS)"}, {ID: "25", Label: "Java 25 (LTS)"}}

var recipes = []Recipe{
	{
		ID: "wails", Name: "Wails 3", Language: "Go · TypeScript", Family: FamilyGo, Goals: []Goal{GoalDesktop},
		Summary: "A desktop app with a Go back end and a web front end built with Vite.",
		Tools:   []string{"go", "node", "wails3"}, ChoiceLabel: "Front end",
		Choices: []Choice{{ID: "vue", Label: "Vue + TypeScript"}, {ID: "react", Label: "React + TypeScript"}, {ID: "svelte", Label: "Svelte + TypeScript"}, {ID: "vanilla", Label: "Vanilla TypeScript"}},
		Tests:   "go test", Lint: "go vet", CreatesFolder: true,
		Preview: []string{"main.go", "greetservice.go", "go.mod", "frontend/", "build/", "Taskfile.yml"},
		generate: func(p Params) []string {
			return []string{"wails3 init -n " + p.Name + " -d . -t " + p.Choice + " -templatefromdefaults=false -q"}
		},
		build: fixed("wails3 task build"), test: fixed("go test ./..."), setup: "(cd frontend && npm install)",
		ci: ciScript{
			Image:   "golang:1.25-bookworm",
			Install: "apt-get update && apt-get install -y nodejs npm libgtk-3-dev libwebkit2gtk-4.1-dev && (cd frontend && npm ci)",
			Build:   "(cd frontend && npm run build)", Test: "go test ./...",
		},
	},
	dotnetRecipe("wpf", "WPF", "A Windows desktop app with XAML.", []Goal{GoalDesktop}, "wpf", false,
		"-p:EnableWindowsTargeting=true"),
	{
		ID: "angular", Name: "Angular", Language: "TypeScript", Family: FamilyNode, Goals: []Goal{GoalWeb},
		Summary: "A single-page app with the Angular CLI.", Tools: []string{"node"}, ChoiceLabel: "Styles",
		Choices: []Choice{{ID: "scss", Label: "SCSS"}, {ID: "css", Label: "CSS"}},
		Tests:   "Angular's test runner (ng test)", Lint: "Add with ng add angular-eslint", LowercaseName: true, Container: true,
		Preview: []string{"angular.json", "package.json", "tsconfig.json", "src/app/", "public/"},
		generate: func(p Params) []string {
			return []string{"npx -y @angular/cli@latest new " + p.Package + " --directory . --defaults --skip-git --style=" + p.Choice}
		},
		build: fixed("npm run build"), test: fixed("npm test -- --watch=false"), setup: "npm install",
		ci:        ciScript{Image: "node:22", Install: "npm ci", Build: "npm run build", Test: "npm test -- --watch=false"},
		container: dockerStatic,
	},
	{
		ID: "vite", Name: "Vite", Language: "TypeScript", Family: FamilyNode, Goals: []Goal{GoalWeb},
		Summary: "A front end with Vite and the framework of your choice.", Tools: []string{"node"}, ChoiceLabel: "Template",
		Choices: []Choice{{ID: "react-ts", Label: "React + TypeScript"}, {ID: "vue-ts", Label: "Vue + TypeScript"}, {ID: "svelte-ts", Label: "Svelte + TypeScript"}, {ID: "vanilla-ts", Label: "Vanilla TypeScript"}},
		Tests:   "None yet: add Vitest", Lint: "ESLint (React template)", LowercaseName: true, Container: true,
		Preview: []string{"package.json", "vite.config.ts", "index.html", "src/", "public/"},
		generate: func(p Params) []string {
			return []string{"npm create vite@latest . -- --template " + p.Choice + " --no-interactive", "npm install"}
		},
		build: fixed("npm run build"), setup: "npm install",
		ci:        ciScript{Image: "node:22", Install: "npm ci", Build: "npm run build"},
		container: dockerStatic,
	},
	{
		ID: "nest", Name: "NestJS", Language: "TypeScript", Family: FamilyNode, Goals: []Goal{GoalAPI},
		Summary: "A Node.js API with the Nest CLI.", Tools: []string{"node"}, Tests: "Jest", Lint: "ESLint + Prettier",
		LowercaseName: true, Container: true,
		Preview: []string{"package.json", "nest-cli.json", "src/main.ts", "src/app.module.ts", "test/"},
		generate: func(p Params) []string {
			return []string{"npx -y @nestjs/cli@latest new " + p.Package + " --directory . --skip-git --package-manager npm"}
		},
		build: fixed("npm run build"), test: fixed("npm test"), setup: "npm install",
		ci:        ciScript{Image: "node:22", Install: "npm ci", Build: "npm run build", Test: "npm test"},
		container: dockerNode,
	},
	{
		ID: "node", Name: "Node.js with TypeScript", Language: "TypeScript", Family: FamilyNode, Goals: []Goal{GoalCLI, GoalLibrary, GoalAPI},
		Summary: "A plain Node.js package: TypeScript, ES modules and the built-in test runner.", Tools: []string{"node"},
		Tests: "node --test (with tsx)", Lint: "tsc --noEmit", LowercaseName: true, Container: true,
		Preview:  []string{"package.json", "tsconfig.json", "src/index.ts", "src/index.test.ts"},
		generate: func(Params) []string { return []string{"npm install --save-dev typescript tsx @types/node"} },
		files:    nodeFiles, filesFirst: true,
		build: fixed("npm run build"), test: fixed("npm test"), setup: "npm install",
		ci:        ciScript{Image: "node:22", Install: "npm ci", Build: "npm run build", Test: "npm test"},
		container: dockerNode,
	},
	{
		ID: "laravel", Name: "Laravel", Language: "PHP", Family: FamilyPHP, Goals: []Goal{GoalWeb, GoalAPI},
		Summary: "A PHP web app or API with Laravel.", Tools: []string{"php", "composer"}, Tests: "PHPUnit (php artisan test)", Lint: "Pint",
		Preview: []string{"composer.json", "artisan", "app/", "routes/", "resources/", "tests/"},
		generate: func(Params) []string {
			return []string{"composer create-project laravel/laravel . --no-interaction --prefer-dist"}
		},
		test: fixed("php artisan test"), setup: "composer install && cp .env.example .env && php artisan key:generate",
		ci: ciScript{
			Image: "php:8.4",
			Install: "apt-get update && apt-get install -y git unzip && curl -sS https://getcomposer.org/installer | php -- --install-dir=/usr/local/bin --filename=composer" +
				" && composer install --no-interaction --prefer-dist && cp .env.example .env && php artisan key:generate",
			Test: "php artisan test",
		},
	},
	{
		ID: "django", Name: "Django", Language: "Python", Family: FamilyPython, Goals: []Goal{GoalWeb},
		Summary: "A Python web app with Django, managed by uv.", Tools: []string{"uv"}, Tests: "Django's test runner", Lint: "manage.py check",
		LowercaseName: true, Container: true,
		Preview: []string{"pyproject.toml", "uv.lock", "manage.py", "<module>/settings.py", "<module>/urls.py"},
		generate: func(p Params) []string {
			return []string{"uv init --bare --name " + p.Package + " --vcs none", "uv add django", "uv run django-admin startproject " + p.Module + " ."}
		},
		build: fixed("uv run python manage.py check"), test: fixed("uv run python manage.py test"), setup: "uv sync",
		ci:        ciScript{Image: "ghcr.io/astral-sh/uv:python3.13-bookworm", Install: "uv sync", Build: "uv run python manage.py check", Test: "uv run python manage.py test"},
		container: dockerDjango,
	},
	{
		ID: "spring", Name: "Spring Boot", Language: "Java", Family: FamilyJava, Goals: []Goal{GoalAPI, GoalWeb},
		Summary: "A Java service from start.spring.io, with Maven Wrapper.", Tools: []string{"java", "curl", "tar"},
		ChoiceLabel: "Version", Choices: javaVersions, Tests: "JUnit 5 + Spring Boot Test", Lint: "Add Spotless or Checkstyle",
		LowercaseName: true, Container: true,
		Preview: []string{"pom.xml", "mvnw", "mvnw.cmd", "src/main/java/", "src/main/resources/application.properties", "src/test/java/"},
		generate: func(p Params) []string {
			return []string{"curl -fsSL https://start.spring.io/starter.tgz -d type=maven-project -d dependencies=web,actuator,validation" +
				" -d javaVersion=" + p.Choice + " -d groupId=com.example -d artifactId=" + p.Package + " -d name=" + p.Package +
				" -d packageName=com.example." + p.Module + " -d baseDir=" + p.Package + " | tar -xzf - --strip-components=1"}
		},
		test:        func(p Params) string { return wrapper(p, "mvnw", "mvnw.cmd") + " -B verify" },
		executables: []string{"mvnw"},
		ci:          ciScript{Image: "eclipse-temurin:21", Test: "./mvnw -B verify"},
		container:   dockerSpring,
	},
	dotnetRecipe("webapi", "ASP.NET Core Web API", "An HTTP API with controllers.", []Goal{GoalAPI, GoalWeb}, "webapi --use-controllers", true, ""),
	{
		ID: "fastapi", Name: "FastAPI", Language: "Python", Family: FamilyPython, Goals: []Goal{GoalAPI},
		Summary: "A Python API with FastAPI, managed by uv.", Tools: []string{"uv"}, Tests: "pytest + TestClient", Lint: "Add Ruff",
		LowercaseName: true, Container: true,
		Preview: []string{"pyproject.toml", "uv.lock", "main.py", "tests/test_main.py"},
		generate: func(p Params) []string {
			return []string{"uv init --bare --name " + p.Package + " --vcs none", `uv add "fastapi[standard]"`, "uv add --dev pytest httpx"}
		},
		files: fastAPIFiles,
		test:  fixed("uv run pytest"), setup: "uv sync",
		ci:        ciScript{Image: "ghcr.io/astral-sh/uv:python3.13-bookworm", Install: "uv sync", Test: "uv run pytest"},
		container: dockerFastAPI,
	},
	{
		ID: "go", Name: "Go module", Language: "Go", Family: FamilyGo, Goals: []Goal{GoalCLI, GoalAPI, GoalLibrary},
		Summary: "A Go module with a first test.", Tools: []string{"go"}, ChoiceLabel: "Kind",
		Choices: []Choice{{ID: "program", Label: "Program"}, {ID: "http", Label: "HTTP service"}, {ID: "library", Label: "Library"}},
		Tests:   "go test", Lint: "go vet (add golangci-lint)", Container: true,
		Preview: []string{"go.mod", "main.go", "main_test.go"},
		generate: func(p Params) []string {
			return []string{"go mod init example.com/" + p.Package}
		},
		files: goFiles,
		build: fixed("go build ./..."), test: fixed("go test ./..."),
		ci:        ciScript{Image: "golang:1.25", Build: "go vet ./... && go build ./...", Test: "go test ./..."},
		container: dockerGo,
	},
	dotnetRecipe("console", ".NET console app", "A command-line program.", []Goal{GoalCLI}, "console", true, ""),
	{
		ID: "uv", Name: "Python package with uv", Language: "Python", Family: FamilyPython, Goals: []Goal{GoalCLI, GoalLibrary},
		Summary: "A Python package with a src layout and pytest, managed by uv.", Tools: []string{"uv"}, ChoiceLabel: "Kind",
		Choices: []Choice{{ID: "package", Label: "Application with a command"}, {ID: "lib", Label: "Library"}},
		Tests:   "pytest", Lint: "Add Ruff", LowercaseName: true,
		Preview: []string{"pyproject.toml", "uv.lock", "src/<module>/__init__.py", "tests/test_<module>.py"},
		generate: func(p Params) []string {
			return []string{"uv init --" + p.Choice + " --name " + p.Package + " --vcs none --no-readme", "uv add --dev pytest"}
		},
		files: pythonFiles,
		test:  fixed("uv run pytest"), setup: "uv sync",
		ci: ciScript{Image: "ghcr.io/astral-sh/uv:python3.13-bookworm", Install: "uv sync", Test: "uv run pytest"},
	},
	{
		ID: "venv", Name: "Python with venv and pip", Language: "Python", Family: FamilyPython, Goals: []Goal{GoalCLI, GoalLibrary},
		Summary: "A Python package without extra tools: pyproject.toml, a virtual environment and pytest.", Tools: []string{"python"},
		Tests: "pytest", Lint: "Add Ruff", LowercaseName: true,
		Preview: []string{"pyproject.toml", "src/<module>/__init__.py", "tests/test_<module>.py", ".venv/"},
		generate: func(p Params) []string {
			return []string{"python -m venv .venv", venvPython(p) + ` -m pip install -e ".[dev]"`}
		},
		files: venvFiles, filesFirst: true,
		test:  func(p Params) string { return venvPython(p) + " -m pytest" },
		setup: `python -m venv .venv && .venv/bin/python -m pip install -e ".[dev]"`,
		ci:    ciScript{Image: "python:3.13", Install: `pip install -e ".[dev]"`, Test: "pytest"},
	},
	gradleRecipe("gradle-app", "Java application with Gradle", "A Java program with JUnit 5.", []Goal{GoalCLI}, "java-application"),
	gradleRecipe("gradle-lib", "Java library with Gradle", "A Java library with JUnit 5.", []Goal{GoalLibrary}, "java-library"),
	dotnetRecipe("classlib", ".NET class library", "A library for NuGet or for your own solutions.", []Goal{GoalLibrary}, "classlib", true, ""),
	{
		ID: TemplateRecipe, Name: "From a template repository", Language: "Any",
		Summary: "Start from a repository of your own or your team's: its files, without its history.",
		Goals:   Goals, Tools: []string{"git"}, Tests: "As in the template", Lint: "As in the template", NeedsSource: true,
		OnlyExtras: []string{ExtraReadme, ExtraEditorConfig, ExtraAgents},
		Preview:    []string{"(the files of the template)"},
		generate: func(p Params) []string {
			return []string{"git clone --depth 1 -- " + p.Source + " ."}
		},
	},
}

// TemplateRecipe is het ID van het recept dat met een sjabloon-repository begint.
const TemplateRecipe = "template"

// dotnetRecipe is een oplossing met het project in src/ en een xUnit-project in tests/. reference zegt of de tests naar
// het project verwijzen; bij WPF kan dat niet, omdat dat project alleen op Windows bouwt. linuxFlag gaat mee met bouwen
// en testen buiten Windows: in CI en in de rooktest op Linux of macOS.
func dotnetRecipe(id, name, summary string, goals []Goal, template string, reference bool, linuxFlag string) Recipe {
	ci := ciScript{Image: "mcr.microsoft.com/dotnet/sdk:10.0", Build: "dotnet build", Test: "dotnet test"}
	if linuxFlag != "" {
		ci.Build += " " + linuxFlag
		ci.Test += " " + linuxFlag
	}
	command := func(verb string) func(Params) string {
		return func(p Params) string {
			if p.Windows || linuxFlag == "" {
				return "dotnet " + verb
			}

			return "dotnet " + verb + " " + linuxFlag
		}
	}

	recipe := Recipe{
		ID: id, Name: name, Language: "C# · .NET", Family: FamilyDotNet, Goals: goals, Summary: summary,
		Tools: []string{"dotnet"}, ChoiceLabel: "Version", Choices: dotnetVersions, Tests: "xUnit", Lint: "dotnet format",
		Preview: []string{"<Name>.slnx", "src/<Name>/", "tests/<Name>.Tests/"},
		generate: func(p Params) []string {
			src, tests := "src/"+p.Name, "tests/"+p.Name+".Tests"
			commands := []string{
				"dotnet new sln -n " + p.Name,
				"dotnet new " + template + " -n " + p.Name + " -o " + src + " -f " + p.Choice,
				"dotnet new xunit -n " + p.Name + ".Tests -o " + tests + " -f " + p.Choice,
				"dotnet sln add " + src + " " + tests,
			}
			// De verwijzing pas na sln add: sinds SDK 10 voegt sln add ook de projecten toe waarnaar een project
			// verwijst, en SDK 11 weigert dan het project dat in dezelfde opdracht al toegevoegd is.
			if reference {
				commands = append(commands, "dotnet add "+tests+" reference "+src)
			}

			return commands
		},
		build: command("build"), test: command("test"), ci: ci,
	}
	if id == "webapi" {
		recipe.Container, recipe.container = true, dockerDotNet
	}

	return recipe
}

// gradleRecipe is een Java-project van gradle init met de Kotlin DSL en JUnit 5. Gradle zet de code in een subproject:
// app/ bij een programma, lib/ bij een bibliotheek.
func gradleRecipe(id, name, summary string, goals []Goal, kind string) Recipe {
	sub, split := "lib/", ""
	if kind == "java-application" {
		sub, split = "app/", " --no-split-project"
	}

	return Recipe{
		ID: id, Name: name, Language: "Java", Family: FamilyJava, Goals: goals, Summary: summary,
		Tools: []string{"java", "gradle"}, ChoiceLabel: "Version", Choices: javaVersions, Tests: "JUnit 5", Lint: "Add Spotless",
		LowercaseName: true,
		Preview:       []string{"settings.gradle.kts", "gradlew", "gradlew.bat", "gradle/", sub + "build.gradle.kts", sub + "src/"},
		generate: func(p Params) []string {
			return []string{"gradle init --type " + kind + " --dsl kotlin --test-framework junit-jupiter --project-name " + p.Package +
				" --package " + p.Module + " --java-version " + p.Choice + split + " --use-defaults --no-daemon"}
		},
		build:       func(p Params) string { return wrapper(p, "gradlew", "gradlew.bat") + " build" },
		executables: []string{"gradlew"},
		ci:          ciScript{Image: "eclipse-temurin:21", Build: "./gradlew build"},
	}
}

func venvPython(p Params) string {
	if p.Windows {
		return `.venv\Scripts\python`
	}

	return ".venv/bin/python"
}

// expand vult de plaatshouders in een pad of tekst in. <version> is de gekozen versie van Java of .NET (21, 10.0).
func expand(text string, p Params) string {
	return strings.NewReplacer("<Name>", p.Name, "<package>", p.Package, "<module>", p.Module,
		"<version>", strings.TrimPrefix(p.Choice, "net")).Replace(text)
}
