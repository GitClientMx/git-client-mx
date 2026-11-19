package services

import (
	"reflect"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// diffOf maakt de diff van één bestand uit regels met een teken ervoor: "+" erbij, "-" eraf en
// " " context. Met fresh is het bestand nieuw.
func diffOf(file string, fresh bool, lines ...string) git.FileDiff {
	hunk := git.Hunk{OldStart: 1, NewStart: 1}
	oldNo, newNo := 1, 1
	for _, line := range lines {
		content := line[1:]
		switch line[0] {
		case '+':
			hunk.Lines = append(hunk.Lines, git.DiffLine{Kind: git.LineAdded, Content: content, NewNumber: newNo})
			newNo++
		case '-':
			hunk.Lines = append(hunk.Lines, git.DiffLine{Kind: git.LineDeleted, Content: content, OldNumber: oldNo})
			oldNo++
		default:
			hunk.Lines = append(hunk.Lines, git.DiffLine{Kind: git.LineContext, Content: content, OldNumber: oldNo, NewNumber: newNo})
			oldNo, newNo = oldNo+1, newNo+1
		}
	}

	diff := git.FileDiff{OldPath: file, NewPath: file, Hunks: []git.Hunk{hunk}}
	if fresh {
		diff.OldPath = ""
	}

	return diff
}

func TestSmellPatterns(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		file  string
		fresh bool
		lines []string
		// want is het soort teken met zijn patroon en regel; leeg betekent geen teken.
		want    SmellKind
		pattern string
		line    int
	}{
		// Overgeslagen tests.
		{name: "it.skip", file: "src/app.spec.ts", lines: []string{"+  it.skip('works', () => {"}, want: SmellSkippedTest, pattern: "it.skip", line: 1},
		{name: "describe.skip", file: "src/sync.test.js", lines: []string{" import x from 'x';", "+describe.skip('Sync', () => {"}, want: SmellSkippedTest, pattern: "describe.skip", line: 2},
		{name: "test.skip", file: "test/a.mjs", lines: []string{"+test.skip('later', () => {})"}, want: SmellSkippedTest, pattern: "test.skip", line: 1},
		{name: "xit", file: "src/a.spec.tsx", lines: []string{"+  xit('retries', async () => {"}, want: SmellSkippedTest, pattern: "xit", line: 1},
		{name: "xdescribe", file: "src/a.spec.ts", lines: []string{"+xdescribe('Store', () => {"}, want: SmellSkippedTest, pattern: "xdescribe", line: 1},
		{name: "xtest", file: "src/a.test.cjs", lines: []string{"+xtest ('slow', () => {})"}, want: SmellSkippedTest, pattern: "xtest", line: 1},
		{name: "t.Skip", file: "internal/sync_test.go", lines: []string{" func TestSync(t *testing.T) {", "+\tt.Skip(\"flaky on CI\")"}, want: SmellSkippedTest, pattern: "t.Skip", line: 2},
		{name: "t.Skipf", file: "a_test.go", lines: []string{"+\tt.Skipf(\"needs %s\", tool)"}, want: SmellSkippedTest, pattern: "t.Skip", line: 1},
		{name: "t.SkipNow", file: "a_test.go", lines: []string{"+\tt.SkipNow()"}, want: SmellSkippedTest, pattern: "t.Skip", line: 1},
		{name: "markTestSkipped", file: "tests/Unit/FooTest.php", lines: []string{"+        $this->markTestSkipped('Later.');"}, want: SmellSkippedTest, pattern: "markTestSkipped", line: 1},
		{name: "markTestIncomplete", file: "tests/FooTest.php", lines: []string{"+        self::markTestIncomplete();"}, want: SmellSkippedTest, pattern: "markTestIncomplete", line: 1},
		{name: "Pest skip", file: "tests/Feature/SyncTest.php", lines: []string{"+it('syncs', function () {})->skip();"}, want: SmellSkippedTest, pattern: "->skip()", line: 1},
		{name: "pytest.mark.skip", file: "tests/test_sync.py", lines: []string{"+@pytest.mark.skip(reason=\"later\")"}, want: SmellSkippedTest, pattern: "pytest.mark.skip", line: 1},
		{name: "unittest.skip", file: "tests/test_sync.py", lines: []string{"+    @unittest.skip(\"later\")"}, want: SmellSkippedTest, pattern: "unittest.skip", line: 1},
		{name: "skipTest", file: "tests/sync_test.py", lines: []string{"+        self.skipTest(\"later\")"}, want: SmellSkippedTest, pattern: "skipTest", line: 1},

		// Geen overgeslagen test.
		{name: "gewone it", file: "src/app.spec.ts", lines: []string{"+  it('skips nothing', () => {"}},
		{name: "exit is geen xit", file: "bin/run.js", lines: []string{"+process.exit(1)"}},
		{name: "t.Skipped", file: "a_test.go", lines: []string{"+\tif t.Skipped() {"}},
		{name: "t.Skip buiten een test", file: "internal/sync.go", lines: []string{"+\tt.Skip(\"x\")"}},
		{name: "it.skip in Go", file: "a_test.go", lines: []string{"+\t// it.skip werkt hier niet"}},
		{name: "pytest.mark.skipif", file: "tests/test_a.py", lines: []string{"+@pytest.mark.skipif(sys.platform == \"win32\", reason=\"posix\")"}},
		{name: "al overgeslagen", file: "src/app.spec.ts", lines: []string{"   it.skip('old', () => {", "+  it('new', () => {"}},

		// Onderdrukte meldingen.
		{name: "@phpstan-ignore-next-line", file: "src/Foo.php", lines: []string{"+        // @phpstan-ignore-next-line"}, want: SmellSuppressed, pattern: "@phpstan-ignore", line: 1},
		{name: "@phpstan-ignore met id", file: "src/Foo.php", lines: []string{"+        return $x; // @phpstan-ignore return.type"}, want: SmellSuppressed, pattern: "@phpstan-ignore", line: 1},
		{name: "eslint-disable-next-line", file: "src/a.ts", lines: []string{"+  // eslint-disable-next-line @typescript-eslint/no-explicit-any"}, want: SmellSuppressed, pattern: "eslint-disable", line: 1},
		{name: "eslint-disable blok", file: "src/a.vue", lines: []string{"+/* eslint-disable */"}, want: SmellSuppressed, pattern: "eslint-disable", line: 1},
		{name: "@ts-ignore", file: "src/a.ts", lines: []string{"+  // @ts-ignore"}, want: SmellSuppressed, pattern: "@ts-ignore", line: 1},
		{name: "@ts-expect-error", file: "src/a.tsx", lines: []string{"+  // @ts-expect-error wrong type"}, want: SmellSuppressed, pattern: "@ts-expect-error", line: 1},
		{name: "@ts-nocheck", file: "src/a.js", lines: []string{"+// @ts-nocheck"}, want: SmellSuppressed, pattern: "@ts-nocheck", line: 1},
		{name: "//nolint", file: "internal/a.go", lines: []string{"+\t_ = f.Close() //nolint:errcheck"}, want: SmellSuppressed, pattern: "//nolint", line: 1},
		{name: "// nolint", file: "internal/a.go", lines: []string{"+\tx := y // nolint"}, want: SmellSuppressed, pattern: "//nolint", line: 1},
		{name: "# type: ignore", file: "app/a.py", lines: []string{"+x = y.z  # type: ignore[attr-defined]"}, want: SmellSuppressed, pattern: "# type: ignore", line: 1},
		{name: "# noqa", file: "app/a.py", lines: []string{"+import os  # noqa: F401"}, want: SmellSuppressed, pattern: "# noqa", line: 1},

		// Geen onderdrukte melding.
		{name: "//nolint in TypeScript", file: "src/a.ts", lines: []string{"+  //nolint"}},
		{name: "@ts-ignore in Go", file: "internal/a.go", lines: []string{"+\t// @ts-ignore"}},
		{name: "weggehaalde nolint", file: "internal/a.go", lines: []string{"-\t_ = f.Close() //nolint:errcheck", "+\tif err := f.Close(); err != nil {"}},

		// Ingeslikte fouten.
		{name: "catch {} op één regel", file: "src/a.ts", lines: []string{"+  } catch (e) {}"}, want: SmellEmptyCatch, pattern: "catch {}", line: 1},
		{name: "catch {} in PHP", file: "src/Foo.php", lines: []string{"+} catch (\\Throwable $e) { }"}, want: SmellEmptyCatch, pattern: "catch {}", line: 1},
		{name: "catch {} zonder variabele", file: "src/a.js", lines: []string{"+} catch {}"}, want: SmellEmptyCatch, pattern: "catch {}", line: 1},
		{name: "catch {} op twee regels", file: "src/a.ts", lines: []string{" try {", "+    } catch (error) {", "+    }"}, want: SmellEmptyCatch, pattern: "catch {}", line: 2},
		{name: "leeggemaakte catch", file: "src/a.ts", lines: []string{" try {", "   run();", " } catch (e) {", "-  console.error(e);", " }"}, want: SmellEmptyCatch, pattern: "catch {}", line: 3},
		{name: "except: pass", file: "app/a.py", lines: []string{"+    except Exception:", "+        pass"}, want: SmellEmptyCatch, pattern: "except: pass", line: 1},
		{name: "except: pass op één regel", file: "app/a.py", lines: []string{"+except: pass"}, want: SmellEmptyCatch, pattern: "except: pass", line: 1},
		{name: "losse recover", file: "internal/a.go", lines: []string{"+\tdefer func() { recover() }()"}, want: SmellEmptyCatch, pattern: "recover()", line: 1},
		{name: "recover weggooien", file: "internal/a.go", lines: []string{"+\t_ = recover()"}, want: SmellEmptyCatch, pattern: "recover()", line: 1},

		// Geen ingeslikte fout.
		{name: "catch met inhoud", file: "src/a.ts", lines: []string{"+} catch (e) {", "+  console.error(e);", "+}"}},
		{name: "lege catch die er al was", file: "src/a.ts", lines: []string{"+const x = 1;", " } catch (e) {", " }"}},
		{name: "recover met if", file: "internal/a.go", lines: []string{"+\tif r := recover(); r != nil {"}},
		{name: "except met afhandeling", file: "app/a.py", lines: []string{"+except ValueError:", "+    log.warning(\"x\")"}},

		// Een groeiende baseline.
		{
			name: "baseline neon", file: "phpstan-baseline.neon",
			lines: []string{"+\t\t-", "+\t\t\tmessage: '#^Call to an undefined method Foo\\:\\:bar\\(\\)\\.$#'", "+\t\t\tcount: 1", "+\t\t\tpath: src/Foo.php"},
			want:  SmellBaseline, pattern: "message", line: 2,
		},
		{name: "baseline rawMessage", file: "build/phpstan-baseline.neon", lines: []string{"+\t\t\trawMessage: 'Call to an undefined method Foo::bar().'"}, want: SmellBaseline, pattern: "message", line: 1},
		{name: "baseline in PHP", file: "phpstan-baseline.php", lines: []string{"+$ignoreErrors[] = [", "+\t'message' => '#^Foo#',"}, want: SmellBaseline, pattern: "message", line: 2},
		{name: "baseline count omhoog", file: "phpstan-baseline.neon", lines: []string{"-\t\t\tcount: 1", "+\t\t\tcount: 3"}, want: SmellBaseline, pattern: "count 1 → 3", line: 1},
		{name: "baseline count in PHP omhoog", file: "phpstan-baseline.php", lines: []string{"-\t'count' => 2,", "+\t'count' => 4,"}, want: SmellBaseline, pattern: "count 2 → 4", line: 1},
		{name: "baseline count omlaag", file: "phpstan-baseline.neon", lines: []string{"-\t\t\tcount: 3", "+\t\t\tcount: 1"}},
		{name: "baseline kleiner", file: "phpstan-baseline.neon", lines: []string{"-\t\t\tmessage: '#^Foo#'"}},

		// Een versoepelde configuratie.
		{name: "lager level", file: "phpstan.neon", lines: []string{" parameters:", "-\tlevel: 8", "+\tlevel: 5"}, want: SmellLoosenedConfig, pattern: "level 8 → 5", line: 2},
		{name: "van max omlaag", file: "phpstan.neon.dist", lines: []string{"-    level: max", "+    level: 9"}, want: SmellLoosenedConfig, pattern: "level max → 9", line: 1},
		{name: "hoger level", file: "phpstan.neon", lines: []string{"-\tlevel: 5", "+\tlevel: 8"}},
		{name: "ignoreErrors als patroon", file: "phpstan.dist.neon", lines: []string{" \tignoreErrors:", "+\t\t- '#^Access to an undefined property#'"}, want: SmellLoosenedConfig, pattern: "ignoreErrors", line: 2},
		{name: "ignoreErrors met identifier", file: "phpstan.neon", lines: []string{"+\t\t-", "+\t\t\tidentifier: missingType.iterableValue"}, want: SmellLoosenedConfig, pattern: "ignoreErrors", line: 2},
		{name: "excludePaths", file: "phpstan.neon", lines: []string{"+\texcludePaths:", "+\t\t- src/Legacy"}, want: SmellLoosenedConfig, pattern: "excludePaths", line: 1},
		{name: "phpunit exclude", file: "phpunit.xml.dist", lines: []string{"             <directory>tests</directory>", "+            <exclude>tests/Slow</exclude>"}, want: SmellLoosenedConfig, pattern: "<exclude>", line: 2},
		{name: "phpunit zonder exclude", file: "phpunit.xml", lines: []string{"+            <directory>tests/Api</directory>"}},

		// Een andere lintconfiguratie: elke wijziging telt, één keer per bestand.
		{name: "eslint.config.js", file: "eslint.config.js", lines: []string{"-    'no-console': 'error',", "+    'no-console': 'off',"}, want: SmellLintConfig, pattern: "+1 −1", line: 1},
		{name: ".golangci.yml", file: ".golangci.yml", lines: []string{"   enable:", "-    - errcheck"}, want: SmellLintConfig, pattern: "+0 −1"},
		{name: ".eslintrc.json", file: "web/.eslintrc.json", lines: []string{"+  \"rules\": {},"}, want: SmellLintConfig, pattern: "+1 −0", line: 1},

		// Bijgewerkte snapshots.
		{name: "snapshot bijgewerkt", file: "src/__snapshots__/app.spec.ts.snap", lines: []string{"-exports[`a`] = `\"old\"`;", "+exports[`a`] = `\"new\"`;"}, want: SmellSnapshot, pattern: "+1 −1"},
		{name: "snapshot erbij voor een nieuwe test", file: "src/__snapshots__/app.spec.ts.snap", lines: []string{" exports[`a`] = `1`;", "+exports[`b`] = `2`;"}},
		{name: "nieuwe snapshot", file: "src/__snapshots__/b.spec.ts.snap", fresh: true, lines: []string{"+exports[`b`] = `2`;"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			smells := diffSmells(diffOf(tc.file, tc.fresh, tc.lines...))
			if tc.want == "" {
				if len(smells) != 0 {
					t.Errorf("verwachtte geen teken: %+v", smells)
				}

				return
			}
			if len(smells) != 1 {
				t.Fatalf("verwachtte één teken: %+v", smells)
			}
			got := smells[0]
			if got.Kind != tc.want || got.Pattern != tc.pattern || got.File != tc.file || got.Line != tc.line {
				t.Errorf("teken = %+v, wil %s %q op regel %d", got, tc.want, tc.pattern, tc.line)
			}
		})
	}
}

func TestSmellTextIsTheLineTrimmed(t *testing.T) {
	t.Parallel()

	smells := diffSmells(diffOf("a_test.go", false, "+\t\tt.Skip(\"later\")  "))
	if len(smells) != 1 || smells[0].Text != `t.Skip("later")` {
		t.Errorf("tekens = %+v", smells)
	}

	long := clipSmell(strings.Repeat("é", maxSmellText+10))
	if want := strings.Repeat("é", maxSmellText) + "…"; long != want {
		t.Errorf("clipSmell = %q", long)
	}

	// Een binaire snapshot die veranderde.
	binary := git.FileDiff{OldPath: "e2e/__snapshots__/home.png", NewPath: "e2e/__snapshots__/home.png", Binary: true}
	if got := diffSmells(binary); !reflect.DeepEqual(got, []QueueSmell{{Kind: SmellSnapshot, Pattern: "binary", File: binary.NewPath}}) {
		t.Errorf("binaire snapshot = %+v", got)
	}
}

func TestRemovedTestFilesAndSnapshots(t *testing.T) {
	t.Parallel()

	files := []git.CommitFile{
		{Path: "internal/sync_test.go", Change: git.ChangeDeleted},
		{Path: "src/app.spec.ts", Change: git.ChangeDeleted},
		{Path: "src/__tests__/store.js", Change: git.ChangeDeleted},
		{Path: "tests/Unit/FooTest.php", Change: git.ChangeDeleted},
		{Path: "tests/test_sync.py", Change: git.ChangeDeleted},
		{Path: "src/__snapshots__/app.spec.ts.snap", Change: git.ChangeDeleted},
		{Path: "internal/a_test.go.bak", OrigPath: "internal/a_test.go", Change: git.ChangeRenamed},
		// Geen teken: geen test, een test die een test blijft, of code van anderen.
		{Path: "src/util.ts", Change: git.ChangeDeleted},
		{Path: "internal/b_test.go", OrigPath: "internal/a2_test.go", Change: git.ChangeRenamed},
		{Path: "vendor/x/y_test.go", Change: git.ChangeDeleted},
		{Path: "node_modules/x/a.spec.js", Change: git.ChangeDeleted},
		{Path: "internal/new_test.go", Change: git.ChangeAdded},
	}

	want := []QueueSmell{
		{Kind: SmellRemovedTest, File: "internal/sync_test.go"},
		{Kind: SmellRemovedTest, File: "src/app.spec.ts"},
		{Kind: SmellRemovedTest, File: "src/__tests__/store.js"},
		{Kind: SmellRemovedTest, File: "tests/Unit/FooTest.php"},
		{Kind: SmellRemovedTest, File: "tests/test_sync.py"},
		{Kind: SmellSnapshot, Pattern: "deleted", File: "src/__snapshots__/app.spec.ts.snap"},
		{Kind: SmellRemovedTest, Pattern: "→ internal/a_test.go.bak", File: "internal/a_test.go"},
	}
	if got := removedSmells(files); !reflect.DeepEqual(got, want) {
		t.Errorf("removedSmells() =\n%+v\nwil\n%+v", got, want)
	}
}

func TestOnlyFilesWithRulesAreScanned(t *testing.T) {
	t.Parallel()

	for file, want := range map[string]bool{
		"src/a.ts":                    true,
		"internal/a.go":               true,
		"src/Foo.php":                 true,
		"app/a.py":                    true,
		"phpstan-baseline.neon":       true,
		"phpunit.xml.dist":            true,
		".golangci.yml":               true,
		"src/__snapshots__/a.ts.snap": true,
		"README.md":                   false,
		"package-lock.json":           false,
		"assets/logo.png":             false,
	} {
		if got := scanned(file); got != want {
			t.Errorf("scanned(%q) = %v", file, got)
		}
	}
	for file, want := range map[string]bool{"vendor/a/b.php": true, "web/node_modules/x.js": true, "dist/app.min.js": true, "src/vendors.ts": false} {
		if got := ignoredPath(file); got != want {
			t.Errorf("ignoredPath(%q) = %v", file, got)
		}
	}
}
