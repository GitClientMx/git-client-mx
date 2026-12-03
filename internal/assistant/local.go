package assistant

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// Een lokaal model voor de kleine dingen (roadmap 74): een HTTP-eindpunt dat het OpenAI-formaat
// (POST /v1/chat/completions) spreekt, zoals Ollama, llama.cpp-server en LM Studio.
//
// Veiligheid:
//   - Een eindpunt dat niet op deze computer staat (niet 127.0.0.0/8, ::1 of localhost) krijgt de
//     code op een andere machine te zien. Dat gebeurt alleen als de gebruiker het voor precies dit
//     eindpunt bevestigde (zie SmallThings.RemoteConfirmed).
//   - Er wordt geen redirect gevolgd, ook niet naar hetzelfde host: een lokale server die doorverwijst
//     stuurt de code anders alsnog ergens heen.
//   - Er gaat geen proxy tussen. Een Authorization-kop gaat er alleen mee als de gebruiker voor dit eindpunt een eigen
//     sleutel bewaarde (versleuteld, zie Service.SaveLocalKey); de Claude-sleutel gaat er nooit heen, en de sleutel van het
//     eindpunt staat nergens in het commandolog of in een foutmelding.
//   - Een fout valt niet terug op Claude: dat zou de code alsnog uitsturen.

// De providers voor de kleine dingen.
const (
	ProviderClaude = "claude"
	ProviderLocal  = "local"
)

// DefaultLocalEndpoint is het eindpunt van Ollama.
const DefaultLocalEndpoint = "http://127.0.0.1:11434"

const (
	// localTimeout: een klein model op een laptop mag langer doen over een antwoord.
	localTimeout = 120 * time.Second
	// maxLocalResponse bytes van het antwoord worden gelezen.
	maxLocalResponse = 1 << 20
	// localPath is het pad dat aan het eindpunt hangt.
	localPath = "/v1/chat/completions"
)

// Soorten fouten van het lokale eindpunt, in LocalError.Kind.
const (
	LocalUnreachable = "unreachable"
	LocalTimeout     = "timeout"
	LocalRedirect    = "redirect"
	LocalStatus      = "status"
	LocalInvalid     = "invalid"
)

// LocalError is een fout van het lokale eindpunt; de aanroeper valt er niet mee terug op Claude.
type LocalError struct {
	Kind   string
	Detail string
}

func (e LocalError) Error() string {
	return "local model: " + e.Kind + ": " + e.Detail
}

// ErrLocalEndpoint betekent: het eindpunt is niet bruikbaar (ongeldig, of niet op deze computer zonder bevestiging).
var ErrLocalEndpoint = errors.New("assistant: local endpoint not usable")

// SmallThings is de keuze van de gebruiker voor de kleine dingen.
type SmallThings struct {
	// Provider is "claude" (standaard) of "local".
	Provider string `json:"provider"`
	// Endpoint en Model horen bij het lokale model; Endpoint is genormaliseerd.
	Endpoint string `json:"endpoint"`
	Model    string `json:"model"`
	// Remote zegt dat het eindpunt niet op deze computer staat.
	Remote bool `json:"remote"`
	// RemoteConfirmed zegt dat de gebruiker dat voor dit eindpunt bevestigde.
	RemoteConfirmed bool `json:"remoteConfirmed"`
	// Host is waar de tekst heen gaat: "host:poort" van het eindpunt.
	Host string `json:"host"`
	// HasKey zegt dat er een sleutel bewaard is voor dit eindpunt; de sleutel zelf verlaat de backend nooit.
	HasKey bool `json:"hasKey"`
	// Functions is per kleine functie wie hem doet, in vaste volgorde.
	Functions []SmallFunction `json:"functions"`
}

// LocalTarget is een eindpunt dat gecontroleerd is en waar tekst heen mag.
type LocalTarget struct {
	// Endpoint is de basis, zonder pad of slot-slash.
	Endpoint string
	Model    string
	// Remote zegt dat het eindpunt niet op deze computer staat (en bevestigd is).
	Remote bool
	// Timeout is de tijd voor een aanroep; nul betekent localTimeout.
	Timeout time.Duration
	// Key is de bewaarde sleutel van dit eindpunt, of leeg: dan gaat er geen Authorization-kop mee.
	Key string
}

// Host is "host:poort" van het eindpunt, om te tonen waar de tekst heen gaat.
func (t LocalTarget) Host() string {
	parsed, err := url.Parse(t.Endpoint)
	if err != nil {
		return t.Endpoint
	}

	return parsed.Host
}

// NormalizeEndpoint controleert een eindpunt en geeft de basis-URL zonder slot-slash, en of het
// niet op deze computer staat. Alleen http en https, zonder inloggegevens, query of fragment.
func NormalizeEndpoint(raw string) (endpoint string, remote bool, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = DefaultLocalEndpoint
	}

	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.Hostname() == "" {
		return "", false, fmt.Errorf("%w: not a valid URL", ErrLocalEndpoint)
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", false, fmt.Errorf("%w: use http or https", ErrLocalEndpoint)
	}

	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", false, fmt.Errorf("%w: no credentials, query or fragment in the address", ErrLocalEndpoint)
	}

	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = ""

	return parsed.String(), !isLoopbackHost(parsed.Hostname()), nil
}

// isLoopbackHost zegt of een host op deze computer staat: localhost of een loopback-adres. Een
// andere naam kan overal naartoe wijzen en geldt als extern.
func isLoopbackHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}

	// Een IPv6-adres met zone ("fe80::1%eth0") verliest de zone voor de controle.
	if zone := strings.IndexByte(host, '%'); zone >= 0 {
		host = host[:zone]
	}

	ip := net.ParseIP(host)

	return ip != nil && ip.IsLoopback()
}

// describeSmallThings maakt van de bewaarde instellingen wat de gebruiker ziet. hasKey zegt of er een sleutel voor het
// eindpunt in de kluis staat.
func describeSmallThings(prefs settings.Assistant, hasKey func(endpoint string) bool) SmallThings {
	things := SmallThings{Provider: ProviderClaude, Endpoint: prefs.LocalEndpoint, Model: prefs.LocalModel}
	if prefs.SmallProvider == ProviderLocal {
		things.Provider = ProviderLocal
	}

	if things.Endpoint == "" {
		things.Endpoint = DefaultLocalEndpoint
	}

	if normal, remote, err := NormalizeEndpoint(things.Endpoint); err == nil {
		things.Endpoint = normal
		things.Remote = remote
		things.RemoteConfirmed = remote && prefs.LocalRemoteAck == normal
		things.Host = LocalTarget{Endpoint: normal}.Host()
		things.HasKey = hasKey != nil && hasKey(normal)
	}

	things.Functions = describeFunctions(things.Provider, prefs.SmallFunctions)

	return things
}

// Target geeft het eindpunt als de keuze "local" is en bruikbaar: een geldig eindpunt, een modelnaam en,
// als het niet op deze computer staat, de bevestiging van de gebruiker.
func (t SmallThings) Target() (LocalTarget, error) {
	endpoint, remote, err := NormalizeEndpoint(t.Endpoint)
	if err != nil {
		return LocalTarget{}, err
	}

	if strings.TrimSpace(t.Model) == "" {
		return LocalTarget{}, fmt.Errorf("%w: no model name", ErrLocalEndpoint)
	}

	if remote && !t.RemoteConfirmed {
		return LocalTarget{}, fmt.Errorf("%w: %s is not on this computer and was not confirmed", ErrLocalEndpoint, LocalTarget{Endpoint: endpoint}.Host())
	}

	return LocalTarget{Endpoint: endpoint, Model: strings.TrimSpace(t.Model), Remote: remote}, nil
}

// De kopjes die een redenerend model om zijn antwoord zet.
var thinkBlock = regexp.MustCompile(`(?s)<think>.*?</think>`)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model     string        `json:"model"`
	Messages  []chatMessage `json:"messages"`
	MaxTokens int64         `json:"max_tokens,omitempty"`
	Stream    bool          `json:"stream"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		// Delta is een stuk van het antwoord bij streamen.
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
}

// thinkFilter houdt wat tussen <think> en </think> staat uit de stukken die tijdens het streamen getoond worden. Een tag
// kan over twee stukken verdeeld zijn; het begin ervan wacht tot het volgende stuk.
type thinkFilter struct {
	inside  bool
	pending string
}

// feed neemt een stuk antwoord en geeft wat daarvan getoond mag worden.
func (f *thinkFilter) feed(chunk string) string {
	text := f.pending + chunk
	f.pending = ""

	var shown strings.Builder

	for text != "" {
		tag := "<think>"
		if f.inside {
			tag = "</think>"
		}

		if index := strings.Index(text, tag); index >= 0 {
			if !f.inside {
				shown.WriteString(text[:index])
			}
			text = text[index+len(tag):]
			f.inside = !f.inside

			continue
		}

		// Het langste einde van text dat het begin van de tag kan zijn, wacht op het volgende stuk.
		hold := 0
		for n := min(len(tag)-1, len(text)); n > 0; n-- {
			if strings.HasSuffix(text, tag[:n]) {
				hold = n

				break
			}
		}

		if !f.inside {
			shown.WriteString(text[:len(text)-hold])
		}
		f.pending = text[len(text)-hold:]

		break
	}

	return shown.String()
}

// flush geeft wat nog wachtte, aan het eind van het antwoord.
func (f *thinkFilter) flush() string {
	pending := f.pending
	f.pending = ""

	if f.inside {
		return ""
	}

	return pending
}

// scrub haalt de sleutel van het eindpunt uit een tekst die de gebruiker te zien krijgt.
func (t LocalTarget) scrub(text string) string {
	text = redact.Secrets(text)
	if t.Key != "" {
		text = strings.ReplaceAll(text, t.Key, redact.Marker)
	}

	return text
}

// chatURL is het adres van de aanroep; een eindpunt dat al op /v1 eindigt krijgt het pad niet dubbel.
func (t LocalTarget) chatURL() string {
	if strings.HasSuffix(t.Endpoint, "/v1") {
		return t.Endpoint + "/chat/completions"
	}

	return t.Endpoint + localPath
}

// complete stuurt system en user naar het eindpunt en geeft de tekst van het antwoord. Met onText streamt het eindpunt het
// antwoord (server-sent events) en komt elk stuk, zonder wat tussen <think>-tags staat, direct bij onText.
func (t LocalTarget) complete(ctx context.Context, system, user string, maxTokens int64, onText func(string)) (string, error) {
	timeout := t.Timeout
	if timeout <= 0 {
		timeout = localTimeout
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	body, err := json.Marshal(chatRequest{
		Model:     t.Model,
		Messages:  []chatMessage{{Role: "system", Content: system}, {Role: "user", Content: user}},
		MaxTokens: maxTokens,
		Stream:    onText != nil,
	})
	if err != nil {
		return "", LocalError{LocalInvalid, err.Error()}
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, t.chatURL(), bytes.NewReader(body))
	if err != nil {
		return "", LocalError{LocalUnreachable, t.scrub(err.Error())}
	}
	request.Header.Set("Content-Type", "application/json")
	if t.Key != "" {
		request.Header.Set("Authorization", "Bearer "+t.Key)
	}

	response, err := localClient().Do(request)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return "", context.Canceled
		}

		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", LocalError{LocalTimeout, fmt.Sprintf("no answer within %s", timeout.Round(time.Second))}
		}

		return "", LocalError{LocalUnreachable, t.scrub(err.Error())}
	}
	defer response.Body.Close()

	switch {
	case response.StatusCode >= 300 && response.StatusCode < 400:
		return "", LocalError{LocalRedirect, fmt.Sprintf("the endpoint answered with a redirect (%d); redirects are not followed", response.StatusCode)}
	case response.StatusCode != http.StatusOK:
		raw, _ := io.ReadAll(io.LimitReader(response.Body, maxLocalResponse)) //nolint:errcheck // Een half antwoord is genoeg voor de melding.

		return "", LocalError{LocalStatus, fmt.Sprintf("%d %s", response.StatusCode, textutil.Clip(t.scrub(strings.TrimSpace(string(raw))), 200))}
	}

	var content string
	if onText != nil && strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		content, err = readStream(response.Body, onText)
	} else {
		content, err = readCompletion(response.Body)
	}

	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return "", context.Canceled
		}

		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", LocalError{LocalTimeout, fmt.Sprintf("no answer within %s", timeout.Round(time.Second))}
		}

		if local, ok := errors.AsType[LocalError](err); ok {
			return "", local
		}

		return "", LocalError{LocalInvalid, t.scrub(err.Error())}
	}

	text := strings.TrimSpace(thinkBlock.ReplaceAllString(content, ""))
	if text == "" {
		return "", LocalError{LocalInvalid, "the answer has no text"}
	}

	// Een eindpunt dat niet streamt, geeft het antwoord in één keer: dan komt het ook zo bij onText.
	if onText != nil && !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		onText(text)
	}

	return text, nil
}

// readCompletion leest een antwoord in het OpenAI-formaat (niet gestreamd) en geeft de tekst.
func readCompletion(body io.Reader) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(body, maxLocalResponse))
	if err != nil {
		return "", err
	}

	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Choices) == 0 {
		return "", LocalError{LocalInvalid, "the answer is not an OpenAI chat completion"}
	}

	return parsed.Choices[0].Message.Content, nil
}

// readStream leest een gestreamd antwoord (regels "data: {...}", afgesloten met "data: [DONE]") en geeft elk stuk aan
// onText. Het geeft de hele tekst terug, met wat tussen <think>-tags stond nog erin.
func readStream(body io.Reader, onText func(string)) (string, error) {
	var (
		whole  strings.Builder
		filter thinkFilter
		read   int
	)

	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLocalResponse)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}

		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			break
		}

		var chunk chatResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil || len(chunk.Choices) == 0 {
			return "", LocalError{LocalInvalid, "the answer is not an OpenAI chat completion stream"}
		}

		part := chunk.Choices[0].Delta.Content
		if part == "" {
			continue
		}

		read += len(part)
		if read > maxLocalResponse {
			return "", LocalError{LocalInvalid, "the answer is too long"}
		}

		whole.WriteString(part)

		if shown := filter.feed(part); shown != "" {
			onText(shown)
		}
	}

	if err := scanner.Err(); err != nil {
		return "", err
	}

	if shown := filter.flush(); shown != "" {
		onText(shown)
	}

	return whole.String(), nil
}

// localClient volgt geen redirect en gebruikt geen proxy: de tekst gaat alleen naar het eindpunt zelf.
func localClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil

	return &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
