package toolchain

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuildCommandFromTheProjectFiles(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		files   map[string]string
		windows bool
		want    string
	}{
		{"nothing", map[string]string{"README.md": "x"}, false, ""},
		{"go", map[string]string{"go.mod": "module x\n"}, false, "go build ./..."},
		{"go wins over a frontend", map[string]string{"go.mod": "module x\n", "package.json": `{"scripts":{"build":"x"}}`}, false, "go build ./..."},
		{"rust", map[string]string{"Cargo.toml": "[package]\n"}, false, "cargo check"},
		{"npm build", map[string]string{"package.json": `{"scripts":{"test":"x","build":"vite build"}}`}, false, "npm run build"},
		{"npm typecheck", map[string]string{"package.json": `{"scripts":{"typecheck":"tsc"}}`}, false, "npm run typecheck"},
		{"npm without scripts", map[string]string{"package.json": `{"name":"x"}`}, false, ""},
		{"broken package.json", map[string]string{"package.json": `{`}, false, ""},
		{"dotnet", map[string]string{"Shop.sln": "", "package.json": `{"scripts":{"build":"x"}}`}, false, "dotnet build"},
		{"two solutions", map[string]string{"A.sln": "", "B.sln": ""}, false, ""},
		{"maven", map[string]string{"pom.xml": ""}, false, "mvn compile"},
		{"maven wrapper on Windows", map[string]string{"pom.xml": "", "mvnw": "", "mvnw.cmd": ""}, true, "mvnw.cmd compile"},
		{"gradle wrapper", map[string]string{"build.gradle.kts": "", "gradlew": ""}, false, "./gradlew assemble"},
		{"php has no build", map[string]string{"composer.json": "{}"}, false, ""},
	} {
		dir := t.TempDir()
		for name, content := range tc.files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got := BuildCommand(dir, tc.windows); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
