package services

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeBuildCommands bewaart de controlecommando's in het geheugen.
type fakeBuildCommands struct {
	mu        sync.Mutex
	commands  map[string]string
	withTests map[string]bool
}

func (f *fakeBuildCommands) BuildWithTests(repository string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.withTests[pathKey(repository)], nil
}

func (f *fakeBuildCommands) SetBuildWithTests(repository string, enabled bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.withTests == nil {
		f.withTests = map[string]bool{}
	}
	f.withTests[pathKey(repository)] = enabled

	return nil
}

func (f *fakeBuildCommands) BuildCommand(repository string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.commands[pathKey(repository)], nil
}

func (f *fakeBuildCommands) SetBuildCommand(repository, command string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.commands == nil {
		f.commands = map[string]string{}
	}
	f.commands[pathKey(repository)] = command

	return nil
}

// buildProbe is een nep-controlecommando: "bouwen" faalt als caller.txt een naam gebruikt die defs.txt
// niet meer heeft, zoals een hernoemde functie met een oproep naar de oude naam. Het telt de
// aanroepen en hoeveel er tegelijk liepen.
type buildProbe struct {
	mu      sync.Mutex
	calls   int
	active  int
	maxSeen int
	// block laat het commando wachten tot de context stopt, voor de test van Stop.
	block bool
	// commands zijn de commando's die liepen, in volgorde.
	commands []string
}

func (p *buildProbe) run(ctx context.Context, dir, command string, out io.Writer) (int, error) {
	p.mu.Lock()
	p.calls++
	p.commands = append(p.commands, command)
	p.active++
	p.maxSeen = max(p.maxSeen, p.active)
	block := p.block
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		p.active--
		p.mu.Unlock()
	}()

	if block {
		<-ctx.Done()

		return -1, ctx.Err()
	}

	defs, _ := os.ReadFile(filepath.Join(dir, "defs.txt")) //nolint:errcheck // Zonder bestand: leeg.
	caller, err := os.ReadFile(filepath.Join(dir, "caller.txt"))
	if err == nil && strings.Contains(string(caller), "Foo") && !strings.Contains(string(defs), "Foo") {
		fmt.Fprint(out, "caller.txt: undefined: Foo\n")

		return 1, nil
	}

	return 0, nil
}

func (p *buildProbe) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.calls
}

type semanticEnv struct {
	*worktreeEnv
	semantic *SemanticService
	commands *fakeBuildCommands
	probe    *buildProbe
}

func newSemanticEnv(t *testing.T) *semanticEnv {
	t.Helper()

	w := newWorktreeEnv(t)
	w.service.trials = filepath.Join(t.TempDir(), "trials")
	w.commit("defs.txt", "Foo\n")
	s := &semanticEnv{worktreeEnv: w, commands: &fakeBuildCommands{}, probe: &buildProbe{}}
	s.semantic = NewSemanticService(w.workspace, w.service, s.commands, s.probe.run, w.notifier)

	return s
}

// waitFor wacht tot de uitslag van de controle aan want voldoet, en geeft hem dan.
func (s *semanticEnv) waitFor(what string, want func(SemanticReport) bool) SemanticReport {
	s.t.Helper()

	// Ruim: onder belasting duurt een proef-worktree per paar lang, en de pairlimit-test heeft er tien.
	deadline := time.Now().Add(5 * time.Minute)
	for {
		seen := s.notifier.count()
		report, err := s.semantic.List(context.Background(), s.root)
		if err != nil {
			s.t.Fatal(err)
		}
		if want(report) {
			return report
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("de controle werd niet %s: %+v", what, report)
		}
		s.notifier.waitForMore(seen, time.Second)
	}
}

func settled(report SemanticReport) bool { return !report.Checking && report.Pairs > 0 }

// twoAgents maakt twee agents die elk schoon mergen met de basis en met elkaar: de een hernoemt Foo,
// de ander roept Foo aan.
func (s *semanticEnv) twoAgents() (rename, call string) {
	s.t.Helper()

	rename, call = s.create("rename"), s.create("call")
	s.commitIn(rename, "defs.txt", "Bar\n")
	s.commitIn(call, "caller.txt", "uses Foo\n")

	return rename, call
}

func TestSemanticDoesNothingWithoutBuildCommand(t *testing.T) {
	t.Parallel()

	s := newSemanticEnv(t)
	s.twoAgents()

	report, err := s.semantic.List(context.Background(), s.root)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)

	if report.Command != "" || report.Pairs != 0 || report.Checking || len(report.Warnings) != 0 {
		t.Errorf("zonder controlecommando: %+v", report)
	}
	if calls := s.probe.callCount(); calls != 0 {
		t.Errorf("het controlecommando liep %d keer zonder instelling", calls)
	}
}

func TestSemanticWarnsAboutPairThatBuildsOnlyApart(t *testing.T) {
	t.Parallel()

	s := newSemanticEnv(t)
	rename, call := s.twoAgents()
	ctx := context.Background()
	if err := s.semantic.SetBuildCommand(ctx, s.root, "go build ./..."); err != nil {
		t.Fatal(err)
	}

	report := s.waitFor("klaar", settled)
	if len(report.Warnings) != 1 {
		t.Fatalf("waarschuwingen = %+v", report.Warnings)
	}
	warning := report.Warnings[0]
	names := []string{warning.First.Name, warning.Second.Name}
	slices.Sort(names)
	if !slices.Equal(names, []string{"call", "rename"}) {
		t.Errorf("het paar is %v", names)
	}
	if warning.ExitCode != 1 || !strings.Contains(warning.Output, "undefined: Foo") || warning.Command != "go build ./..." {
		t.Errorf("waarschuwing = %+v", warning)
	}
	// De zin komt uit de twee diffs: rename haalt Foo weg, call gebruikt het in een nieuwe regel.
	if want := "rename removes or renames Foo, and call uses it in new lines (caller.txt)"; warning.Reason != want {
		t.Errorf("Reason = %q, want %q", warning.Reason, want)
	}
	// Het is een waarschuwing: de branches en werkmappen zijn onaangeroerd, en de proef-worktrees weg.
	if status := strings.TrimSpace(runInOut(t, rename, "status", "--porcelain")); status != "" {
		t.Errorf("de werkmap van rename is veranderd: %s", status)
	}
	if entries, _ := os.ReadDir(s.service.trials); len(entries) != 0 { //nolint:errcheck // Zonder map is er niets.
		t.Errorf("er staan proef-worktrees: %d", len(entries))
	}

	// De opdracht voor elke kant noemt de andere branch en de uitvoer.
	delivery, err := s.semantic.SendFeedback(ctx, s.root, rename, call)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"agent/rename", "agent/call", "undefined: Foo", "go build ./...", "report_status", "A likely cause", "rename removes or renames Foo"} {
		if !strings.Contains(delivery.Prompt, want) {
			t.Errorf("de opdracht mist %q:\n%s", want, delivery.Prompt)
		}
	}
	if delivery.Sent || delivery.Terminal != "" {
		t.Errorf("zonder terminal gaat er niets in een terminal: %+v", delivery)
	}
	if _, err := s.semantic.SendFeedback(ctx, s.root, rename, s.root); err == nil {
		t.Error("een paar zonder waarschuwing kreeg toch een opdracht")
	}
}

func TestSemanticChecksAgainOnlyAfterACommit(t *testing.T) {
	t.Parallel()

	s := newSemanticEnv(t)
	rename, call := s.twoAgents()
	ctx := context.Background()
	if err := s.semantic.SetBuildCommand(ctx, s.root, "build"); err != nil {
		t.Fatal(err)
	}
	s.waitFor("klaar", settled)
	calls := s.probe.callCount()

	// Een bestandswijziging zonder commit is geen reden om opnieuw te controleren.
	if err := os.WriteFile(filepath.Join(call, "caller.txt"), []byte("uses Bar\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, err := s.semantic.List(ctx, s.root); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(200 * time.Millisecond)
	if got := s.probe.callCount(); got != calls {
		t.Fatalf("het commando liep opnieuw zonder commit: %d na %d", got, calls)
	}

	// Na de commit wel, en de waarschuwing is dan weg.
	runIn(t, call, "add", "--", "caller.txt")
	runIn(t, call, "commit", "--quiet", "-m", "use Bar")
	s.commitIn(rename, "extra.txt", "x\n")
	report := s.waitFor("opnieuw gecontroleerd zonder waarschuwing", func(r SemanticReport) bool {
		return settled(r) && s.probe.callCount() > calls
	})
	if len(report.Warnings) != 0 {
		t.Errorf("de waarschuwing bleef na het herstel: %+v", report.Warnings)
	}
}

func TestSemanticSkipsAttemptsOfTheSameTask(t *testing.T) {
	t.Parallel()

	s := newSemanticEnv(t)
	ctx := context.Background()
	paths, err := s.service.CreateAgents(ctx, s.root, NewAgents{Name: "best", Attempts: 2, Task: "rename the function Foo"})
	if err != nil {
		t.Fatal(err)
	}
	s.commitIn(paths[0], "defs.txt", "Bar\n")
	s.commitIn(paths[1], "caller.txt", "uses Foo\n")
	if err := s.semantic.SetBuildCommand(ctx, s.root, "build"); err != nil {
		t.Fatal(err)
	}

	report, err := s.semantic.List(ctx, s.root)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)

	if report.Pairs != 0 || s.probe.callCount() != 0 {
		t.Errorf("twee pogingen van een groep zijn gecontroleerd: %+v, %d aanroepen", report, s.probe.callCount())
	}
}

func TestSemanticNoWarningWhenOneBranchBreaksAlone(t *testing.T) {
	t.Parallel()

	s := newSemanticEnv(t)
	other, broken := s.create("other"), s.create("broken")
	// broken faalt ook alleen al: hij hernoemt Foo en roept het nog aan. other raakt dat niet.
	s.commitIn(other, "other.txt", "x\n")
	s.commitIn(broken, "defs.txt", "Bar\n")
	s.commitIn(broken, "caller.txt", "uses Foo\n")
	if err := s.semantic.SetBuildCommand(context.Background(), s.root, "build"); err != nil {
		t.Fatal(err)
	}

	report := s.waitFor("klaar", settled)

	if len(report.Warnings) != 0 {
		t.Errorf("een branch die alleen al faalt, gaf een waarschuwing: %+v", report.Warnings)
	}
}

func TestSemanticOneCheckAtATimeAndPairLimit(t *testing.T) {
	t.Parallel()

	s := newSemanticEnv(t)
	ctx := context.Background()
	// Zes agents met elk een eigen bestand: vijftien paren, waarvan er tien gecontroleerd worden.
	for i := range 6 {
		path := s.create(fmt.Sprintf("agent%d", i))
		s.commitIn(path, fmt.Sprintf("file%d.txt", i), "x\n")
	}
	if err := s.semantic.SetBuildCommand(ctx, s.root, "build"); err != nil {
		t.Fatal(err)
	}

	report := s.waitFor("klaar", settled)

	if report.Pairs != maxSemanticPairs || report.Skipped != 15-maxSemanticPairs {
		t.Errorf("paren = %d, overgeslagen = %d", report.Pairs, report.Skipped)
	}
	// Elk paar draait het commando op de proef-merge; er faalt er geen, dus er zijn geen losse controles.
	if calls := s.probe.callCount(); calls != maxSemanticPairs {
		t.Errorf("aanroepen = %d, wil %d", calls, maxSemanticPairs)
	}
	if s.probe.maxSeen != 1 {
		t.Errorf("er liepen %d controles tegelijk", s.probe.maxSeen)
	}
}

func TestSemanticStopAbortsAndStaysQuiet(t *testing.T) {
	t.Parallel()

	s := newSemanticEnv(t)
	s.probe.block = true
	s.twoAgents()
	ctx := context.Background()
	if err := s.semantic.SetBuildCommand(ctx, s.root, "build"); err != nil {
		t.Fatal(err)
	}

	s.waitFor("bezig", func(r SemanticReport) bool { return r.Checking && s.probe.callCount() > 0 })
	if err := s.semantic.Stop(ctx, s.root); err != nil {
		t.Fatal(err)
	}
	report := s.waitFor("gestopt", func(r SemanticReport) bool { return !r.Checking })
	if len(report.Warnings) != 0 {
		t.Errorf("een afgebroken controle gaf een waarschuwing: %+v", report.Warnings)
	}

	// Zonder nieuwe commit begint er niets opnieuw.
	calls := s.probe.callCount()
	time.Sleep(200 * time.Millisecond)
	if _, err := s.semantic.List(ctx, s.root); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if got := s.probe.callCount(); got != calls {
		t.Errorf("na Stop liep het commando opnieuw: %d na %d", got, calls)
	}
}

func TestSemanticRejectsBadBuildCommand(t *testing.T) {
	t.Parallel()

	s := newSemanticEnv(t)
	ctx := context.Background()

	if err := s.semantic.SetBuildCommand(ctx, s.root, "a\nb"); err == nil {
		t.Error("een commando over twee regels werd bewaard")
	}
	if err := s.semantic.SetBuildCommand(ctx, s.root, strings.Repeat("x", MaxTestCommand+1)); err == nil {
		t.Error("een te lang commando werd bewaard")
	}
	if err := s.semantic.SetBuildCommand(ctx, s.root, "  go build ./...  "); err != nil {
		t.Fatal(err)
	}
	if command, _ := s.semantic.BuildCommand(ctx, s.root); command != "go build ./..." {
		t.Errorf("BuildCommand = %q", command)
	}
}

func TestSemanticWarningReachesTheNotice(t *testing.T) {
	t.Parallel()

	s := newSemanticEnv(t)
	var mu sync.Mutex
	var got []SemanticWarning
	s.semantic.onWarning(func(w SemanticWarning) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, w)
	})
	s.twoAgents()
	if err := s.semantic.SetBuildCommand(context.Background(), s.root, "build"); err != nil {
		t.Fatal(err)
	}
	s.waitFor("klaar", settled)

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 {
		t.Errorf("meldingen = %d, wil 1", len(got))
	}
}

func TestSemanticCanRunTheTestsOfTheQueueAfterTheBuild(t *testing.T) {
	t.Parallel()

	s := newSemanticEnv(t)
	s.twoAgents()
	ctx := context.Background()
	tests := &fakeTestCommands{}
	s.semantic.SetTestCommands(tests)

	if err := s.semantic.SetBuildCommand(ctx, s.root, "go build ./..."); err != nil {
		t.Fatal(err)
	}
	if err := tests.SetTestCommand(s.root, "go test ./..."); err != nil {
		t.Fatal(err)
	}

	// Uit: alleen het controlecommando.
	report := s.waitFor("klaar", settled)
	if report.WithTests || report.Command != "go build ./..." {
		t.Fatalf("report = %+v", report)
	}
	if on, err := s.semantic.BuildWithTests(ctx, s.root); err != nil || on {
		t.Fatalf("BuildWithTests = %v, %v", on, err)
	}

	// Aan: de controle begint opnieuw met build en tests achter elkaar, en het paneel ziet nog het build-commando.
	if err := s.semantic.SetBuildWithTests(ctx, s.root, true); err != nil {
		t.Fatal(err)
	}
	before := s.probe.callCount()
	report = s.waitFor("opnieuw klaar", func(r SemanticReport) bool { return settled(r) && r.WithTests && s.probe.callCount() > before })
	if report.Command != "go build ./..." {
		t.Errorf("Command = %q", report.Command)
	}
	s.probe.mu.Lock()
	seen := slices.Contains(s.probe.commands, "go build ./... && go test ./...")
	s.probe.mu.Unlock()
	if !seen {
		t.Errorf("commando's = %v", s.probe.commands)
	}

	// Zonder testcommando in de wachtrij valt er niets achter te zetten.
	if err := tests.SetTestCommand(s.root, ""); err != nil {
		t.Fatal(err)
	}
	if report = s.waitFor("zonder tests", func(r SemanticReport) bool { return settled(r) && !r.WithTests }); report.Command != "go build ./..." {
		t.Errorf("report = %+v", report)
	}
}
