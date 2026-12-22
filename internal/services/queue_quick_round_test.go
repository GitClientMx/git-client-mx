package services

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
)

// quickEnv is een wachtrij met een Go-module, een volledig testcommando "full" en een nep-runner die elk commando onthoudt. De
// snelle ronde is "go test ./pkg": de Go-tests bij pkg/a.go.
type quickEnv struct {
	*queueEnv
	dossiers *DossierService
	one      string

	mu        sync.Mutex
	commands  []string
	failQuick bool
	failFull  bool
}

func (e *quickEnv) run(_ context.Context, _, command string, out io.Writer) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.commands = append(e.commands, command)
	if (command == "go test ./pkg" && e.failQuick) || (command == "full" && e.failFull) {
		_, _ = io.WriteString(out, "--- FAIL: TestA\nFAIL\n")

		return 1, nil
	}
	_, _ = io.WriteString(out, "ok\n")

	return 0, nil
}

func (e *quickEnv) ran() []string {
	e.mu.Lock()
	defer e.mu.Unlock()

	return append([]string(nil), e.commands...)
}

// newQuickEnv maakt een branch "one" die pkg/a.go verandert, met pkg/a_test.go op main.
func newQuickEnv(t *testing.T, changed map[string]string) *quickEnv {
	t.Helper()

	e := &quickEnv{}
	q, dossiers := newDossierEnv(t, e.run, nil)
	e.queueEnv, e.dossiers = q, dossiers

	commitFiles(t, q.root, map[string]string{"go.mod": "module x\n", "pkg/a.go": "package pkg\n", "pkg/a_test.go": "package pkg\n", "README.md": "r\n"})
	e.one = q.create("one")
	commitFiles(t, e.one, changed)

	return e
}

// ready zet de branch in de wachtrij en wacht tot hij klaar of mislukt is.
func (e *quickEnv) settled() QueueItem {
	e.t.Helper()

	if err := e.queue.Enqueue(context.Background(), e.root, e.one); err != nil {
		e.t.Fatal(err)
	}
	list := e.waitFor("klaar of mislukt", func(list MergeQueueList) bool {
		for _, item := range list.Items {
			if item.Name == "one" && (item.State == QueueReady || item.State == QueueFailed) {
				return true
			}
		}

		return false
	})

	return itemOf(e.t, list, "one")
}

func TestQuickRoundIsOffByDefault(t *testing.T) {
	t.Parallel()

	e := newQuickEnv(t, map[string]string{"pkg/a.go": "package pkg\n// x\n"})
	ctx := context.Background()
	if err := e.queue.SetTestCommand(ctx, e.root, "full"); err != nil {
		t.Fatal(err)
	}

	item := e.settled()
	if item.State != QueueReady || item.QuickTest != nil || strings.Join(e.ran(), "|") != "full" {
		t.Fatalf("item = %+v, commando's = %v", item, e.ran())
	}
	if list, _ := e.queue.List(ctx, e.root); list.QuickRound {
		t.Error("QuickRound hoort standaard uit te staan")
	}
}

func TestQuickRoundRunsTheRelatedTestsBeforeTheFullSet(t *testing.T) {
	t.Parallel()

	e := newQuickEnv(t, map[string]string{"pkg/a.go": "package pkg\n// x\n"})
	ctx := context.Background()
	if err := e.queue.SetTestCommand(ctx, e.root, "full"); err != nil {
		t.Fatal(err)
	}
	if err := e.queue.SetQuickRound(ctx, e.root, true); err != nil {
		t.Fatal(err)
	}

	item := e.settled()
	if got := strings.Join(e.ran(), "|"); got != "go test ./pkg|full" {
		t.Fatalf("commando's = %q", got)
	}
	if item.State != QueueReady || item.QuickTest == nil || !item.QuickTest.Passed || !item.QuickTest.Quick || item.QuickTest.Command != "go test ./pkg" {
		t.Fatalf("QuickTest = %+v (state %s)", item.QuickTest, item.State)
	}
	// De volledige ronde is de laatste poort en blijft de uitslag van het item.
	if item.Test == nil || item.Test.Quick || item.Test.Command != "full" || !item.Test.Passed {
		t.Errorf("Test = %+v", item.Test)
	}
	if list, _ := e.queue.List(ctx, e.root); !list.QuickRound {
		t.Error("QuickRound hoort aan te staan")
	}
}

func TestQuickRoundThatFailsStopsBeforeTheFullSet(t *testing.T) {
	t.Parallel()

	e := newQuickEnv(t, map[string]string{"pkg/a.go": "package pkg\n// x\n"})
	e.failQuick = true
	ctx := context.Background()
	if err := e.queue.SetTestCommand(ctx, e.root, "full"); err != nil {
		t.Fatal(err)
	}
	if err := e.queue.SetQuickRound(ctx, e.root, true); err != nil {
		t.Fatal(err)
	}

	item := e.settled()
	if got := strings.Join(e.ran(), "|"); got != "go test ./pkg" {
		t.Fatalf("de volledige ronde hoort niet te starten: %q", got)
	}
	if item.State != QueueFailed || item.Test == nil || !item.Test.Quick || item.Test.Passed || item.QuickTest == nil {
		t.Fatalf("item = %+v", item)
	}
	if !strings.Contains(item.Feedback, "The quick round (the tests related to your change) failed") || !strings.Contains(item.Feedback, "The full test run did not start.") {
		t.Errorf("terugkoppeling = %q", item.Feedback)
	}
	if !strings.Contains(item.Feedback, "go test ./pkg") {
		t.Errorf("de terugkoppeling noemt het commando niet: %q", item.Feedback)
	}
}

func TestQuickRoundThatPassesStillRunsAFailingFullSet(t *testing.T) {
	t.Parallel()

	e := newQuickEnv(t, map[string]string{"pkg/a.go": "package pkg\n// x\n"})
	e.failFull = true
	ctx := context.Background()
	if err := e.queue.SetTestCommand(ctx, e.root, "full"); err != nil {
		t.Fatal(err)
	}
	if err := e.queue.SetQuickRound(ctx, e.root, true); err != nil {
		t.Fatal(err)
	}

	item := e.settled()
	if item.State != QueueFailed || item.Test == nil || item.Test.Quick || item.Test.Command != "full" || item.QuickTest == nil || !item.QuickTest.Passed {
		t.Fatalf("item = %+v", item)
	}
}

func TestQuickRoundSkipsWhenNoTestBelongsToTheChange(t *testing.T) {
	t.Parallel()

	e := newQuickEnv(t, map[string]string{"README.md": "changed\n"})
	ctx := context.Background()
	if err := e.queue.SetTestCommand(ctx, e.root, "full"); err != nil {
		t.Fatal(err)
	}
	if err := e.queue.SetQuickRound(ctx, e.root, true); err != nil {
		t.Fatal(err)
	}

	item := e.settled()
	if item.QuickTest != nil || strings.Join(e.ran(), "|") != "full" {
		t.Fatalf("item.QuickTest = %+v, commando's = %v", item.QuickTest, e.ran())
	}
}

func TestQuickRoundNeedsAFullTestCommand(t *testing.T) {
	t.Parallel()

	e := newQuickEnv(t, map[string]string{"pkg/a.go": "package pkg\n// x\n"})
	if err := e.queue.SetQuickRound(context.Background(), e.root, true); err != nil {
		t.Fatal(err)
	}

	item := e.settled()
	if item.State != QueueReady || item.QuickTest != nil || len(e.ran()) != 0 {
		t.Fatalf("zonder volledig testcommando hoort er niets te draaien: %+v, %v", item, e.ran())
	}
}

func TestQuickRoundInstallsBeforeJavaScriptTests(t *testing.T) {
	t.Parallel()

	e := newQuickEnv(t, map[string]string{
		"pkg/a.go":         "package pkg\n// x\n",
		"web/package.json": `{"scripts": {"test": "vitest run"}}`, "web/package-lock.json": "{}",
		"web/a.ts": "export const a = 1\n", "web/a.spec.ts": "export {}\n",
	})
	ctx := context.Background()
	if err := e.queue.SetTestCommand(ctx, e.root, "full"); err != nil {
		t.Fatal(err)
	}
	if err := e.queue.SetQuickRound(ctx, e.root, true); err != nil {
		t.Fatal(err)
	}

	e.settled()
	const want = "go test ./pkg && npm --prefix web ci && npm --prefix web test -- a.spec.ts --passWithNoTests|full"
	if got := strings.Join(e.ran(), "|"); got != want {
		t.Fatalf("commando's = %q, want %q", got, want)
	}
}
