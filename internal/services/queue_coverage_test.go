package services

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

func TestParseCoverageFormats(t *testing.T) {
	goData, err := parseCoverage([]byte("mode: set\nx/pkg/a.go:3.14,5.2 1 0\nx/pkg/a.go:7.1,7.9 1 4\n"))
	if err != nil || goData.format != coverageGo || !slices.Equal(goData.files["x/pkg/a.go"], []coverageSpan{{3, 5, false}, {7, 7, true}}) {
		t.Errorf("go: %+v, %v", goData, err)
	}

	lcov, err := parseCoverage([]byte("TN:\r\nSF:src/a.ts\r\nDA:1,3\r\nDA:2,0\r\nend_of_record\r\n"))
	if err != nil || lcov.format != coverageLcov || !slices.Equal(lcov.files["src/a.ts"], []coverageSpan{{1, 1, true}, {2, 2, false}}) {
		t.Errorf("lcov: %+v, %v", lcov, err)
	}

	istanbul, err := parseCoverage([]byte(`{"/r/a.ts":{"path":"/r/a.ts","statementMap":{"0":{"start":{"line":4},"end":{"line":6}}},"s":{"0":0}}}`))
	if err != nil || istanbul.format != coverageIstanbul || !slices.Equal(istanbul.files["/r/a.ts"], []coverageSpan{{4, 4, false}}) {
		t.Errorf("istanbul: %+v, %v", istanbul, err)
	}

	for _, bad := range []string{"", "hello", "mode: set\nrubbish", `{"a":1}`, "SF:a\nDA:x,1\n"} {
		if _, err := parseCoverage([]byte(bad)); err == nil {
			t.Errorf("%q is geen rapport", bad)
		}
	}
}

func TestCoverageFileNameStaysInsideTheRun(t *testing.T) {
	known := func(name string) bool { return name == "frontend/src/a.ts" || name == "src/a.ts" }
	roots := []string{"C:/trials/abc", "/mnt/c/trials/abc"}

	for name, want := range map[string]string{
		`c:\Trials\abc\frontend\src\a.ts`:                   "frontend/src/a.ts",
		"/mnt/c/trials/abc/src/a.ts":                        "src/a.ts",
		"/home/u/.cache/git-client-mx/trials/Xy12/src/a.ts": "src/a.ts",
		"src/a.ts":                     "frontend/src/a.ts",
		"/etc/passwd":                  "",
		"/elsewhere/frontend/src/a.ts": "",
		"../../../../src/a.ts":         "",
		"/mnt/c/trials/abc/../../../../elsewhere/src/a.ts":     "",
		"/home/u/.cache/git-client-mx/trials/Xy12/other.ts":    "",
		"/home/u/.cache/git-client-mx/trials/Xy12/../src/a.ts": "",
	} {
		if got := coverageFileName(name, "frontend/coverage/lcov.info", roots, known); got != want {
			t.Errorf("coverageFileName(%q) = %q, wil %q", name, got, want)
		}
	}
}

func TestCleanCoverageReports(t *testing.T) {
	got, err := cleanCoverageReports([]string{" coverage.out ", "", `frontend\coverage\lcov.info`, "./coverage.out"})
	if err != nil || !slices.Equal(got, []string{"coverage.out", "frontend/coverage/lcov.info"}) {
		t.Errorf("cleanCoverageReports = %q, %v", got, err)
	}
	for _, bad := range []string{"../x", "/etc/passwd", `C:\x`, "a/../../x", ".git/config", "node_modules/x.info", "."} {
		if _, err := cleanCoverageReports([]string{bad}); err == nil {
			t.Errorf("%q hoort geweigerd te worden", bad)
		}
	}
}

func TestCoveragePromptNamesTheLines(t *testing.T) {
	prompt := coveragePrompt("agent/x", "main", "ab12", QueueCoverage{Uncovered: 4, Files: []CoverageFile{{Path: "pkg/a.go", Lines: []int{3, 4, 5, 9}}}})
	for _, want := range []string{"(request ab12)", "agent/x", "pkg/a.go: 3-5, 9", "report_status"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("opdracht mist %q:\n%s", want, prompt)
		}
	}
}

// coverageStore is een testcommando met rapporten, zonder instellingenbestand.
type coverageStore struct {
	*settings.Store
}

// newCoverageEnv maakt een branch "one" die pkg/a.go aanvult; write doet wat het testcommando in de proef-merge doet.
func newCoverageEnv(t *testing.T, reports []string, write func(dir string)) (*queueEnv, string) {
	t.Helper()

	env := newQueueEnv(t, func(_ context.Context, dir, _ string, _ io.Writer) (int, error) {
		write(dir)

		return 0, nil
	})
	commitFiles(t, env.root, map[string]string{"go.mod": "module x\n", "pkg/a.go": "package pkg\n", "old.out": "mode: set\n"})
	store := coverageStore{settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))}
	env.queue.tests = store
	one := env.create("one")
	commitFiles(t, one, map[string]string{"pkg/a.go": "package pkg\n\nfunc A() int {\n\t// uitleg\n\treturn 1\n}\n\nfunc B() int {\n\treturn 2\n}\n"})

	ctx := context.Background()
	if err := env.queue.SetTestCommand(ctx, env.root, "test"); err != nil {
		t.Fatal(err)
	}
	if err := env.queue.SetCoverageReports(ctx, env.root, reports); err != nil {
		t.Fatal(err)
	}
	if err := env.queue.Enqueue(ctx, env.root, one); err != nil {
		t.Fatal(err)
	}

	return env, one
}

func readyCoverage(t *testing.T, env *queueEnv) QueueItem {
	t.Helper()

	list := env.waitFor("klaar", func(list MergeQueueList) bool {
		return len(list.Items) == 1 && list.Items[0].State == QueueReady
	})

	return list.Items[0]
}

func TestMergeQueueMeasuresTheCoverageOfTheDiff(t *testing.T) {
	env, one := newCoverageEnv(t, []string{"out/coverage.out", "missing.info"}, func(dir string) {
		if err := os.MkdirAll(filepath.Join(dir, "out"), 0o750); err != nil {
			t.Error(err)
		}
		profile := "mode: set\nx/pkg/a.go:3.14,6.2 1 1\nx/pkg/a.go:8.14,10.2 1 0\n"
		if err := os.WriteFile(filepath.Join(dir, "out", "coverage.out"), []byte(profile), 0o600); err != nil {
			t.Error(err)
		}
	})

	item := readyCoverage(t, env)
	coverage := item.Coverage
	if coverage == nil || coverage.Commit != item.Merge || !slices.Equal(coverage.Reports, []string{"out/coverage.out"}) {
		t.Fatalf("coverage = %+v", coverage)
	}
	if coverage.Measured != 4 || coverage.Uncovered != 2 || len(coverage.Files) != 1 || !slices.Equal(coverage.Files[0].Lines, []int{8, 9}) {
		t.Errorf("coverage = %+v", coverage)
	}
	if len(coverage.Problems) != 1 || !strings.HasPrefix(coverage.Problems[0], "missing.info: ") {
		t.Errorf("problems = %q", coverage.Problems)
	}

	delivery, err := env.queue.SendCoverage(context.Background(), env.root, one)
	if err != nil || delivery.Sent || !strings.Contains(delivery.Prompt, "pkg/a.go: 8-9") {
		t.Errorf("SendCoverage = %+v, %v", delivery, err)
	}
}

func TestMergeQueueDoesNotReadAnOldCoverageReport(t *testing.T) {
	// old.out staat in de repository; het commando schrijft niets.
	env, one := newCoverageEnv(t, []string{"old.out"}, func(string) {})

	coverage := readyCoverage(t, env).Coverage
	if coverage == nil || len(coverage.Reports) != 0 || len(coverage.Problems) != 1 {
		t.Fatalf("coverage = %+v", coverage)
	}
	if _, err := env.queue.SendCoverage(context.Background(), env.root, one); err == nil {
		t.Error("zonder rapport is er niets te vragen")
	}
}

func TestMergeQueueRejectsACoverageReportOfOtherSource(t *testing.T) {
	env, _ := newCoverageEnv(t, []string{"c.out"}, func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, "c.out"), []byte("mode: set\nx/pkg/a.go:90.1,99.2 1 0\n"), 0o600); err != nil {
			t.Error(err)
		}
	})

	coverage := readyCoverage(t, env).Coverage
	if coverage == nil || len(coverage.Reports) != 0 || len(coverage.Problems) != 1 || !strings.Contains(coverage.Problems[0], "does not match") {
		t.Fatalf("coverage = %+v", coverage)
	}
}

// Git zet een tab achter een pad met een spatie; zo'n bestand telt gewoon mee.
func TestChangedLinesOfAPathWithSpaces(t *testing.T) {
	t.Parallel()

	got := branchChangedLines("--- a/src/My Widget/a.ts\t\n+++ b/src/My Widget/a.ts\t\r\n@@ -0,0 +1 @@\n+x\n")
	if !got["src/My Widget/a.ts"][1] {
		t.Errorf("changed = %v", got)
	}
}
