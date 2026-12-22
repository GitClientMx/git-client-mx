package toolchain

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

func failedIn(output string) []string {
	f := &FailedTests{}
	_, _ = io.WriteString(f, output)
	names, _ := f.Names()

	return names
}

func TestFailedTestsPerRunner(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name, output string
		want         []string
	}{
		{
			"go", "--- FAIL: TestTotal (0.00s)\n    --- FAIL: TestTotal/vat (0.00s)\n        a_test.go:9: got 1\n--- FAIL: TestSum (0.01s)\nFAIL\nFAIL\tshop/cart\t0.004s\n" +
				"ok  \tshop/user\t0.002s\nFAIL\tshop/api [build failed]\nFAIL\tshop/db\t0.1s\nFAIL\n",
			[]string{"shop/cart TestTotal/vat", "shop/cart TestSum", "shop/api [build failed]", "shop/db"},
		},
		{"go, halverwege gestopt", "--- FAIL: TestTotal (0.00s)\n", []string{"TestTotal"}},
		{
			"vitest", " ❯ src/cart.spec.ts (2 tests | 1 failed) 5ms\n   × totals > include VAT 3ms\n\n FAIL  src/cart.spec.ts > totals > include VAT\nAssertionError: expected\n" +
				" FAIL  |web| src/b.spec.ts > rounds\n FAIL  src/c.spec.ts [ src/c.spec.ts ]\n",
			[]string{"src/cart.spec.ts > totals > include VAT", "src/b.spec.ts > rounds", "src/c.spec.ts"},
		},
		{
			"jest", "FAIL src/cart.test.js (5.2 s)\n  ● Console\n\n  ● totals › include VAT\n\n    expect(received)\n\nFAIL src/b.test.js\n  ● Test suite failed to run\n" +
				"PASS src/c.test.js\nSummary of all failing tests\nFAIL src/cart.test.js\n  ● totals › include VAT\n",
			[]string{"src/cart.test.js › totals › include VAT", "src/b.test.js"},
		},
		{
			"karma", "Chrome Headless 131.0.0.0 (Linux 0.0.0) CartComponent totals include VAT FAILED\nChrome Headless 131.0.0.0 (Linux 0.0.0): Executed 2 of 2 (1 FAILED) (0.01 secs)\n",
			[]string{"CartComponent totals include VAT"},
		},
		{
			"phpunit", "There was 1 failure:\n\n1) Tests\\CartTest::testTotal with data set \"vat\"\nFailed asserting\n\n--\n\nThere was 1 skipped test:\n\n1) Tests\\CartTest::testLater\n",
			[]string{"Tests\\CartTest::testTotal with data set \"vat\""},
		},
		{
			"dotnet", "[xUnit.net 00:00:00.51]     Shop.CartTests.Total [FAIL]\n  Failed Shop.CartTests.Total(vat: 21) [12 ms]\n  Failed Shop.CartTests.Sum [< 1 ms]\n" +
				"failed Shop.UserTests.Name (1s 20ms)\n\nFailed!  - Failed:     2, Passed:     3, Skipped:     0, Total:     5, Duration: 20 ms - Shop.dll (net10.0)\n",
			[]string{"Shop.CartTests.Total(vat: 21)", "Shop.CartTests.Sum", "Shop.UserTests.Name"},
		},
		{
			"maven", "[ERROR] Tests run: 2, Failures: 1, Errors: 0, Skipped: 0, Time elapsed: 0.05 s <<< FAILURE! -- in shop.CartTest\n" +
				"[ERROR] shop.CartTest.total -- Time elapsed: 0.01 s <<< FAILURE!\n[ERROR] sum(shop.CartTest)  Time elapsed: 0.01 s  <<< ERROR!\n",
			[]string{"shop.CartTest.total", "sum(shop.CartTest)"},
		},
		{
			"gradle", "> Task :app:compileJava\n> Task :app:test FAILED\n\nCartTest > total() FAILED\n    org.opentest4j.AssertionFailedError at CartTest.java:12\n",
			[]string{"CartTest > total()"},
		},
		{
			"pytest", "tests/test_cart.py::test_total FAILED  [ 50%]\n=== short test summary info ===\nFAILED tests/test_cart.py::test_total[a b] - assert 1 == 2\nERROR tests/test_db.py - ImportError: no db\n",
			[]string{"tests/test_cart.py::test_total[a b]", "tests/test_db.py"},
		},
		{
			"cargo", "test cart::tests::total ... FAILED\ntest cart::tests::sum ... ok\n\nfailures:\n    cart::tests::total\n        FAIL [   0.005s] shop cart::tests::vat\n",
			[]string{"cart::tests::total", "shop cart::tests::vat"},
		},
		{"kleuren en Windows-regels", "\x1b[31m--- FAIL: TestA (0.00s)\x1b[0m\r\nFAIL\tx\t0.1s\r\n", []string{"x TestA"}},
		{"onbekend", "3 checks failed\nError: something\nmake: *** [test] Error 1\n", nil},
	} {
		if got := failedIn(c.output); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestFailedTestsReadsAcrossWrites(t *testing.T) {
	t.Parallel()

	f := &FailedTests{}
	for _, c := range []byte("test a::b ... FAILED\ntest c::d ... FAILED") {
		_, _ = f.Write([]byte{c})
	}
	if names, cut := f.Names(); !slices.Equal(names, []string{"a::b", "c::d"}) || cut {
		t.Errorf("namen = %q, %v", names, cut)
	}

	f = &FailedTests{}
	_, _ = io.WriteString(f, strings.Repeat("x", 3*maxFailedLine)+"\n")
	for i := range maxFailed + 1 {
		_, _ = fmt.Fprintf(f, "test t%d ... FAILED\n", i)
	}
	if names, cut := f.Names(); len(names) != maxFailed || !cut {
		t.Errorf("%d namen, cut = %v", len(names), cut)
	}
}
