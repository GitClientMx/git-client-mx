package assistant

import (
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
//   - Er gaat geen proxy tussen en nooit een Authorization-kop mee, dus ook nooit de Claude-sleutel.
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

// describeSmallThings maakt van de bewaarde instellingen wat de gebruiker ziet.
func describeSmallThings(provider, endpoint, model, remoteAck string) SmallThings {
	things := SmallThings{Provider: ProviderClaude, Endpoint: endpoint, Model: model}
	if provider == ProviderLocal {
		things.Provider = ProviderLocal
	}

	if things.Endpoint == "" {
		things.Endpoint = DefaultLocalEndpoint
	}

	if normal, remote, err := NormalizeEndpoint(things.Endpoint); err == nil {
		things.Endpoint = normal
		things.Remote = remote
		things.RemoteConfirmed = remote && remoteAck == normal
		things.Host = LocalTarget{Endpoint: normal}.Host()
	}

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
	} `json:"choices"`
}

// chatURL is het adres van de aanroep; een eindpunt dat al op /v1 eindigt krijgt het pad niet dubbel.
func (t LocalTarget) chatURL() string {
	if strings.HasSuffix(t.Endpoint, "/v1") {
		return t.Endpoint + "/chat/completions"
	}

	return t.Endpoint + localPath
}

// complete stuurt system en user naar het eindpunt en geeft de tekst van het antwoord.
func (t LocalTarget) complete(ctx context.Context, system, user string, maxTokens int64) (string, error) {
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
	})
	if err != nil {
		return "", LocalError{LocalInvalid, err.Error()}
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, t.chatURL(), bytes.NewReader(body))
	if err != nil {
		return "", LocalError{LocalUnreachable, err.Error()}
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := localClient().Do(request)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return "", context.Canceled
		}

		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", LocalError{LocalTimeout, fmt.Sprintf("no answer within %s", timeout.Round(time.Second))}
		}

		return "", LocalError{LocalUnreachable, redact.Secrets(err.Error())}
	}
	defer response.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(response.Body, maxLocalResponse))
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", LocalError{LocalTimeout, fmt.Sprintf("no answer within %s", timeout.Round(time.Second))}
		}

		return "", LocalError{LocalInvalid, redact.Secrets(err.Error())}
	}

	switch {
	case response.StatusCode >= 300 && response.StatusCode < 400:
		return "", LocalError{LocalRedirect, fmt.Sprintf("the endpoint answered with a redirect (%d); redirects are not followed", response.StatusCode)}
	case response.StatusCode != http.StatusOK:
		return "", LocalError{LocalStatus, fmt.Sprintf("%d %s", response.StatusCode, clipText(redact.Secrets(strings.TrimSpace(string(raw))), 200))}
	}

	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Choices) == 0 {
		return "", LocalError{LocalInvalid, "the answer is not an OpenAI chat completion"}
	}

	text := strings.TrimSpace(thinkBlock.ReplaceAllString(parsed.Choices[0].Message.Content, ""))
	if text == "" {
		return "", LocalError{LocalInvalid, "the answer has no text"}
	}

	return text, nil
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
