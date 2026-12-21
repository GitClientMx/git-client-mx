package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSuggestTestCommand(t *testing.T) {
	t.Parallel()

	const (
		npmInit  = `{"scripts": {"test": "echo \"Error: no test specified\" && exit 1"}}`
		vitest   = `{"scripts": {"test": "vitest run"}}`
		viteOnly = `{"scripts": {"build": "vite build"}}`
		testList = `{"scripts": {"test": ["@php artisan config:clear", "@php artisan test"]}}`
	)

	tests := []struct {
		name    string
		files   map[string]string
		windows bool
		command string
		from    []string
	}{
		{name: "niets", files: nil},
		{name: "npm init zonder tests", files: map[string]string{"package.json": npmInit, "package-lock.json": "{}"}},
		{name: "kapotte JSON", files: map[string]string{"package.json": "{", "composer.json": "["}},
		{
			name:    "npm met lockfile",
			files:   map[string]string{"package.json": vitest, "package-lock.json": "{}"},
			command: "npm ci && npm test",
			from:    []string{"package.json"},
		},
		{
			name:    "npm zonder lockfile",
			files:   map[string]string{"package.json": vitest},
			command: "npm install && npm test",
			from:    []string{"package.json"},
		},
		{
			name:    "pnpm",
			files:   map[string]string{"package.json": vitest, "pnpm-lock.yaml": ""},
			command: "pnpm install && pnpm test",
			from:    []string{"package.json"},
		},
		{
			name:    "yarn",
			files:   map[string]string{"package.json": vitest, "yarn.lock": ""},
			command: "yarn install && yarn test",
			from:    []string{"package.json"},
		},
		{
			name:    "composer met test-script",
			files:   map[string]string{"composer.json": testList},
			command: "composer install && composer test",
			from:    []string{"composer.json"},
		},
		{
			name:    "pest op Windows",
			files:   map[string]string{"composer.json": `{"require-dev": {"pestphp/pest": "^3.0", "phpunit/phpunit": "^11.0"}}`},
			windows: true,
			command: `composer install && vendor\bin\pest`,
			from:    []string{"composer.json"},
		},
		{
			name:    "phpunit uit require-dev",
			files:   map[string]string{"composer.json": `{"require-dev": {"phpunit/phpunit": "^11.0"}}`},
			command: "composer install && vendor/bin/phpunit",
			from:    []string{"composer.json"},
		},
		{
			// PHP schrijft een leeg object soms als []; de rest van composer.json telt dan nog.
			name:    "phpunit.xml.dist, met lege lijsten",
			files:   map[string]string{"composer.json": `{"scripts": [], "require-dev": []}`, "phpunit.xml.dist": "<phpunit/>"},
			windows: true,
			command: `composer install && vendor\bin\phpunit`,
			from:    []string{"composer.json"},
		},
		{
			// Laravel: package.json is er voor Vite, zonder tests.
			name:    "laravel",
			files:   map[string]string{"composer.json": testList, "package.json": viteOnly, "package-lock.json": "{}"},
			command: "composer install && composer test",
			from:    []string{"composer.json"},
		},
		{
			name:    "go",
			files:   map[string]string{"go.mod": "module x\n"},
			command: "go test ./...",
			from:    []string{"go.mod"},
		},
		{
			// Een API in .NET met een Vite-frontend zonder tests in dezelfde map.
			name:    "dotnet naast vite",
			files:   map[string]string{"Shop.sln": "", "package.json": viteOnly},
			command: "dotnet test",
			from:    []string{"Shop.sln"},
		},
		{
			name:    "alles tegelijk",
			files:   map[string]string{"composer.json": testList, "package.json": vitest, "package-lock.json": "{}", "go.mod": "module x\n"},
			command: "composer install && composer test && npm ci && npm test && go test ./...",
			from:    []string{"composer.json", "package.json", "go.mod"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range tt.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			got := suggestTestCommand(dir, tt.windows)
			if got.Command != tt.command || !slices.Equal(got.From, tt.from) {
				t.Errorf("suggestTestCommand = %q uit %v, wil %q uit %v", got.Command, got.From, tt.command, tt.from)
			}
		})
	}
}

// fileExists zegt of er iets op path staat; voor de tests in dit pakket.
func fileExists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

func TestMergeQueueSuggestsFromTheMainWorktree(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	if err := os.WriteFile(filepath.Join(q.root, "go.mod"), []byte("module x\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := q.queue.SuggestTestCommand(context.Background(), q.root)
	if err != nil || got.Command != "go test ./..." || !slices.Equal(got.From, []string{"go.mod"}) {
		t.Errorf("SuggestTestCommand = %+v, %v", got, err)
	}
}
