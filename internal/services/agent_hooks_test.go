package services

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// hookFile leest het instellingenbestand dat Prepare schreef, en geeft per gebeurtenis de url. SessionStart hoort een opdracht
// met de url achteraan te zijn (Claude Code roept daar geen http-hooks aan), de rest een http-hook.
func hookFile(t *testing.T, path string) map[string]string {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Type    string `json:"type"`
				URL     string `json:"url"`
				Command string `json:"command"`
				Timeout int    `json:"timeout"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}

	urls := map[string]string{}
	for event, groups := range settings.Hooks {
		if len(groups) != 1 || len(groups[0].Hooks) != 1 || groups[0].Hooks[0].Timeout <= 0 {
			t.Fatalf("hook %s = %+v", event, groups)
		}
		hook := groups[0].Hooks[0]
		want, url := "http", hook.URL
		if event == "SessionStart" {
			if !strings.HasPrefix(hook.Command, "curl.exe ") || !strings.Contains(hook.Command, `--data-binary "@-"`) {
				t.Fatalf("hook %s stuurt de melding niet door: %q", event, hook.Command)
			}
			_, configPath, found := strings.Cut(hook.Command, `--config "`)
			configPath = strings.TrimSuffix(configPath, `"`)
			if !found {
				t.Fatalf("hook %s leest zijn url niet uit een bestand: %q", event, hook.Command)
			}
			config, err := os.ReadFile(configPath)
			if err != nil {
				t.Fatal(err)
			}
			url = strings.Trim(strings.TrimSpace(strings.TrimPrefix(string(config), "url =")), `"`)
			if strings.Contains(hook.Command, "/hook/") {
				t.Fatalf("het geheim staat op de commandoregel: %q", hook.Command)
			}
			want = "command"
		}
		if hook.Type != want {
			t.Fatalf("hook %s has type %q, want %q", event, hook.Type, want)
		}
		urls[event] = url
	}

	return urls
}

func postHook(t *testing.T, url, body string) int {
	t.Helper()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck // Een test.

	return resp.StatusCode
}

func TestAgentHooksReportTheState(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	got := map[string][]PromptState{}
	hooks := NewAgentHooks(filepath.Join(t.TempDir(), "hooks"), func(terminal string, state PromptState) {
		mu.Lock()
		defer mu.Unlock()

		got[terminal] = append(got[terminal], state)
	})
	t.Cleanup(hooks.Close)

	file, err := hooks.Prepare("terminal-1")
	if err != nil {
		t.Fatal(err)
	}
	urls := hookFile(t, file)
	if len(urls) != len(hookEvents) {
		t.Fatalf("hooks = %v", urls)
	}

	for _, step := range []struct {
		event, body string
		want        PromptState
	}{
		{"UserPromptSubmit", `{"hook_event_name":"UserPromptSubmit"}`, PromptWorking},
		{"Notification", `{"notification_type":"permission_prompt","message":"Claude needs your permission"}`, PromptAsking},
		{"PostToolUse", `{}`, PromptWorking},
		{"Stop", `{"stop_hook_active":false}`, PromptIdle},
		{"Notification", `{"notification_type":"elicitation_dialog"}`, PromptAsking},
		{"Notification", `{"notification_type":"idle_prompt"}`, PromptIdle},
	} {
		if code := postHook(t, urls[step.event], step.body); code != http.StatusOK {
			t.Fatalf("%s: HTTP %d", step.event, code)
		}
		mu.Lock()
		last := got["terminal-1"][len(got["terminal-1"])-1]
		mu.Unlock()
		if last != step.want {
			t.Errorf("na %s %s: stand %q; want %q", step.event, step.body, last, step.want)
		}
	}

	// Een soort melding die de app niet volgt, verandert niets.
	mu.Lock()
	before := len(got["terminal-1"])
	mu.Unlock()
	postHook(t, urls["Notification"], `{"notification_type":"auth_success"}`)
	mu.Lock()
	defer mu.Unlock()
	if len(got["terminal-1"]) != before {
		t.Errorf("auth_success veranderde de stand: %v", got["terminal-1"])
	}
}

func TestAgentHooksRefuseWhatTheyDoNotKnow(t *testing.T) {
	t.Parallel()

	hooks := NewAgentHooks(filepath.Join(t.TempDir(), "hooks"), func(string, PromptState) { t.Error("een onbekende melding mag niets zetten") })
	t.Cleanup(hooks.Close)

	file, err := hooks.Prepare("terminal-1")
	if err != nil {
		t.Fatal(err)
	}
	url := hookFile(t, file)["Stop"]

	// Een verkeerd geheim, een verkeerd pad en een verkeerde methode.
	wrong := strings.Replace(url, "/hook/", "/hook/0000", 1)
	if code := postHook(t, wrong, `{}`); code != http.StatusNotFound {
		t.Errorf("verkeerd geheim: HTTP %d", code)
	}
	origin, _, _ := strings.Cut(url, "/hook/")
	if code := postHook(t, origin+"/andere/pad", `{}`); code != http.StatusNotFound {
		t.Errorf("verkeerd pad: HTTP %d", code)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close() //nolint:errcheck // Een test.
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET: HTTP %d", resp.StatusCode)
	}
}

func TestAgentHooksReleaseTheTerminal(t *testing.T) {
	t.Parallel()

	called := make(chan struct{}, 1)
	dir := filepath.Join(t.TempDir(), "hooks")
	hooks := NewAgentHooks(dir, func(string, PromptState) { called <- struct{}{} })
	t.Cleanup(hooks.Close)

	file, err := hooks.Prepare("terminal-1")
	if err != nil {
		t.Fatal(err)
	}
	other, err := hooks.Prepare("terminal-2")
	if err != nil {
		t.Fatal(err)
	}
	url := hookFile(t, file)["Stop"]

	hooks.Release("terminal-1")

	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("het bestand is er nog: %v", err)
	}
	if code := postHook(t, url, `{}`); code != http.StatusNotFound {
		t.Errorf("na Release: HTTP %d", code)
	}
	select {
	case <-called:
		t.Error("na Release mag een melding niets meer zetten")
	case <-time.After(50 * time.Millisecond):
	}
	// De andere terminal is niet geraakt.
	if code := postHook(t, hookFile(t, other)["Stop"], `{}`); code != http.StatusOK {
		t.Errorf("andere terminal: HTTP %d", code)
	}
}

func TestPrepareOrNone(t *testing.T) {
	t.Parallel()

	var none *AgentHooks
	if file := none.PrepareOrNone("terminal-1"); file != "" {
		t.Errorf("zonder hooks = %q", file)
	}

	// Een map die niet te maken is (een bestand in de weg): geen bestand, geen paniek.
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, bytes.NewBufferString("x").Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	hooks := NewAgentHooks(filepath.Join(blocker, "hooks"), nil)
	t.Cleanup(hooks.Close)
	if file := hooks.PrepareOrNone("terminal-1"); file != "" {
		t.Errorf("met een onbeschrijfbare map = %q", file)
	}
}

func TestTerminalFollowsTheHooksOfClaudeCode(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	q.terminals.echoTimeout = 300 * time.Millisecond
	t.Cleanup(EnableAgentHooks(q.terminals, filepath.Join(t.TempDir(), "hooks")))
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "c.txt", "c\n")

	terminal, err := q.service.StartAgentInApp(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	console := q.consoles.last(t)
	t.Cleanup(func() { console.stop(0) })

	// Claude Code kreeg het instellingenbestand mee, en zet bracketed paste aan.
	if console.settings == "" {
		t.Fatal("Claude Code startte zonder instellingen met hooks")
	}
	urls := hookFile(t, console.settings)
	console.output <- []byte("\x1b[?2004h welcome")
	waitForEvent(t, q.notifier, "met de welkomsttekst", func(event any) bool {
		output, ok := event.(TerminalOutput)

		return ok && bytes.Contains(output.Data, []byte("welcome"))
	})
	console.answer(claudeAtItsPrompt)

	prompt := func(want PromptState) {
		t.Helper()
		waitForEvent(t, q.notifier, "stand "+string(want), func(event any) bool {
			p, ok := event.(TerminalPrompt)

			return ok && p.ID == terminal.ID && p.Prompt == want
		})
		for _, listed := range q.terminals.List() {
			if listed.ID == terminal.ID && listed.Prompt != want {
				t.Errorf("List: stand %q; want %q", listed.Prompt, want)
			}
		}
	}

	// Hij vraagt om toestemming: de app dient niets in, dus ook geen Enter die "Yes" kiest.
	postHook(t, urls["Notification"], `{"notification_type":"permission_prompt"}`)
	prompt(PromptAsking)
	if _, sent := q.terminals.submit(terminal.Path, "doe iets", "request x"); sent {
		t.Error("tijdens een vraag hoort er niets verstuurd te worden")
	}
	if input, _ := console.state(); input != "" {
		t.Errorf("tijdens een vraag hoort er niets in Claude Code te komen: %q", input)
	}

	// Klaar met zijn beurt: de opdracht gaat erin, en hij werkt weer.
	postHook(t, urls["Stop"], `{}`)
	prompt(PromptIdle)

	delivered := false
	console.answer(func(input []byte) []byte {
		delivered = true

		return claudeAtItsPrompt(input)
	})
	if _, sent := q.terminals.submit(terminal.Path, "Do something (request y)\nthen more", "request y"); !sent || !delivered {
		t.Fatalf("aan de prompt: sent=%v delivered=%v", sent, delivered)
	}
	prompt(PromptWorking)

	// Stopt Claude Code, dan is er geen stand meer en werkt de melding niet meer.
	console.stop(0)
	waitForEvent(t, q.notifier, "dat Claude Code stopte", func(event any) bool { _, ok := event.(TerminalExit); return ok })
	for _, listed := range q.terminals.List() {
		if listed.ID == terminal.ID && listed.Prompt != PromptUnknown {
			t.Errorf("na het stoppen: stand %q", listed.Prompt)
		}
	}
	if code := postHook(t, urls["Stop"], `{}`); code != http.StatusNotFound {
		t.Errorf("na het stoppen: HTTP %d", code)
	}
}

func TestEscapeInterruptsTheWorkingState(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	q.terminals.interruptGrace = 300 * time.Millisecond
	t.Cleanup(EnableAgentHooks(q.terminals, filepath.Join(t.TempDir(), "hooks")))
	one := q.create("one")
	q.commitIn(one, "c.txt", "c\n")

	terminal, err := q.service.StartAgentInApp(context.Background(), q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	console := q.consoles.last(t)
	t.Cleanup(func() { console.stop(0) })
	urls := hookFile(t, console.settings)

	prompt := func() PromptState {
		for _, listed := range q.terminals.List() {
			if listed.ID == terminal.ID {
				return listed.Prompt
			}
		}

		return PromptUnknown
	}
	waitFor := func(want PromptState) {
		t.Helper()
		waitForEvent(t, q.notifier, "stand "+string(want), func(event any) bool {
			p, ok := event.(TerminalPrompt)

			return ok && p.ID == terminal.ID && p.Prompt == want
		})
	}

	// Esc zonder dat Claude Code werkt: er gebeurt niets.
	if err := q.terminals.Write(terminal.ID, escapeKey); err != nil {
		t.Fatal(err)
	}

	// Esc terwijl hij werkt en er daarna geen hook komt: hij is onderbroken en wacht op de prompt.
	postHook(t, urls["UserPromptSubmit"], `{}`)
	waitFor(PromptWorking)
	if err := q.terminals.Write(terminal.ID, escapeKey); err != nil {
		t.Fatal(err)
	}
	waitFor(PromptIdle)

	// Esc, maar er komt nog een hook (hij werkt door): de stand blijft op werkt.
	postHook(t, urls["UserPromptSubmit"], `{}`)
	waitFor(PromptWorking)
	if err := q.terminals.Write(terminal.ID, escapeKey); err != nil {
		t.Fatal(err)
	}
	postHook(t, urls["PostToolUse"], `{}`)
	time.Sleep(3 * q.terminals.interruptGrace)
	if got := prompt(); got != PromptWorking {
		t.Errorf("na Esc en een hook: stand %q; want %q", got, PromptWorking)
	}
}

func TestAgentHooksRefuseAForeignHost(t *testing.T) {
	t.Parallel()

	hooks := NewAgentHooks(filepath.Join(t.TempDir(), "hooks"), func(string, PromptState) {})
	t.Cleanup(hooks.Close)

	file, err := hooks.Prepare("terminal-1")
	if err != nil {
		t.Fatal(err)
	}
	url := hookFile(t, file)["Stop"]

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "evil.example"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close() //nolint:errcheck // Een test.
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("andere Host: HTTP %d, want 404", resp.StatusCode)
	}
	if code := postHook(t, url, `{}`); code != http.StatusOK {
		t.Errorf("eigen Host: HTTP %d, want 200", code)
	}
}
