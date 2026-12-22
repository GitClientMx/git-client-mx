package devtools

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// Stappen voor de foto (102). Alles wat de gebruiker intypte gaat als gegeven mee: selectors als
// argument van een vaste functie, een waarde via Input.insertText. Niets wordt in broncode geplakt. De
// pagina mag de herkomst waar hij begon niet verlaten: een navigatie daarbuiten wordt afgebroken.

// De soorten stappen.
const (
	Goto  = "goto"
	Click = "click"
	Fill  = "fill"
	Wait  = "wait"
)

// Step is één stap: Target is een pad (Goto) of een CSS-selector, Value wat Fill intypt.
type Step struct {
	Action string
	Target string
	Value  string
}

// Plan is wat er voor een foto gebeurt.
type Plan struct {
	// Page is het adres om eerst te openen; leeg is de pagina die het venster al toont.
	Page  string
	Steps []Step
	// Settle is de rust tussen de laatste stap en de foto.
	Settle time.Duration
}

const (
	// stepTimeout is hoe lang een stap op zijn element of pagina wacht.
	stepTimeout = 10 * time.Second
	stepPoll    = 100 * time.Millisecond
	// afterAction is de rust na een klik of navigatie, zodat de pagina eraan kan beginnen.
	afterAction = 500 * time.Millisecond
	// De maten van de onzichtbare browser, dezelfde als bij een foto zonder stappen.
	width, height = 1280, 800
)

// act is de enige code die in de pagina draait. Hij begint met de herkomst: op een andere pagina doet
// hij niets. Een klik opent geen nieuw venster, anders ontsnapt de navigatie aan de controle.
const act = `function (action, selector, origin) {
  if (location.protocol + '//' + location.host !== origin) { return 'origin'; }
  if (action === 'loaded') { return document.readyState === 'complete' ? 'ok' : 'loading'; }
  const element = document.querySelector(selector);
  if (!element || element.getClientRects().length === 0) { return 'missing'; }
  if (action === 'click') {
    window.open = () => null;
    const opener = element.closest('a, area, form') || element.form;
    if (opener) { opener.target = '_self'; }
    element.removeAttribute('formtarget');
    element.click();
  }
  if (action === 'fill') {
    if (!(element instanceof HTMLInputElement || element instanceof HTMLTextAreaElement) || element.disabled || element.readOnly) { return 'field'; }
    element.focus();
    element.select();
    if (document.activeElement !== element) { return 'field'; }
  }
  return 'ok';
}`

// Drive voert plan uit in het venster van de app op port en maakt dan een PNG.
func Drive(ctx context.Context, port int, plan Plan) ([]byte, error) {
	page, err := window(ctx, port)
	if err != nil {
		return nil, err
	}

	return drive(ctx, page, plan, false)
}

// DriveBlank is Drive voor een net gestarte onzichtbare browser met een lege pagina op port.
func DriveBlank(ctx context.Context, port int, plan Plan) ([]byte, error) {
	page, err := find(ctx, port, func(string) bool { return true })
	if err != nil {
		return nil, err
	}

	return drive(ctx, page, plan, true)
}

// originOf is de herkomst van address zoals location.protocol + '//' + location.host hem geeft.
func originOf(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	scheme, host := strings.ToLower(u.Scheme), strings.ToLower(u.Host)
	switch scheme {
	case "http":
		host = strings.TrimSuffix(host, ":80")
	case "https":
		host = strings.TrimSuffix(host, ":443")
	}

	return scheme + "://" + host
}

// local is of address van de app op deze computer is. Stappen vullen testgegevens in: die gaan niet
// naar een server elders.
func local(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		host := strings.ToLower(u.Hostname())
		ip := net.ParseIP(host)

		return host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".test") ||
			(ip != nil && ip.IsLoopback())
	case "", "data", "blob", "about", "javascript", "chrome", "devtools":
		return false
	default:
		// Een eigen schema van een desktop-app, zoals file:// of app://.
		return true
	}
}

type message struct {
	ID     int             `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// session is een verbinding met één pagina. Eén goroutine leest, zodat een navigatie die op ons
// antwoord wacht ook doorgaat terwijl er niets gevraagd wordt.
type session struct {
	connection *websocket.Conn
	done       chan struct{}
	// events krijgt de meldingen van de overlay (Pick); nil laat ze vallen. Alleen die: na DOM.enable komen er veel
	// meldingen over de DOM, die het kanaal anders vullen.
	events chan message

	mu      sync.Mutex
	next    int
	waiting map[int]chan message
	// frame is het hoofdframe, origin de herkomst die het niet mag verlaten, blocked waar het toch
	// heen wilde.
	frame, origin, blocked string
}

func (s *session) read(ctx context.Context) {
	defer close(s.done)

	for {
		var got message
		if err := wsjson.Read(ctx, s.connection, &got); err != nil {
			return
		}
		if got.Method == "Fetch.requestPaused" {
			s.paused(ctx, got.Params)

			continue
		}
		if got.Method != "" {
			if s.events != nil && strings.HasPrefix(got.Method, "Overlay.") {
				select {
				case s.events <- got:
				default:
				}
			}

			continue
		}

		s.mu.Lock()
		reply := s.waiting[got.ID]
		delete(s.waiting, got.ID)
		s.mu.Unlock()
		if reply != nil {
			reply <- got
		}
	}
}

// paused laat een navigatie door, of breekt haar af als het hoofdframe zijn herkomst wil verlaten.
func (s *session) paused(ctx context.Context, params json.RawMessage) {
	var request struct {
		RequestID string `json:"requestId"`
		FrameID   string `json:"frameId"`
		Request   struct {
			URL string `json:"url"`
		} `json:"request"`
	}
	if json.Unmarshal(params, &request) != nil {
		return
	}

	method, answer := "Fetch.continueRequest", map[string]any{"requestId": request.RequestID}
	s.mu.Lock()
	to := originOf(request.Request.URL)
	leaving := request.FrameID == s.frame && to != s.origin
	s.mu.Unlock()
	if leaving {
		method, answer["errorReason"] = "Fetch.failRequest", "Aborted"
	}

	// Lukt dit niet, dan blijft de navigatie staan en loopt de stap vast.
	if _, err := s.send(ctx, method, answer); err != nil {
		return
	}
	// Pas nu melden: wie de fout ziet, sluit de verbinding, en zonder afbreken gaat de navigatie dan door.
	if leaving {
		s.mu.Lock()
		s.blocked = to
		s.mu.Unlock()
	}
}

// send stuurt een opdracht en geeft het kanaal waarop het antwoord komt.
func (s *session) send(ctx context.Context, method string, params map[string]any) (<-chan message, error) {
	reply := make(chan message, 1)
	s.mu.Lock()
	s.next++
	id := s.next
	s.waiting[id] = reply
	s.mu.Unlock()

	return reply, wsjson.Write(ctx, s.connection, map[string]any{"id": id, "method": method, "params": params})
}

// call stuurt een opdracht en leest het antwoord in result (nil: niet nodig).
func (s *session) call(ctx context.Context, method string, params map[string]any, result any) error {
	reply, err := s.send(ctx, method, params)
	if err != nil {
		return err
	}
	select {
	case got := <-reply:
		if got.Error != nil {
			return errors.New(got.Error.Message)
		}
		if result == nil {
			return nil
		}

		return json.Unmarshal(got.Result, result)
	case <-s.done:
		return errors.New("the page closed the debug connection")
	case <-ctx.Done():
		return ctx.Err()
	}
}

// errSelector is een selector die geen CSS is.
var errSelector = errors.New("not a valid CSS selector")

// run voert act uit in de pagina, met de waarden als argumenten.
func (s *session) run(ctx context.Context, action, selector string) (string, error) {
	var global struct {
		Result struct {
			ObjectID string `json:"objectId"`
		} `json:"result"`
	}
	if err := s.call(ctx, "Runtime.evaluate", map[string]any{"expression": "globalThis"}, &global); err != nil {
		return "", err
	}

	var out struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
		Exception *struct{} `json:"exceptionDetails"`
	}
	err := s.call(ctx, "Runtime.callFunctionOn", map[string]any{
		"objectId": global.Result.ObjectID, "functionDeclaration": act, "returnByValue": true,
		"arguments": []map[string]any{{"value": action}, {"value": selector}, {"value": s.origin}},
	}, &out)
	if err == nil && out.Exception != nil {
		err = errSelector
	}

	return out.Result.Value, err
}

// until herhaalt run tot het lukt. Een fout van tijdens een navigatie telt niet.
func (s *session) until(ctx context.Context, action, selector string) error {
	deadline := time.Now().Add(stepTimeout)
	for {
		state, err := s.run(ctx, action, selector)
		if left := s.left(); left != nil {
			return left
		}
		switch {
		case errors.Is(err, errSelector) || ctx.Err() != nil:
			return err
		case err == nil && state == "ok":
			return nil
		}
		if time.Now().After(deadline) {
			switch state {
			case "origin":
				return fmt.Errorf("the page is no longer on %s", s.origin)
			case "field":
				return errors.New("that element is not a text field that can be filled in")
			case "loading":
				return errors.New("the page did not finish loading")
			}

			return fmt.Errorf("nothing visible matches within %s", stepTimeout)
		}
		if err := pause(ctx, stepPoll); err != nil {
			return err
		}
	}
}

// left is de fout als de pagina haar herkomst wilde verlaten.
func (s *session) left() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.blocked == "" {
		return nil
	}

	return fmt.Errorf("blocked: the page tried to go to %s; steps stay on %s", s.blocked, s.origin)
}

func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// open gaat naar address en wacht tot de pagina geladen is.
func (s *session) open(ctx context.Context, address string) error {
	var result struct {
		ErrorText string `json:"errorText"`
	}
	if err := s.call(ctx, "Page.navigate", map[string]any{"url": address}, &result); err != nil {
		return err
	}
	if left := s.left(); left != nil {
		return left
	}
	if result.ErrorText != "" {
		return errors.New(result.ErrorText)
	}
	if err := pause(ctx, afterAction); err != nil {
		return err
	}

	return s.until(ctx, "loaded", "")
}

func (s *session) step(ctx context.Context, step Step) error {
	switch step.Action {
	case Goto:
		if !strings.HasPrefix(step.Target, "/") || strings.HasPrefix(step.Target, "//") || !strings.HasPrefix(s.origin, "http") {
			return errors.New("go to needs a path on a web address")
		}

		return s.open(ctx, s.origin+step.Target)
	case Wait:
		return s.until(ctx, Wait, step.Target)
	case Click:
		if err := s.until(ctx, Click, step.Target); err != nil {
			return err
		}

		return pause(ctx, afterAction)
	case Fill:
		if err := s.until(ctx, Fill, step.Target); err != nil {
			return err
		}

		return s.call(ctx, "Input.insertText", map[string]any{"text": step.Value}, nil)
	default:
		return errors.New("not a known step")
	}
}

func drive(ctx context.Context, page target, plan Plan, blank bool) ([]byte, error) {
	start := plan.Page
	if start == "" {
		start = page.URL
	}
	if !local(start) {
		return nil, fmt.Errorf("steps only run on an app on this computer (localhost, 127.0.0.1 or a .test name), not on %s", originOf(start))
	}

	ctx, cancel := context.WithTimeout(ctx, time.Minute+plan.Settle)
	defer cancel()

	connection, hangUp, err := dial(ctx, page)
	if err != nil {
		return nil, err
	}
	defer hangUp()

	s := &session{connection: connection, done: make(chan struct{}), waiting: map[int]chan message{}, origin: originOf(start)}
	go s.read(ctx)

	if err := s.guard(ctx, blank); err != nil {
		return nil, err
	}
	if plan.Page != "" {
		if err := s.open(ctx, plan.Page); err != nil {
			return nil, fmt.Errorf("opening the page: %w", err)
		}
	}
	for i, step := range plan.Steps {
		if err := s.step(ctx, step); err != nil {
			// Met de soort en het doel, nooit met de ingevulde waarde.
			return nil, fmt.Errorf("step %d (%s %s): %w", i+1, step.Action, step.Target, err)
		}
	}
	if err := pause(ctx, plan.Settle); err != nil {
		return nil, err
	}
	if err := s.until(ctx, "loaded", ""); err != nil {
		return nil, fmt.Errorf("after the steps: %w", err)
	}

	var shot struct {
		Data string `json:"data"`
	}
	if err := s.call(ctx, "Page.captureScreenshot", map[string]any{"format": "png"}, &shot); err != nil {
		return nil, err
	}

	return base64.StdEncoding.DecodeString(shot.Data)
}

// guard zet de bewaking van de herkomst aan, voor er iets op de pagina gebeurt.
func (s *session) guard(ctx context.Context, blank bool) error {
	var tree struct {
		FrameTree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	if err := s.call(ctx, "Page.getFrameTree", nil, &tree); err != nil {
		return err
	}
	s.mu.Lock()
	s.frame = tree.FrameTree.Frame.ID
	s.mu.Unlock()

	patterns := []map[string]any{{"urlPattern": "*", "resourceType": "Document"}}
	if err := s.call(ctx, "Fetch.enable", map[string]any{"patterns": patterns}, nil); err != nil {
		return err
	}
	if !blank {
		return nil
	}
	size := map[string]any{"width": width, "height": height, "deviceScaleFactor": 1, "mobile": false}

	return s.call(ctx, "Emulation.setDeviceMetricsOverride", size, nil)
}
