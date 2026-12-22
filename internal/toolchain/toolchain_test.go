package toolchain

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDetect(t *testing.T) {
	t.Parallel()

	const testProject = `<Project Sdk="Microsoft.NET.Sdk"><ItemGroup><PackageReference Include="xunit" /></ItemGroup></Project>`

	tests := []struct {
		name    string
		files   map[string]string
		dirs    []string
		windows bool
		want    []Project
	}{
		{name: "lege map", want: nil},
		{
			// Een map met de naam van een manifest is geen manifest.
			name: "map heet pom.xml",
			dirs: []string{"pom.xml", "src/test"},
			want: nil,
		},
		{
			name:  "npm init zonder tests",
			files: map[string]string{"package.json": `{"scripts": {"test": "echo \"Error: no test specified\" && exit 1"}}`},
			want:  []Project{{Ecosystem: Node, Manifest: "package.json"}},
		},
		{
			name:  "kapotte composer.json",
			files: map[string]string{"composer.json": "["},
			want:  []Project{{Ecosystem: PHP, Manifest: "composer.json"}},
		},
		{
			name:  "go",
			files: map[string]string{"go.mod": "module x\n"},
			want:  []Project{{Ecosystem: Go, Manifest: "go.mod", Test: "go test ./..."}},
		},
		{
			name:  "dotnet met één solution",
			files: map[string]string{"Shop.slnx": "<Solution/>", "Shop.Api.csproj": testProject},
			want:  []Project{{Ecosystem: DotNet, Manifest: "Shop.slnx", Test: "dotnet test"}},
		},
		{
			name:  "dotnet met één project zonder solution",
			files: map[string]string{"Tool.FSPROJ": testProject},
			want:  []Project{{Ecosystem: DotNet, Manifest: "Tool.FSPROJ", Test: "dotnet test"}},
		},
		{
			// dotnet test weigert bij meer dan één solution: dan kiest de gebruiker.
			name:  "dotnet met twee solutions",
			files: map[string]string{"B.sln": "", "A.sln": ""},
			want:  []Project{{Ecosystem: DotNet, Manifest: "A.sln"}},
		},
		{
			name:  "maven zonder wrapper",
			files: map[string]string{"pom.xml": "<project/>"},
			want:  []Project{{Ecosystem: Maven, Manifest: "pom.xml", Test: "mvn test"}},
		},
		{
			name:  "maven-wrapper op Linux",
			files: map[string]string{"pom.xml": "<project/>", "mvnw": "", "mvnw.cmd": ""},
			want:  []Project{{Ecosystem: Maven, Manifest: "pom.xml", Test: "./mvnw test"}},
		},
		{
			name:    "maven-wrapper op Windows",
			files:   map[string]string{"pom.xml": "<project/>", "mvnw": "", "mvnw.cmd": ""},
			windows: true,
			want:    []Project{{Ecosystem: Maven, Manifest: "pom.xml", Test: "mvnw.cmd test"}},
		},
		{
			name:    "gradle-wrapper op Windows",
			files:   map[string]string{"settings.gradle.kts": "", "build.gradle.kts": "", "gradlew": "", "gradlew.bat": ""},
			windows: true,
			want:    []Project{{Ecosystem: Gradle, Manifest: "build.gradle.kts", Test: "gradlew.bat test"}},
		},
		{
			// Alleen gradlew zonder .bat: op Windows dan gradle van het pad.
			name:    "gradle-wrapper zonder bat op Windows",
			files:   map[string]string{"build.gradle": "", "gradlew": ""},
			windows: true,
			want:    []Project{{Ecosystem: Gradle, Manifest: "build.gradle", Test: "gradle test"}},
		},
		{
			name:  "python zonder pytest",
			files: map[string]string{"requirements.txt": "requests==2.32\npytest-cov\n"},
			want:  []Project{{Ecosystem: Python, Manifest: "requirements.txt"}},
		},
		{
			name:  "pytest in requirements-dev",
			files: map[string]string{"requirements.txt": "requests\n", "requirements-dev.txt": "pytest>=8\n"},
			want:  []Project{{Ecosystem: Python, Manifest: "requirements-dev.txt", Test: "python -m pytest"}},
		},
		{
			name:  "pytest-configuratie in pyproject met uv",
			files: map[string]string{"pyproject.toml": "[project]\nname = \"x\"\n\n[tool.pytest.ini_options]\naddopts = \"-q\"\n", "uv.lock": ""},
			want:  []Project{{Ecosystem: Python, Manifest: "pyproject.toml", Test: "uv run pytest"}},
		},
		{
			name:  "pytest als dependency met poetry",
			files: map[string]string{"pyproject.toml": "[tool.poetry.group.dev.dependencies]\npytest = \"^8.0\"\n", "poetry.lock": ""},
			want:  []Project{{Ecosystem: Python, Manifest: "pyproject.toml", Test: "poetry install && poetry run pytest"}},
		},
		{
			name:  "conftest.py zonder manifest telt niet",
			files: map[string]string{"conftest.py": ""},
			want:  nil,
		},
		{
			name:  "conftest.py met setup.py",
			files: map[string]string{"setup.py": "", "conftest.py": ""},
			want:  []Project{{Ecosystem: Python, Manifest: "setup.py", Test: "python -m pytest"}},
		},
		{
			name:  "rust",
			files: map[string]string{"Cargo.toml": "[package]\n"},
			want:  []Project{{Ecosystem: Rust, Manifest: "Cargo.toml", Test: "cargo test"}},
		},
		{
			name: "volgorde bij meer ecosystemen",
			files: map[string]string{
				"Cargo.toml": "", "pom.xml": "", "go.mod": "", "Api.csproj": testProject,
				"package.json": `{"scripts": {"test": "vitest run"}}`, "yarn.lock": "",
			},
			want: []Project{
				{Ecosystem: Node, Manifest: "package.json", Test: "yarn install && yarn test"},
				{Ecosystem: Go, Manifest: "go.mod", Test: "go test ./..."},
				{Ecosystem: DotNet, Manifest: "Api.csproj", Test: "dotnet test"},
				{Ecosystem: Maven, Manifest: "pom.xml", Test: "mvn test"},
				{Ecosystem: Rust, Manifest: "Cargo.toml", Test: "cargo test"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			for _, sub := range tt.dirs {
				if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			for name, content := range tt.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			if got := Detect(dir, tt.windows); !slices.Equal(got, tt.want) {
				t.Errorf("Detect = %+v, wil %+v", got, tt.want)
			}
		})
	}
}

func TestDetectMissingDirectory(t *testing.T) {
	t.Parallel()

	if got := Detect(filepath.Join(t.TempDir(), "weg"), false); got != nil {
		t.Errorf("Detect = %+v, wil niets", got)
	}
}

func TestPytestRequirement(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]bool{
		"pytest":                      true,
		"pytest==8.3.1":               true,
		"pytest[testing]>=8":          true,
		"PyTest ; python_version>3":   true,
		`dev = ["pytest>=8", "ruff"]`: true,
		"pytest-cov":                  false,
		"pytest_asyncio":              false,
		"mypytest":                    false,
	} {
		if got := pytestRequirement.MatchString(text); got != want {
			t.Errorf("pytestRequirement(%q) = %v, wil %v", text, got, want)
		}
	}
}

func TestKeepInstalledOnlyDropsACleanInstall(t *testing.T) {
	t.Parallel()

	empty, installed := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(installed, "node_modules"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ command, dir, want string }{
		{"npm ci && npm test", installed, "npm test"},
		{"npm ci && npm test", empty, "npm ci && npm test"},
		{"pnpm install && pnpm test", installed, "pnpm install && pnpm test"},
		{"npm test", installed, "npm test"},
		{"npm ci", installed, "npm ci"},
	} {
		if got := KeepInstalled(test.command, test.dir); got != test.want {
			t.Errorf("KeepInstalled(%q) = %q, want %q", test.command, got, test.want)
		}
	}
}
