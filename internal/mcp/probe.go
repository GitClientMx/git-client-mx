package mcp

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"git-client-mx/internal/textutil"
)

// De proef met clients (mcp-clients.json): welke protocolversie, koppen en capabilities een client meestuurt. Daarmee is te
// beslissen hoe een actie in de client zelf bevestigd kan worden (elicitation): de oude manier op de stroom van een POST
// (2025-06-18 tot 2025-11-25), of als input_required in het antwoord op tools/call (2026-07-28). Alleen wat een client zegt over
// zichzelf, nooit de argumenten van een tool of het token.

const (
	// maxProbeShapes: zoveel verschillende vormen van verzoeken onthoudt de proef; de oudste gaat eruit.
	maxProbeShapes = 50
	// maxProbeCapabilities: zo lang mag de JSON met capabilities in het bestand worden.
	maxProbeCapabilities = 4000
	// maxProbeField: zo lang mag een kop of versie in het bestand worden.
	maxProbeField = 100
)

// ProbeShape is één vorm van verzoek die een client stuurde: alles behalve tijden is de sleutel.
type ProbeShape struct {
	FirstSeen time.Time `json:"firstSeen"`
	// HTTPMethod is GET (de stroom) of POST.
	HTTPMethod string `json:"httpMethod"`
	// Method is de JSON-RPC-methode, "(response)" voor een antwoord van de client, "(notification)" zonder id, of leeg.
	Method string `json:"method"`
	// Client en ClientVersion: uit clientInfo van initialize, uit _meta van een verzoek (2026-07-28), of de naam van de sessie.
	Client        string `json:"client"`
	ClientVersion string `json:"clientVersion,omitempty"`
	// ProtocolVersion: protocolVersion van initialize, of io.modelcontextprotocol/protocolVersion in _meta.
	ProtocolVersion string `json:"protocolVersion,omitempty"`
	// De koppen die bij 2026-07-28 horen, en Accept (text/event-stream: de client kan een stroom als antwoord lezen).
	HeaderProtocolVersion string `json:"headerProtocolVersion,omitempty"`
	HeaderMethod          string `json:"headerMethod,omitempty"`
	Accept                string `json:"accept,omitempty"`
	HasSession            bool   `json:"hasSession"`
	// Refused is de HTTP-status waarmee het endpoint het verzoek weigerde vóór het protocol, zoals 400 voor een onbekende
	// MCP-Protocol-Version; 0: doorgelaten.
	Refused int `json:"refused,omitempty"`
	// Capabilities: capabilities van initialize, of io.modelcontextprotocol/clientCapabilities in _meta; JSON als tekst.
	Capabilities string `json:"capabilities,omitempty"`
}

// probe houdt de vormen bij en schrijft het bestand als er een nieuwe bij komt.
type probe struct {
	path string
	now  func() time.Time

	mu     sync.Mutex
	shapes map[ProbeShape]time.Time
}

func newProbe(path string, now func() time.Time) *probe {
	return &probe{path: path, now: now, shapes: map[ProbeShape]time.Time{}}
}

// probed is wat de proef uit een bericht leest; alleen de velden die over de client gaan.
type probed struct {
	ID     json.RawMessage `json:"id"`
	Method *string         `json:"method"`
	Params struct {
		ProtocolVersion string          `json:"protocolVersion"`
		Capabilities    json.RawMessage `json:"capabilities"`
		ClientInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"clientInfo"`
		Meta struct {
			ProtocolVersion    string          `json:"io.modelcontextprotocol/protocolVersion"`
			ClientCapabilities json.RawMessage `json:"io.modelcontextprotocol/clientCapabilities"`
			ClientInfo         struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"io.modelcontextprotocol/clientInfo"`
		} `json:"_meta"`
	} `json:"params"`
}

// shapeOf maakt de vorm van een verzoek; sessionClient is de naam van de sessie, of leeg.
func shapeOf(r *http.Request, body []byte, sessionClient string, refused int) ProbeShape {
	shape := ProbeShape{
		HTTPMethod:            r.Method,
		Refused:               refused,
		HeaderProtocolVersion: field(r.Header.Get("MCP-Protocol-Version")),
		HeaderMethod:          field(r.Header.Get("Mcp-Method")),
		Accept:                field(r.Header.Get("Accept")),
		HasSession:            r.Header.Get("Mcp-Session-Id") != "",
		Client:                sessionClient,
	}

	var message probed
	if len(bytes.TrimSpace(body)) == 0 || json.Unmarshal(body, &message) != nil {
		return shape
	}

	switch {
	case message.Method != nil:
		shape.Method = field(*message.Method)
	case len(message.ID) > 0:
		shape.Method = "(response)"
	default:
		shape.Method = "(notification)"
	}

	params := message.Params
	if params.ClientInfo.Name != "" {
		shape.Client, shape.ClientVersion = ClientName(params.ClientInfo.Name), field(params.ClientInfo.Version)
	}
	if params.Meta.ClientInfo.Name != "" {
		shape.Client, shape.ClientVersion = ClientName(params.Meta.ClientInfo.Name), field(params.Meta.ClientInfo.Version)
	}

	shape.ProtocolVersion = field(params.ProtocolVersion)
	if params.Meta.ProtocolVersion != "" {
		shape.ProtocolVersion = field(params.Meta.ProtocolVersion)
	}

	capabilities := params.Capabilities
	if len(params.Meta.ClientCapabilities) > 0 {
		capabilities = params.Meta.ClientCapabilities
	}
	shape.Capabilities = compactJSON(capabilities)

	return shape
}

// field maakt een tekst van een client kort en zonder regeleinden, voor het bestand.
func field(text string) string {
	return textutil.Cut(strings.Map(func(char rune) rune {
		if unicode.IsControl(char) {
			return ' '
		}

		return char
	}, text), maxProbeField)
}

// compactJSON is raw zonder witruimte, ingekort tot maxProbeCapabilities; leeg als het geen JSON is.
func compactJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}

	var buffer bytes.Buffer
	if json.Compact(&buffer, raw) != nil {
		return ""
	}

	return textutil.Cut(buffer.String(), maxProbeCapabilities)
}

// Record legt de vorm van een verzoek vast, met refused de status als het endpoint het weigerde (anders 0); een nieuwe vorm komt
// meteen in het bestand.
func (p *probe) Record(r *http.Request, body []byte, sessionClient string, refused int) {
	if p == nil {
		return
	}

	shape := shapeOf(r, body, sessionClient, refused)

	// Schrijven onder mu: twee nieuwe vormen tegelijk botsen anders op dezelfde tempnaam. Een nieuwe vorm is zeldzaam.
	p.mu.Lock()
	defer p.mu.Unlock()

	if _, seen := p.shapes[shape]; seen {
		return
	}
	p.shapes[shape] = p.now().UTC()
	for len(p.shapes) > maxProbeShapes {
		p.dropOldest()
	}

	if err := saveProbe(p.path, p.list()); err != nil {
		slog.Warn("MCP client probe", "err", err)
	}
}

// dropOldest haalt de vorm weg die het eerst gezien is; onder mu.
func (p *probe) dropOldest() {
	var oldest ProbeShape
	var at time.Time
	first := true
	for shape, seen := range p.shapes {
		if first || seen.Before(at) {
			oldest, at, first = shape, seen, false
		}
	}
	delete(p.shapes, oldest)
}

// list zijn de vormen, de nieuwste eerst; onder mu.
func (p *probe) list() []ProbeShape {
	list := make([]ProbeShape, 0, len(p.shapes))
	for shape, seen := range p.shapes {
		shape.FirstSeen = seen
		list = append(list, shape)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].FirstSeen.After(list[j].FirstSeen) })

	return list
}

func saveProbe(path string, shapes []ProbeShape) error {
	data, err := json.MarshalIndent(shapes, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	temp := path + ".tmp"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return err
	}

	return os.Rename(temp, path)
}
