package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// stuckEnv is een StuckWatch met een terminal die werkt, een eigen klok en een voortgang die de test zelf zet.
type stuckEnv struct {
	*StuckWatch
	terminal Terminal

	mu       sync.Mutex
	clock    time.Time
	progress string
	alerts   []string
	changes  int
}

func newStuckEnv(t *testing.T) *stuckEnv {
	t.Helper()

	e := &stuckEnv{
		clock:    time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC),
		progress: "a",
		terminal: Terminal{ID: "t1", Title: "one", Path: t.TempDir(), Running: true, Prompt: PromptWorking},
	}
	e.StuckWatch = newStuckWatch(
		func() []Terminal {
			e.mu.Lock()
			defer e.mu.Unlock()

			return []Terminal{e.terminal}
		},
		func(title, path, reason string) {
			e.mu.Lock()
			defer e.mu.Unlock()

			e.alerts = append(e.alerts, title+" | "+path+" | "+reason)
		},
		func(string) {
			e.mu.Lock()
			defer e.mu.Unlock()

			e.changes++
		},
	)
	e.now = func() time.Time {
		e.mu.Lock()
		defer e.mu.Unlock()

		return e.clock
	}
	e.StuckWatch.progress = func(context.Context, string) (string, error) {
		e.mu.Lock()
		defer e.mu.Unlock()

		return e.progress, nil
	}

	return e
}

func (e *stuckEnv) advance(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.clock = e.clock.Add(d)
}

func (e *stuckEnv) set(update func(*stuckEnv)) {
	e.mu.Lock()
	defer e.mu.Unlock()

	update(e)
}

func (e *stuckEnv) alertCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()

	return len(e.alerts)
}

func (e *stuckEnv) changeCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.changes
}

func (e *stuckEnv) call(command string, times int) {
	for range times {
		e.tool(e.terminal, toolCallOf("Bash", json.RawMessage(`{"command":"`+command+`"}`)))
	}
}

func TestToolCallOfNamesTheStepAndKeepsEqualStepsEqual(t *testing.T) {
	t.Parallel()

	a := toolCallOf("Bash", json.RawMessage(`{"command":"go test ./...", "description": "x"}`))
	same := toolCallOf("Bash", json.RawMessage(`{ "command": "go test ./...",   "description": "x" }`))
	other := toolCallOf("Bash", json.RawMessage(`{"command":"go vet ./..."}`))
	read := toolCallOf("Read", json.RawMessage(`{"file_path":"a/b.go"}`))
	long := toolCallOf("Bash", json.RawMessage(`{"command":"`+strings.Repeat("word ", 60)+`"}`))

	if a.Key != same.Key || a.Key == other.Key || a.Key == read.Key {
		t.Errorf("sleutels: %q %q %q %q", a.Key, same.Key, other.Key, read.Key)
	}
	if a.Label != "Bash: go test ./..." || read.Label != "Read: a/b.go" {
		t.Errorf("omschrijvingen: %q en %q", a.Label, read.Label)
	}
	if n := len([]rune(long.Label)); n > len("Bash: ")+maxStuckLabel {
		t.Errorf("een lange omschrijving is %d tekens", n)
	}

	for name, input := range map[string]json.RawMessage{"leeg": nil, "geen object": json.RawMessage(`"text"`), "kapot": json.RawMessage(`{`)} {
		call := toolCallOf("Task", input)
		if call.Label != "Task" || !strings.HasPrefix(call.Key, "Task") {
			t.Errorf("%s: %+v", name, call)
		}
	}
}

func TestAnAgentThatRepeatsTheSameStepIsFlaggedOnce(t *testing.T) {
	t.Parallel()

	e := newStuckEnv(t)

	e.call("go test ./...", StuckRepeats-1)
	if e.get(e.terminal.Path) != nil || e.alertCount() != 0 {
		t.Fatalf("na %d keer: %+v, %d meldingen", StuckRepeats-1, e.get(e.terminal.Path), e.alertCount())
	}

	e.call("go test ./...", 1)
	info := e.get(e.terminal.Path)
	if info == nil || info.Kind != StuckRepeat || !strings.Contains(info.Reason, "5 times in a row: Bash: go test ./...") {
		t.Fatalf("stand = %+v", info)
	}
	if e.alertCount() != 1 || !strings.Contains(e.alerts[0], "one | ") {
		t.Fatalf("meldingen = %v", e.alerts)
	}

	// Doorgaan geeft geen tweede melding, en een andere stap haalt de melding niet weg: de gebruiker klikt haar zelf weg.
	e.call("go test ./...", 3)
	e.call("go vet ./...", 1)
	e.call("go test ./...", StuckRepeats)
	if e.alertCount() != 1 || e.get(e.terminal.Path) == nil {
		t.Errorf("%d meldingen, stand %+v", e.alertCount(), e.get(e.terminal.Path))
	}
}

func TestStepsThatAlternateOrAreInterruptedAreNotAKringetje(t *testing.T) {
	t.Parallel()

	e := newStuckEnv(t)

	for range 6 {
		e.call("go test ./...", 1)
		e.call("go vet ./...", 1)
	}
	e.call("go build", StuckRepeats-1)
	e.call("go vet ./...", 1)
	e.call("go build", StuckRepeats-1)

	if e.get(e.terminal.Path) != nil || e.alertCount() != 0 {
		t.Errorf("stand = %+v, meldingen = %v", e.get(e.terminal.Path), e.alerts)
	}
}

func TestAWorkingAgentWithoutProgressIsFlaggedAfterTwentyMinutes(t *testing.T) {
	t.Parallel()

	e := newStuckEnv(t)
	ctx := context.Background()

	e.check(ctx)
	e.advance(StuckQuietAfter - time.Minute)
	e.check(ctx)
	if e.get(e.terminal.Path) != nil {
		t.Fatalf("te vroeg gemeld: %+v", e.get(e.terminal.Path))
	}

	e.advance(time.Minute)
	e.check(ctx)

	info := e.get(e.terminal.Path)
	if info == nil || info.Kind != StuckQuiet || !strings.Contains(info.Reason, "20 minutes no commit was made and no file changed") {
		t.Fatalf("stand = %+v", info)
	}
	if e.alertCount() != 1 {
		t.Fatalf("meldingen = %v", e.alerts)
	}

	e.advance(10 * time.Minute)
	e.check(ctx)
	if e.alertCount() != 1 {
		t.Errorf("%d meldingen voor dezelfde stilte", e.alertCount())
	}

	// Voortgang haalt de melding niet weg: wat er gebeurde, blijft zichtbaar tot de gebruiker het wegklikt.
	e.set(func(e *stuckEnv) { e.progress = "b" })
	e.check(ctx)
	if e.get(e.terminal.Path) == nil {
		t.Error("de melding verdween vanzelf toen er weer voortgang was")
	}
}

func TestAnAgentThatWaitsForTheMergeQueueIsNotStuck(t *testing.T) {
	t.Parallel()

	e := newStuckEnv(t)
	waiting := true
	e.waiting = func(path string) bool {
		e.mu.Lock()
		defer e.mu.Unlock()

		return waiting && path == e.terminal.Path
	}

	// Tijdens wait_for_queue_event zegt de terminal dat hij werkt, en er verandert niets op schijf.
	for range 45 {
		e.check(context.Background())
		e.advance(time.Minute)
	}
	// Elke ronde die verloopt is dezelfde aanroep.
	wait := toolCallOf("mcp__git-client-mx__wait_for_queue_event", json.RawMessage(`{"worktree":"x"}`))
	for range StuckRepeats + 1 {
		e.tool(e.terminal, wait)
	}
	if e.alertCount() != 0 || e.get(e.terminal.Path) != nil {
		t.Fatalf("an agent that waits for the merge queue was flagged: %v", e.alerts)
	}

	// Wacht hij niet meer en gebeurt er daarna niets, dan telt de tijd vanaf dat moment.
	e.set(func(*stuckEnv) { waiting = false })
	e.check(context.Background())
	e.advance(StuckQuietAfter - time.Minute)
	e.check(context.Background())
	if e.alertCount() != 0 {
		t.Fatalf("the time spent waiting counted: %v", e.alerts)
	}
	e.advance(time.Minute)
	e.check(context.Background())
	if info := e.get(e.terminal.Path); info == nil || info.Kind != StuckQuiet {
		t.Errorf("after the wait the agent can be stuck again, got %+v", info)
	}
}

func TestAnAgentThatIsNotWorkingCannotBeStuck(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*Terminal){
		"vraagt":            func(t *Terminal) { t.Prompt = PromptAsking },
		"wacht op opdracht": func(t *Terminal) { t.Prompt = PromptIdle },
		"gestopt":           func(t *Terminal) { t.Running = false },
		"een shell":         func(t *Terminal) { t.Shell = true },
	} {
		e := newStuckEnv(t)
		e.set(func(e *stuckEnv) { change(&e.terminal) })

		e.check(context.Background())
		e.advance(2 * StuckQuietAfter)
		e.check(context.Background())

		if e.get(e.terminal.Path) != nil || e.alertCount() != 0 {
			t.Errorf("%s: %+v, %v", name, e.get(e.terminal.Path), e.alerts)
		}
	}
}

func TestAFlaggedAgentStaysUntilTheUserDismissesIt(t *testing.T) {
	t.Parallel()

	for name, event := range map[string]func(*stuckEnv){
		"vraagt nu":       func(e *stuckEnv) { e.prompt(e.terminal, PromptAsking) },
		"is klaar":        func(e *stuckEnv) { e.prompt(e.terminal, PromptIdle) },
		"nieuwe opdracht": func(e *stuckEnv) { e.forget(e.terminal) },
		"terminal weg": func(e *stuckEnv) {
			e.set(func(e *stuckEnv) { e.terminal.Running = false })
			e.check(context.Background())
		},
	} {
		e := newStuckEnv(t)
		e.call("go test ./...", StuckRepeats)
		if e.get(e.terminal.Path) == nil {
			t.Fatalf("%s: niet gemeld", name)
		}

		event(e)

		if e.get(e.terminal.Path) == nil {
			t.Errorf("%s: de melding verdween zonder dat de gebruiker haar wegklikte", name)
		}
	}
}

func TestDismissingStartsOverAndANewEpisodeIsAFreshNotice(t *testing.T) {
	t.Parallel()

	e := newStuckEnv(t)

	if e.dismiss(e.terminal.Path) {
		t.Error("wegklikken zonder melding hoort niets te zijn")
	}
	if e.changeCount() != 0 {
		t.Errorf("de cockpit werd bijgewerkt voor niets: %d", e.changeCount())
	}

	e.call("go test ./...", StuckRepeats)
	changes := e.changeCount()

	if !e.dismiss(e.terminal.Path) || e.get(e.terminal.Path) != nil {
		t.Fatalf("na wegklikken: %+v", e.get(e.terminal.Path))
	}
	if e.changeCount() == changes {
		t.Error("de cockpit werd niet bijgewerkt na het wegklikken")
	}

	// De teller begon opnieuw: nog vier keer is geen melding, vijf keer wel, en dat is een tweede melding.
	e.call("go test ./...", StuckRepeats-1)
	if e.get(e.terminal.Path) != nil || e.alertCount() != 1 {
		t.Fatalf("te vroeg opnieuw gemeld: %+v, %d meldingen", e.get(e.terminal.Path), e.alertCount())
	}
	e.call("go test ./...", 1)
	if e.get(e.terminal.Path) == nil || e.alertCount() != 2 {
		t.Errorf("een nieuwe keer vastzitten hoort een nieuwe melding te zijn: %+v, %d meldingen", e.get(e.terminal.Path), e.alertCount())
	}
}

func TestAFlagForAWorktreeThatIsGoneIsForgotten(t *testing.T) {
	t.Parallel()

	e := newStuckEnv(t)
	e.call("go test ./...", StuckRepeats)

	// De map bestaat nog: de melding blijft.
	e.prune()
	if e.get(e.terminal.Path) == nil {
		t.Fatal("een worktree die er nog is, hoort zijn melding te houden")
	}

	// Een nieuwe worktree met dezelfde naam mag er geen erven.
	gone := filepath.Join(t.TempDir(), "removed")
	e.stuck[pathKey(gone)] = StuckInfo{Kind: StuckRepeat, Reason: "old"}
	e.prune()
	if e.get(gone) != nil {
		t.Errorf("een melding van een verdwenen worktree bleef staan: %+v", e.get(gone))
	}
	if e.get(e.terminal.Path) == nil {
		t.Error("prune haalde de melding van een bestaande worktree weg")
	}
}

func TestAnAgentThatWorksAgainStartsWithAFreshClock(t *testing.T) {
	t.Parallel()

	e := newStuckEnv(t)
	ctx := context.Background()

	e.check(ctx)
	e.advance(StuckQuietAfter - time.Minute)
	e.prompt(e.terminal, PromptWorking)
	e.advance(5 * time.Minute)
	e.check(ctx)

	if e.get(e.terminal.Path) != nil {
		t.Errorf("de tijd van voor het werken telde mee: %+v", e.get(e.terminal.Path))
	}
}

func TestTheHookHandsOverEveryActionAndStillNamesTheFile(t *testing.T) {
	t.Parallel()

	hooks := NewAgentHooks(t.TempDir(), nil)
	hooks.targets["secret"] = hookTarget{terminal: "t1"}

	var mu sync.Mutex
	var tools []string
	var files []string
	hooks.onTool = func(terminal string, call toolCall) {
		mu.Lock()
		defer mu.Unlock()

		tools = append(tools, terminal+" "+call.Label)
	}
	hooks.respond = func(_ string, call hookCall) hookReply {
		mu.Lock()
		defer mu.Unlock()

		files = append(files, call.Event+" "+call.File)

		return hookReply{}
	}

	post := func(event, body string) {
		request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/hook/secret/"+event, strings.NewReader(body))
		hooks.serve(httptest.NewRecorder(), request)
	}
	post("PostToolUse", `{"tool_name":"Bash","tool_input":{"command":"go test ./..."}}`)
	post("PostToolUse", `{"tool_name":"Edit","tool_input":{"file_path":"a.go"}}`)
	post("PreToolUse", `{"tool_name":"Edit","tool_input":{"file_path":"b.go"}}`)
	post("PostToolUse", `{"tool_name":"Weird","tool_input":"not an object"}`)
	post("PostToolUse", `{"tool_input":{"command":"no tool name"}}`)
	post("Stop", `{}`)

	mu.Lock()
	defer mu.Unlock()

	if want := []string{"t1 Bash: go test ./...", "t1 Edit: a.go", "t1 Weird"}; strings.Join(tools, "|") != strings.Join(want, "|") {
		t.Errorf("acties = %v, wil %v", tools, want)
	}
	if want := []string{"PostToolUse ", "PostToolUse a.go", "PreToolUse b.go", "PostToolUse ", "PostToolUse "}; strings.Join(files, "|") != strings.Join(want, "|") {
		t.Errorf("bestanden = %q, wil %q", files, want)
	}
}

func TestTheCockpitListShowsWhyAnAgentLooksStuck(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()

	path, err := w.service.Create(ctx, w.root, "one", "")
	if err != nil {
		t.Fatal(err)
	}
	watch := newStuckWatch(func() []Terminal { return nil }, nil, func(string) {})
	watch.stuck[pathKey(path)] = StuckInfo{Kind: StuckRepeat, Reason: "The same step 5 times in a row: Bash: go test"}
	w.service.stuck = watch

	list, err := w.service.List(ctx, w.root)
	if err != nil {
		t.Fatal(err)
	}

	found := false
	for _, info := range list.Worktrees {
		switch {
		case samePath(info.Path, path):
			found = true
			if info.Stuck == nil || info.Stuck.Kind != StuckRepeat {
				t.Errorf("de agent staat niet als vast: %+v", info.Stuck)
			}
		case info.Stuck != nil:
			t.Errorf("%s staat ten onrechte als vast", info.Name)
		}
	}
	if !found {
		t.Fatal("de worktree staat niet in de lijst")
	}
}

func TestDismissStuckClearsTheMarkInTheCockpitList(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()

	path, err := w.service.Create(ctx, w.root, "one", "")
	if err != nil {
		t.Fatal(err)
	}
	watch := newStuckWatch(func() []Terminal { return nil }, nil, func(string) {})
	watch.stuck[pathKey(path)] = StuckInfo{Kind: StuckQuiet, Reason: "No progress"}
	w.service.stuck = watch

	if err := w.service.DismissStuck(ctx, w.root, path); err != nil {
		t.Fatal(err)
	}
	list, err := w.service.List(ctx, w.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range list.Worktrees {
		if info.Stuck != nil {
			t.Errorf("%s staat nog als vast: %+v", info.Name, info.Stuck)
		}
	}

	// Een pad dat geen worktree is, wordt geweigerd; zonder melding is wegklikken geen fout.
	if err := w.service.DismissStuck(ctx, w.root, filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Error("een onbekende worktree hoort een fout te geven")
	}
	if err := w.service.DismissStuck(ctx, w.root, path); err != nil {
		t.Errorf("wegklikken zonder melding: %v", err)
	}

	bare := newWorktreeEnv(t)
	barePath, err := bare.service.Create(ctx, bare.root, "two", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := bare.service.DismissStuck(ctx, bare.root, barePath); err != nil {
		t.Errorf("zonder bewaking: %v", err)
	}
}

func TestToolCallLabelHidesSecrets(t *testing.T) {
	t.Parallel()

	call := toolCallOf("Bash", json.RawMessage(`{"command":"curl https://jan:ghp_abcdefghijklmnopqrstuvwxyz0123456789@example.com/x"}`))
	if strings.Contains(call.Label, "ghp_abcdefghijklmnopqrstuvwxyz0123456789") {
		t.Errorf("de omschrijving toont een token: %q", call.Label)
	}
}
