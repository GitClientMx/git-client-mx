package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/textutil"
)

// Versie 2026-07-28 van MCP, naast de oudere op hetzelfde adres. Zonder sessie: elk verzoek draagt in params._meta de versie, de client
// en wat hij kan, en de koppen MCP-Protocol-Version, Mcp-Method en (bij tools/call, resources/read en prompts/get) Mcp-Name zeggen
// hetzelfde. Een client vraagt eerst server/discover; wie initialize stuurt, krijgt het oude protocol met een sessie.
//
// Besluiten:
//   - Dezelfde methoden en dezelfde antwoorden als het oude protocol; elk resultaat krijgt resultType, en de lijsten en resources/read
//     ttlMs 0 (niet bewaren: de lijst met tools hangt af van de instellingen, en een resource van wat er nu in de repository is).
//   - Wat 2026-07-28 niet meer kent (ping, resources/subscribe, resources/unsubscribe), is een onbekende methode. Abonneren gaat met
//     subscriptions/listen (subscriptions.go).
//   - Een tool die de gebruiker in de client iets vraagt (elicit.go), antwoordt met input_required. De tool zelf wacht in het geheugen
//     (suspendedRun) tot de client hem opnieuw aanroept met het antwoord en dezelfde requestState: die is willekeurig, één keer bruikbaar,
//     en hoort bij dezelfde client, tool en argumenten.

// ModernVersion is de versie van het protocol zonder sessie.
const ModernVersion = "2026-07-28"

const (
	// Foutcodes van 2026-07-28.
	codeHeaderMismatch     = -32020
	codeUnsupportedVersion = -32022
	// discoverTTL: zo lang mag een client het antwoord op server/discover bewaren. Wat erin staat, verandert pas met een nieuwe versie
	// van de app.
	discoverTTL = time.Hour
	// suspendLife: zo lang wacht een tool op de tweede aanroep met het antwoord; iets langer dan askTimeout, zodat een laat antwoord
	// nog de uitkomst "geen antwoord op tijd" krijgt in plaats van een onbekende requestState.
	suspendLife = askTimeout + time.Minute
	// maxSuspended: zoveel tools tegelijk die op een antwoord in de client wachten; ze houden ook een plek van maxInFlight bezet.
	maxSuspended = maxInFlight
)

// Wat in _meta van 2026-07-28 staat.
const (
	metaProtocolVersion    = "io.modelcontextprotocol/protocolVersion"
	metaClientInfo         = "io.modelcontextprotocol/clientInfo"
	metaClientCapabilities = "io.modelcontextprotocol/clientCapabilities"
	metaServerInfo         = "io.modelcontextprotocol/serverInfo"
	metaSubscriptionID     = "io.modelcontextprotocol/subscriptionId"
)

// cacheable zijn de methoden waarvan het resultaat ttlMs en cacheScope moet hebben.
var cacheable = []string{"tools/list", "prompts/list", "resources/list", "resources/read", "resources/templates/list"}

// modernMeta is wat in params._meta van een verzoek van 2026-07-28 staat.
type modernMeta struct {
	ProtocolVersion string `json:"io.modelcontextprotocol/protocolVersion"`
	ClientInfo      struct {
		Name string `json:"name"`
	} `json:"io.modelcontextprotocol/clientInfo"`
	ClientCapabilities json.RawMessage `json:"io.modelcontextprotocol/clientCapabilities"`
}

// modernRequest beantwoordt een verzoek van 2026-07-28; ok is onwaar voor een verzoek van het oude protocol. Dat is het als de kop of
// _meta een versie noemt die geen oude is, behalve bij initialize: dat kiest altijd het oude protocol.
func (p *Protocol) modernRequest(ctx context.Context, id json.RawMessage, message request, incoming Incoming) (Reply, bool) {
	method := *message.Method
	if method == "initialize" {
		return Reply{}, false
	}

	var params struct {
		Meta modernMeta `json:"_meta"`
	}
	_ = json.Unmarshal(message.Params, &params)
	meta := params.Meta

	legacyHeader := incoming.Version == "" || slices.Contains(Versions, incoming.Version)
	if meta.ProtocolVersion == "" && legacyHeader {
		return Reply{}, false
	}

	if reply, failed := p.checkModern(id, method, message.Params, meta, incoming); failed {
		return reply, true
	}

	client := ClientName(meta.ClientInfo.Name)
	canAsk := canElicit(meta.ClientCapabilities)
	p.mu.Lock()
	p.noteClient(client, canAsk, incoming.Holder)
	p.mu.Unlock()

	switch method {
	case "server/discover":
		return Reply{Body: resultBody(id, p.discover())}, true
	case "tools/call":
		return Reply{Body: p.callModern(ctx, id, message.Params, client, canAsk)}, true
	case "subscriptions/listen":
		return p.listen(id, message.Params, client), true
	case "tools/list", "prompts/list", "prompts/get", "resources/list", "resources/templates/list", "resources/read", "completion/complete":
		// Dezelfde antwoorden als het oude protocol, zonder sessie; een sessie-id dat toch meekomt, telt niet.
		reply := p.HandleIncoming(ctx, withoutMeta(message), Incoming{Client: client, Holder: incoming.Holder})

		return Reply{Body: modernResult(reply.Body, slices.Contains(cacheable, method))}, true
	default:
		return Reply{Body: errorBody(id, codeMethodNotFound, "Method not found: "+textutil.Cut(method, 100)), Status: 404}, true
	}
}

// checkModern controleert versie, _meta en koppen van een verzoek van 2026-07-28; failed met de fout als er iets niet klopt.
func (p *Protocol) checkModern(id json.RawMessage, method string, raw json.RawMessage, meta modernMeta, incoming Incoming) (Reply, bool) {
	switch {
	case meta.ProtocolVersion == "":
		return Reply{Body: errorBody(id, codeInvalidParams, "Invalid params: _meta must name "+metaProtocolVersion+"."), Status: 400}, true
	case meta.ProtocolVersion != ModernVersion:
		return Reply{Body: UnsupportedVersion(id, meta.ProtocolVersion), Status: 400}, true
	case incoming.Version != meta.ProtocolVersion:
		return mismatch(id, "MCP-Protocol-Version", incoming.Version, meta.ProtocolVersion), true
	case decodeHeader(incoming.Method) != method:
		return mismatch(id, "Mcp-Method", incoming.Method, method), true
	}

	var named struct {
		Name string `json:"name"`
		URI  string `json:"uri"`
	}
	_ = json.Unmarshal(raw, &named)

	want, needsName := "", true
	switch method {
	case "tools/call", "prompts/get":
		want = named.Name
	case "resources/read":
		want = named.URI
	default:
		needsName = false
	}
	if needsName && decodeHeader(incoming.Name) != want {
		return mismatch(id, "Mcp-Name", incoming.Name, want), true
	}

	return Reply{}, false
}

// UnsupportedVersion is de fout voor een versie die het endpoint niet kent, met de versies die het wel kent.
func UnsupportedVersion(id json.RawMessage, requested string) []byte {
	return errorBodyData(id, codeUnsupportedVersion, "Unsupported protocol version", map[string]any{
		"supported": append([]string{ModernVersion}, Versions...), "requested": textutil.Cut(requested, 40),
	})
}

func mismatch(id json.RawMessage, header, got, want string) Reply {
	message := "Header mismatch: " + header + " header value '" + textutil.Cut(got, 100) + "' does not match body value '" + textutil.Cut(want, 100) + "'"

	return Reply{Body: errorBody(id, codeHeaderMismatch, message), Status: 400}
}

// decodeHeader leest een kop die als =?base64?…?= kan komen (een waarde die niet veilig in een kop past).
func decodeHeader(value string) string {
	inner, ok := strings.CutPrefix(value, "=?base64?")
	if !ok {
		return value
	}
	inner, ok = strings.CutSuffix(inner, "?=")
	if !ok {
		return value
	}
	decoded, err := base64.StdEncoding.DecodeString(inner)
	if err != nil {
		return value
	}

	return string(decoded)
}

// withoutMeta is het bericht zonder _meta in params, zodat de methoden van het oude protocol het lezen zoals altijd.
func withoutMeta(message request) []byte {
	var params map[string]json.RawMessage
	if json.Unmarshal(message.Params, &params) == nil {
		delete(params, "_meta")
	}

	return encode(map[string]any{"jsonrpc": "2.0", "id": message.ID, "method": *message.Method, "params": params})
}

// modernResult zet resultType (en bij een lijst of resources/read ttlMs en cacheScope) in het resultaat van een antwoord.
func modernResult(body []byte, cache bool) []byte {
	var envelope map[string]json.RawMessage
	if json.Unmarshal(body, &envelope) != nil {
		return body
	}
	raw, ok := envelope["result"]
	if !ok {
		return body
	}

	var result map[string]json.RawMessage
	if json.Unmarshal(raw, &result) != nil {
		return body
	}
	if _, set := result["resultType"]; !set {
		result["resultType"] = json.RawMessage(`"complete"`)
	}
	if cache {
		result["ttlMs"] = json.RawMessage(`0`)
		result["cacheScope"] = json.RawMessage(`"private"`)
	}
	envelope["result"] = encode(result)

	return encode(envelope)
}

// discover is het antwoord op server/discover.
func (p *Protocol) discover() map[string]any {
	return map[string]any{
		"resultType":        "complete",
		"supportedVersions": append([]string{ModernVersion}, Versions...),
		"capabilities": map[string]any{
			"tools":       map[string]any{"listChanged": p.offersChangingTools()},
			"prompts":     map[string]any{"listChanged": false},
			"resources":   map[string]any{"subscribe": true, "listChanged": false},
			"completions": map[string]any{},
		},
		"_meta":        map[string]any{metaServerInfo: map[string]any{"name": Name, "title": "Git Client MX", "version": p.version}},
		"instructions": instructions,
		"ttlMs":        discoverTTL.Milliseconds(),
		"cacheScope":   "private",
	}
}

// --- tools/call met input_required ---

// suspendedRun is een tool die (misschien) op de gebruiker in de client wacht: de goroutine die hem uitvoert, en de kanalen ernaartoe.
type suspendedRun struct {
	*pendingRun
	until time.Time
}

type pendingRun struct {
	tool   string
	client string
	args   json.RawMessage
	// questions: de tool wil iets vragen (de tekst); answers: het antwoord (accept, decline of cancel); done: de uitkomst.
	questions chan string
	answers   chan string
	done      chan Outcome
	cancel    context.CancelFunc
}

// inputAsker vraagt via input_required: de vraag gaat naar het wachtende verzoek, het antwoord komt met de volgende aanroep.
type inputAsker struct {
	run *pendingRun
}

func (a *inputAsker) ask(ctx context.Context, message string) (string, error) {
	select {
	case a.run.questions <- message:
	case <-ctx.Done():
		return "", ctx.Err()
	}

	select {
	case action := <-a.run.answers:
		return action, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// callModern is tools/call van 2026-07-28. Zonder elicitation in de capabilities is het een gewone aanroep; anders loopt de tool in een
// goroutine die kan wachten op een tweede aanroep met het antwoord.
func (p *Protocol) callModern(ctx context.Context, id, params json.RawMessage, client string, canAsk bool) []byte {
	var resumed struct {
		RequestState   string                     `json:"requestState"`
		InputResponses map[string]json.RawMessage `json:"inputResponses"`
	}
	_ = json.Unmarshal(params, &resumed)

	name, args, problem := p.callParams(id, withoutMetaParams(params))
	if problem != nil {
		return problem
	}

	if resumed.RequestState != "" {
		run := p.resume(resumed.RequestState, client, name, args)
		if run == nil {
			return modernResult(resultBody(id, toolResult("This confirmation is unknown or has expired; nothing was done. Call the tool again to ask anew.", true)), false)
		}
		select {
		case run.answers <- askAction(resumed.InputResponses[askKey]):
		default:
		}

		return p.await(ctx, id, run)
	}

	end, ok := p.begin(name)
	if !ok {
		return modernResult(resultBody(id, toolResult(busyText, true)), false)
	}
	if !canAsk {
		defer end()

		return modernResult(resultBody(id, toolOutcome(p.run(ctx, client, name, args))), false)
	}

	// Los van het verzoek: na input_required is dat voorbij, en de tool wacht dan op het volgende.
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	run := &pendingRun{
		tool: name, client: client, args: args,
		questions: make(chan string, 1), answers: make(chan string, 1), done: make(chan Outcome, 1), cancel: cancel,
	}
	go func() {
		defer end()
		defer cancel()
		run.done <- p.run(withAsker(runCtx, &inputAsker{run: run}), client, name, args)
	}()

	return p.await(ctx, id, run)
}

// withoutMetaParams is params zonder _meta, inputResponses en requestState.
func withoutMetaParams(params json.RawMessage) json.RawMessage {
	var fields map[string]json.RawMessage
	if json.Unmarshal(params, &fields) != nil {
		return params
	}
	delete(fields, "_meta")
	delete(fields, "inputResponses")
	delete(fields, "requestState")

	return encode(fields)
}

// await wacht tot de tool klaar is (het resultaat) of iets vraagt (input_required met een nieuwe requestState). Gaat de client weg,
// dan stopt de tool.
func (p *Protocol) await(ctx context.Context, id json.RawMessage, run *pendingRun) []byte {
	select {
	case outcome := <-run.done:
		return modernResult(resultBody(id, toolOutcome(outcome)), false)
	case message := <-run.questions:
		state, ok := p.suspend(run)
		if !ok {
			// Te veel tegelijk: nee zeggen, zodat de tool netjes stopt.
			run.answers <- actionCancel

			return p.await(ctx, id, run)
		}

		return resultBody(id, map[string]any{
			"resultType": "input_required",
			"inputRequests": map[string]any{
				askKey: map[string]any{"method": "elicitation/create", "params": askParams(message)},
			},
			"requestState": state,
		})
	case <-ctx.Done():
		run.cancel()

		return errorBody(id, codeInvalidRequest, "The request was cancelled.")
	}
}

// suspend bewaart run onder een nieuwe requestState; onwaar als er al maxSuspended wachten.
func (p *Protocol) suspend(run *pendingRun) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.sweepSuspended()
	if len(p.suspended) >= maxSuspended {
		return "", false
	}

	state := randomHex(16)
	p.suspended[state] = suspendedRun{pendingRun: run, until: p.now().Add(suspendLife)}

	return state, true
}

// resume haalt de wachtende tool bij state op, één keer; nil als die er niet (meer) is of niet bij client, tool en argumenten hoort.
func (p *Protocol) resume(state, client, tool string, args json.RawMessage) *pendingRun {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.sweepSuspended()
	run, ok := p.suspended[state]
	if !ok || run.client != client || run.tool != tool || !sameJSON(run.args, args) {
		return nil
	}
	delete(p.suspended, state)

	return run.pendingRun
}

// sweepSuspended haalt verlopen requestStates weg en stopt hun tool; p.mu moet vastgehouden worden.
func (p *Protocol) sweepSuspended() {
	now := p.now()
	for state, run := range p.suspended {
		if now.After(run.until) {
			run.cancel()
			delete(p.suspended, state)
		}
	}
}

// sameJSON zegt of a en b dezelfde JSON zijn, ook met de sleutels in een andere volgorde.
func sameJSON(a, b json.RawMessage) bool {
	if bytes.Equal(a, b) {
		return true
	}

	var left, right any
	if json.Unmarshal(a, &left) != nil || json.Unmarshal(b, &right) != nil {
		return false
	}

	return reflect.DeepEqual(left, right)
}
