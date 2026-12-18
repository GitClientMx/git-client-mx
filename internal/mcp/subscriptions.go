package mcp

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Abonneren op resources: een client die `gitmx://status` of `gitmx://worktrees` volgt, hoort het als die veranderen, in plaats van
// `get_status` te blijven aanroepen. Dat is het enige waar dit endpoint een lange verbinding voor opent: een GET met
// `Accept: text/event-stream`, de stroom voor meldingen van de server (Streamable HTTP, 2025-06-18).
//
// Besluiten:
//   - Een melding zegt alleen DAT iets veranderde (`notifications/resources/updated` met de uri), nooit wat: de client leest de resource
//     opnieuw, met dezelfde controles en dezelfde afkap als altijd. Er zit dus geen gegeven in de stroom dat niet ook in een tool zit.
//   - Alleen `gitmx://status` en `gitmx://worktrees`. Die veranderen door de watcher van de app en de meldingen van agents; de andere
//     resources (een commit, het log) veranderen niet vanzelf, of zo vaak dat een melding niets waard is (`gitmx://state` wisselt met elke klik).
//   - Een stroom per sessie, en hooguit maxStreams tegelijk. Een tweede GET voor dezelfde sessie is een 409, geen tweede stroom: het
//     protocol wil elk bericht op één stroom.
//   - Geen herhaling na een verbroken verbinding (geen event-id's, geen Last-Event-ID): een melding is "kijk opnieuw", en de client weet
//     dat hij na het heropenen van de stroom opnieuw moet lezen. Wat gemist is tijdens de onderbreking, haalt die ene read in.
//   - Meldingen worden samengevoegd: wat binnen streamCoalesce komt, is één bericht per uri. Een watcher die tien keer afgaat, geeft één
//     melding, geen tien.
//   - Dezelfde controles als de POST (host, origin, token), en de stroom stopt als het token vernieuwd wordt: een stroom die met het
//     oude token geopend is, mag niet blijven leven.
//   - Lukt een schrijfactie niet binnen streamWriteTimeout, dan gaat de stroom dicht: een client die niet meer leest, houdt niets vast.
//   - Over dezelfde stroom gaat ook `notifications/tools/list_changed`: de lijst met tools verandert als de gebruiker een groep acties aan- of
//     uitzet (tools/list laat alleen de acties zien van groepen die aan staan). Die melding is voor elke sessie met een stroom, ook zonder
//     abonnement: er valt niets op te abonneren, en een client die de lijst niet opnieuw leest, werkt met een verouderde. Ze wordt net zo
//     samengevoegd als de rest.

const (
	// maxStreams: zoveel stromen tegelijk, voor alle clients samen. Er zijn hooguit maxSessions clients, en een mens heeft er een paar.
	maxStreams = 8
	// streamPingEvery: zo vaak een commentaarregel, zodat een tussenliggende proxy of de client de verbinding niet als dood ziet; en zo vaak
	// wordt gekeken of het token nog hetzelfde is.
	streamPingEvery = 20 * time.Second
	// streamCoalesce: meldingen die binnen deze tijd na de eerste komen, gaan samen in één bericht.
	streamCoalesce = 400 * time.Millisecond
	// streamWriteTimeout: zo lang mag één schrijfactie op de stroom duren. De WriteTimeout van de server (15 minuten) geldt voor het hele
	// antwoord en is voor een stroom te kort; dit is per bericht.
	streamWriteTimeout = 10 * time.Second
)

// De resources waar je op kunt abonneren.
const (
	resourceStatus    = "gitmx://status"
	resourceWorktrees = "gitmx://worktrees"
)

// subscribable zijn de resources waar je op kunt abonneren.
var subscribable = []string{resourceStatus, resourceWorktrees}

var (
	errStreamOpen      = errors.New("a stream is already open for this session")
	errTooManyStreams  = errors.New("too many open streams")
	errNoSession       = errors.New("subscribing needs a session: send initialize first, and the Mcp-Session-Id it returned with this request")
	errNotSubscribable = errors.New("that resource cannot be subscribed to: subscribe to gitmx://status or gitmx://worktrees")
)

// subscriber is wat het endpoint van één sessie onthoudt: waarop hij abonneerde, wat er nog te melden is, en of er een stroom is.
type subscriber struct {
	subscribed map[string]bool
	pending    map[string]bool
	// toolsChanged: de lijst met tools is veranderd sinds de laatste melding.
	toolsChanged bool
	// tools: de stroom wil horen dat de lijst met tools veranderde. Altijd bij de GET-stroom; bij subscriptions/listen alleen als de
	// client om toolsListChanged vroeg.
	tools bool
	// wake maakt de stroom wakker; een melding bij een volle wake is al onderweg.
	wake chan struct{}
	// done gaat dicht als de sessie weggaat (een nieuwe sessie schoof haar weg).
	done chan struct{}
	open bool
}

// hub houdt de abonnementen van alle sessies bij en geeft meldingen door aan wie een stroom heeft.
type hub struct {
	mu          sync.Mutex
	subscribers map[string]*subscriber
}

func newHub() *hub {
	return &hub{subscribers: map[string]*subscriber{}}
}

// entry geeft het register van een sessie, of maakt het. h.mu moet vastgehouden worden.
func (h *hub) entry(session string) *subscriber {
	sub, ok := h.subscribers[session]
	if !ok {
		sub = &subscriber{subscribed: map[string]bool{}, pending: map[string]bool{}, wake: make(chan struct{}, 1), done: make(chan struct{})}
		h.subscribers[session] = sub
	}

	return sub
}

// subscribe voegt uri toe aan de abonnementen van de sessie; vaker abonneren op dezelfde uri doet niets.
func (h *hub) subscribe(session, uri string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.entry(session).subscribed[uri] = true
}

// unsubscribe haalt uri weg; een uri waar de sessie niet op abonneerde, is geen fout.
func (h *hub) unsubscribe(session, uri string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	sub, ok := h.subscribers[session]
	if !ok {
		return
	}
	delete(sub.subscribed, uri)
	delete(sub.pending, uri)
	h.forgetIfEmpty(session, sub)
}

// forgetIfEmpty ruimt de sessie op als er niets aan hangt. h.mu moet vastgehouden worden.
func (h *hub) forgetIfEmpty(session string, sub *subscriber) {
	if !sub.open && len(sub.subscribed) == 0 {
		delete(h.subscribers, session)
	}
}

// notify zegt tegen elke sessie met een stroom en een abonnement op uri dat die veranderd is.
func (h *hub) notify(uri string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, sub := range h.subscribers {
		if !sub.open || !sub.subscribed[uri] {
			continue
		}

		sub.pending[uri] = true
		select {
		case sub.wake <- struct{}{}:
		default:
		}
	}
}

// notifyToolsChanged zegt tegen elke sessie met een stroom dat de lijst met tools veranderd is.
func (h *hub) notifyToolsChanged() {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, sub := range h.subscribers {
		if !sub.open || !sub.tools {
			continue
		}

		sub.toolsChanged = true
		select {
		case sub.wake <- struct{}{}:
		default:
		}
	}
}

// takeToolsChanged zegt of de lijst met tools veranderde sinds de vorige keer, en wist dat.
func (h *hub) takeToolsChanged(sub *subscriber) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	changed := sub.toolsChanged
	sub.toolsChanged = false

	return changed
}

// attach koppelt een stroom aan de sessie. Er is er hooguit een per sessie en hooguit maxStreams in totaal.
func (h *hub) attach(session string) (*subscriber, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	open := 0
	for _, sub := range h.subscribers {
		if sub.open {
			open++
		}
	}
	if sub, ok := h.subscribers[session]; ok && sub.open {
		return nil, errStreamOpen
	}
	if open >= maxStreams {
		return nil, errTooManyStreams
	}

	sub := h.entry(session)
	sub.open, sub.tools = true, true

	return sub, nil
}

// attachListen opent een stroom voor subscriptions/listen (2026-07-28), zonder sessie: een eigen sleutel, met de abonnementen erbij.
func (h *hub) attachListen(uris []string, tools bool) (string, *subscriber, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	open := 0
	for _, sub := range h.subscribers {
		if sub.open {
			open++
		}
	}
	if open >= maxStreams {
		return "", nil, errTooManyStreams
	}

	key := "listen-" + randomHex(8)
	sub := h.entry(key)
	sub.open, sub.tools = true, tools
	for _, uri := range uris {
		sub.subscribed[uri] = true
	}

	return key, sub, nil
}

// detach laat de stroom los; de abonnementen blijven, zodat de client een nieuwe stroom kan openen zonder opnieuw te abonneren.
func (h *hub) detach(session string, sub *subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()

	sub.open = false
	sub.pending = map[string]bool{}
	sub.toolsChanged = false
	h.forgetIfEmpty(session, sub)
}

// take geeft wat er te melden is, op volgorde van de uri's, en wist het.
func (h *hub) take(sub *subscriber) []string {
	h.mu.Lock()
	defer h.mu.Unlock()

	uris := make([]string, 0, len(sub.pending))
	for uri := range sub.pending {
		uris = append(uris, uri)
	}
	slices.Sort(uris)
	sub.pending = map[string]bool{}

	return uris
}

// drop beëindigt de sessie: de stroom gaat dicht en de abonnementen verdwijnen.
func (h *hub) drop(session string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if sub, ok := h.subscribers[session]; ok {
		close(sub.done)
		delete(h.subscribers, session)
	}
}

// streams is het aantal open stromen.
func (h *hub) streams() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	open := 0
	for _, sub := range h.subscribers {
		if sub.open {
			open++
		}
	}

	return open
}

// subscribedTo zegt of de sessie op uri abonneerde.
func (h *hub) subscribedTo(session, uri string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	sub, ok := h.subscribers[session]

	return ok && sub.subscribed[uri]
}

// --- resources/subscribe en resources/unsubscribe ---

// subscription beantwoordt resources/subscribe (subscribe waar) en resources/unsubscribe. Het komt in de activiteit als
// "resources/subscribe <uri>", zoals resources/read.
func (p *Protocol) subscription(id, params json.RawMessage, sessionID, client string, subscribe bool) []byte {
	started := p.now()

	var given struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(params, &given); err != nil || given.URI == "" || len(given.URI) > maxResourceURI {
		return errorBody(id, codeInvalidParams, "Invalid params: expected a uri.")
	}

	method := "resources/unsubscribe "
	if subscribe {
		method = "resources/subscribe "
	}

	switch {
	case !p.Known(sessionID):
		return errorBody(id, codeInvalidParams, errNoSession.Error())
	case !slices.Contains(subscribable, given.URI) || !p.resourceAvailable(given.URI):
		return errorBody(id, codeInvalidParams, errNotSubscribable.Error())
	}

	if subscribe {
		p.hub.subscribe(sessionID, given.URI)
	} else {
		p.hub.unsubscribe(sessionID, given.URI)
	}
	if p.onCall != nil {
		p.onCall(CallInfo{Tool: method + given.URI, Client: client, Took: p.now().Sub(started)})
	}

	return resultBody(id, map[string]any{})
}

// resourceAvailable zegt of de resource met deze uri er is: de tool waar hij op leunt bestaat.
func (p *Protocol) resourceAvailable(uri string) bool {
	for _, item := range resources {
		if item.URI == uri {
			return item.available(p.tools)
		}
	}

	return false
}

// Known zegt of dit een sessie is die dit endpoint uitgaf en nog kent.
func (p *Protocol) Known(id string) bool {
	if id == "" {
		return false
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	_, ok := p.sessions[id]

	return ok
}

// Notify meldt aan elke client met een stroom en een abonnement dat uri veranderd is.
func (p *Protocol) Notify(uri string) {
	p.hub.notify(uri)
}

// --- De stroom ---

// Notify meldt dat uri veranderd is; zie Protocol.Notify.
func (s *Server) Notify(uri string) {
	s.protocol.Notify(uri)
}

// acceptsEventStream zegt of de client een stroom van gebeurtenissen wil: Accept noemt text/event-stream.
func acceptsEventStream(accept string) bool {
	for _, part := range strings.Split(accept, ",") {
		if media, _, err := mime.ParseMediaType(strings.TrimSpace(part)); err == nil && media == "text/event-stream" {
			return true
		}
	}

	return false
}

// serveStream is de GET: de stroom voor meldingen van de server. De controles van Check zijn al gedaan, met secret: het
// token waarmee de stroom geopend is. Wordt dat vernieuwd, dan gaat de stroom dicht.
func (s *Server) serveStream(w http.ResponseWriter, r *http.Request, secret string) {
	session := r.Header.Get("Mcp-Session-Id")

	switch {
	case !acceptsEventStream(r.Header.Get("Accept")):
		w.WriteHeader(http.StatusNotAcceptable)

		return
	case session == "":
		w.WriteHeader(http.StatusBadRequest)

		return
	case !s.protocol.Known(session):
		// Een sessie die dit endpoint niet (meer) kent, zoals na een herstart van de app: 404, en de client begint opnieuw met initialize.
		w.WriteHeader(http.StatusNotFound)

		return
	}

	sub, err := s.protocol.hub.attach(session)
	switch {
	case errors.Is(err, errStreamOpen):
		w.WriteHeader(http.StatusConflict)

		return
	case err != nil:
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusServiceUnavailable)

		return
	}
	defer s.protocol.hub.detach(session, sub)

	s.pump(w, r, secret, sub, streamFrames{
		intro:   ": connected\n\n",
		tools:   func() []byte { return toolsChanged },
		updated: updated,
	})
}

// streamFrames zijn de berichten van een stroom: wat er als eerste gaat, de meldingen, en wat er als laatste gaat als de server de
// stroom sluit (2026-07-28: het resultaat van subscriptions/listen); closing mag nil zijn.
type streamFrames struct {
	intro   string
	tools   func() []byte
	updated func(uri string) []byte
	closing []byte
}

// pump houdt een stroom open: pings, en de meldingen voor sub, samengevoegd per streamCoalesce. Hij stopt als de client weggaat, de
// sessie verdwijnt of het token vernieuwd wordt.
func (s *Server) pump(w http.ResponseWriter, r *http.Request, secret string, sub *subscriber, frames streamFrames) {
	controller := http.NewResponseController(w)
	write := func(text string) bool {
		// De WriteTimeout van de server geldt voor het hele antwoord; per bericht een eigen limiet vervangt hem.
		_ = controller.SetWriteDeadline(time.Now().Add(streamWriteTimeout))
		if _, err := io.WriteString(w, text); err != nil {
			return false
		}

		return controller.Flush() == nil
	}
	message := func(data []byte) bool { return write("event: message\ndata: " + string(data) + "\n\n") }
	closing := func() {
		if frames.closing != nil {
			message(frames.closing)
		}
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if !write(frames.intro) {
		return
	}

	ping := time.NewTicker(s.pingEvery)
	defer ping.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-sub.done:
			closing()

			return
		case <-ping.C:
			if s.currentSecret() != secret {
				closing()

				return
			}
			if !write(": ping\n\n") {
				return
			}
		case <-sub.wake:
			// Even wachten, zodat een reeks meldingen één bericht wordt.
			wait := time.NewTimer(s.coalesce)
			select {
			case <-wait.C:
			case <-r.Context().Done():
				wait.Stop()

				return
			case <-sub.done:
				wait.Stop()
				closing()

				return
			}

			if s.protocol.hub.takeToolsChanged(sub) && !message(frames.tools()) {
				return
			}
			for _, uri := range s.protocol.hub.take(sub) {
				if !message(frames.updated(uri)) {
					return
				}
			}
		}
	}
}

// toolsChanged is het bericht dat de lijst met tools veranderd is: de client leest tools/list opnieuw.
var toolsChanged = encode(map[string]any{"jsonrpc": "2.0", "method": "notifications/tools/list_changed"})

// ToolsChanged meldt aan elke client met een stroom dat de lijst met tools veranderd is.
func (p *Protocol) ToolsChanged() {
	p.hub.notifyToolsChanged()
}

// ToolsChanged meldt dat de lijst met tools veranderd is; zie Protocol.ToolsChanged.
func (s *Server) ToolsChanged() {
	s.protocol.ToolsChanged()
}

// updated is het bericht dat een resource veranderd is.
func updated(uri string) []byte {
	return encode(map[string]any{"jsonrpc": "2.0", "method": "notifications/resources/updated", "params": map[string]any{"uri": uri}})
}
