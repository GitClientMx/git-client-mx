package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

type reproEnv struct {
	*bisectEnv
	repro    *BisectReproService
	notifier *fakeNotifier
}

// newReproEnv maakt een rij van n commits waarvan bug.txt er vanaf commit bug in staat.
func newReproEnv(t *testing.T, n, bug int) *reproEnv {
	t.Helper()

	return newReproEnvWith(t, n, bug, nil)
}

// newReproEnvWith is newReproEnv met een eigen shell voor de scripts; nil is de echte.
func newReproEnvWith(t *testing.T, n, bug int, run CommandRunner) *reproEnv {
	t.Helper()

	e := &reproEnv{bisectEnv: newBisectEnv(t, n, bug, nil, run), notifier: &fakeNotifier{}}
	e.repro = NewBisectReproService(e.workspace, e.queue, e.notifier)

	return e
}

// wait wacht tot de zoektocht klaar is en geeft zijn stand.
func (e *reproEnv) wait() BisectRepro {
	e.t.Helper()

	deadline := time.Now().Add(90 * time.Second)
	for {
		status, err := e.repro.Status(context.Background(), e.root)
		if err != nil {
			e.t.Fatal(err)
		}
		if status != nil && !status.Running {
			return *status
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("de zoektocht werd niet klaar: %+v", status)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (e *reproEnv) run(script, bad, good string, keep bool) error {
	return e.repro.Run(context.Background(), e.root, script, bad, good, true, keep)
}

// hang is een shell waarin het script blijft hangen tot het afgebroken wordt. Een echt script dat
// slaapt, laat zonder Job object (zoals in de desktop-app) zijn kindproces achter, en dat houdt de
// worktree vast.
func hang(ctx context.Context, _, _ string, out io.Writer) (int, error) {
	fmt.Fprint(out, "started\n")
	<-ctx.Done()

	return -1, ctx.Err()
}

func (e *reproEnv) worktreeCount() int {
	return len(strings.Split(strings.TrimSpace(e.out("worktree", "list")), "\n"))
}

func TestReproFindsTheFirstBadCommitAndLeavesNoTrace(t *testing.T) {
	e := newReproEnv(t, 8, 5)
	culprit := e.hashes[5]
	e.git("notes", "--ref=refs/notes/agents", "add", "-m", "Request: Export the report\nApproach: Added bug.txt as a cache", culprit)
	// Ongecommit werk van de gebruiker: de zoektocht raakt het niet aan en maakt er een snapshot van.
	e.write("scratch.txt", "mine\n")

	if err := e.run("test ! -f bug.txt\n", "", e.hashes[0], false); err != nil {
		t.Fatal(err)
	}
	result := e.wait()
	// De frontend vraagt de stand niet zelf op: hij hoort het bij de start, bij het zoeken en aan het eind.
	if got := e.notifier.count(); got < 3 {
		t.Errorf("meldingen = %d, wil er minstens drie", got)
	}

	if result.Phase != ReproFound || result.Problem != "" || result.Culprit == nil {
		t.Fatalf("de zoektocht vond niets: %+v\n%s", result, result.Output)
	}
	if result.Culprit.Hash != culprit {
		t.Errorf("schuldige commit = %s, wil %s", result.Culprit.Hash, culprit)
	}
	if result.Culprit.Subject != "commit 5" || result.Culprit.Author == "" || result.Culprit.Date == "" {
		t.Errorf("gegevens van de commit: %+v", result.Culprit)
	}
	if len(result.Culprit.Intents) != 1 || result.Culprit.Intents[0].Request != "Export the report" || result.Culprit.Intents[0].Approach != "Added bug.txt as a cache" {
		t.Errorf("intentie: %+v", result.Culprit.Intents)
	}
	if result.Tested < 2 || result.Snapshot == "" {
		t.Errorf("getest %d keer, snapshot %q", result.Tested, result.Snapshot)
	}
	if result.KeptScript != "" {
		t.Errorf("het script is niet opgeruimd: %s", result.KeptScript)
	}

	// De werkmap van de gebruiker en zijn eigen bisect zijn onaangeroerd.
	e.assertContent("scratch.txt", "mine\n")
	if got := strings.TrimSpace(e.out("rev-parse", "HEAD")); got != e.hashes[len(e.hashes)-1] {
		t.Errorf("HEAD verschoof naar %s", got)
	}
	if op, err := e.workspace.operation(context.Background(), e.root); err != nil || op.Kind != "" {
		t.Errorf("er staat een bewerking in de werkmap: %+v, %v", op, err)
	}
	if n := e.worktreeCount(); n != 1 {
		t.Errorf("de wegwerp-worktree is niet weggehaald: %d worktrees", n)
	}
}

func TestReproRefusesWithoutConfirmation(t *testing.T) {
	e := newReproEnv(t, 4, 3)

	err := e.repro.Run(context.Background(), e.root, "exit 1\n", "", e.hashes[0], false, false)

	if err == nil || !strings.Contains(err.Error(), "confirm") {
		t.Fatalf("zonder bevestiging hoort Run te weigeren, kreeg %v", err)
	}
	if status, _ := e.repro.Status(context.Background(), e.root); status != nil {
		t.Errorf("er begon toch een zoektocht: %+v", status)
	}
}

func TestReproChecksTheArgumentsBeforeStarting(t *testing.T) {
	e := newReproEnv(t, 4, 3)

	for name, args := range map[string][3]string{
		"leeg script":    {"  \n", "", e.hashes[0]},
		"geen goede":     {"exit 1\n", "", ""},
		"onbekende":      {"exit 1\n", "", "no-such-branch"},
		"dezelfde":       {"exit 1\n", e.hashes[2], e.hashes[2]},
		"verkeerde kant": {"exit 1\n", e.hashes[0], e.hashes[2]},
	} {
		if err := e.run(args[0], args[1], args[2], false); err == nil {
			t.Errorf("%s: Run hoort te weigeren", name)
		}
	}
}

func TestReproStopsWhenTheScriptDoesNotFailOnTheBadCommit(t *testing.T) {
	e := newReproEnv(t, 4, 3)

	if err := e.run("exit 0\n", "", e.hashes[0], false); err != nil {
		t.Fatal(err)
	}
	result := e.wait()

	if result.Phase != ReproFailed || !strings.Contains(result.Problem, "doesn't reproduce") {
		t.Errorf("een script dat altijd slaagt hoort te stoppen: %+v", result)
	}
	if result.Culprit != nil {
		t.Errorf("geen schuldige verwacht: %+v", result.Culprit)
	}
}

func TestReproStopsWhenTheScriptFailsOnTheGoodCommit(t *testing.T) {
	e := newReproEnv(t, 4, 3)

	if err := e.run("exit 1\n", "", e.hashes[0], false); err != nil {
		t.Fatal(err)
	}
	result := e.wait()

	if result.Phase != ReproFailed || !strings.Contains(result.Problem, "fails on the good commit") {
		t.Errorf("een script dat altijd faalt hoort te stoppen: %+v", result)
	}
	if n := e.worktreeCount(); n != 1 {
		t.Errorf("de wegwerp-worktree is niet weggehaald: %d worktrees", n)
	}
}

func TestReproKeepsTheScriptWhenAsked(t *testing.T) {
	e := newReproEnv(t, 6, 4)

	if err := e.run("test ! -f bug.txt\n", "", e.hashes[0], true); err != nil {
		t.Fatal(err)
	}
	result := e.wait()
	if result.Phase != ReproFound || result.KeptScript == "" {
		t.Fatalf("het script hoort bewaard te zijn: %+v", result)
	}
	t.Cleanup(func() { _ = os.RemoveAll(strings.TrimSuffix(strings.TrimSuffix(result.KeptScript, "repro.sh"), "/")) })

	text, err := os.ReadFile(result.KeptScript)
	if err != nil || string(text) != "test ! -f bug.txt\n" {
		t.Errorf("bewaard script: %q, %v", text, err)
	}
	if strings.HasPrefix(strings.ToLower(result.KeptScript), strings.ToLower(e.root)) {
		t.Errorf("het script staat in de repository: %s", result.KeptScript)
	}
}

func TestReproCancelStopsTheScriptAndCleansUp(t *testing.T) {
	e := newReproEnvWith(t, 4, 3, hang)

	// Het script blijft op de foute commit hangen tot het afgebroken wordt.
	if err := e.run("sleep 60\n", "", e.hashes[0], false); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		status, _ := e.repro.Status(context.Background(), e.root)
		if status != nil && strings.Contains(status.Output, "started") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("het script begon niet: %+v", status)
		}
		time.Sleep(100 * time.Millisecond)
	}

	if err := e.repro.Cancel(context.Background(), e.root); err != nil {
		t.Fatal(err)
	}
	result := e.wait()

	if result.Phase != ReproCancelled || result.Problem != "" {
		t.Errorf("afgebroken: %+v", result)
	}
	if n := e.worktreeCount(); n != 1 {
		t.Errorf("de wegwerp-worktree is niet weggehaald: %d worktrees", n)
	}
}

func TestReproRefusesASecondSearchWhileOneRuns(t *testing.T) {
	e := newReproEnvWith(t, 4, 3, hang)

	if err := e.run("sleep 60\n", "", e.hashes[0], false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.repro.Cancel(context.Background(), e.root) })

	err := e.run("exit 1\n", "", e.hashes[0], false)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != CodeBusy {
		t.Errorf("een tweede zoektocht hoort busy te geven, kreeg %v", err)
	}
}

func TestDismissForgetsAFinishedSearch(t *testing.T) {
	e := newReproEnv(t, 4, 3)

	if err := e.run("exit 0\n", "", e.hashes[0], false); err != nil {
		t.Fatal(err)
	}
	e.wait()

	if err := e.repro.Dismiss(context.Background(), e.root); err != nil {
		t.Fatal(err)
	}
	if status, _ := e.repro.Status(context.Background(), e.root); status != nil {
		t.Errorf("de uitkomst staat er nog: %+v", status)
	}
}

// Oudere git schrijft "is the first bad commit", nieuwere "is the first 'bad' commit". De CI had de nieuwere,
// Git for Windows en de git 2.43 in WSL de oudere; zonder deze test zag alleen de CI dat het misging.
func TestReproWriterReadsTheCulpritInBothSpellingsOfGit(t *testing.T) {
	const hash = "0123456789abcdef0123456789abcdef01234567"

	for name, line := range map[string]string{
		"older git":   hash + " is the first bad commit\n",
		"newer git":   hash + " is the first 'bad' commit\n",
		"sha-256":     strings.Repeat("ab", 32) + " is the first 'bad' commit\n",
		"windows eol": hash + " is the first 'bad' commit\r\n",
	} {
		w := newReproWriter()
		if _, err := w.Write([]byte("running 'sh' '/tmp/repro.sh'\n" + line)); err != nil {
			t.Fatal(err)
		}

		want := strings.TrimSuffix(strings.TrimSuffix(strings.SplitN(line, " ", 2)[0], "\n"), "\r")
		if got := w.culprit(); got != want {
			t.Errorf("%s: culprit %q, want %q", name, got, want)
		}
	}

	// Een regel die er alleen op lijkt, telt niet.
	w := newReproWriter()
	if _, err := w.Write([]byte(hash + " is the first 'good' commit\nnot a hash is the first bad commit\n")); err != nil {
		t.Fatal(err)
	}
	if got := w.culprit(); got != "" {
		t.Errorf("culprit %q, want none", got)
	}
}

func TestReproWriterReadsTheProgressOfGit(t *testing.T) {
	w := newReproWriter()

	for _, chunk := range []string{
		"Bisecting: 3 revisions left to test after this (roughly 2 steps)\r\n[abc] commit 4\nrunn",
		"ing  'sh' '/tmp/repro.sh'\nBisecting: 0 revisions left to test after this (roughly 1 step)\n",
		"running 'sh' '/tmp/repro.sh'\n0123456789abcdef0123456789abcdef01234567 is the first bad commit\n",
	} {
		if _, err := w.Write([]byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}

	tested, left := w.progress()
	if tested != 2 || left != 1 || w.culprit() != "0123456789abcdef0123456789abcdef01234567" {
		t.Errorf("tested %d, left %d, culprit %q", tested, left, w.culprit())
	}
}
