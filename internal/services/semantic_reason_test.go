package services

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSemanticReasonNamesWhatOneSideRemovedAndTheOtherUses(t *testing.T) {
	t.Parallel()

	a := SemanticSide{Name: "one"}
	b := SemanticSide{Name: "two"}
	renamed := []byte("diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ -1 +1 @@\n-func LoadConfig() {}\n+func ReadConfig() {}\n")
	calls := []byte("diff --git a/y.go b/y.go\n--- a/y.go\n+++ b/y.go\n@@ -1 +1,2 @@\n context\n+\tLoadConfig()\n")
	unrelated := []byte("diff --git a/z.go b/z.go\n--- a/z.go\n+++ b/z.go\n@@ -1 +1 @@\n-x := 1\n+x := 2\n")

	cases := []struct {
		name         string
		first, other []byte
		want         string
	}{
		{"first renames, second uses", renamed, calls, "one removes or renames LoadConfig, and two uses it in new lines (y.go)"},
		{"second renames, first uses", calls, renamed, "two removes or renames LoadConfig, and one uses it in new lines (y.go)"},
		{"nothing in common", renamed, unrelated, ""},
		{"a name that is also added is not gone", []byte("-func LoadConfig() {}\n+func LoadConfig(x int) {}\n"), calls, ""},
	}
	for _, tc := range cases {
		if got := semanticReason(a, b, tc.first, tc.other); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestSuggestBuildCommandFromTheProjectFiles(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"nothing", map[string]string{"README.md": "x"}, ""},
		{"go", map[string]string{"go.mod": "module x\n"}, "go build ./..."},
		{"go wins over a frontend", map[string]string{"go.mod": "module x\n", "package.json": `{"scripts":{"build":"x"}}`}, "go build ./..."},
		{"rust", map[string]string{"Cargo.toml": "[package]\n"}, "cargo check"},
		{"npm build", map[string]string{"package.json": `{"scripts":{"test":"x","build":"vite build"}}`}, "npm run build"},
		{"npm typecheck", map[string]string{"package.json": `{"scripts":{"typecheck":"tsc"}}`}, "npm run typecheck"},
		{"npm without scripts", map[string]string{"package.json": `{"name":"x"}`}, ""},
		{"broken package.json", map[string]string{"package.json": `{`}, ""},
	}
	for _, tc := range cases {
		dir := t.TempDir()
		for name, content := range tc.files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got := suggestBuildCommand(dir); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
