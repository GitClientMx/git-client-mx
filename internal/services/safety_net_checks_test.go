package services

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"git-client-mx/internal/settings"
)

// De rest van 119: de dekking en de mutatiecheck voor elke taal, en voor een testvangnet over alle app-code.

func TestParseCoverageXMLFormats(t *testing.T) {
	t.Parallel()

	jacoco := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<!DOCTYPE report PUBLIC "-//JACOCO//DTD Report 1.1//EN" "report.dtd">
<report name="shop"><package name="com/shop"><sourcefile name="Cart.java">
<line nr="3" mi="0" ci="4" mb="0" cb="0"/><line nr="5" mi="2" ci="0" mb="0" cb="0"/>
</sourcefile></package></report>`
	clover := `<?xml version="1.0"?><coverage generated="1"><project timestamp="1"><file name="Cart.php" path="/work/src/Cart.php">
<line num="7" type="stmt" count="2"/><line num="9" type="stmt" count="0"/></file></project></coverage>`
	cobertura := `<?xml version="1.0" ?><coverage line-rate="0.5"><sources><source>/work</source></sources><packages><package name="shop">
<classes><class name="cart" filename="shop/cart.py"><lines><line number="1" hits="1"/><line number="2" hits="0"/></lines></class></classes>
</package></packages></coverage>`

	for _, c := range []struct {
		name, content, format, file string
		want                        []coverageSpan
	}{
		{"jacoco", jacoco, coverageJaCoCo, "com/shop/Cart.java", []coverageSpan{{3, 3, true}, {5, 5, false}}},
		{"clover", clover, coverageClover, "/work/src/Cart.php", []coverageSpan{{7, 7, true}, {9, 9, false}}},
		{"cobertura", cobertura, coverageCobertura, "shop/cart.py", []coverageSpan{{1, 1, true}, {2, 2, false}}},
	} {
		data, err := parseCoverage([]byte(c.content))
		if err != nil || data.format != c.format || !reflect.DeepEqual(data.files[c.file], c.want) || len(data.files) != 1 {
			t.Errorf("%s: %+v, %v", c.name, data, err)
		}
	}
	if _, err := parseCoverage([]byte(`<html><body>no</body></html>`)); err == nil {
		t.Error("an HTML page is no coverage report")
	}
}

func TestBySuffixFindsOneFile(t *testing.T) {
	t.Parallel()

	names := []string{"src/main/java/com/shop/Cart.java", "src/main/java/com/shop/Order.java", "a/util.py", "b/util.py"}
	if got := bySuffix("com/shop/Cart.java", names); got != "src/main/java/com/shop/Cart.java" {
		t.Errorf("got %q", got)
	}
	if got := bySuffix("util.py", names); got != "" {
		t.Errorf("two candidates must give nothing, got %q", got)
	}
	if got := bySuffix("/abs/Cart.java", names); got != "" {
		t.Errorf("an absolute path is never matched by its tail, got %q", got)
	}
	for name, want := range map[string]bool{"src/Cart.cs": true, "app/cart.py": true, "src/lib.rs": true, "tests/test_cart.py": false, "src/cart.test.ts": false, "a.d.ts": false} {
		if isCoverable(name) != want {
			t.Errorf("isCoverable(%q) = %v", name, !want)
		}
	}
}

func TestSafetyNetCoverageCountsAllAppCode(t *testing.T) {
	env := newQueueEnv(t, func(_ context.Context, dir, _ string, _ io.Writer) (int, error) {
		lcov := "SF:src/cart.js\nDA:1,1\nDA:2,0\nend_of_record\n"
		if err := os.MkdirAll(filepath.Join(dir, "coverage"), 0o750); err != nil {
			t.Error(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "coverage", "lcov.info"), []byte(lcov), 0o600); err != nil {
			t.Error(err)
		}

		return 0, nil
	})
	commitFiles(t, env.root, map[string]string{"src/cart.js": "export const a = 1;\nexport const b = 2;\n", "src/other.js": "export const c = 3;\n"})
	env.queue.tests = coverageStore{settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))}
	one := env.create("one")
	commitFiles(t, one, map[string]string{"src/cart.test.js": "test('a', () => {});\n"})
	ctx := context.Background()
	env.workspace.markSafetyNet(ctx, env.root, true, []string{strings.TrimSpace(runInOut(t, one, "branch", "--show-current"))})

	if err := env.queue.SetTestCommand(ctx, env.root, "test"); err != nil {
		t.Fatal(err)
	}
	if err := env.queue.SetCoverageReports(ctx, env.root, []string{"coverage/lcov.info"}); err != nil {
		t.Fatal(err)
	}
	if err := env.queue.Enqueue(ctx, env.root, one); err != nil {
		t.Fatal(err)
	}

	coverage := readyCoverage(t, env).Coverage
	// De branch veranderde geen app-code; toch telt alle app-code die het rapport kent, en het bestand dat geen test laadt.
	if coverage == nil || !coverage.Whole || coverage.Measured != 2 || coverage.Uncovered != 1 {
		t.Fatalf("coverage = %+v", coverage)
	}
	if len(coverage.Files) != 1 || coverage.Files[0].Path != "src/cart.js" || !slices.Equal(coverage.Files[0].Lines, []int{2}) {
		t.Errorf("files = %+v", coverage.Files)
	}
	if !slices.Equal(coverage.Unmeasured, []string{"src/other.js"}) {
		t.Errorf("unmeasured = %v", coverage.Unmeasured)
	}
}

func TestSafetyNetCommandWritesTheCoverageReport(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	w.writeIn(one, "go.mod", "module shop\n")

	setup, err := w.service.SafetyNetCommand(ctx, w.root, one)
	if err != nil {
		t.Fatal(err)
	}
	if setup.Command != "go test -coverprofile=coverage.out ./..." || !slices.Equal(setup.Reports, []string{"coverage.out"}) {
		t.Errorf("setup = %+v", setup)
	}

	task := safetyNetTask(nil, false)
	if strings.Contains(task, "coverage.out") {
		t.Error("without projects the task names no report")
	}
}

func TestFindTextMutationSitesSkipsCommentsStringsAndGenerics(t *testing.T) {
	t.Parallel()

	src := []byte(strings.Join([]string{
		"// if (a < b) in a comment",
		"const label = 'a < b && c';",
		"function small(n: number): boolean { return n < 3 && ok; }",
		"const list: Array<string> = [];",
		"const f = (x) => x === 1 ? true : false;",
		"/* a > b",
		"   still a comment */ const g = `${a < b}`;",
	}, "\n"))
	all := map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true}

	var got []string
	for _, site := range findTextMutationSites("src/cart.ts", src, all, textLanguage("src/cart.ts")) {
		got = append(got, site.Kind+"|"+site.Original+"|"+site.Replacement+"|"+string(rune('0'+site.Line)))
	}
	want := []string{
		"comparison|<|>=|3", "boundary|3|4|3", "logical|&&||||3",
		"comparison|===|!==|5", "boundary|1|2|5", "boolean|true|false|5", "boolean|false|true|5",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sites = %v, want %v", got, want)
	}

	python := findTextMutationSites("cart.py", []byte("# a and b\nif a and not b or c == 'x and y':\n    return True\n"), map[int]bool{1: true, 2: true, 3: true}, langPython)
	var words []string
	for _, site := range python {
		words = append(words, site.Original+">"+site.Replacement)
	}
	if !reflect.DeepEqual(words, []string{"and>or", "or>and", "==>!=", "True>False"}) {
		t.Errorf("python = %v", words)
	}

	rust := findTextMutationSites("lib.rs", []byte("let f = move || a < b;\nlet c: &'a str = \"x\";\n"), map[int]bool{1: true, 2: true}, langRust)
	if len(rust) != 1 || rust[0].Original != "<" {
		t.Errorf("rust = %+v; || is also a closure there", rust)
	}
}

// fakeSuite is een testcommando voor de mutatiecheck buiten Go: het faalt zodra src/cart.js zijn grens van 3 verliest
// (zoals een test die small(1) en small(5) controleert), en schrijft bij report een lcov-rapport.
type fakeSuite struct {
	t      *testing.T
	report string
	mu     sync.Mutex
	runs   int
}

func (f *fakeSuite) run(_ context.Context, dir, _ string, out io.Writer) (int, error) {
	f.mu.Lock()
	f.runs++
	f.mu.Unlock()

	// Andere runs, zoals van de wachtrij zelf, slagen gewoon.
	src, err := os.ReadFile(filepath.Join(dir, "src", "cart.js"))
	if err == nil {
		return f.judge(dir, string(src), out), nil
	}

	return 0, nil
}

// judge schrijft het rapport en geeft de exitcode voor de bron src van src/cart.js.
func (f *fakeSuite) judge(dir, src string, out io.Writer) int {
	if f.report != "" {
		if err := os.MkdirAll(filepath.Join(dir, "coverage"), 0o750); err != nil {
			f.t.Error(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "coverage", "lcov.info"), []byte(f.report), 0o600); err != nil {
			f.t.Error(err)
		}
	}
	if !strings.Contains(src, "n < 3") {
		fmt.Fprintln(out, " FAIL  src/cart.test.js > small")

		return 1
	}

	return 0
}

const cartJS = "export function small(n) {\n  return n < 3;\n}\nexport function label(n) {\n  return n === 1 ? 'one' : 'more';\n}\n"

func TestMutationCheckMutatesJavaScriptWithTheTestCommand(t *testing.T) {
	t.Parallel()

	suite := &fakeSuite{t: t}
	q, dossiers := newDossierEnv(t, suite.run, nil)
	one := q.create("one")
	q.commitPathIn(one, "src/cart.js", cartJS)
	if err := q.queue.SetTestCommand(context.Background(), q.root, "npm test"); err != nil {
		t.Fatal(err)
	}
	s := NewMutationService(q.workspace, dossiers, q.queue, q.notifier)

	if err := s.Start(context.Background(), q.root, one, 0); err != nil {
		t.Fatal(err)
	}
	run := waitForMutations(t, s, q.root)

	if run.Phase != MutationDone || run.Problem != "" || run.SafetyNet {
		t.Fatalf("run = %+v", run)
	}
	got := map[string]string{}
	for _, result := range run.Results {
		got[result.Original+">"+result.Replacement] = result.Outcome
	}
	want := map[string]string{"<>>=": MutationKilled, "3>4": MutationKilled, "===>!==": MutationSurvived, "1>2": MutationSurvived}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("outcomes = %v, want %v", got, want)
	}
	if data, err := os.ReadFile(filepath.Join(one, "src", "cart.js")); err != nil || string(data) != cartJS {
		t.Errorf("the agent's worktree changed: %v", err)
	}
}

func TestMutationCheckOfASafetyNetMutatesCoveredAppCode(t *testing.T) {
	t.Parallel()

	// Alleen regel 2 (small) liep in de tests; label niet.
	suite := &fakeSuite{t: t, report: "SF:src/cart.js\nDA:2,1\nDA:5,0\nend_of_record\n"}
	q, dossiers := newDossierEnv(t, suite.run, nil)
	commitFiles(t, q.root, map[string]string{"src/cart.js": cartJS, "package.json": `{"scripts":{"test":"vitest run"}}`})
	one := q.create("one")
	q.commitPathIn(one, "src/cart.test.js", "test('small', () => {});\n")
	ctx := context.Background()
	q.workspace.markSafetyNet(ctx, q.root, true, []string{strings.TrimSpace(runInOut(t, one, "branch", "--show-current"))})
	if err := q.queue.SetTestCommand(ctx, q.root, "npm test"); err != nil {
		t.Fatal(err)
	}
	s := NewMutationService(q.workspace, dossiers, q.queue, q.notifier)

	if err := s.Start(ctx, q.root, one, 0); err != nil {
		t.Fatal(err)
	}
	run := waitForMutations(t, s, q.root)

	if run.Phase != MutationDone || !run.SafetyNet || run.NoReport || run.TestFiles != 1 {
		t.Fatalf("run = %+v", run)
	}
	for _, result := range run.Results {
		if result.Line != 2 {
			t.Errorf("a mutation outside the covered lines: %+v", result)
		}
	}
	if run.Killed != 2 || run.Survived != 0 {
		t.Errorf("counts = %+v", run)
	}
}
