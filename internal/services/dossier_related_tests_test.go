package services

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// commitFiles schrijft de bestanden en commit ze samen in dir.
func commitFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()

	for name, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		runIn(t, dir, "add", "--", name)
	}
	runIn(t, dir, "commit", "--quiet", "-m", "samen")
}

func reasonsOf(tests []RelatedTest, name string) []TestReason {
	for _, test := range tests {
		if test.Path == name {
			return test.Reasons
		}
	}

	return nil
}

func TestRelatedTestsFromNamesAndCoChange(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var commands []string
	run := func(_ context.Context, _, command string, out io.Writer) (int, error) {
		mu.Lock()
		commands = append(commands, command)
		mu.Unlock()
		_, _ = out.Write([]byte("ok\n"))

		return 0, nil
	}
	q, dossiers := newDossierEnv(t, run, nil)
	ctx := context.Background()

	// De geschiedenis op main: parser.go en zijn integratietest veranderden drie keer samen, en
	// één keer in een grote opruiming die niet telt. De commits "1" en "2" raakten regel 2 van parser.go, en dat is precies de regel die
	// de branch vervangt: dat is bewijs per regel (line-change) en geen co-change van het hele bestand.
	commitFiles(t, q.root, map[string]string{"go.mod": "module x\n", "pkg/parser.go": "package pkg\n", "pkg/parser_test.go": "package pkg\n", "pkg/parser_extra_test.go": "package pkg\n"})
	for _, n := range []string{"1", "2"} {
		commitFiles(t, q.root, map[string]string{"pkg/parser.go": "package pkg\n// " + n + "\n", "pkg/parser_extra_test.go": "package pkg\n// " + n + "\n"})
	}
	bulk := map[string]string{"pkg/parser.go": "package pkg\n// bulk\n"}
	for i := range coChangeBulk + 1 {
		bulk["gen/g"+strings.Repeat("x", i)+"_test.go"] = "package gen\n"
	}
	commitFiles(t, q.root, bulk)
	commitFiles(t, q.root, map[string]string{"web/app.ts": "a\n", "web/app.spec.ts": "a\n", "web/util.ts": "u\n", "tests/Util.spec.ts": "u\n", "docs/readme.md": "r\n"})

	one := q.create("one")
	commitFiles(t, one, map[string]string{"pkg/parser.go": "package pkg\n// nieuw\n", "web/app.ts": "b\n", "web/util.ts": "v\n", "docs/readme.md": "s\n", "web/new.spec.ts": "n\n"})

	got, err := dossiers.RelatedTests(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}

	cases := map[string][]TestReason{
		"pkg/parser_test.go":       {{Kind: TestReasonName, Source: "pkg/parser.go"}},
		"pkg/parser_extra_test.go": {{Kind: TestReasonLineChange, Source: "pkg/parser.go", Commits: 2}},
		"web/app.spec.ts":          {{Kind: TestReasonName, Source: "web/app.ts"}},
		"web/new.spec.ts":          {{Kind: TestReasonChanged}},
	}
	for name, want := range cases {
		if reasons := reasonsOf(got.Tests, name); !reflect.DeepEqual(reasons, want) {
			t.Errorf("%s: redenen = %+v, want %+v", name, reasons, want)
		}
	}
	// tests/Util.spec.ts heet anders dan util.ts (hoofdletter): geen naamtreffer, en gen/ was bulk.
	for _, test := range got.Tests {
		if strings.HasPrefix(test.Path, "gen/") || test.Path == "tests/Util.spec.ts" {
			t.Errorf("onverwachte test %s", test.Path)
		}
	}
	// De naam telt zwaarder dan co-change, en zelf gewijzigd het zwaarst.
	if got.Tests[0].Path != "web/new.spec.ts" {
		t.Errorf("volgorde = %+v", got.Tests)
	}
	// Alleen de Go-tests draaien, per pakket, en de rest wordt gemeld.
	if got.Command != "go test ./pkg" || got.Unrunnable != 2 {
		t.Errorf("Command = %q, Unrunnable = %d", got.Command, got.Unrunnable)
	}

	result, err := dossiers.RunRelatedTests(ctx, q.root, one)
	if err != nil || !result.Passed || result.Command != "go test ./pkg" || result.Unrunnable != 2 || !strings.Contains(result.Output, "ok") {
		t.Errorf("RunRelatedTests = %+v, %v", result, err)
	}
	if len(commands) != 1 || commands[0] != "go test ./pkg" {
		t.Errorf("commando's = %v", commands)
	}
}

func TestRelatedTestsWithoutGoModulesRunNothing(t *testing.T) {
	t.Parallel()

	var runs atomic.Int32
	q, dossiers := newDossierEnv(t, countingRunner(&runs), nil)
	ctx := context.Background()
	commitFiles(t, q.root, map[string]string{"a.go": "package a\n", "a_test.go": "package a\n"})
	one := q.create("one")
	commitFiles(t, one, map[string]string{"a.go": "package a\n// x\n"})

	got, err := dossiers.RelatedTests(ctx, q.root, one)
	if err != nil || len(got.Tests) != 1 || got.Command != "" || got.Unrunnable != 1 {
		t.Fatalf("RelatedTests = %+v, %v", got, err)
	}
	assertCode(t, func() error { _, err := dossiers.RunRelatedTests(ctx, q.root, one); return err }(), CodeInvalidArgument)
}

func TestTestStemAndGoTestDir(t *testing.T) {
	t.Parallel()

	for test, want := range map[string]string{"a/lex_test.go": "lex", "x/lex.spec.ts": "lex", "x/lex.test.js": "lex", "t/LexTest.php": "Lex", "t/test_lex.py": "lex", "t/lex_test.py": "lex",
		"t/LexTests.cs": "Lex", "src/test/java/LexTest.java": "Lex", "src/test/kotlin/LexIT.kt": "Lex", "tests/lex.rs": "lex"} {
		if got := testStem(test); got != want {
			t.Errorf("testStem(%s) = %q, want %q", test, got, want)
		}
	}

	paths := map[string]bool{"go.mod": true}
	for test, want := range map[string]string{"a_test.go": ".", "pkg/a_test.go": "./pkg", "my pkg/a_test.go": "", "-x/a_test.go": "", "web/a.spec.ts": ""} {
		if got := goTestDir(test, paths); got != want {
			t.Errorf("goTestDir(%s) = %q, want %q", test, got, want)
		}
	}
	if got := goTestDir("pkg/a_test.go", map[string]bool{}); got != "" {
		t.Errorf("zonder go.mod: %q", got)
	}
}

func TestTestsForFileLooksAtNamesNextToTheFile(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, nil, nil)
	ctx := context.Background()

	commitFiles(t, q.root, map[string]string{"go.mod": "module x\n", "pkg/parser.go": "package pkg\n", "pkg/parser_test.go": "package pkg\n", "pkg/other.go": "package pkg\n"})

	found, err := dossiers.TestsForFile(ctx, q.root, "pkg/parser.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Tests) != 1 || found.Tests[0].Path != "pkg/parser_test.go" || reasonsOf(found.Tests, "pkg/parser_test.go")[0].Kind != TestReasonName {
		t.Errorf("tests bij parser.go = %+v", found.Tests)
	}

	// Een bestand zonder test, en een bestand dat zelf een test is.
	if found, err = dossiers.TestsForFile(ctx, q.root, "pkg/other.go"); err != nil || len(found.Tests) != 0 {
		t.Errorf("tests bij other.go = %+v, %v", found.Tests, err)
	}
	if found, err = dossiers.TestsForFile(ctx, q.root, "pkg/parser_test.go"); err != nil || len(found.Tests) != 1 || reasonsOf(found.Tests, "pkg/parser_test.go")[0].Kind != TestReasonChanged {
		t.Errorf("tests bij parser_test.go = %+v, %v", found.Tests, err)
	}

	if _, err := dossiers.TestsForFile(ctx, q.root, "../buiten.go"); err == nil {
		t.Error("een pad buiten de repository moet geweigerd worden")
	}
}

func TestGoTestPackageFindsTheNearestModule(t *testing.T) {
	t.Parallel()

	paths := map[string]bool{"go.mod": true, "tools/go.mod": true, "tools/deep/go.mod": true, "my mod/go.mod": true}
	for test, want := range map[string][2]string{
		"a_test.go":                    {".", "."},
		"pkg/a_test.go":                {".", "./pkg"},
		"tools/a_test.go":              {"tools", "."},
		"tools/cmd/a_test.go":          {"tools", "./cmd"},
		"tools/cmd/x/a_test.go":        {"tools", "./cmd/x"},
		"tools/deep/pkg/a_test.go":     {"tools/deep", "./pkg"},
		"my mod/a_test.go":             {"", ""},
		"tools/my pkg/a_test.go":       {"", ""},
		"web/a.spec.ts":                {"", ""},
		"tools/cmd/not_a_go_file_test": {"", ""},
	} {
		module, pkg := goTestPackage(test, paths)
		if module != want[0] || pkg != want[1] {
			t.Errorf("goTestPackage(%s) = %q, %q, want %q, %q", test, module, pkg, want[0], want[1])
		}
	}

	// Zonder go.mod ergens boven de test is er geen module om in te draaien.
	if module, pkg := goTestPackage("pkg/a_test.go", map[string]bool{"other/go.mod": true}); module != "" || pkg != "" {
		t.Errorf("zonder go.mod: %q, %q", module, pkg)
	}
}

func TestGoTestCommandGroupsPackagesPerModule(t *testing.T) {
	t.Parallel()

	if got := goTestCommand(nil); got != "" {
		t.Errorf("leeg: %q", got)
	}
	if got := goTestCommand(map[string][]string{".": {"./b", "./a"}}); got != "go test ./a ./b" {
		t.Errorf("root: %q", got)
	}

	got := goTestCommand(map[string][]string{"tools": {"./cmd", "."}, ".": {"./pkg"}, "api": {"./x"}})
	if want := "go test ./pkg && go -C api test ./x && go -C tools test . ./cmd"; got != want {
		t.Errorf("modules = %q, want %q", got, want)
	}
}

func TestRelatedTestsRunGoModulesInSubdirectories(t *testing.T) {
	t.Parallel()

	var commands []string
	var mu sync.Mutex
	run := func(_ context.Context, _, command string, out io.Writer) (int, error) {
		mu.Lock()
		commands = append(commands, command)
		mu.Unlock()
		_, _ = io.WriteString(out, "ok\n")

		return 0, nil
	}
	q, dossiers := newDossierEnv(t, run, nil)
	ctx := context.Background()
	commitFiles(t, q.root, map[string]string{
		"tools/go.mod": "module tools\n", "tools/cmd/main.go": "package main\n", "tools/cmd/main_test.go": "package main\n",
		"go.mod": "module x\n", "pkg/a.go": "package pkg\n", "pkg/a_test.go": "package pkg\n",
	})
	one := q.create("one")
	commitFiles(t, one, map[string]string{"tools/cmd/main.go": "package main\n// x\n", "pkg/a.go": "package pkg\n// x\n"})

	got, err := dossiers.RelatedTests(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	const want = "go test ./pkg && go -C tools test ./cmd"
	if got.Command != want || got.Unrunnable != 0 {
		t.Fatalf("RelatedTests = %+v", got)
	}
	for _, test := range got.Tests {
		if !test.Runnable {
			t.Errorf("%s is niet te draaien", test.Path)
		}
	}

	result, err := dossiers.RunRelatedTests(ctx, q.root, one)
	if err != nil || !result.Passed || result.Command != want {
		t.Fatalf("RunRelatedTests = %+v, %v", result, err)
	}
	if len(commands) != 1 || commands[0] != want {
		t.Errorf("commando's = %v", commands)
	}
}

func TestScriptTestKindAndCommand(t *testing.T) {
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
		if got := scriptTestKind(script); got != kind {
			t.Errorf("scriptTestKind(%q) = %q, want %q", script, got, kind)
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
		if got := scriptTestCommand(c.dir, c.script, c.files); got != c.want {
			t.Errorf("scriptTestCommand(%q, %q) = %q, want %q", c.dir, c.script, got, c.want)
		}
	}
}

func TestRelatedTestsRunScriptAndPHPTests(t *testing.T) {
	t.Parallel()

	var commands []string
	var mu sync.Mutex
	run := func(_ context.Context, _, command string, out io.Writer) (int, error) {
		mu.Lock()
		commands = append(commands, command)
		mu.Unlock()
		_, _ = io.WriteString(out, "ok\n")

		return 0, nil
	}
	q, dossiers := newDossierEnv(t, run, nil)
	ctx := context.Background()
	commitFiles(t, q.root, map[string]string{
		"composer.json": `{"require-dev": {"phpunit/phpunit": "^11"}}`,
		"src/Foo.php":   "<?php\n", "tests/FooTest.php": "<?php\n",
		"web/package.json": `{"scripts": {"test": "vitest"}}`,
		"web/src/a.ts":     "export const a = 1\n", "web/src/a.spec.ts": "export {}\n",
		"app/package.json": `{"scripts": {"test": "echo no tests"}}`,
		"app/b.ts":         "export const b = 1\n", "app/b.spec.ts": "export {}\n",
	})
	one := q.create("one")
	commitFiles(t, one, map[string]string{
		"src/Foo.php": "<?php\n// x\n", "tests/FooTest.php": "<?php\n// x\n",
		"web/src/a.ts": "export const a = 2\n", "app/b.ts": "export const b = 2\n",
	})

	got, err := dossiers.RelatedTests(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	const want = "npm --prefix web test -- run src/a.spec.ts && php vendor/bin/phpunit tests/FooTest.php"
	// app/b.spec.ts staat in de lijst maar niet in de opdracht: zijn test-script zegt niets over hoe je hem draait.
	if got.Command != want || got.Unrunnable != 1 {
		t.Fatalf("RelatedTests = %+v, want command %q", got, want)
	}

	result, err := dossiers.RunRelatedTests(ctx, q.root, one)
	if err != nil || !result.Passed || result.Command != want || result.Unrunnable != 1 {
		t.Fatalf("RunRelatedTests = %+v, %v", result, err)
	}
}

func TestIsTestFileForClassLanguagesAndCargo(t *testing.T) {
	t.Parallel()

	for file, want := range map[string]bool{
		"tests/Shop.Tests/CartTests.cs": true, "src/test/java/a/CartTest.java": true, "src/it/CartIT.java": true,
		"app/src/test/kotlin/CartTest.kt": true, "tests/cart.rs": true, "crates/x/tests/cart.rs": true,
		"src/Cart.cs": false, "src/AUDIT.java": false, "Test.cs": false, "IT.java": false, "src/cart.rs": false,
	} {
		if got := isTestFile(file); got != want {
			t.Errorf("isTestFile(%s) = %v, want %v", file, got, want)
		}
	}
}

func TestRelatedTestsRunDotNetPytestAndCargoTests(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, nil, nil)
	ctx := context.Background()
	commitFiles(t, q.root, map[string]string{
		"Shop.sln": "", "src/Shop/Cart.cs": "class Cart {}\n", "tests/Shop.Tests/CartTests.cs": "class CartTests {}\n",
		"pyproject.toml": "[tool.pytest.ini_options]\n", "shop/cart.py": "x = 1\n", "tests/test_cart.py": "def test_x(): pass\n",
		"Cargo.toml": "[package]\n", "src/cart.rs": "pub fn x() {}\n", "tests/cart.rs": "#[test] fn x() {}\n",
	})
	one := q.create("one")
	commitFiles(t, one, map[string]string{
		"src/Shop/Cart.cs": "class Cart { }\n", "shop/cart.py": "x = 2\n", "src/cart.rs": "pub fn x() { }\n",
	})

	got, err := dossiers.RelatedTests(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	const want = `dotnet test --filter "FullyQualifiedName~CartTests." && python -m pytest tests/test_cart.py && cargo test --test cart`
	if got.Command != want || got.Unrunnable != 0 || len(got.Tests) != 3 {
		t.Fatalf("RelatedTests = %+v, want command %q", got, want)
	}
}

func TestRelatedTestsLeavePythonWithoutPytest(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, nil, nil)
	ctx := context.Background()
	commitFiles(t, q.root, map[string]string{"requirements.txt": "requests\n", "cart.py": "x = 1\n", "test_cart.py": "import unittest\n"})
	one := q.create("one")
	commitFiles(t, one, map[string]string{"cart.py": "x = 2\n"})

	got, err := dossiers.RelatedTests(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	if got.Command != "" || got.Unrunnable != 1 {
		t.Fatalf("zonder pytest hoort de test niet te draaien: %+v", got)
	}
}

func TestRelatedTestsNeedPHPUnitInComposer(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, nil, nil)
	ctx := context.Background()
	commitFiles(t, q.root, map[string]string{
		"composer.json": `{"require-dev": {"pestphp/pest": "^3"}}`,
		"src/Foo.php":   "<?php\n", "tests/FooTest.php": "<?php\n",
	})
	one := q.create("one")
	commitFiles(t, one, map[string]string{"src/Foo.php": "<?php\n// x\n"})

	got, err := dossiers.RelatedTests(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	if got.Command != "" || got.Unrunnable != 1 || len(got.Tests) != 1 {
		t.Fatalf("zonder phpunit/phpunit hoort de test niet te draaien: %+v", got)
	}
}

func TestRelatedTestsSeparateTheSameLinesFromTheSameFile(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, nil, nil)
	ctx := context.Background()

	calc := func(a, c string) string { return "package pkg\n// " + a + "\n// b\n// " + c + "\n" }
	commitFiles(t, q.root, map[string]string{"go.mod": "module x\n", "pkg/calc.go": calc("a0", "c0"), "pkg/zone_test.go": "package pkg\n// 0\n", "pkg/other_test.go": "package pkg\n// 0\n"})
	// Regel 2 van calc.go veranderde drie keer samen met zone_test.go, regel 4 drie keer samen met other_test.go.
	for _, n := range []string{"1", "2", "3"} {
		commitFiles(t, q.root, map[string]string{"pkg/calc.go": calc("a"+n, "c0"), "pkg/zone_test.go": "package pkg\n// " + n + "\n"})
	}
	for _, n := range []string{"1", "2", "3"} {
		commitFiles(t, q.root, map[string]string{"pkg/calc.go": calc("a3", "c"+n), "pkg/other_test.go": "package pkg\n// " + n + "\n"})
	}

	// De branch verandert regel 2.
	one := q.create("one")
	commitFiles(t, one, map[string]string{"pkg/calc.go": calc("branch", "c3")})

	got, err := dossiers.RelatedTests(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}

	// zone_test.go veranderde in de commits die regel 2 raakten (de eerste en drie veranderingen): bewijs per regel, en dan niet nog eens
	// als bewijs van het hele bestand. other_test.go raakte de regel van de branch niet, alleen hetzelfde bestand: dat blijft co-change.
	if reasons := reasonsOf(got.Tests, "pkg/zone_test.go"); !reflect.DeepEqual(reasons, []TestReason{{Kind: TestReasonLineChange, Source: "pkg/calc.go", Commits: 4}}) {
		t.Errorf("zone_test.go: %+v", reasons)
	}
	if reasons := reasonsOf(got.Tests, "pkg/other_test.go"); !reflect.DeepEqual(reasons, []TestReason{{Kind: TestReasonCoChange, Source: "pkg/calc.go", Commits: 4}}) {
		t.Errorf("other_test.go: %+v", reasons)
	}
	// Bewijs per regel staat boven bewijs per bestand, ook bij evenveel commits.
	if len(got.Tests) != 2 || got.Tests[0].Path != "pkg/zone_test.go" {
		t.Errorf("volgorde = %+v", got.Tests)
	}
}

func TestRelatedTestsFallBackToTheFileWhenTheBranchOnlyAddsLines(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, nil, nil)
	ctx := context.Background()

	commitFiles(t, q.root, map[string]string{"go.mod": "module x\n", "pkg/calc.go": "package pkg\n", "pkg/zone_test.go": "package pkg\n"})
	for _, n := range []string{"1", "2"} {
		commitFiles(t, q.root, map[string]string{"pkg/calc.go": "package pkg\n// " + n + "\n", "pkg/zone_test.go": "package pkg\n// " + n + "\n"})
	}

	// De branch voegt alleen een regel toe: er zijn geen oude regels om te volgen, dus het hele bestand telt.
	one := q.create("one")
	commitFiles(t, one, map[string]string{"pkg/calc.go": "package pkg\n// 2\n// extra\n"})

	got, err := dossiers.RelatedTests(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	if reasons := reasonsOf(got.Tests, "pkg/zone_test.go"); len(reasons) != 1 || reasons[0].Kind != TestReasonCoChange {
		t.Errorf("zone_test.go: %+v", reasons)
	}
}
