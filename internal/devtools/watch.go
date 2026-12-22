package devtools

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket/wsjson"
)

// Meekijken met een draaiende app (roadmap 117): fouten in de console, onafgevangen exceptions en mislukte verzoeken van
// de pagina, zolang de app draait. De app wordt niets gevraagd behalve deze meldingen aan te zetten; er draait geen code in
// de pagina.

// De soorten meldingen.
const (
	// Console: console.error, een onafgevangen exception of een foutmelding van de browser zelf.
	Console = "console"
	// Network: een verzoek dat mislukte, of een antwoord met een status van 400 of hoger.
	Network = "network"
)

// Event is een fout uit de pagina.
type Event struct {
	Kind    string
	Message string
	// Where is de plek: een bestand of adres met regel, of het adres van het verzoek.
	Where string
}

const (
	// rewatch is de pauze voor er opnieuw gekoppeld wordt aan een venster dat wegging, zoals bij een herstart.
	rewatch = 2 * time.Second
	// maxRequests is hoeveel lopende verzoeken een watcher onthoudt voor de methode bij een antwoord.
	maxRequests = 2000
)

// Watch kijkt mee met het venster van de app op port tot ctx stopt, en geeft elke fout aan report. Gaat het venster weg,
// zoals bij een herstart van de app, dan koppelt Watch opnieuw zodra er weer een is.
func Watch(ctx context.Context, port int, report func(Event)) {
	for ctx.Err() == nil {
		if page, err := window(ctx, port); err == nil {
			// Een verbroken verbinding is hier gewoon het eind van een ronde: het venster ging weg.
			if err := follow(ctx, page, "", report); err != nil {
				slog.Debug("devtools watch", "port", port, "error", err)
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(rewatch):
		}
	}
}

// WatchBlank opent address in een net gestarte onzichtbare browser met een lege pagina op port, en kijkt mee tot ctx stopt.
// Alleen een adres op deze computer.
func WatchBlank(ctx context.Context, port int, address string, report func(Event)) error {
	web := strings.HasPrefix(address, "http://") || strings.HasPrefix(address, "https://")
	if !web || !local(address) {
		return fmt.Errorf("only an app on this computer can be watched (localhost, 127.0.0.1 or a .test name), not %s", originOf(address))
	}
	page, err := find(ctx, port, func(string) bool { return true })
	if err != nil {
		return err
	}

	return follow(ctx, page, address, report)
}

// follow verbindt met page, zet de meldingen aan, opent open als dat er is, en geeft fouten door tot de verbinding sluit.
func follow(ctx context.Context, page target, open string, report func(Event)) error {
	connection, hangUp, err := dial(ctx, page)
	if err != nil {
		return err
	}
	defer hangUp()

	calls := []string{"Runtime.enable", "Log.enable", "Network.enable"}
	for i, method := range calls {
		if err := wsjson.Write(ctx, connection, map[string]any{"id": i + 1, "method": method}); err != nil {
			return err
		}
	}
	if open != "" {
		if err := wsjson.Write(ctx, connection, map[string]any{"id": len(calls) + 1, "method": "Page.navigate", "params": map[string]any{"url": open}}); err != nil {
			return err
		}
	}

	requests := map[string]string{}
	for {
		var got message
		if err := wsjson.Read(ctx, connection, &got); err != nil {
			return err
		}
		if got.Method == "" {
			continue
		}
		if event, ok := eventOf(got.Method, got.Params, requests); ok {
			report(event)
		}
	}
}

// eventOf maakt van een melding van de pagina een Event, als het een fout is. requests onthoudt per verzoek de methode en
// het adres, voor een antwoord of mislukking later.
func eventOf(method string, params json.RawMessage, requests map[string]string) (Event, bool) {
	switch method {
	case "Runtime.consoleAPICalled":
		return consoleCall(params)
	case "Runtime.exceptionThrown":
		return exception(params)
	case "Log.entryAdded":
		return logEntry(params)
	case "Network.requestWillBeSent":
		var sent struct {
			RequestID string `json:"requestId"`
			Request   struct {
				Method string `json:"method"`
				URL    string `json:"url"`
			} `json:"request"`
		}
		if json.Unmarshal(params, &sent) == nil && len(requests) < maxRequests {
			requests[sent.RequestID] = sent.Request.Method + " " + sent.Request.URL
		}
	case "Network.responseReceived":
		var received struct {
			RequestID string `json:"requestId"`
			Response  struct {
				URL        string `json:"url"`
				Status     int    `json:"status"`
				StatusText string `json:"statusText"`
			} `json:"response"`
		}
		if json.Unmarshal(params, &received) != nil || received.Response.Status < 400 {
			return Event{}, false
		}
		request := requestOf(requests, received.RequestID, received.Response.URL)
		status := strconv.Itoa(received.Response.Status)
		if received.Response.StatusText != "" {
			status += " " + received.Response.StatusText
		}

		return Event{Kind: Network, Message: request + " → " + status, Where: received.Response.URL}, true
	case "Network.loadingFailed":
		var failed struct {
			RequestID string `json:"requestId"`
			ErrorText string `json:"errorText"`
			Canceled  bool   `json:"canceled"`
		}
		if json.Unmarshal(params, &failed) != nil || failed.Canceled {
			return Event{}, false
		}
		request := requestOf(requests, failed.RequestID, "")
		delete(requests, failed.RequestID)
		_, address, _ := strings.Cut(request, " ")

		return Event{Kind: Network, Message: request + " → " + failed.ErrorText, Where: address}, true
	case "Network.loadingFinished":
		var finished struct {
			RequestID string `json:"requestId"`
		}
		if json.Unmarshal(params, &finished) == nil {
			delete(requests, finished.RequestID)
		}
	}

	return Event{}, false
}

// requestOf is "METHODE adres" van het verzoek id, of "GET fallback" als het onbekend is.
func requestOf(requests map[string]string, id, fallback string) string {
	if request, ok := requests[id]; ok {
		return request
	}

	return "GET " + fallback
}

type callFrame struct {
	URL    string `json:"url"`
	Line   int    `json:"lineNumber"`
	Column int    `json:"columnNumber"`
}

type stackTrace struct {
	CallFrames []callFrame `json:"callFrames"`
}

// place is de plek van de bovenste regel van trace; DevTools telt de regels vanaf 0.
func (t *stackTrace) place() string {
	if t == nil || len(t.CallFrames) == 0 || t.CallFrames[0].URL == "" {
		return ""
	}

	return t.CallFrames[0].URL + ":" + strconv.Itoa(t.CallFrames[0].Line+1)
}

type remoteObject struct {
	Type        string          `json:"type"`
	Value       json.RawMessage `json:"value"`
	Description string          `json:"description"`
}

// text is hoe de console een waarde toont: een tekst zonder aanhalingstekens, anders de beschrijving of de waarde.
func (o remoteObject) text() string {
	var s string
	if o.Type == "string" && json.Unmarshal(o.Value, &s) == nil {
		return s
	}
	if o.Description != "" {
		return o.Description
	}

	return string(o.Value)
}

func consoleCall(params json.RawMessage) (Event, bool) {
	var call struct {
		Type       string         `json:"type"`
		Args       []remoteObject `json:"args"`
		StackTrace *stackTrace    `json:"stackTrace"`
	}
	if json.Unmarshal(params, &call) != nil || (call.Type != "error" && call.Type != "assert") {
		return Event{}, false
	}
	parts := make([]string, 0, len(call.Args))
	for _, arg := range call.Args {
		parts = append(parts, arg.text())
	}

	return Event{Kind: Console, Message: strings.Join(parts, " "), Where: call.StackTrace.place()}, true
}

func exception(params json.RawMessage) (Event, bool) {
	var thrown struct {
		Details struct {
			Text       string        `json:"text"`
			URL        string        `json:"url"`
			Line       int           `json:"lineNumber"`
			Exception  *remoteObject `json:"exception"`
			StackTrace *stackTrace   `json:"stackTrace"`
		} `json:"exceptionDetails"`
	}
	if json.Unmarshal(params, &thrown) != nil {
		return Event{}, false
	}
	details := thrown.Details
	text := details.Text
	if details.Exception != nil {
		// De beschrijving is de melding met de stack eronder: alleen de eerste regel, de plek komt apart.
		description, _, _ := strings.Cut(details.Exception.text(), "\n")
		if description != "" {
			text = "Uncaught " + description
		}
	}
	where := details.StackTrace.place()
	if where == "" && details.URL != "" {
		where = details.URL + ":" + strconv.Itoa(details.Line+1)
	}

	return Event{Kind: Console, Message: text, Where: where}, text != ""
}

func logEntry(params json.RawMessage) (Event, bool) {
	var added struct {
		Entry struct {
			Level  string `json:"level"`
			Source string `json:"source"`
			Text   string `json:"text"`
			URL    string `json:"url"`
		} `json:"entry"`
	}
	// Een mislukt verzoek meldt de browser ook hier; dat komt al via Network.
	if json.Unmarshal(params, &added) != nil || added.Entry.Level != "error" || added.Entry.Source == "network" {
		return Event{}, false
	}

	return Event{Kind: Console, Message: added.Entry.Text, Where: added.Entry.URL}, added.Entry.Text != ""
}
