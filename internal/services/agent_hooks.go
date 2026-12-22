package services

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Hooks van Claude Code (roadmap 22): de app start Claude Code in een terminal met een eigen
// instellingenbestand (`claude --settings <bestand>`), met hooks die de app zelf aanroepen. Zo weet
// de app wanneer Claude Code aan zijn prompt staat (Stop), werkt (UserPromptSubmit, PostToolUse) of
// op de gebruiker wacht (Notification: een toestemming of een vraag), in plaats van dat te raden
// uit de echo van geplakte tekst.
//
// Hoe: `type: "http"`-hooks, die Claude Code POST naar een listener van de app op 127.0.0.1. Elke
// terminal heeft een eigen geheim in het pad; wie het geheim niet kent, kan niets melden. Het
// bestand staat in de map van de app en gaat weg als de terminal stopt. De gebruiker zijn eigen
// instellingen en hooks blijven gelden: `--settings` voegt toe.

// PromptState is wat Claude Code in een terminal doet, voor zover de hooks het melden.
type PromptState string

// De standen.
const (
	// PromptUnknown: er kwam (nog) geen hook binnen, of Claude Code meldt ze niet.
	PromptUnknown PromptState = ""
	// PromptWorking: Claude Code is aan het werk.
	PromptWorking PromptState = "working"
	// PromptIdle: Claude Code is klaar met zijn beurt en wacht op een opdracht.
	PromptIdle PromptState = "idle"
	// PromptAsking: Claude Code wacht op de gebruiker, om toestemming of een antwoord. Een opdracht
	// die dan binnenkomt, wordt niet gelezen, en een Enter kiest de gemarkeerde optie.
	PromptAsking PromptState = "asking"
)

// hookEvents zijn de hooks die de app vraagt, met de stand die ze betekenen. Een Notification
// beslist zelf, aan de hand van zijn soort (zie stateOf).
//
// SessionStart geeft geen stand, maar het model van de sessie (voor de herkomst van commits, roadmap 71).
var hookEvents = []string{"UserPromptSubmit", "PreToolUse", "PostToolUse", "Stop", "Notification", "SessionStart"}

// editTools zijn de acties waarvoor de app PreToolUse wil horen: die een bestand veranderen. Wat een agent met een shell doet,
// ziet de app zo niet.
const editTools = "Edit|Write|NotebookEdit"

// changesFile zegt of tool een van de editTools is.
func changesFile(tool string) bool {
	return tool != "" && slices.Contains(strings.Split(editTools, "|"), tool)
}

// maxHookBody is hoe groot een melding van een hook mag zijn: ruim de velden die de app leest.
const maxHookBody = 1 << 20

// hookTarget is de terminal waar een geheim bij hoort.
type hookTarget struct {
	terminal string
	file     string
	// curl is het configuratiebestand van curl.exe met de url (en dus het geheim) voor de SessionStart-hook.
	curl string
}

// AgentHooks ontvangt de hooks van Claude Code in de terminals van de app. De listener start bij
// de eerste terminal.
type AgentHooks struct {
	dir      string
	onPrompt func(terminal string, state PromptState)
	// onSubmit krijgt de opdracht die Claude Code zojuist kreeg (UserPromptSubmit), voordat de hook
	// antwoordt: Claude Code wacht erop, dus wat hier gebeurt, gebeurt vóór de agent aan het werk gaat.
	onSubmit func(terminal, prompt string)
	// respond zegt wat de app terugzegt op een actie van Claude Code (zie coordinator); nil zonder.
	respond func(terminal string, call hookCall) hookReply
	// onTool krijgt elke actie die de agent deed, na afloop (PostToolUse); nil zonder.
	onTool func(terminal string, call toolCall)
	// onSession krijgt het model waarmee een sessie van Claude Code begon (SessionStart); leeg als hij het niet meldde.
	onSession func(terminal, model string)

	mu       sync.Mutex
	listener net.Listener
	server   *http.Server
	targets  map[string]hookTarget
}

// NewAgentHooks maakt een AgentHooks. dir is waar de instellingenbestanden komen; onPrompt hoort
// bij elke melding de stand van de terminal te zetten.
func NewAgentHooks(dir string, onPrompt func(terminal string, state PromptState)) *AgentHooks {
	return &AgentHooks{dir: dir, onPrompt: onPrompt, targets: map[string]hookTarget{}}
}

// Prepare schrijft het instellingenbestand voor de terminal met dit id en geeft het pad. Een fout
// betekent: start Claude Code zonder; de app valt dan terug op de echo.
func (h *AgentHooks) Prepare(terminal string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if err := h.listenLocked(); err != nil {
		return "", err
	}

	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	secret := hex.EncodeToString(raw[:])

	if err := os.MkdirAll(h.dir, 0o700); err != nil {
		return "", err
	}
	file := filepath.Join(h.dir, secret+".json")
	curl := filepath.Join(h.dir, secret+".curl")
	// Het geheim staat in een bestand voor de gebruiker alleen, niet op de commandoregel: die staat in de processenlijst.
	if err := os.WriteFile(curl, []byte(fmt.Sprintf("url = %q\n", h.hookURL(secret, "SessionStart"))), 0o600); err != nil {
		return "", err
	}
	if err := os.WriteFile(file, h.settings(secret, curl), 0o600); err != nil {
		_ = os.Remove(curl) //nolint:errcheck // Opruimen is een gunst.

		return "", err
	}
	h.targets[secret] = hookTarget{terminal: terminal, file: file, curl: curl}

	return file, nil
}

// Release vergeet de terminal: zijn geheim werkt niet meer en het bestand gaat weg.
func (h *AgentHooks) Release(terminal string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for secret, target := range h.targets {
		if target.terminal == terminal {
			_ = os.Remove(target.file) //nolint:errcheck // Een bestand dat er niet meer is, is ook goed.
			_ = os.Remove(target.curl) //nolint:errcheck // Idem.
			delete(h.targets, secret)
		}
	}
}

// Close stopt de listener en ruimt alle bestanden op.
func (h *AgentHooks) Close() {
	h.mu.Lock()
	server := h.server
	for secret, target := range h.targets {
		_ = os.Remove(target.file) //nolint:errcheck // Zie Release.
		_ = os.Remove(target.curl) //nolint:errcheck // Idem.
		delete(h.targets, secret)
	}
	h.server, h.listener = nil, nil
	h.mu.Unlock()

	if server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = server.Shutdown(ctx) //nolint:errcheck // De app sluit af.
	}
}

// listenLocked start de listener als hij er nog niet is. Onder h.mu.
func (h *AgentHooks) listenLocked() error {
	if h.listener != nil {
		return nil
	}

	// Bestanden van een vorig proces dat niet netjes stopte: hun geheimen werken toch niet meer.
	for _, pattern := range []string{"*.json", "*.curl"} {
		if old, err := filepath.Glob(filepath.Join(h.dir, pattern)); err == nil {
			for _, file := range old {
				_ = os.Remove(file) //nolint:errcheck // Opruimen is een gunst.
			}
		}
	}

	// Poort 0: het systeem kiest. Een vaste poort kan bezet of gereserveerd zijn (Windows houdt
	// bereiken vrij voor Hyper-V).
	var config net.ListenConfig
	listener, err := config.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}

	server := &http.Server{
		Handler:           onlyHost(listener.Addr().String(), http.HandlerFunc(h.serve)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
	}
	h.listener, h.server = listener, server
	go func() { _ = server.Serve(listener) }() //nolint:errcheck // Serve geeft een fout bij Shutdown.

	return nil
}

// settings is het instellingenbestand voor Claude Code: per hook een aanroep naar de app.
func (h *AgentHooks) settings(secret, curlConfig string) []byte {
	hooks := map[string]any{}
	for _, event := range hookEvents {
		url := h.hookURL(secret, event)
		hook := map[string]any{"type": "http", "url": url, "timeout": 5}
		if event == "SessionStart" {
			// Bij SessionStart roept Claude Code geen http-hooks aan, alleen opdrachten; curl.exe (onderdeel van Windows) stuurt
			// dan dezelfde melding van stdin door. De aanhalingstekens om @- zijn voor PowerShell, zonder Git Bash.
			hook = map[string]any{"type": "command", "command": `curl.exe --silent --noproxy "*" --max-time 5 --data-binary "@-" --config "` + filepath.ToSlash(curlConfig) + `"`, "timeout": 10}
		}
		group := map[string]any{"hooks": []any{hook}}
		if event == "PreToolUse" {
			group["matcher"] = editTools
		}
		hooks[event] = []any{group}
	}
	data, _ := json.Marshal(map[string]any{"hooks": hooks}) //nolint:errcheck // Alleen strings en getallen.

	return data
}

// hookURL is het adres van de hook voor dit geheim en deze gebeurtenis. Onder h.mu, met een listener.
func (h *AgentHooks) hookURL(secret, event string) string {
	return fmt.Sprintf("http://%s/hook/%s/%s", h.listener.Addr(), secret, event)
}

// serve neemt een hook aan: /hook/<geheim>/<gebeurtenis>, met de JSON van Claude Code als body.
func (h *AgentHooks) serve(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if r.Method != http.MethodPost || len(parts) != 3 || parts[0] != "hook" {
		http.NotFound(w, r)

		return
	}

	h.mu.Lock()
	target, ok := h.targets[parts[1]]
	h.mu.Unlock()
	if !ok {
		http.NotFound(w, r)

		return
	}

	var body struct {
		NotificationType string          `json:"notification_type"`
		Prompt           string          `json:"prompt"`
		Model            string          `json:"model"`
		ToolName         string          `json:"tool_name"`
		ToolInput        json.RawMessage `json:"tool_input"`
	}
	var input struct {
		File     string `json:"file_path"`
		Notebook string `json:"notebook_path"`
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxHookBody))
	if err == nil {
		_ = json.Unmarshal(data, &body) //nolint:errcheck // Zonder velden telt alleen de gebeurtenis.
		if json.Unmarshal(body.ToolInput, &input) != nil {
			// Invoer die geen object is, noemt geen bestand.
			input.File, input.Notebook = "", ""
		}
	}

	if parts[2] == "UserPromptSubmit" && h.onSubmit != nil {
		h.onSubmit(target.terminal, body.Prompt)
	}
	if parts[2] == "PostToolUse" && h.onTool != nil && body.ToolName != "" {
		h.onTool(target.terminal, toolCallOf(body.ToolName, body.ToolInput))
	}
	if parts[2] == "SessionStart" && h.onSession != nil {
		h.onSession(target.terminal, body.Model)
	}
	if state, known := stateOf(parts[2], body.NotificationType); known && h.onPrompt != nil {
		h.onPrompt(target.terminal, state)
	}

	var reply hookReply
	if h.respond != nil && slices.Contains(replyEvents, parts[2]) {
		reply = h.respond(target.terminal, hookCall{Event: parts[2], File: cmp.Or(input.File, input.Notebook), Tool: body.ToolName})
	}

	w.Header().Set("Content-Type", "application/json")
	// Een antwoord dat niet aankomt, is een hook zonder antwoord: Claude Code gaat dan gewoon door.
	if err := json.NewEncoder(w).Encode(reply.output(parts[2])); err != nil {
		slog.Debug("hook reply", "event", parts[2], "error", err)
	}
}

// replyEvents zijn de hooks waarop de app iets terugzegt. Niet Stop: tekst daar laat de agent nog een beurt doen.
var replyEvents = []string{"UserPromptSubmit", "PreToolUse", "PostToolUse"}

// output is het antwoord zoals Claude Code het leest; leeg zonder iets te melden.
func (r hookReply) output(event string) map[string]any {
	specific := map[string]any{}
	if r.Context != "" {
		specific["additionalContext"] = r.Context
	}
	switch {
	case r.Deny != "" && event == "PreToolUse":
		specific["permissionDecision"] = "deny"
		specific["permissionDecisionReason"] = r.Deny
	case r.Ask != "" && event == "PreToolUse":
		specific["permissionDecision"] = "ask"
		specific["permissionDecisionReason"] = r.Ask
	}
	if len(specific) == 0 {
		return map[string]any{}
	}
	specific["hookEventName"] = event

	return map[string]any{"hookSpecificOutput": specific}
}

// stateOf is de stand die een hook betekent; known is onwaar voor wat de app niet volgt.
func stateOf(event, notification string) (state PromptState, known bool) {
	switch event {
	case "UserPromptSubmit", "PostToolUse":
		return PromptWorking, true
	case "Stop":
		return PromptIdle, true
	case "Notification":
		switch notification {
		case "permission_prompt", "elicitation_dialog", "elicitation_url_dialog", "agent_needs_input":
			return PromptAsking, true
		case "idle_prompt":
			return PromptIdle, true
		}
	}

	return PromptUnknown, false
}

// PrepareOrNone is Prepare voor een AgentHooks die nil mag zijn: zonder hooks, of als het niet lukt,
// is het pad leeg en start Claude Code zonder; de app valt dan terug op de echo.
func (h *AgentHooks) PrepareOrNone(terminal string) string {
	if h == nil {
		return ""
	}
	file, err := h.Prepare(terminal)
	if err != nil {
		return ""
	}

	return file
}

// onlyHost laat alleen verzoeken door met de kop Host van de eigen listener. Tegen DNS-rebinding: een
// webpagina kan een naam naar 127.0.0.1 laten wijzen, maar de Host blijft die naam.
func onlyHost(host string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.NotFound(w, r)

			return
		}

		next.ServeHTTP(w, r)
	})
}
