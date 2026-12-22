package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/toolchain"
)

// worktree is de worktree op path in de lijst.
func (w *worktreeEnv) worktree(path string) WorktreeInfo {
	w.t.Helper()

	for _, info := range w.list().Worktrees {
		if samePath(info.Path, path) {
			return info
		}
	}
	w.t.Fatalf("no worktree at %s", path)

	return WorktreeInfo{}
}

func TestTestSupportAllowsTestsConfigAndManifestsOnly(t *testing.T) {
	t.Parallel()

	allowed := []string{
		"cart_test.go", "src/cart.test.ts", "src/__tests__/cart.js", "tests/CartTest.php", "tests/test_cart.py",
		"src/test/java/shop/CartTest.java", "tests/Shop.Tests/Shop.Tests.csproj", "tests/fixtures/order.json",
		"package.json", "go.mod", "Cargo.toml", "pyproject.toml", "conftest.py", "phpunit.xml.dist", "pom.xml",
		"vitest.config.ts", "playwright.config.ts", "Shop.sln", "coverlet.runsettings", ".gitignore",
	}
	for _, file := range allowed {
		if !testSupport(file) {
			t.Errorf("testSupport(%q) = false, want true", file)
		}
	}
	refused := []string{"cart.go", "src/cart.ts", "src/Shop/Cart.cs", "src/Shop/Shop.csproj", "app/Models/Cart.php", "shop/cart.py", "src/main.rs", "index.html", "README.md"}
	for _, file := range refused {
		if testSupport(file) {
			t.Errorf("testSupport(%q) = true, want false", file)
		}
	}
}

func TestSafetyNetTaskNamesTheRunnerPerEcosystem(t *testing.T) {
	t.Parallel()

	task := safetyNetTask([]toolchain.Project{{Ecosystem: toolchain.DotNet}, {Ecosystem: toolchain.Node}}, true)
	for _, want := range []string{".NET and JavaScript/TypeScript", "xUnit", "Vitest", "Playwright", "report_status", "Test command:", "coverage report"} {
		if !strings.Contains(task, want) {
			t.Errorf("task misses %q:\n%s", want, task)
		}
	}
	if strings.Contains(safetyNetTask([]toolchain.Project{{Ecosystem: toolchain.Go}}, false), "Playwright") {
		t.Error("Playwright is only for a web app")
	}
}

func TestSafetyNetIsOfferedOnlyWithoutTests(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()

	if offer, err := w.service.SafetyNet(ctx, w.root); err != nil || offer.Needed {
		t.Fatalf("without a project = %+v, %v", offer, err)
	}

	w.commitPathIn(w.root, "go.mod", "module shop\n\ngo 1.22\n")
	w.commitPathIn(w.root, "cart.go", "package shop\n")
	offer, err := w.service.SafetyNet(ctx, w.root)
	if err != nil || !offer.Needed || !slices.Equal(offer.Ecosystems, []string{"Go"}) || !strings.Contains(offer.Task, "go test") {
		t.Fatalf("a Go project without tests = %+v, %v", offer, err)
	}

	w.commitPathIn(w.root, "cart_test.go", "package shop\n")
	if offer, err := w.service.SafetyNet(ctx, w.root); err != nil || offer.Needed {
		t.Fatalf("with a test = %+v, %v", offer, err)
	}
}

func TestRustUnitTestsInTheCodeCount(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "main.rs"), []byte("fn main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if hasTests(dir, []string{"src/main.rs"}) {
		t.Error("main.rs has no tests")
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "cart.rs"), []byte("#[cfg(test)]\nmod tests {\n    #[test]\n    fn adds() {}\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !hasTests(dir, []string{"src/main.rs", "src/cart.rs"}) {
		t.Error("a #[test] in the code counts")
	}
}

func TestASafetyNetWorktreeShowsAppCodeAsBoundaryUntilAllowed(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	paths, err := w.service.CreateAgents(ctx, w.root, NewAgents{Name: "net", Attempts: 1, Task: "lay a safety net", SafetyNet: true})
	if err != nil {
		t.Fatal(err)
	}
	path := paths[0]
	w.commitPathIn(path, "cart_test.go", "package shop\n")
	w.commitPathIn(path, "cart.go", "package shop\n")

	info := w.worktree(path)
	if info.SafetyNet != SafetyNetTests {
		t.Fatalf("SafetyNet = %q", info.SafetyNet)
	}
	if len(info.Boundaries) != 1 || info.Boundaries[0].File != "cart.go" || info.Boundaries[0].Pattern != safetyNetPattern || !info.Boundaries[0].Committed {
		t.Fatalf("Boundaries = %+v, want only cart.go", info.Boundaries)
	}

	if err := w.service.AllowAppCode(ctx, w.root, path); err != nil {
		t.Fatal(err)
	}
	if info := w.worktree(path); info.SafetyNet != SafetyNetAllowed || len(info.Boundaries) != 0 {
		t.Fatalf("after AllowAppCode = %q, %+v", info.SafetyNet, info.Boundaries)
	}

	// Een gewone agent op dezelfde branchnaam later is geen testvangnet meer.
	other, err := w.service.CreateAgents(ctx, w.root, NewAgents{Name: "plain", Attempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	if info := w.worktree(other[0]); info.SafetyNet != "" {
		t.Errorf("a plain agent has SafetyNet %q", info.SafetyNet)
	}
	if err := w.service.AllowAppCode(ctx, w.root, other[0]); err == nil {
		t.Error("AllowAppCode only works on a safety net")
	}
}

func TestTheHookRefusesAppCodeInASafetyNet(t *testing.T) {
	t.Parallel()

	w, one, _ := coordinated(t)
	ctx := context.Background()
	w.service.workspace.markSafetyNet(ctx, w.root, true, []string{agentBranchPrefix + "one"})

	reply := edit(w, one, "PreToolUse", "cart.go")
	if !strings.Contains(reply.Deny, "safety net") || !strings.Contains(reply.Deny, "report_status") || reply.Ask != "" {
		t.Fatalf("an edit of app code = %+v, want a refusal", reply)
	}
	specific, ok := reply.output("PreToolUse")["hookSpecificOutput"].(map[string]any)
	if !ok || specific["permissionDecision"] != "deny" || specific["permissionDecisionReason"] != reply.Deny {
		t.Errorf("output = %v", reply.output("PreToolUse"))
	}
	if reply := edit(w, one, "PreToolUse", "cart_test.go"); reply.Deny != "" {
		t.Errorf("an edit of a test = %+v, want it allowed", reply)
	}

	w.service.workspace.saveSafetyNet(ctx, w.root, []string{agentBranchPrefix + "one"}, safetyNetMark{Allowed: true})
	if reply := edit(w, one, "PreToolUse", "cart.go"); reply.Deny != "" {
		t.Errorf("after the user allowed app code = %+v", reply)
	}
}
