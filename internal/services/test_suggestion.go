package services

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// TestSuggestion is een voorstel voor het testcommando van een repository, afgeleid uit de
// projectbestanden in de hoofdwerkmap. Het is alleen een voorstel: de dialoog vult het in, en de
// gebruiker past het aan en slaat het zelf op. Zo bepaalt een repository nog steeds niet wat er op
// de machine draait.
type TestSuggestion struct {
	// Command is leeg als er niets te herkennen viel.
	Command string `json:"command"`
	// From zijn de bestanden waarop het voorstel steunt, zoals "package.json".
	From []string `json:"from"`
}

// SuggestTestCommand stelt een testcommando voor de repository in root voor, op basis van
// composer.json, package.json en go.mod in de hoofdwerkmap. Alleen wat in de map zelf staat telt;
// een project in een submap, zoals frontend/, herkent het niet.
func (q *MergeQueue) SuggestTestCommand(ctx context.Context, root string) (TestSuggestion, error) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return TestSuggestion{}, err
	}

	return suggestTestCommand(rq.main, runtime.GOOS == "windows"), nil
}

// suggestTestCommand kijkt in dir naar PHP, JavaScript en Go, in die volgorde, en zet de
// gevonden stappen achter elkaar. Op Windows draait het commando in cmd.exe, en daar is een "/"
// in een programmapad een optie: vendor/bin/phpunit wordt dan vendor\bin\phpunit.
func suggestTestCommand(dir string, windows bool) TestSuggestion {
	var steps, from []string

	if command := composerTests(dir, windows); command != "" {
		steps = append(steps, command)
		from = append(from, "composer.json")
	}
	if command := nodeTests(dir); command != "" {
		steps = append(steps, command)
		from = append(from, "package.json")
	}
	if fileExists(filepath.Join(dir, "go.mod")) {
		steps = append(steps, "go test ./...")
		from = append(from, "go.mod")
	}

	return TestSuggestion{Command: strings.Join(steps, " && "), From: from}
}

// composerTests: het test-script van Composer als dat er is, anders Pest of PHPUnit uit vendor.
func composerTests(dir string, windows bool) string {
	var composer map[string]json.RawMessage
	if !readJSON(filepath.Join(dir, "composer.json"), &composer) {
		return ""
	}
	// Los gelezen: PHP schrijft een leeg object soms als [], en dan blijft alleen dat veld leeg.
	var scripts, requireDev map[string]json.RawMessage
	_ = json.Unmarshal(composer["scripts"], &scripts)
	_ = json.Unmarshal(composer["require-dev"], &requireDev)

	requires := func(name string) bool {
		_, ok := requireDev[name]

		return ok
	}
	bin := func(name string) string {
		if windows {
			return `vendor\bin\` + name
		}

		return "vendor/bin/" + name
	}

	switch {
	case scripts["test"] != nil:
		return "composer install && composer test"
	case requires("pestphp/pest"):
		return "composer install && " + bin("pest")
	case requires("phpunit/phpunit") || fileExists(filepath.Join(dir, "phpunit.xml")) || fileExists(filepath.Join(dir, "phpunit.xml.dist")):
		return "composer install && " + bin("phpunit")
	default:
		return ""
	}
}

// nodeTests: installeren met de package manager van de lockfile, dan het test-script. Met CI=true
// installeren pnpm en Yarn al strikt volgens de lockfile; npm doet dat met npm ci.
func nodeTests(dir string) string {
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if !readJSON(filepath.Join(dir, "package.json"), &pkg) {
		return ""
	}
	// npm init zet er een test-script in dat alleen faalt: dat telt niet als tests.
	test := pkg.Scripts["test"]
	if test == "" || strings.Contains(test, "no test specified") {
		return ""
	}

	switch {
	case fileExists(filepath.Join(dir, "pnpm-lock.yaml")):
		return "pnpm install && pnpm test"
	case fileExists(filepath.Join(dir, "yarn.lock")):
		return "yarn install && yarn test"
	case fileExists(filepath.Join(dir, "package-lock.json")), fileExists(filepath.Join(dir, "npm-shrinkwrap.json")):
		return "npm ci && npm test"
	default:
		return "npm install && npm test"
	}
}

// readJSON leest path in v; false als het bestand er niet is of geen geldige JSON bevat.
func readJSON(path string, v any) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}

	return json.Unmarshal(data, v) == nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}
