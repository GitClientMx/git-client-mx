//go:build unix

// Alleen op Unix: scripts/queue-test.sh is voor het testcommando van de queue in WSL/Linux en gebruikt bash, en de nepversies zijn shellscripts.
// Een buildconstraint is eerlijker dan een test die zichzelf overslaat: op Windows bestaat de test niet, in plaats van dat hij als overgeslagen meetelt.

package queuetest

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// De aanroepen die het script doet, zoals de nepversies ze vastleggen.
const (
	callGoTest   = "go test -tags purego ./internal/..."
	callNpmCI    = "npm ci --no-audit --no-fund"
	callLint     = "npm run lint"
	callNgTest   = "npx ng test --watch=false"
	callNgBuild  = "npx ng build"
	callGolangci = "golangci-lint run --build-tags purego . ./internal/..."
)

var (
	goOnly     = []string{callGoTest, callGolangci}
	everything = []string{callGoTest, callNpmCI, callLint, callNgTest, callNgBuild, callGolangci}
)

// shim is een nepversie van een programma: hij schrijft zijn aanroep op, en faalt als QT_FAIL erin voorkomt.
const shim = `#!/bin/sh
call="$(basename "$0") $*"
echo "$call" >> "$QT_CALLS"
if [ -n "${QT_FAIL:-}" ]; then
  case "$call" in
    *"$QT_FAIL"*)
      if [ -n "${QT_OUTPUT:-}" ]; then cat "$QT_OUTPUT"; fi
      exit 1 ;;
  esac
fi
exit 0
`

// project is een kleine repository met een frontend, en de nepversies in bin/.
type project struct {
	t     *testing.T
	dir   string
	calls string
	cache string
}

func newProject(t *testing.T) *project {
	t.Helper()

	// Geen skip als dit ontbreekt: zonder bash en node kan deze repository de frontend niet bouwen, dus het is een fout van de omgeving.
	for _, program := range []string{"bash", "node"} {
		if _, err := exec.LookPath(program); err != nil {
			t.Fatalf("%s ontbreekt: het script en de hash van de frontend hebben het nodig: %v", program, err)
		}
	}

	p := &project{t: t, dir: t.TempDir(), cache: filepath.Join(t.TempDir(), "cache")}
	p.calls = filepath.Join(p.dir, "calls.log")

	// Het echte script en de echte hashfunctie, uit de repository; de rest is nep.
	p.copy(filepath.Join("..", "..", "scripts", "queue-test.sh"), "scripts/queue-test.sh")
	p.copy(filepath.Join("..", "..", "scripts", "queue-remote.sh"), "scripts/queue-remote.sh")
	p.copy(filepath.Join("..", "..", "scripts", "local-lock.sh"), "scripts/local-lock.sh")
	p.copy(filepath.Join("..", "..", "scripts", "agent-test-run.sh"), "scripts/agent-test-run.sh")
	p.copy(filepath.Join("..", "..", "scripts", "local-lock-hold.sh"), "scripts/local-lock-hold.sh")
	p.copy(filepath.Join("..", "..", "scripts", "queue-remote", "Dockerfile"), "scripts/queue-remote/Dockerfile")
	p.copy(filepath.Join("..", "..", "frontend", "scripts", "inputs-hash.mjs"), "frontend/scripts/inputs-hash.mjs")
	for name, content := range map[string]string{
		"frontend/package.json":            `{"name":"frontend"}`,
		"frontend/package-lock.json":       `{"lockfileVersion":3}`,
		"frontend/src/app/a.ts":            "export const a = 1;\n",
		"frontend/bindings/service.ts":     "export type Service = string;\n",
		"internal/services/x.go":           "package services\n",
		"docs/notes.md":                    "notities\n",
		"frontend/node_modules/dep/i.js":   "geinstalleerd\n",
		"frontend/dist/index.html":         "",
		"frontend/.angular/cache/stuff.js": "cache\n",
	} {
		if name == "frontend/dist/index.html" {
			continue
		}
		p.write(name, content)
	}

	for _, name := range []string{"go", "npm", "npx", "golangci-lint"} {
		p.write(filepath.Join("bin", name), shim)
		if err := os.Chmod(filepath.Join(p.dir, "bin", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	return p
}

func (p *project) copy(from, to string) {
	p.t.Helper()

	data, err := os.ReadFile(from)
	if err != nil {
		p.t.Fatal(err)
	}
	p.write(to, string(data))
}

func (p *project) write(name, content string) {
	p.t.Helper()

	path := filepath.Join(p.dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		p.t.Fatal(err)
	}
}

// run draait scripts/queue-test.sh, en geeft zijn uitvoer, de aanroepen en de fout. QT_FAIL laat een aanroep waarin die tekst voorkomt falen.
func (p *project) run(extraEnv ...string) (output string, calls []string, err error) {
	p.t.Helper()

	return p.runScript("queue-test.sh", extraEnv...)
}

// ownEnv is de omgeving van de test zonder de QUEUE_-instellingen. Draait de queue zelf deze tests lokaal (de terugval van queue-remote.sh), dan staan
// QUEUE_SLOTS, QUEUE_MEMORY en de rest erin, en zouden de scripts onder test die overnemen. Wat een test nodig heeft, geeft hij zelf mee.
func ownEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(entry string) bool { return strings.HasPrefix(entry, "QUEUE_") })
}

// runScript draait een script uit scripts/ van het project.
func (p *project) runScript(script string, extraEnv ...string) (output string, calls []string, err error) {
	p.t.Helper()

	if err := os.WriteFile(p.calls, nil, 0o644); err != nil {
		p.t.Fatal(err)
	}

	cmd := exec.CommandContext(p.t.Context(), "bash", filepath.Join(p.dir, "scripts", script))
	cmd.Env = append(ownEnv(),
		"PATH="+filepath.Join(p.dir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"),
		"QT_CALLS="+p.calls,
		"XDG_CACHE_HOME="+p.cache,
		"QT_FAIL=",
		"QT_OUTPUT=",
	)
	cmd.Env = append(cmd.Env, extraEnv...)

	out, err := cmd.CombinedOutput()

	data, readErr := os.ReadFile(p.calls)
	if readErr != nil {
		p.t.Fatal(readErr)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line != "" {
			calls = append(calls, line)
		}
	}

	return string(out), calls, err
}

func (p *project) mustRun(extraEnv ...string) (output string, calls []string) {
	p.t.Helper()

	output, calls, err := p.run(extraEnv...)
	if err != nil {
		p.t.Fatalf("het script faalde: %v\n%s", err, output)
	}

	return output, calls
}

// markers zijn de sleutels in frontend/.angular/queue-pass.
func (p *project) markers() []string {
	p.t.Helper()

	entries, err := os.ReadDir(filepath.Join(p.dir, "frontend", ".angular", "queue-pass"))
	if err != nil {
		return nil
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return names
}

func (p *project) log() string {
	p.t.Helper()

	data, err := os.ReadFile(filepath.Join(p.cache, "git-client-mx", "queue-test.log"))
	if err != nil {
		return ""
	}

	return string(data)
}

func expect(t *testing.T, what string, got, want []string) {
	t.Helper()

	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

func TestTheFirstRunIsFullAndTheSecondSkipsTheFrontend(t *testing.T) {
	t.Parallel()

	p := newProject(t)

	_, calls := p.mustRun()
	expect(t, "de eerste run (geen marker)", calls, everything)
	if got := p.markers(); len(got) != 1 {
		t.Fatalf("na een groene volledige run hoort er één marker te zijn: %v", got)
	}

	output, calls := p.mustRun()
	expect(t, "de tweede run, niets veranderd", calls, goOnly)
	if !strings.Contains(output, "overgeslagen") {
		t.Errorf("de uitvoer zegt niet dat er is overgeslagen:\n%s", output)
	}

	// De root embedt frontend/dist: golangci-lint heeft het bestand nodig, ook als de build is overgeslagen.
	if _, err := os.Stat(filepath.Join(p.dir, "frontend", "dist", "index.html")); err != nil {
		t.Errorf("er is geen frontend/dist/index.html voor de root van de repository: %v", err)
	}

	// Het log laat zien wat er gebeurde, voor de evaluatie na de proef.
	log := p.log()
	if strings.Count(log, "mode=full") != 1 || strings.Count(log, "mode=skip") != 1 || strings.Count(log, "exit=0") != 2 {
		t.Errorf("het log klopt niet:\n%s", log)
	}
}

// Een branch die alleen Go raakt, of de documentatie, of wat de frontend zelf bijhoudt aan caches, slaat over.
func TestChangesOutsideTheFrontendSkipIt(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.mustRun()

	for name, change := range map[string]func(){
		"een Go-bestand":            func() { p.write("internal/services/x.go", "package services\n\nconst Gewijzigd = true\n") },
		"een nieuw Go-bestand":      func() { p.write("internal/git/new.go", "package git\n") },
		"de documentatie":           func() { p.write("docs/notes.md", "andere notities\n") },
		"node_modules":              func() { p.write("frontend/node_modules/dep/i.js", "opnieuw geinstalleerd\n") },
		"de cache van Angular":      func() { p.write("frontend/.angular/cache/stuff.js", "andere cache\n") },
		"een build die er al lag":   func() { p.write("frontend/dist/index.html", "<html>build</html>\n") },
		"de uitvoer van playwright": func() { p.write("frontend/test-results/r.json", "{}\n") },
	} {
		change()
		_, calls := p.mustRun()
		expect(t, name+" hoort de frontend niet te raken", calls, goOnly)
	}
}

// Elke wijziging in de frontend geeft een volledige run, ook de bindings die de Go-kant genereert.
func TestChangesInTheFrontendRunItAgain(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.mustRun()

	for name, change := range map[string]func(){
		"een bronbestand":   func() { p.write("frontend/src/app/a.ts", "export const a = 2;\n") },
		"een nieuw bestand": func() { p.write("frontend/src/app/b.ts", "export const b = 1;\n") },
		"de bindings":       func() { p.write("frontend/bindings/service.ts", "export type Service = number;\n") },
		"package-lock.json": func() { p.write("frontend/package-lock.json", `{"lockfileVersion":3,"packages":{}}`) },
		"een script":        func() { p.write("frontend/scripts/lint.mjs", "// ander script\n") },
		"een configuratie":  func() { p.write("frontend/angular.json", "{}\n") },
	} {
		change()

		_, calls := p.mustRun()
		expect(t, name+" hoort een volledige run te geven", calls, everything)

		// Direct daarna is het weer groen en dus weer over te slaan, met één marker.
		_, calls = p.mustRun()
		expect(t, name+": de run erna", calls, goOnly)
		if got := p.markers(); len(got) != 1 {
			t.Errorf("%s: er hoort één marker te zijn: %v", name, got)
		}
	}
}

// Een frontend die niet slaagde, mag nooit een marker krijgen: de volgende poging draait weer alles.
func TestAFailingFrontendLeavesNoMarker(t *testing.T) {
	t.Parallel()

	for name, failing := range map[string]string{
		"npm ci":   callNpmCI,
		"lint":     callLint,
		"ng test":  callNgTest,
		"ng build": callNgBuild,
	} {
		p := newProject(t)
		p.write("frontend/src/app/a.ts", "export const a = 3;\n")

		output, calls, err := p.run("QT_FAIL=" + failing)
		if err == nil {
			t.Fatalf("%s faalde, maar het script slaagde:\n%s", name, output)
		}
		if got := p.markers(); len(got) != 0 {
			t.Errorf("%s: een rode frontend kreeg toch een marker: %v", name, got)
		}
		if slices.Contains(calls, callGolangci) {
			t.Errorf("%s: na een rode frontend hoort golangci-lint niet meer te draaien: %q", name, calls)
		}

		_, calls = p.mustRun()
		expect(t, name+": de volgende poging draait weer alles", calls, everything)
	}
}

// Een Go-test die faalt, stopt vóór de frontend, en laat een marker van een eerdere groene run ongemoeid.
func TestAFailingGoTestStopsBeforeTheFrontend(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.mustRun()
	marker := p.markers()

	output, calls, err := p.run("QT_FAIL=" + callGoTest)
	if err == nil {
		t.Fatalf("de Go-test faalde, maar het script slaagde:\n%s", output)
	}
	expect(t, "alleen de Go-test", calls, []string{callGoTest})
	expect(t, "de marker van de eerdere groene run", p.markers(), marker)
	if !strings.Contains(p.log(), "exit=1") {
		t.Errorf("de mislukte run staat niet in het log:\n%s", p.log())
	}
}

// De wachtrij bewaart van de uitvoer alleen het eind. Wat faalde, moet daar dus nog een keer staan, ook als er na de
// fout nog honderden regels van andere pakketten komen.
func TestTheNamesOfFailedTestsAreRepeatedAtTheEnd(t *testing.T) {
	t.Parallel()

	noise := strings.Repeat("2026/12/02 10:53:42 WARN prompt library action=\"resolve base\"\n", 300)
	for name, tc := range map[string]struct {
		failing string
		output  string
		want    []string
	}{
		"go": {
			failing: callGoTest,
			output: "--- FAIL: TestFetch (0.20s)\n    groups_test.go:171: nee\n" +
				"--- FAIL: TestQueue (0.00s)\n    --- FAIL: TestQueue/een_geval (0.00s)\n" + noise +
				"FAIL\nFAIL\tgit-client-mx/internal/services\t38.585s\nok  \tgit-client-mx/internal/settings\t(cached)\n" + noise + "FAIL\n",
			want: []string{"internal/services: TestFetch", "internal/services: TestQueue", "internal/services: TestQueue/een_geval"},
		},
		"een pakket zonder testnaam": {
			failing: callGoTest,
			output: "# git-client-mx/internal/git\nx.go:3:2: undefined: y\nFAIL\tgit-client-mx/internal/git [build failed]\n" +
				"panic: test timed out after 10m0s\n" + noise + "FAIL\tgit-client-mx/internal/mcp\t600.1s\n" + noise,
			want: []string{"internal/git: [build failed]", "internal/mcp: panic: test timed out after 10m0s"},
		},
		"vitest": {
			failing: callNgTest,
			output: "     × faalt met opzet 7ms\n FAIL  |frontend| src/app/zz.spec.ts > groep > faalt met opzet\n" + noise +
				" FAIL  |frontend| src/app/zz.spec.ts > groep > faalt met opzet\n Test Files  1 failed (1)\n",
			want: []string{"src/app/zz.spec.ts > groep > faalt met opzet"},
		},
	} {
		p := newProject(t)
		p.write("failure.txt", tc.output)

		output, _, err := p.run("QT_FAIL="+tc.failing, "QT_OUTPUT="+filepath.Join(p.dir, "failure.txt"))
		if err == nil {
			t.Fatalf("%s: het script slaagde:\n%s", name, output)
		}
		_, summary, found := strings.Cut(output, "==> gefaalde tests\n")
		if !found {
			t.Errorf("%s: geen lijst van gefaalde tests aan het eind", name)

			continue
		}
		lines := strings.Split(strings.TrimSpace(summary), "\n")
		if len(lines) == 0 || !strings.HasPrefix(lines[len(lines)-1], "QUEUE_TEST_RESULT ") {
			t.Errorf("%s: de uitslagregel hoort de laatste te zijn: %q", name, lines)

			continue
		}
		expect(t, name, lines[:len(lines)-1], tc.want)
	}
}

// Zonder gefaalde test komt er geen lijst: bij groen niet, en ook niet als een andere stap rood is.
func TestNoListOfFailedTestsWithoutAFailedTest(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	output, _ := p.mustRun()
	if strings.Contains(output, "gefaalde tests") {
		t.Errorf("een groene run noemt gefaalde tests:\n%s", output)
	}

	output, _, err := p.run("QT_FAIL=" + callGolangci)
	if err == nil || strings.Contains(output, "gefaalde tests") {
		t.Errorf("alleen golangci-lint faalde (%v):\n%s", err, output)
	}
}

// QUEUE_FULL=1 draait alles, ook met een marker: de uitweg uit de proef zonder bestanden te verwijderen.
func TestQueueFullForcesEverything(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.mustRun()

	_, calls := p.mustRun("QUEUE_FULL=1")
	expect(t, "QUEUE_FULL=1", calls, everything)

	// En daarna slaagt het weer: de marker is vernieuwd, niet weg.
	_, calls = p.mustRun()
	expect(t, "de run na QUEUE_FULL=1", calls, goOnly)
}

// Het script kan niet vastlopen op een log dat niet te schrijven is: dat verandert de uitkomst van een run niet.
func TestAnUnwritableLogDoesNotFailTheRun(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	// Een bestand waar de map van het log moet komen.
	if err := os.WriteFile(p.cache, []byte("geen map"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, calls := p.mustRun()
	expect(t, "een run met een onbeschrijfbaar log", calls, everything)
}
