package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/events"
	"git-client-mx/internal/settings"
)

// --- Endpoint.Confirm: in de client of in de app ---

// fakeAsker antwoordt met action, of met err; block laat hem wachten tot ctx klaar is.
type fakeAsker struct {
	action  string
	err     error
	block   bool
	message string
}

func (a *fakeAsker) ask(ctx context.Context, message string) (string, error) {
	a.message = message
	if a.block {
		<-ctx.Done()

		return "", ctx.Err()
	}

	return a.action, a.err
}

func newAskEndpoint(t *testing.T, askInClient ...string) (*Endpoint, *recordingNotifier) {
	t.Helper()

	store := settings.NewStore(filepath.Join(t.TempDir(), "s.json"))
	if _, err := store.UpdateMCP(func(m *settings.MCP) { m.AskInClient = askInClient }); err != nil {
		t.Fatal(err)
	}
	notifier := &recordingNotifier{}

	return NewEndpoint(Options{Settings: store, Dir: t.TempDir(), Notifier: notifier, Token: NewToken()}), notifier
}

func TestConfirmAsksInTheChosenClient(t *testing.T) {
	t.Parallel()

	endpoint, _ := newAskEndpoint(t, "claude-code")
	request := ConfirmRequest{Client: "claude-code", Tool: "push", Repository: "app", Title: "Push main to origin", Details: []string{"3 commits"}, Danger: true}

	accept := &fakeAsker{action: actionAccept}
	approved, err := endpoint.Confirm(withAsker(context.Background(), accept), request)
	if !approved || err != nil {
		t.Fatalf("accept = %v, %v", approved, err)
	}
	for _, part := range []string{"Push main to origin", "claude-code asks for push in app", "3 commits", "cannot simply be undone"} {
		if !strings.Contains(accept.message, part) {
			t.Errorf("the question misses %q:\n%s", part, accept.message)
		}
	}

	for _, action := range []string{actionDecline, actionCancel} {
		approved, err := endpoint.Confirm(withAsker(context.Background(), &fakeAsker{action: action}), request)
		if approved || err != nil {
			t.Errorf("%s = %v, %v; want a refusal", action, approved, err)
		}
	}

	endpoint.askTimeout = 20 * time.Millisecond
	if _, err := endpoint.Confirm(withAsker(context.Background(), &fakeAsker{block: true}), request); !errors.Is(err, ErrNoAnswer) {
		t.Errorf("no answer in the client = %v, want ErrNoAnswer", err)
	}
}

// Kan de client het niet, koos de gebruiker het niet voor deze client, of past de vraag niet: dan vraagt de app.
func TestConfirmFallsBackToTheApp(t *testing.T) {
	t.Parallel()

	long := make([]string, 400)
	for i := range long {
		long[i] = "src/a/very/long/path/to/a/file.go"
	}
	cases := map[string]struct {
		client  string
		asker   asker
		details []string
	}{
		"the client cannot ask": {client: "claude-code", asker: &fakeAsker{err: errCannotAsk}},
		"not chosen":            {client: "other-client", asker: &fakeAsker{action: actionAccept}},
		"no asker":              {client: "claude-code"},
		"too long to show":      {client: "claude-code", asker: &fakeAsker{action: actionAccept}, details: long},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			endpoint, notifier := newAskEndpoint(t, "claude-code")
			ctx := context.Background()
			if test.asker != nil {
				ctx = withAsker(ctx, test.asker)
			}

			done := make(chan bool, 1)
			go func() {
				approved, err := endpoint.Confirm(ctx, ConfirmRequest{Client: test.client, Title: "Commit", Details: test.details})
				done <- approved && err == nil
			}()

			request := notifier.wait(t, events.NameMCPConfirm).(ConfirmRequest)
			NewEndpointService(endpoint).Answer(context.Background(), request.ID, true)
			if !<-done {
				t.Error("the answer in the app did not count")
			}
		})
	}
}

// Vindt de gebruiker de eigen vraag van een client genoeg, dan vraagt de app niets, als de client dat met zijn eigen token bewijst; behalve
// bij een actie die niet terug te draaien is of iets op de forge zet.
func TestConfirmTrustsTheClientsOwnPrompt(t *testing.T) {
	t.Parallel()

	const trusted = "claude-ai (via mcp-remote 0.14.3)"
	endpoint, notifier := newAskEndpoint(t)
	service := NewEndpointService(endpoint)
	if _, err := service.SetApproval(context.Background(), trusted, ApprovalTrust); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetApproval(context.Background(), "claude-code", ApprovalTrust); err != nil {
		t.Fatal(err)
	}

	own := withHolder(context.Background(), trusted)
	approved, err := endpoint.Confirm(own, ConfirmRequest{Client: trusted, Tool: "commit", Title: "Commit to main"})
	if !approved || err != nil {
		t.Errorf("trusted client = %v, %v; want approved without a question", approved, err)
	}
	if notifier.count() != 0 {
		t.Errorf("the app asked anyway: %d events", notifier.count())
	}

	for name, test := range map[string]struct {
		ctx     context.Context
		request ConfirmRequest
	}{
		// Push en wat naar de forge gaat blijven in de app.
		"danger":  {own, ConfirmRequest{Client: trusted, Tool: "push", Title: "Push main", Danger: true}},
		"outward": {own, ConfirmRequest{Client: trusted, Tool: "comment_on_issue", Title: "Comment on issue #3", Outward: true}},
		// Een andere client, of dezelfde naam met het gedeelde token of het token van een ander: het kan elk proces met het token zijn.
		"other client":       {context.Background(), ConfirmRequest{Client: "plain", Tool: "commit", Title: "Commit to main"}},
		"shared token":       {context.Background(), ConfirmRequest{Client: trusted, Tool: "commit", Title: "Commit to main"}},
		"token of another":   {withHolder(context.Background(), "claude-code"), ConfirmRequest{Client: trusted, Tool: "commit", Title: "Commit to main"}},
		"name of the holder": {withHolder(context.Background(), trusted), ConfirmRequest{Client: "claude-code", Tool: "commit", Title: "Commit to main"}},
	} {
		seen := notifier.count()
		done := make(chan bool, 1)
		go func() {
			approved, err := endpoint.Confirm(test.ctx, test.request)
			done <- approved && err == nil
		}()

		notifier.waitForMore(seen, 2*time.Second)
		asked := notifier.wait(t, events.NameMCPConfirm).(ConfirmRequest)
		if asked.Tool != test.request.Tool {
			t.Errorf("%s: the app asked for %s, want %s", name, asked.Tool, test.request.Tool)
		}
		service.Answer(context.Background(), asked.ID, false)
		if <-done {
			t.Errorf("%s: %s of %s went through without the app", name, test.request.Tool, test.request.Client)
		}
	}
}

func TestSetApprovalAndClients(t *testing.T) {
	t.Parallel()

	endpoint, _ := newAskEndpoint(t)
	service := NewEndpointService(endpoint)
	endpoint.server.protocol.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25",`+
		`"capabilities":{"elicitation":{"form":{},"url":{}}},"clientInfo":{"name":"claude-code"}}}`), "")
	endpoint.server.protocol.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"clientInfo":{"name":"plain"}}}`), "")

	if _, err := service.SetApproval(context.Background(), "not/a name", ApprovalAsk); err == nil {
		t.Error("a name with / was accepted")
	}
	if _, err := service.SetApproval(context.Background(), "plain", "always"); err == nil {
		t.Error("an unknown approval was accepted")
	}
	if _, err := service.SetApproval(context.Background(), "gone-client", ApprovalAsk); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetApproval(context.Background(), "plain", ApprovalAsk); err != nil {
		t.Fatal(err)
	}
	// Een nieuwe keuze vervangt de vorige: plain staat daarna alleen bij trust.
	if _, err := service.SetApproval(context.Background(), "plain", ApprovalTrust); err != nil {
		t.Fatal(err)
	}
	status, err := service.SetApproval(context.Background(), "claude-code", ApprovalAsk)
	if err != nil {
		t.Fatal(err)
	}

	want := []ClientChoice{
		{Name: "claude-code", Seen: true, CanAsk: true, Approval: ApprovalAsk},
		{Name: "gone-client", Approval: ApprovalAsk},
		{Name: "plain", Seen: true, Approval: ApprovalTrust, OwnToken: true},
	}
	if !equalChoices(status.Clients, want) {
		t.Errorf("clients = %+v\nwant %+v", status.Clients, want)
	}
	prefs, _ := endpoint.options.Settings.MCP()
	if strings.Join(prefs.AskInClient, ",") != "claude-code,gone-client" || strings.Join(prefs.TrustClient, ",") != "plain" {
		t.Errorf("settings = ask %v, trust %v", prefs.AskInClient, prefs.TrustClient)
	}

	if endpoint.clientToken("plain") == "" || endpoint.clientToken("claude-code") != "" {
		t.Errorf("own tokens = %v; want one for plain, the trusted client", endpoint.clientTokens())
	}

	status, _ = service.SetApproval(context.Background(), "gone-client", ApprovalApp)
	if len(status.Clients) != 2 {
		t.Errorf("after setting gone-client back to the app: %+v", status.Clients)
	}

	// Niet meer vertrouwd: het eigen token verdwijnt, en werkt dus niet meer.
	if _, err := service.SetApproval(context.Background(), "plain", ApprovalApp); err != nil {
		t.Fatal(err)
	}
	if len(endpoint.clientTokens()) != 0 {
		t.Errorf("own tokens after trust was taken away = %v", endpoint.clientTokens())
	}
}

func equalChoices(a, b []ClientChoice) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

// --- Over HTTP: een tool die vraagt ---

// askingTools heeft een tool die de gebruiker in de client iets vraagt, en een die niets vraagt.
type askingTools struct{}

func (askingTools) List() []Tool {
	return []Tool{{Name: "ask"}, {Name: "get_status", ReadOnly: true}}
}

func (askingTools) Has(name string) bool { return name == "ask" || name == "get_status" }

func (askingTools) Call(ctx context.Context, client, name string, _ json.RawMessage) (string, bool) {
	if name == "get_status" {
		return "clean", false
	}

	a := askerOf(ctx)
	if a == nil {
		return "no asker", false
	}
	action, err := a.ask(ctx, "May "+client+" do it?")
	if err != nil {
		return "error: " + err.Error(), true
	}

	return "action=" + action, false
}

// askEnv is het endpoint over echt HTTP met askingTools.
type askEnv struct {
	t        *testing.T
	server   *Server
	listener *httptest.Server
	token    string
}

func newAskEnv(t *testing.T) *askEnv {
	t.Helper()

	env := &askEnv{t: t, token: NewToken()}
	env.server = NewServer(askingTools{}, "test", func() (string, error) { return env.token, nil }, nil)
	env.server.pingEvery, env.server.coalesce = 40*time.Millisecond, 30*time.Millisecond
	env.listener = httptest.NewServer(nil)
	t.Cleanup(env.listener.Close)
	port, _ := strconv.Atoi(env.listener.URL[strings.LastIndex(env.listener.URL, ":")+1:])
	env.listener.Config.Handler = env.server.Handler(port)

	return env
}

// send stuurt body met de koppen; een lege waarde haalt een kop weg.
func (e *askEnv) send(body string, header map[string]string) *http.Response {
	e.t.Helper()

	request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, e.listener.URL+Path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Authorization", "Bearer "+e.token)
	for key, value := range header {
		if value == "" {
			request.Header.Del(key)
		} else {
			request.Header.Set(key, value)
		}
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = response.Body.Close() })

	return response
}

func readAll(t *testing.T, response *http.Response) string {
	t.Helper()

	data, _ := io.ReadAll(response.Body)

	return string(data)
}

// linesOf leest een antwoord dat een stroom is, regel voor regel.
func linesOf(response *http.Response) *stream {
	opened := &stream{response: response, lines: make(chan string, 256), cancel: func() {}}
	go func() {
		defer close(opened.lines)
		scanner := bufio.NewScanner(response.Body)
		for scanner.Scan() {
			opened.lines <- scanner.Text()
		}
	}()

	return opened
}

// message leest het volgende bericht (data: …) van de stroom.
func (s *stream) message(t *testing.T) map[string]any {
	t.Helper()

	line := s.next("data: ", 3*time.Second)
	if line == "" {
		t.Fatal("no message on the stream")
	}
	var message map[string]any
	if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &message); err != nil {
		t.Fatal(err)
	}

	return message
}

func (e *askEnv) initialize(capabilities string) string {
	e.t.Helper()

	response := e.send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":`+capabilities+
		`,"clientInfo":{"name":"claude-code"}}}`, nil)
	session := response.Header.Get("Mcp-Session-Id")
	if session == "" {
		e.t.Fatalf("no session: %s", readAll(e.t, response))
	}

	return session
}

// 2025-11-25: de vraag gaat over de stroom van het antwoord op tools/call, het antwoord komt in een eigen POST.
func TestLegacyAskOverTheReplyStream(t *testing.T) {
	t.Parallel()

	for _, answer := range []struct{ reply, want string }{
		{`"result":{"action":"accept","content":{}}`, "action=accept"},
		{`"result":{"action":"decline"}`, "action=decline"},
		{`"result":{"action":"something"}`, "action=cancel"},
		{`"error":{"code":-32601,"message":"Method not found"}`, "error: " + errCannotAsk.Error()},
	} {
		env := newAskEnv(t)
		session := env.initialize(`{"elicitation":{"form":{},"url":{}}}`)

		response := env.send(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"ask","arguments":{}}}`, map[string]string{"Mcp-Session-Id": session})
		if got := response.Header.Get("Content-Type"); got != "text/event-stream" {
			t.Fatalf("content type %q, want a stream", got)
		}
		lines := linesOf(response)

		question := lines.message(t)
		params, _ := question["params"].(map[string]any)
		if question["method"] != "elicitation/create" || params["message"] != "May claude-code do it?" || params["mode"] != "form" {
			t.Fatalf("question = %v", question)
		}
		id, _ := question["id"].(string)

		// Een antwoord uit een andere sessie telt niet.
		other := env.initialize(`{}`)
		env.send(`{"jsonrpc":"2.0","id":"`+id+`","result":{"action":"accept"}}`, map[string]string{"Mcp-Session-Id": other})

		if reply := env.send(`{"jsonrpc":"2.0","id":"`+id+`",`+answer.reply+`}`, map[string]string{"Mcp-Session-Id": session}); reply.StatusCode != http.StatusAccepted {
			t.Errorf("the answer got %d, want 202", reply.StatusCode)
		}

		result := lines.message(t)
		if result["id"] != float64(7) || !strings.Contains(toJSON(result["result"]), answer.want) {
			t.Errorf("result for %s = %v, want %q", answer.reply, result, answer.want)
		}
	}
}

// Zonder elicitation in de capabilities, of zonder Accept voor een stroom: geen vraag in de client, gewoon JSON.
func TestLegacyNoAskWithoutCapability(t *testing.T) {
	t.Parallel()

	env := newAskEnv(t)
	session := env.initialize(`{"roots":{}}`)
	response := env.send(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"ask","arguments":{}}}`, map[string]string{"Mcp-Session-Id": session})
	if body := readAll(t, response); response.Header.Get("Content-Type") != "application/json" || !strings.Contains(body, "no asker") {
		t.Errorf("without elicitation: %s %s", response.Header.Get("Content-Type"), body)
	}

	session = env.initialize(`{"elicitation":{}}`)
	response = env.send(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"ask","arguments":{}}}`,
		map[string]string{"Mcp-Session-Id": session, "Accept": "application/json"})
	if body := readAll(t, response); !strings.Contains(body, "no asker") {
		t.Errorf("without a stream: %s", body)
	}
}

func toJSON(value any) string {
	data, _ := json.Marshal(value)

	return string(data)
}

// --- 2026-07-28 ---

// modern maakt params met _meta van 2026-07-28; capabilities mag leeg zijn.
func modern(capabilities, rest string) string {
	if capabilities == "" {
		capabilities = "{}"
	}
	meta := `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"claude-code","version":"2.1.352"},` +
		`"io.modelcontextprotocol/clientCapabilities":` + capabilities + `}`
	if rest == "" {
		return "{" + meta + "}"
	}

	return "{" + meta + "," + rest + "}"
}

func modernHeaders(method, name string) map[string]string {
	return map[string]string{"MCP-Protocol-Version": ModernVersion, "Mcp-Method": method, "Mcp-Name": name}
}

func decodeReply(t *testing.T, response *http.Response) map[string]any {
	t.Helper()

	var message map[string]any
	body := readAll(t, response)
	if err := json.Unmarshal([]byte(body), &message); err != nil {
		t.Fatalf("not JSON: %s", body)
	}

	return message
}

func TestModernDiscoverAndLists(t *testing.T) {
	t.Parallel()

	env := newAskEnv(t)

	response := env.send(`{"jsonrpc":"2.0","id":"d","method":"server/discover","params":`+modern("", "")+`}`, modernHeaders("server/discover", ""))
	if response.StatusCode != http.StatusOK || response.Header.Get("Mcp-Session-Id") != "" {
		t.Fatalf("discover: %d, session %q", response.StatusCode, response.Header.Get("Mcp-Session-Id"))
	}
	result, _ := decodeReply(t, response)["result"].(map[string]any)
	if result["resultType"] != "complete" || !strings.Contains(toJSON(result["supportedVersions"]), `"2026-07-28","2025-11-25"`) ||
		result["ttlMs"] == nil || result["instructions"] == nil {
		t.Errorf("discover = %v", result)
	}

	response = env.send(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":`+modern("", "")+`}`, modernHeaders("tools/list", ""))
	result, _ = decodeReply(t, response)["result"].(map[string]any)
	if result["resultType"] != "complete" || result["ttlMs"] != float64(0) || result["cacheScope"] != "private" || !strings.Contains(toJSON(result["tools"]), `"ask"`) {
		t.Errorf("tools/list = %v", result)
	}

	// Zonder elicitation een gewone aanroep, met resultType.
	response = env.send(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":`+modern("", `"name":"ask","arguments":{}`)+`}`, modernHeaders("tools/call", "ask"))
	result, _ = decodeReply(t, response)["result"].(map[string]any)
	if result["resultType"] != "complete" || !strings.Contains(toJSON(result["content"]), "no asker") {
		t.Errorf("tools/call without elicitation = %v", result)
	}
}

func TestModernRefusesWhatDoesNotMatch(t *testing.T) {
	t.Parallel()

	env := newAskEnv(t)
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":` + modern("", `"name":"get_status","arguments":{}`) + `}`

	cases := map[string]struct {
		body   string
		header map[string]string
		status int
		code   float64
	}{
		"no Mcp-Method":         {call, map[string]string{"MCP-Protocol-Version": ModernVersion, "Mcp-Name": "get_status"}, 400, codeHeaderMismatch},
		"another Mcp-Name":      {call, modernHeaders("tools/call", "push"), 400, codeHeaderMismatch},
		"no version header":     {call, map[string]string{"Mcp-Method": "tools/call", "Mcp-Name": "get_status"}, 400, codeHeaderMismatch},
		"unknown _meta version": {strings.Replace(call, "2026-07-28", "2099-01-01", 1), modernHeaders("tools/call", "get_status"), 400, codeUnsupportedVersion},
		"no _meta":              {`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`, modernHeaders("tools/list", ""), 400, codeInvalidParams},
		"gone in 2026-07-28":    {`{"jsonrpc":"2.0","id":1,"method":"ping","params":` + modern("", "") + `}`, modernHeaders("ping", ""), 404, codeMethodNotFound},
		"unknown header version": {`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`,
			map[string]string{"MCP-Protocol-Version": "2099-01-01"}, 400, codeUnsupportedVersion},
	}
	for name, test := range cases {
		response := env.send(test.body, test.header)
		message := decodeReply(t, response)
		failure, _ := message["error"].(map[string]any)
		if response.StatusCode != test.status || failure["code"] != test.code {
			t.Errorf("%s: %d %v, want %d with %v", name, response.StatusCode, message, test.status, test.code)
		}
	}

	// Een base64-kop telt zoals de waarde zelf.
	response := env.send(call, modernHeaders("tools/call", "=?base64?Z2V0X3N0YXR1cw==?="))
	if response.StatusCode != http.StatusOK {
		t.Errorf("base64 Mcp-Name: %d %s", response.StatusCode, readAll(t, response))
	}
}

// 2026-07-28: input_required met de vraag; de client roept de tool opnieuw aan met het antwoord en dezelfde requestState.
func TestModernAskWithInputRequired(t *testing.T) {
	t.Parallel()

	env := newAskEnv(t)
	capabilities := `{"elicitation":{"form":{}}}`
	first := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":` + modern(capabilities, `"name":"ask","arguments":{"x":1,"y":2}`) + `}`

	result, _ := decodeReply(t, env.send(first, modernHeaders("tools/call", "ask")))["result"].(map[string]any)
	if result["resultType"] != "input_required" {
		t.Fatalf("first call = %v", result)
	}
	state, _ := result["requestState"].(string)
	question, _ := result["inputRequests"].(map[string]any)[askKey].(map[string]any)
	params, _ := question["params"].(map[string]any)
	if state == "" || question["method"] != "elicitation/create" || params["message"] != "May claude-code do it?" {
		t.Fatalf("input request = %v", result)
	}

	retry := func(state, args string) map[string]any {
		body := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":` + modern(capabilities,
			`"name":"ask","arguments":`+args+`,"requestState":"`+state+`","inputResponses":{"confirm":{"action":"accept","content":{}}}`) + `}`
		result, _ := decodeReply(t, env.send(body, modernHeaders("tools/call", "ask")))["result"].(map[string]any)

		return result
	}

	// Andere argumenten horen niet bij deze requestState; de juiste (in een andere volgorde) wel, één keer.
	if got := retry(state, `{"x":2,"y":2}`); !strings.Contains(toJSON(got["content"]), "unknown or has expired") {
		t.Errorf("other arguments = %v", got)
	}
	if got := retry(state, `{"y":2,"x":1}`); got["resultType"] != "complete" || !strings.Contains(toJSON(got["content"]), "action=accept") {
		t.Errorf("retry = %v", got)
	}
	if got := retry(state, `{"x":1,"y":2}`); !strings.Contains(toJSON(got["content"]), "unknown or has expired") {
		t.Errorf("second retry with the same state = %v", got)
	}
}

// subscriptions/listen: eerst wat het endpoint meldt, dan de meldingen met het id van het verzoek in _meta.
func TestModernListen(t *testing.T) {
	t.Parallel()

	env := newStreamEnv(t)
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, env.listener.URL+Path, strings.NewReader(
		`{"jsonrpc":"2.0","id":"listen-1","method":"subscriptions/listen","params":`+
			modern("", `"notifications":{"toolsListChanged":true,"resourceSubscriptions":["gitmx://status","gitmx://commit/abc"]}`)+`}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Authorization", "Bearer "+env.secret())
	for key, value := range modernHeaders("subscriptions/listen", "") {
		if value != "" {
			request.Header.Set(key, value)
		}
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	if response.StatusCode != http.StatusOK {
		t.Fatalf("listen: %d", response.StatusCode)
	}
	lines := linesOf(response)

	ack := lines.message(t)
	if ack["method"] != "notifications/subscriptions/acknowledged" ||
		toJSON(ack["params"]) != `{"_meta":{"io.modelcontextprotocol/subscriptionId":"listen-1"},"notifications":{"resourceSubscriptions":["gitmx://status"],"toolsListChanged":true}}` {
		t.Fatalf("ack = %v", toJSON(ack))
	}

	env.server.Notify("gitmx://status")
	updated := lines.message(t)
	if updated["method"] != "notifications/resources/updated" ||
		toJSON(updated["params"]) != `{"_meta":{"io.modelcontextprotocol/subscriptionId":"listen-1"},"uri":"gitmx://status"}` {
		t.Errorf("updated = %v", toJSON(updated))
	}

	// Een nieuw token sluit de stroom, met het resultaat van listen als laatste bericht.
	env.renewToken()
	closing := lines.message(t)
	if closing["id"] != "listen-1" || toJSON(closing["result"]) != `{"_meta":{"io.modelcontextprotocol/subscriptionId":"listen-1"},"resultType":"complete"}` {
		t.Errorf("closing = %v", toJSON(closing))
	}
}
