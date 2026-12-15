package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/doctable"
	"git-client-mx/internal/events"
	"git-client-mx/internal/settings"
)

// streamEnv is het endpoint over echt HTTP, met korte tijden voor de stroom, en een token dat te vernieuwen is.
type streamEnv struct {
	t        *testing.T
	server   *Server
	listener *httptest.Server
	port     int

	mu    sync.Mutex
	token string
	// renewAfterRead vernieuwt het token meteen nadat de server het één keer las.
	renewAfterRead bool
}

func newStreamEnv(t *testing.T) *streamEnv {
	t.Helper()

	r := newRepo(t)
	env := &streamEnv{t: t, token: NewToken()}
	env.server = NewServer(r.tools, "test", func() (string, error) {
		env.mu.Lock()
		defer env.mu.Unlock()

		token := env.token
		if env.renewAfterRead {
			env.renewAfterRead, env.token = false, NewToken()
		}

		return token, nil
	}, nil)
	env.server.pingEvery, env.server.coalesce = 40*time.Millisecond, 30*time.Millisecond

	env.listener = httptest.NewServer(nil)
	t.Cleanup(env.listener.Close)
	env.port, _ = strconv.Atoi(env.listener.URL[strings.LastIndex(env.listener.URL, ":")+1:])
	env.listener.Config.Handler = env.server.Handler(env.port)

	return env
}

func (e *streamEnv) secret() string {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.token
}

func (e *streamEnv) renewToken() {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.token = NewToken()
}

// post stuurt een bericht; session mag leeg zijn.
func (e *streamEnv) post(body, session string) (*http.Response, string) {
	e.t.Helper()

	request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, e.listener.URL+Path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+e.secret())
	if session != "" {
		request.Header.Set("Mcp-Session-Id", session)
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		e.t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)

	return response, string(data)
}

func (e *streamEnv) initialize() string {
	e.t.Helper()

	response, body := e.post(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"test-client"}}}`, "")
	session := response.Header.Get("Mcp-Session-Id")
	if session == "" {
		e.t.Fatalf("initialize gaf geen sessie: %d %s", response.StatusCode, body)
	}

	return session
}

func (e *streamEnv) subscribe(session, uri string) string {
	e.t.Helper()

	_, body := e.post(`{"jsonrpc":"2.0","id":2,"method":"resources/subscribe","params":{"uri":"`+uri+`"}}`, session)

	return body
}

// stream opent de GET en geeft de regels die de server stuurt. De regels-kanaal gaat dicht als de stroom eindigt.
type stream struct {
	response *http.Response
	lines    chan string
	cancel   context.CancelFunc
}

func (e *streamEnv) openStream(session string, header map[string]string) (*stream, int) {
	e.t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, e.listener.URL+Path, nil)
	request.Header.Set("Accept", "text/event-stream")
	request.Header.Set("Authorization", "Bearer "+e.secret())
	if session != "" {
		request.Header.Set("Mcp-Session-Id", session)
	}
	for key, value := range header {
		if value == "" {
			request.Header.Del(key)
		} else {
			request.Header.Set(key, value)
		}
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		cancel()
		e.t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
		cancel()

		return nil, response.StatusCode
	}

	opened := &stream{response: response, lines: make(chan string, 256), cancel: cancel}
	go func() {
		defer close(opened.lines)
		scanner := bufio.NewScanner(response.Body)
		for scanner.Scan() {
			opened.lines <- scanner.Text()
		}
	}()
	e.t.Cleanup(func() { cancel(); _ = response.Body.Close() })

	return opened, http.StatusOK
}

// next wacht op de volgende regel die begint met prefix; "" als de stroom eindigt of de tijd om is. Commentaarregels (": ping") worden
// overgeslagen, behalve als daar om gevraagd wordt.
func (s *stream) next(prefix string, within time.Duration) string {
	deadline := time.After(within)
	for {
		select {
		case line, ok := <-s.lines:
			if !ok {
				return ""
			}
			if strings.HasPrefix(line, prefix) {
				return line
			}
		case <-deadline:
			return ""
		}
	}
}

// updates telt de meldingen die er binnen within komen, en geeft hun uri's.
func (s *stream) updates(within time.Duration) []string {
	var uris []string
	deadline := time.After(within)
	for {
		select {
		case line, ok := <-s.lines:
			if !ok {
				return uris
			}
			if data, found := strings.CutPrefix(line, "data: "); found {
				var message struct {
					Method string `json:"method"`
					Params struct {
						URI string `json:"uri"`
					} `json:"params"`
				}
				if err := json.Unmarshal([]byte(data), &message); err == nil && message.Method == "notifications/resources/updated" {
					uris = append(uris, message.Params.URI)
				}
			}
		case <-deadline:
			return uris
		}
	}
}

// ended zegt of de stroom binnen within eindigt.
func (s *stream) ended(within time.Duration) bool {
	deadline := time.After(within)
	for {
		select {
		case _, ok := <-s.lines:
			if !ok {
				return true
			}
		case <-deadline:
			return false
		}
	}
}

func waitFor(t *testing.T, what string, within time.Duration, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(within)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("%s: niet binnen %s", what, within)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSubscribeAndGetNotified(t *testing.T) {
	t.Parallel()

	env := newStreamEnv(t)
	session := env.initialize()

	// initialize meldt dat abonneren kan.
	if _, body := env.post(`{"jsonrpc":"2.0","id":3,"method":"initialize","params":{}}`, ""); !strings.Contains(body, `"subscribe":true`) {
		t.Errorf("initialize meldt geen subscribe: %s", body)
	}

	if body := env.subscribe(session, "gitmx://status"); !strings.Contains(body, `"result":{}`) {
		t.Fatalf("subscribe = %s", body)
	}

	opened, status := env.openStream(session, nil)
	if opened == nil {
		t.Fatalf("de stroom opende niet: %d", status)
	}
	if got := opened.response.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type = %q", got)
	}
	if line := opened.next(": connected", time.Second); line == "" {
		t.Fatal("de stroom begint niet met een regel dat hij verbonden is")
	}

	// Een melding voor wat je volgt, komt aan: alleen de uri, geen gegevens.
	env.server.Notify("gitmx://status")
	if got := opened.updates(500 * time.Millisecond); len(got) != 1 || got[0] != "gitmx://status" {
		t.Fatalf("meldingen = %v", got)
	}

	// Wat je niet volgt, komt niet.
	env.server.Notify("gitmx://worktrees")
	env.server.Notify("gitmx://branches")
	if got := opened.updates(300 * time.Millisecond); len(got) != 0 {
		t.Errorf("meldingen voor niet gevolgde resources: %v", got)
	}

	// Een reeks wordt één melding.
	for range 10 {
		env.server.Notify("gitmx://status")
	}
	if got := opened.updates(400 * time.Millisecond); len(got) < 1 || len(got) > 2 {
		t.Errorf("tien meldingen vlak na elkaar gaven %d berichten: %v", len(got), got)
	}

	// Volgen van twee resources geeft per resource een melding, op volgorde.
	env.subscribe(session, "gitmx://worktrees")
	env.server.Notify("gitmx://worktrees")
	env.server.Notify("gitmx://status")
	if got := opened.updates(400 * time.Millisecond); len(got) != 2 || got[0] != "gitmx://status" || got[1] != "gitmx://worktrees" {
		t.Errorf("twee resources = %v", got)
	}

	// Niet meer volgen.
	if _, body := env.post(`{"jsonrpc":"2.0","id":4,"method":"resources/unsubscribe","params":{"uri":"gitmx://status"}}`, session); !strings.Contains(body, `"result":{}`) {
		t.Errorf("unsubscribe = %s", body)
	}
	env.server.Notify("gitmx://status")
	if got := opened.updates(300 * time.Millisecond); len(got) != 0 {
		t.Errorf("melding na unsubscribe: %v", got)
	}
}

func TestSubscribeIsStrict(t *testing.T) {
	t.Parallel()

	env := newStreamEnv(t)
	session := env.initialize()

	for name, test := range map[string]struct{ params, session, want string }{
		"een resource die niet te volgen is": {`{"uri":"gitmx://branches"}`, session, "cannot be subscribed to"},
		"een template":                       {`{"uri":"gitmx://commit/abcd1234"}`, session, "cannot be subscribed to"},
		"een vreemde uri":                    {`{"uri":"file:///etc/passwd"}`, session, "cannot be subscribed to"},
		"zonder uri":                         {`{}`, session, "expected a uri"},
		"te lange uri":                       {`{"uri":"gitmx://` + strings.Repeat("a", 600) + `"}`, session, "expected a uri"},
		"zonder sessie":                      {`{"uri":"gitmx://status"}`, "", "needs a session"},
		"met een sessie die niet bestaat":    {`{"uri":"gitmx://status"}`, "00000000000000000000000000000000", "needs a session"},
	} {
		_, body := env.post(`{"jsonrpc":"2.0","id":5,"method":"resources/subscribe","params":`+test.params+`}`, test.session)
		if !strings.Contains(body, `"error"`) || !strings.Contains(body, test.want) {
			t.Errorf("%s: %s", name, body)
		}
	}

	if env.server.protocol.hub.subscribedTo(session, "gitmx://branches") {
		t.Error("een geweigerd abonnement is toch onthouden")
	}

	// Vaker abonneren op hetzelfde is geen fout en geeft geen dubbele melding.
	env.subscribe(session, "gitmx://status")
	env.subscribe(session, "gitmx://status")
	opened, _ := env.openStream(session, nil)
	if opened == nil {
		t.Fatal("geen stroom")
	}
	env.server.Notify("gitmx://status")
	if got := opened.updates(400 * time.Millisecond); len(got) != 1 {
		t.Errorf("tweemaal abonneren gaf %d meldingen: %v", len(got), got)
	}
}

func TestStreamRefusals(t *testing.T) {
	t.Parallel()

	env := newStreamEnv(t)
	session := env.initialize()

	for name, test := range map[string]struct {
		header map[string]string
		want   int
	}{
		"geen token":            {map[string]string{"Authorization": ""}, http.StatusUnauthorized},
		"verkeerd token":        {map[string]string{"Authorization": "Bearer " + NewToken()}, http.StatusUnauthorized},
		"een browser":           {map[string]string{"Origin": "https://example.invalid"}, http.StatusForbidden},
		"zonder Accept":         {map[string]string{"Accept": ""}, http.StatusNotAcceptable},
		"Accept die er niet is": {map[string]string{"Accept": "application/json"}, http.StatusNotAcceptable},
		"zonder sessie":         {map[string]string{"Mcp-Session-Id": ""}, http.StatusBadRequest},
		"onbekende sessie":      {map[string]string{"Mcp-Session-Id": "00000000000000000000000000000000"}, http.StatusNotFound},
		"onbekende versie":      {map[string]string{"Mcp-Protocol-Version": "1999-01-01"}, http.StatusBadRequest},
	} {
		if opened, got := env.openStream(session, test.header); opened != nil || got != test.want {
			t.Errorf("%s: status %d, verwacht %d", name, got, test.want)
		}
	}

	// Een andere host (tegen DNS-rebinding).
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, env.listener.URL+Path, nil)
	request.Host = "evil.example:" + strconv.Itoa(env.port)
	request.Header.Set("Accept", "text/event-stream")
	request.Header.Set("Authorization", "Bearer "+env.secret())
	request.Header.Set("Mcp-Session-Id", session)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Errorf("andere host: status %d", response.StatusCode)
	}

	// Andere methoden dan GET en POST.
	for _, method := range []string{http.MethodDelete, http.MethodPut, http.MethodPatch} {
		request, _ := http.NewRequestWithContext(context.Background(), method, env.listener.URL+Path, nil)
		request.Header.Set("Authorization", "Bearer "+env.secret())
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusMethodNotAllowed || response.Header.Get("Allow") != "GET, POST" {
			t.Errorf("%s: status %d, Allow %q", method, response.StatusCode, response.Header.Get("Allow"))
		}
	}

	if open := env.server.protocol.hub.streams(); open != 0 {
		t.Errorf("een geweigerde GET liet %d stroom open", open)
	}
}

func TestOnlyOneStreamPerSessionAndAtMostMaxStreams(t *testing.T) {
	t.Parallel()

	env := newStreamEnv(t)

	first := env.initialize()
	opened, _ := env.openStream(first, nil)
	if opened == nil {
		t.Fatal("de eerste stroom opende niet")
	}
	if again, status := env.openStream(first, nil); again != nil || status != http.StatusConflict {
		t.Errorf("een tweede stroom voor dezelfde sessie: %d, verwacht 409", status)
	}

	// Zoveel stromen als er mogen, en dan een 503.
	for range maxStreams - 1 {
		if next, status := env.openStream(env.initialize(), nil); next == nil {
			t.Fatalf("een stroom onder de grens werd geweigerd: %d", status)
		}
	}
	if over, status := env.openStream(env.initialize(), nil); over != nil || status != http.StatusServiceUnavailable {
		t.Errorf("een stroom boven de grens: %d, verwacht 503", status)
	}

	// Sluit een stroom, en er is weer plek: de server houdt niets vast van een client die weg is.
	opened.cancel()
	waitFor(t, "de grens weer onder maxStreams", 2*time.Second, func() bool { return env.server.protocol.hub.streams() < maxStreams })
	if next, status := env.openStream(env.initialize(), nil); next == nil {
		t.Errorf("na het sluiten van een stroom is er geen plek: %d", status)
	}
}

// De server heeft een ReadTimeout (een minuut) en een WriteTimeout (een kwartier) voor gewone verzoeken. Een stroom leeft langer dan beide:
// met de limieten van de echte server zou hij anders na een minuut stilletjes sterven, zonder dat een andere test dat ziet.
func TestStreamOutlivesTheServerTimeouts(t *testing.T) {
	t.Parallel()

	env := newStreamEnv(t)
	env.listener.Config.ReadTimeout = 300 * time.Millisecond
	env.listener.Config.WriteTimeout = 300 * time.Millisecond

	session := env.initialize()
	env.subscribe(session, "gitmx://status")
	opened, status := env.openStream(session, nil)
	if opened == nil {
		t.Fatalf("geen stroom: %d", status)
	}

	// Ruim langer dan beide limieten, met pings ertussen (elke 40 ms): de stroom moet er nog zijn.
	time.Sleep(1200 * time.Millisecond)

	env.server.Notify("gitmx://status")
	if got := opened.updates(500 * time.Millisecond); len(got) != 1 {
		t.Errorf("de stroom overleefde de limieten van de server niet: %v", got)
	}
}

func TestStreamSurvivesReconnecting(t *testing.T) {
	t.Parallel()

	env := newStreamEnv(t)
	session := env.initialize()
	env.subscribe(session, "gitmx://status")

	opened, _ := env.openStream(session, nil)
	if opened == nil {
		t.Fatal("geen stroom")
	}
	opened.cancel()
	waitFor(t, "de stroom is weg", 2*time.Second, func() bool { return env.server.protocol.hub.streams() == 0 })

	// Een melding zonder stroom gaat nergens heen: ze wacht niet op een volgende.
	env.server.Notify("gitmx://status")

	// Het abonnement bleef, dus een nieuwe stroom hoeft niet opnieuw te abonneren.
	again, status := env.openStream(session, nil)
	if again == nil {
		t.Fatalf("de nieuwe stroom opende niet: %d", status)
	}
	if got := again.updates(300 * time.Millisecond); len(got) != 0 {
		t.Errorf("een melding van vóór de stroom kwam toch: %v", got)
	}
	env.server.Notify("gitmx://status")
	if got := again.updates(400 * time.Millisecond); len(got) != 1 {
		t.Errorf("na heropenen: %v", got)
	}
}

func TestStreamEndsWhenTheTokenIsRenewed(t *testing.T) {
	t.Parallel()

	env := newStreamEnv(t)
	session := env.initialize()
	opened, _ := env.openStream(session, nil)
	if opened == nil {
		t.Fatal("geen stroom")
	}

	env.renewToken()

	// Elke pingEvery wordt het token vergeleken: een stroom die met het oude geopend is, gaat dicht.
	if !opened.ended(2 * time.Second) {
		t.Error("een stroom met een vernieuwd token bleef open")
	}
	waitFor(t, "de stroom is opgeruimd", 2*time.Second, func() bool { return env.server.protocol.hub.streams() == 0 })
}

// Het token kan vernieuwd worden tussen de controle van Authorization en het begin van de stroom. Die is met het oude
// geopend, en hoort dus ook dan dicht te gaan.
func TestStreamEndsWhenTheTokenIsRenewedWhileItOpens(t *testing.T) {
	t.Parallel()

	env := newStreamEnv(t)
	session := env.initialize()

	env.mu.Lock()
	env.renewAfterRead = true
	// openStream stuurt het token van nu mee; de server leest het één keer en dan is het vernieuwd.
	env.mu.Unlock()
	opened, _ := env.openStream(session, nil)
	if opened == nil {
		t.Fatal("geen stroom")
	}

	if !opened.ended(2 * time.Second) {
		t.Error("een stroom die met het oude token geopend is, bleef open")
	}
}

func TestStreamEndsWhenTheSessionIsEvicted(t *testing.T) {
	t.Parallel()

	env := newStreamEnv(t)
	oldest := env.initialize()
	env.subscribe(oldest, "gitmx://status")
	opened, _ := env.openStream(oldest, nil)
	if opened == nil {
		t.Fatal("geen stroom")
	}

	// Meer sessies dan het endpoint onthoudt: de oudste gaat eruit, en zijn stroom en abonnementen mee.
	for range maxSessions + 1 {
		env.initialize()
	}

	if !opened.ended(2 * time.Second) {
		t.Error("de stroom van een sessie die het endpoint vergat bleef open")
	}
	if env.server.protocol.hub.subscribedTo(oldest, "gitmx://status") {
		t.Error("de abonnementen van een vergeten sessie bleven")
	}
}

// --- Het register zelf.

func TestHub(t *testing.T) {
	t.Parallel()

	h := newHub()

	// Zonder stroom wordt er niets bewaard: een melding is geen wachtrij.
	h.subscribe("s", "gitmx://status")
	h.notify("gitmx://status")
	sub, err := h.attach("s")
	if err != nil {
		t.Fatal(err)
	}
	if got := h.take(sub); len(got) != 0 {
		t.Errorf("een melding van vóór de stroom wacht toch: %v", got)
	}

	h.subscribe("s", "gitmx://worktrees")
	h.notify("gitmx://worktrees")
	h.notify("gitmx://status")
	h.notify("gitmx://status")
	h.notify("gitmx://branches")
	if got := h.take(sub); len(got) != 2 || got[0] != "gitmx://status" || got[1] != "gitmx://worktrees" {
		t.Errorf("take = %v: op volgorde, zonder dubbele en zonder wat niet gevolgd wordt", got)
	}
	if got := h.take(sub); len(got) != 0 {
		t.Errorf("take wist niet: %v", got)
	}

	if _, err := h.attach("s"); err == nil {
		t.Error("een tweede stroom voor dezelfde sessie")
	}

	// Loslaten laat de abonnementen staan, maar een sessie zonder iets wordt vergeten.
	h.detach("s", sub)
	if !h.subscribedTo("s", "gitmx://status") || h.streams() != 0 {
		t.Error("detach hoort de abonnementen te laten staan")
	}
	h.unsubscribe("s", "gitmx://status")
	h.unsubscribe("s", "gitmx://worktrees")
	h.unsubscribe("nooit-geweest", "gitmx://status")
	if len(h.subscribers) != 0 {
		t.Errorf("een sessie zonder abonnementen of stroom blijft bewaard: %v", h.subscribers)
	}

	// drop sluit de stroom.
	h.subscribe("t", "gitmx://status")
	other, _ := h.attach("t")
	h.drop("t")
	select {
	case <-other.done:
	default:
		t.Error("drop sloot de stroom niet")
	}
	h.drop("t")
}

// De watcher en de agents melden hun veranderingen aan de abonnees, met het juiste onderscheid.
func TestEndpointNotifiesSubscribers(t *testing.T) {
	t.Parallel()

	endpoint := NewEndpoint(Options{Settings: settings.NewStore(filepath.Join(t.TempDir(), "s.json")), Dir: t.TempDir(), Token: NewToken()})
	h := endpoint.server.protocol.hub

	h.subscribe("s", "gitmx://status")
	h.subscribe("s", "gitmx://worktrees")
	sub, err := h.attach("s")
	if err != nil {
		t.Fatal(err)
	}

	endpoint.EventEmitted(events.NameWorktreeStatus)
	if got := h.take(sub); len(got) != 1 || got[0] != "gitmx://worktrees" {
		t.Errorf("een melding van een agent: %v", got)
	}

	endpoint.EventEmitted(events.NameRepositoryChanged)
	if got := h.take(sub); len(got) != 2 {
		t.Errorf("een verandering in de repository: %v", got)
	}

	// Een event dat voor abonnees niets verandert, meldt niets.
	endpoint.EventEmitted(events.NameMergeQueueChanged)
	endpoint.EventEmitted(events.NameSyncProgress)
	if got := h.take(sub); len(got) != 0 {
		t.Errorf("een event zonder melding: %v", got)
	}
}

// Elke resource die een event meldt, is er een waar een client op kan abonneren: anders gaat de melding naar niemand.
func TestEventResourcesAreSubscribable(t *testing.T) {
	t.Parallel()

	for name, resources := range eventResources {
		if len(resources) == 0 {
			t.Errorf("%s meldt geen resource", name)
		}

		for _, uri := range resources {
			if !slices.Contains(subscribable, uri) {
				t.Errorf("%s meldt %s, waar een client niet op kan abonneren", name, uri)
			}
		}
	}
}

// Een abonnement komt in de activiteit, zonder meer dan de uri.
func TestSubscriptionIsRecordedInTheActivity(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	var recorded []CallInfo
	protocol := NewProtocol(r.tools, "test", func(info CallInfo) { recorded = append(recorded, info) })

	reply := protocol.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"clientInfo":{"name":"claude-code"}}}`), "")
	session := reply.Session
	if session == "" {
		t.Fatal("geen sessie")
	}

	for _, method := range []string{"resources/subscribe", "resources/unsubscribe"} {
		reply := protocol.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":2,"method":"`+method+`","params":{"uri":"gitmx://status"}}`), session)
		if !strings.Contains(string(reply.Body), `"result":{}`) {
			t.Fatalf("%s = %s", method, reply.Body)
		}
	}

	if len(recorded) != 2 || recorded[0].Tool != "resources/subscribe gitmx://status" || recorded[1].Tool != "resources/unsubscribe gitmx://status" || recorded[0].Client != "claude-code" {
		t.Errorf("activiteit = %+v", recorded)
	}
}

// De tabel in docs/events.md die zegt welk event welke resource meldt, komt uit eventResources.
// Bijwerken: wails3 task docs:events
func TestEventResourcesTable(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, len(eventResources))
	for name := range eventResources {
		names = append(names, name)
	}

	sort.Strings(names)

	var table strings.Builder

	table.WriteString("| Event | Melding voor abonnees op |\n|---|---|\n")

	for _, name := range names {
		table.WriteString("| `" + name + "` | `" + strings.Join(eventResources[name], "`, `") + "` |\n")
	}

	table.WriteString("| alle andere | niets |\n")

	doctable.Check(t, "../../docs/events.md", "mcp", table.String(), "wails3 task docs:events")
}
