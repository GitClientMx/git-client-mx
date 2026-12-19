package desktop

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/agentcli"
)

// realClaude zet TestClaudeCodeShowsAPaste aan. Die start een echte Claude Code en hoort dus niet
// in elke testrun; hij stuurt niets naar Anthropic.
const realClaude = "GCMX_REAL_CLAUDE"

// TestClaudeCodeShowsAPaste controleert met een echte Claude Code in een pseudoconsole waar
// TerminalService.submit (internal/services) op rekent: Claude Code zet bracketed paste aan, en
// toont een plak met \r als regeleinde in zijn invoer, zodat de eerste regel in de uitvoer staat.
// De Enter erna, en wat er gebeurt als Claude Code iets vraagt, staat in ONTWIKKELEN.md; dat
// testen kost een beurt van het model.
//
// Draai hem na een nieuwe versie van Claude Code, in een map die Claude Code al vertrouwt:
//
//	GCMX_REAL_CLAUDE=1 GCMX_REAL_CLAUDE_DIR=<map> go test ./internal/desktop -run TestClaudeCodeShowsAPaste -v
func TestClaudeCodeShowsAPaste(t *testing.T) {
	if os.Getenv(realClaude) == "" {
		t.Skip("zet " + realClaude + "=1 om het met een echte Claude Code te controleren")
	}
	claude, err := exec.LookPath("claude")
	if err != nil {
		t.Skip("Claude Code staat niet op het PATH")
	}
	dir := os.Getenv("GCMX_REAL_CLAUDE_DIR")
	if dir == "" {
		dir, _ = os.Getwd() //nolint:errcheck // Zonder werkmap start Claude Code in die van de app.
	}

	console, err := startPseudoConsole(dir, 120, 30, claude)
	if err != nil {
		t.Fatal(err)
	}
	defer console.Close()
	defer console.Kill() //nolint:errcheck // Stopt hij al, dan is dat goed.

	var (
		mu  sync.Mutex
		out bytes.Buffer
	)
	go func() {
		buf := make([]byte, 32<<10)
		for {
			n, err := console.Read(buf)
			mu.Lock()
			out.Write(buf[:n])
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	output := func() string {
		mu.Lock()
		defer mu.Unlock()

		return out.String()
	}
	waitFor := func(what string, from int, found func(string) bool) {
		t.Helper()

		deadline := time.Now().Add(30 * time.Second)
		for !found(output()[from:]) {
			if time.Now().After(deadline) {
				t.Fatalf("Claude Code deed niet %s; de uitvoer:\n%q", what, output()[from:])
			}
			time.Sleep(100 * time.Millisecond)
		}
	}

	waitFor("bracketed paste aan", 0, func(s string) bool { return strings.Contains(s, "\x1b[?2004h") })
	// Even wachten tot de invoer klaarstaat: de rest van het eerste scherm.
	time.Sleep(3 * time.Second)

	codes := regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|\x1b[ -/]*[0-~]")
	squash := func(s string) string {
		return strings.Join(strings.Fields(codes.ReplaceAllString(s, "")), "")
	}

	mark := len(output())
	first := "Git Client MX merge queue (request 0a1b2c): paste check."
	if _, err := console.Write([]byte("\x1b[200~" + first + "\rSecond line.\rThird line.\x1b[201~")); err != nil {
		t.Fatal(err)
	}
	waitFor("de plak tonen", mark, func(s string) bool { return strings.Contains(squash(s), squash(first)) })

	// Geen Enter: Ctrl+C maakt de invoer leeg, en stopt Claude Code niet.
	_, _ = console.Write([]byte("\x03")) //nolint:errcheck // De Kill hierboven ruimt toch op.
}

// TestClaudeCodeReportsItsHooks controleert met een echte Claude Code in een pseudoconsole dat
// `claude --settings <bestand>` (zoals de app het start) de hooks aanroept: Stop na een beurt van
// het model. Dat kost één kort antwoord van het model, dus alleen met GCMX_REAL_CLAUDE=1. Het
// instellingenbestand staat in een map met een spatie, voor de aanhalingstekens in de opdrachtregel.
func TestClaudeCodeReportsItsHooks(t *testing.T) {
	if os.Getenv(realClaude) == "" {
		t.Skip("zet " + realClaude + "=1 om het met een echte Claude Code te controleren")
	}
	if _, err := exec.LookPath("claude"); err != nil {
		t.Skip("Claude Code staat niet op het PATH")
	}
	dir := os.Getenv("GCMX_REAL_CLAUDE_DIR")
	if dir == "" {
		dir, _ = os.Getwd() //nolint:errcheck // Zonder werkmap start Claude Code in die van de app.
	}

	events := make(chan string, 16)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		events <- r.URL.Path
		_, _ = w.Write([]byte("{}")) //nolint:errcheck // Een test.
	}))
	t.Cleanup(server.Close)

	settings := filepath.Join(t.TempDir(), "with space", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	hook := func(event string) string {
		return `"` + event + `":[{"hooks":[{"type":"http","url":"` + server.URL + `/hook/` + event + `","timeout":5}]}]`
	}
	if err := os.WriteFile(settings, []byte(`{"hooks":{`+hook("UserPromptSubmit")+","+hook("Stop")+`}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	console, err := StartAgentInPseudoConsole(dir, agentcli.Start{Task: "Reply with the single word OK", Settings: settings}, 120, 30)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = console.Kill() //nolint:errcheck // Opruimen.
		console.Close()
	})
	go func() { _, _ = io.Copy(io.Discard, console) }() //nolint:errcheck // De uitvoer leegmaken, anders loopt de pipe vol.

	for _, want := range []string{"/hook/UserPromptSubmit", "/hook/Stop"} {
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("hook %q, verwacht %q", got, want)
			}
		case <-time.After(90 * time.Second):
			t.Fatalf("Claude Code meldde %s niet", want)
		}
	}
}
