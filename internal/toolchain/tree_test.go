package toolchain

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// treeOf maakt een Tree van bestanden met hun inhoud.
func treeOf(files map[string]string) *Tree {
	return NewTree(slices.Collect(maps.Keys(files)), func(file string) []byte { return []byte(files[file]) }, false)
}

func TestGoPackageFindsTheNearestModule(t *testing.T) {
	t.Parallel()

	tree := NewTree([]string{"go.mod", "tools/go.mod", "tools/deep/go.mod", "my mod/go.mod"}, nil, false)
	for test, want := range map[string][2]string{
		"a_test.go":                    {".", "."},
		"pkg/a_test.go":                {".", "./pkg"},
		"my pkg/a_test.go":             {"", ""},
		"-x/a_test.go":                 {"", ""},
		"tools/a_test.go":              {"tools", "."},
		"tools/cmd/a_test.go":          {"tools", "./cmd"},
		"tools/cmd/x/a_test.go":        {"tools", "./cmd/x"},
		"tools/deep/pkg/a_test.go":     {"tools/deep", "./pkg"},
		"my mod/a_test.go":             {"", ""},
		"tools/my pkg/a_test.go":       {"", ""},
		"web/a.spec.ts":                {"", ""},
		"tools/cmd/not_a_go_file_test": {"", ""},
	} {
		module, pkg := tree.GoPackage(test)
		if module != want[0] || pkg != want[1] {
			t.Errorf("GoPackage(%s) = %q, %q, want %q, %q", test, module, pkg, want[0], want[1])
		}
	}

	// Zonder go.mod ergens boven de test is er geen module om in te draaien.
	if module, pkg := NewTree([]string{"other/go.mod"}, nil, false).GoPackage("pkg/a_test.go"); module != "" || pkg != "" {
		t.Errorf("zonder go.mod: %q, %q", module, pkg)
	}
}

func TestGoCommandGroupsPackagesPerModule(t *testing.T) {
	t.Parallel()

	if got := goCommand(nil); got != "" {
		t.Errorf("leeg: %q", got)
	}
	if got := goCommand(map[string][]string{".": {"./b", "./a"}}); got != "go test ./a ./b" {
		t.Errorf("root: %q", got)
	}

	got := goCommand(map[string][]string{"tools": {"./cmd", "."}, ".": {"./pkg"}, "api": {"./x"}})
	if want := "go test ./pkg && go -C api test ./x && go -C tools test . ./cmd"; got != want {
		t.Errorf("modules = %q, want %q", got, want)
	}
}

func TestScriptKindAndCommand(t *testing.T) {
	t.Parallel()

	for script, kind := range map[string]string{
		"ng test":                      "angular",
		"ng test --watch=false":        "angular",
		"vitest":                       "vitest",
		"vitest run":                   "vitest",
		"jest --ci":                    "jest",
		"echo no test && exit 1":       "",
		"":                             "",
		"node --test":                  "",
		"cross-env CI=1 vitest run -c": "vitest",
	} {
		if got := scriptKind(script); got != kind {
			t.Errorf("scriptKind(%q) = %q, want %q", script, got, kind)
		}
	}

	for _, c := range []struct {
		dir, script string
		files       []string
		want        string
	}{
		{".", "ng test", []string{"src/b.spec.ts", "src/a.spec.ts"}, "npm test -- --watch=false --include src/a.spec.ts --include src/b.spec.ts"},
		{"web", "vitest", []string{"a.test.ts"}, "npm --prefix web test -- run a.test.ts"},
		{"web", "vitest run", []string{"a.test.ts"}, "npm --prefix web test -- a.test.ts"},
		{".", "jest", []string{"x/a.test.js"}, "npm test -- x/a.test.js"},
	} {
		if got := scriptCommand(c.dir, "test", c.script, c.files); got != c.want {
			t.Errorf("scriptCommand(%q, %q) = %q, want %q", c.dir, c.script, got, c.want)
		}
	}
}

func TestATestScriptThatCallsOtherScriptsRunsItsUnitTests(t *testing.T) {
	t.Parallel()

	const manifest = `{"scripts": {"test": "npm run test:unit && npm run test:e2e", "test:unit": "vitest run", "test:e2e": "playwright test"}}`
	tree := treeOf(map[string]string{"package-lock.json": "{}", "package.json": manifest, "src/cart.test.ts": ""})

	if got, want := tree.RunFresh([]string{"src/cart.test.ts"}), "npm ci && npm run test:unit -- src/cart.test.ts --passWithNoTests"; got != want {
		t.Errorf("RunFresh = %q, want %q", got, want)
	}

	// Roept het script alleen iets aan dat geen losse bestanden draait, dan is er niets te doen.
	tree = treeOf(map[string]string{"package.json": `{"scripts": {"test": "npm run lint && npm run e2e", "lint": "eslint .", "e2e": "playwright test"}}`, "a.test.ts": ""})
	if got := tree.RunFresh([]string{"a.test.ts"}); got != "" {
		t.Errorf("RunFresh without a unit runner = %q, want nothing", got)
	}
}

func TestRunFreshInstallsForJavaScriptAndPHP(t *testing.T) {
	t.Parallel()

	const vitest = `{"scripts": {"test": "vitest run"}}`
	for _, c := range []struct {
		name  string
		files map[string]string
		tests []string
		want  string
	}{
		{
			"npm zonder lockfile", map[string]string{"package.json": vitest}, []string{"a.test.ts"},
			"npm install && npm test -- a.test.ts --passWithNoTests",
		},
		{
			"een pnpm-workspace installeert één keer, bij de lockfile",
			map[string]string{"pnpm-lock.yaml": "", "package.json": "{}", "a/package.json": vitest, "b/package.json": vitest},
			[]string{"b/x.test.ts", "a/x.test.ts"},
			"pnpm install && npm --prefix a test -- x.test.ts --passWithNoTests && npm --prefix b test -- x.test.ts --passWithNoTests",
		},
		{
			"yarn in een submap", map[string]string{"web/yarn.lock": "", "web/package.json": `{"scripts": {"test": "jest"}}`}, []string{"web/a.test.js"},
			"yarn --cwd web install && npm --prefix web test -- a.test.js --passWithNoTests",
		},
		{
			"angular alleen onder src", map[string]string{"package-lock.json": "{}", "package.json": `{"scripts": {"test": "ng test"}}`},
			[]string{"src/a.spec.ts", "e2e/b.spec.ts"}, "npm ci && npm test -- --watch=false --include src/a.spec.ts",
		},
		{
			"php na de talen die zelf ophalen",
			map[string]string{
				"composer.json": `{"require-dev": {"phpunit/phpunit": "^11"}, "require": []}`, "go.mod": "module x\n",
				"tests/ATest.php": "<?php final class ATest extends TestCase {}", "tests/BaseTest.php": "<?php abstract class BaseTest {}",
			},
			[]string{"tests/ATest.php", "tests/BaseTest.php", "x_test.go"}, "go test . && composer install && php vendor/bin/phpunit tests/ATest.php",
		},
		{
			"pytest alleen met tests erin",
			map[string]string{"pytest.ini": "", "tests/test_a.py": "class TestA:\n    async def test_x(self): ...\n", "tests/test_util.py": "HELPER = 1\n"},
			[]string{"tests/test_a.py", "tests/test_util.py"}, "python -m pytest tests/test_a.py",
		},
		{
			"cargo met eigen targets", map[string]string{"Cargo.toml": "[package]\n[[test]]\nname = \"all\"\n", "tests/a.rs": ""}, []string{"tests/a.rs"}, "",
		},
	} {
		if got := treeOf(c.files).RunFresh(c.tests); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRunFreshLeavesGradleTestsItMightNotFind(t *testing.T) {
	t.Parallel()

	const cart = "app/src/test/kotlin/CartTest.kt"
	for name, c := range map[string]struct {
		source, settings, build, want string
	}{
		"gewoon":             {"class CartTest {}", "include(\"app\")", "plugins { java }", "gradle :app:test --tests CartTest"},
		"andere klassenaam":  {"class CartSpecs {}", "", "", ""},
		"abstract":           {"abstract class CartTest {}", "", "", ""},
		"eigen projectnaam":  {"class CartTest {}", "project(\":x\").projectDir = file(\"app\")", "", ""},
		"een Android-module": {"class CartTest {}", "", "plugins { id(\"com.android.application\") }", ""},
	} {
		tree := treeOf(map[string]string{"settings.gradle.kts": c.settings, "app/build.gradle.kts": c.build, cart: c.source})
		if got := tree.RunFresh([]string{cart}); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		// "Run these" laat de keuze aan de gebruiker, die de uitvoer meteen ziet.
		if got := tree.RunTests([]string{cart}); got != "gradle :app:test --tests CartTest" {
			t.Errorf("%s: RunTests = %q", name, got)
		}
	}
}

func TestRunFreshStaysWithinTheCommandLine(t *testing.T) {
	t.Parallel()

	files := map[string]string{"package.json": `{"scripts": {"test": "jest"}}`}
	var tests []string
	for i := range 200 {
		tests = append(tests, "src/"+strings.Repeat("a", 40)+string(rune('a'+i%26))+strings.Repeat("b", i/26)+".test.js")
	}
	if got := treeOf(files).RunFresh(tests); got != "" {
		t.Errorf("een commando van %d tekens past niet in cmd.exe", len(got))
	}
	if got := treeOf(files).RunFresh(tests[:3]); got == "" {
		t.Error("drie tests passen wel")
	}
}
