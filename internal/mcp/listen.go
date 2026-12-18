package mcp

import (
	"encoding/json"
	"net/http"
	"slices"
)

// subscriptions/listen (2026-07-28) vervangt resources/subscribe en de GET-stroom: één POST waarvan het antwoord een stroom is. De
// client zegt in params.notifications wat hij wil horen; het eerste bericht zegt wat het endpoint daarvan doet
// (notifications/subscriptions/acknowledged), en elke melding draagt het id van het verzoek in _meta. Dezelfde besluiten als de
// GET-stroom (subscriptions.go): alleen gitmx://status en gitmx://worktrees, samengevoegde meldingen, dicht bij een nieuw token.

// Listen is een geaccepteerd subscriptions/listen: wat de server op de stroom zet.
type Listen struct {
	ID     json.RawMessage
	Client string
	// Tools: de client hoort dat de lijst met tools veranderde. URIs: de resources waarvan hij hoort dat ze veranderden.
	Tools bool
	URIs  []string
}

// listen leest subscriptions/listen en houdt alleen wat het endpoint kan melden.
func (p *Protocol) listen(id, params json.RawMessage, client string) Reply {
	var given struct {
		Notifications struct {
			ToolsListChanged      bool     `json:"toolsListChanged"`
			ResourceSubscriptions []string `json:"resourceSubscriptions"`
		} `json:"notifications"`
	}
	if json.Unmarshal(params, &given) != nil {
		return Reply{Body: errorBody(id, codeInvalidParams, "Invalid params: expected notifications."), Status: http.StatusBadRequest}
	}

	listen := &Listen{ID: id, Client: client, Tools: given.Notifications.ToolsListChanged && p.offersChangingTools(), URIs: []string{}}
	for _, uri := range given.Notifications.ResourceSubscriptions {
		if slices.Contains(subscribable, uri) && p.resourceAvailable(uri) && !slices.Contains(listen.URIs, uri) {
			listen.URIs = append(listen.URIs, uri)
		}
	}

	return Reply{Listen: listen}
}

// acknowledged is het eerste bericht op de stroom: wat het endpoint van de vraag gaat melden.
func (l *Listen) acknowledged() []byte {
	agreed := map[string]any{}
	if l.Tools {
		agreed["toolsListChanged"] = true
	}
	if len(l.URIs) > 0 {
		agreed["resourceSubscriptions"] = l.URIs
	}

	return encode(map[string]any{"jsonrpc": "2.0", "method": "notifications/subscriptions/acknowledged", "params": map[string]any{
		"_meta": l.meta(), "notifications": agreed,
	}})
}

func (l *Listen) meta() map[string]any {
	return map[string]any{metaSubscriptionID: l.ID}
}

// serveListen is het antwoord op subscriptions/listen: een stroom tot de client hem sluit of het token vernieuwd wordt.
func (s *Server) serveListen(w http.ResponseWriter, r *http.Request, secret string, listen *Listen) {
	if !acceptsEventStream(r.Header.Get("Accept")) {
		writeJSON(w, http.StatusNotAcceptable, errorBody(listen.ID, codeInvalidRequest, "subscriptions/listen needs Accept: text/event-stream."))

		return
	}

	key, sub, err := s.protocol.hub.attachListen(listen.URIs, listen.Tools)
	if err != nil {
		w.Header().Set("Retry-After", "30")
		writeJSON(w, http.StatusServiceUnavailable, errorBody(listen.ID, codeInvalidRequest, "Too many open streams; try again later."))

		return
	}
	defer s.protocol.hub.drop(key)

	s.record(CallInfo{Tool: "subscriptions/listen", Client: listen.Client})

	meta := listen.meta()
	s.pump(w, r, secret, sub, streamFrames{
		intro: "event: message\ndata: " + string(listen.acknowledged()) + "\n\n",
		tools: func() []byte {
			return encode(map[string]any{"jsonrpc": "2.0", "method": "notifications/tools/list_changed", "params": map[string]any{"_meta": meta}})
		},
		updated: func(uri string) []byte {
			return encode(map[string]any{"jsonrpc": "2.0", "method": "notifications/resources/updated", "params": map[string]any{"uri": uri, "_meta": meta}})
		},
		closing: encode(map[string]any{"jsonrpc": "2.0", "id": listen.ID, "result": map[string]any{"resultType": "complete", "_meta": meta}}),
	})
}
