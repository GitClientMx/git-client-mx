package assistant

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"git-client-mx/internal/llm"
	"git-client-mx/internal/settings"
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

// localPath is het pad dat aan het eindpunt hangt.
const localPath = "/v1/chat/completions"

// Soorten fouten van het lokale eindpunt, in LocalError.Kind: die van llm.EndpointError.
const (
	LocalUnreachable = llm.EndpointUnreachable
	LocalTimeout     = llm.EndpointTimeout
	LocalRedirect    = llm.EndpointRedirect
	LocalStatus      = llm.EndpointStatus
	LocalInvalid     = llm.EndpointInvalid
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
	// Clouds zijn de aanbieders in de cloud, met of er een sleutel is en welk model gekozen is.
	Clouds []CloudStatus `json:"clouds"`
}

// LocalTarget is een eindpunt dat gecontroleerd is en waar tekst heen mag.
type LocalTarget struct {
	// Endpoint is de basis, zonder pad of slot-slash.
	Endpoint string
	Model    string
	// Remote zegt dat het eindpunt niet op deze computer staat (en bevestigd is).
	Remote bool
	// Timeout is de tijd voor een aanroep; nul betekent de standaard van de adapter.
	Timeout time.Duration
	// Key is de bewaarde sleutel van dit eindpunt, of leeg: dan gaat er geen Authorization-kop mee.
	Key string
	// Provider is leeg bij een lokaal eindpunt, en anders de aanbieder in de cloud (zie Clouds). Endpoint is dan het vaste
	// adres van die aanbieder, waar /chat/completions direct aan hangt.
	Provider string
}

// invalid is de fout van een antwoord dat niet bruikbaar is: LocalError, of CloudError bij een aanbieder in de cloud.
func (t LocalTarget) invalid(detail string) error {
	if t.Provider != "" {
		return CloudError{Provider: t.Provider, Kind: LocalInvalid, Detail: detail}
	}

	return LocalError{LocalInvalid, detail}
}

// label is hoe het commandolog deze aanroep noemt: "local", of de aanbieder in de cloud.
func (t LocalTarget) label() string {
	if t.Provider != "" {
		return t.Provider
	}

	return ProviderLocal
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
	if prefs.SmallProvider != "" && knownProvider(prefs.SmallProvider) {
		things.Provider = prefs.SmallProvider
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

// chatURL is het adres van de aanroep: /responses bij OpenAI zelf, anders /chat/completions.
func (t LocalTarget) chatURL() string {
	if t.Provider == ProviderOpenAI {
		return llm.ResponsesURL(t.base())
	}

	return llm.ChatURL(t.base())
}

// base is het adres waar het pad van de aanroep aan hangt; een lokaal eindpunt dat al op /v1 eindigt krijgt het niet dubbel.
func (t LocalTarget) base() string {
	if t.Provider != "" || strings.HasSuffix(t.Endpoint, "/v1") {
		return t.Endpoint
	}

	return t.Endpoint + strings.TrimSuffix(localPath, "/chat/completions")
}

// config is de instelling van de OpenAI-compatibele adapter voor dit doel. Alleen OpenAI zelf krijgt de Responses API;
// zie llm.Config.OpenAI.
func (t LocalTarget) config() llm.Config {
	return llm.Config{Key: t.Key, BaseURL: t.base(), Timeout: t.Timeout, OpenAI: t.Provider == ProviderOpenAI}
}

// complete stuurt system en user naar het eindpunt, via de OpenAI-compatibele adapter, en geeft de tekst van het antwoord
// zonder wat tussen <think>-tags staat. Met onText streamt het eindpunt het antwoord en komt elk stuk direct bij onText.
func (t LocalTarget) complete(ctx context.Context, system, user string, maxTokens int64, onText func(string)) (string, error) {
	provider, err := llm.New(llm.KindOpenAI, t.config())
	if err != nil {
		return "", err
	}

	response, err := provider.Send(ctx, llm.Request{
		Model:     t.Model,
		System:    system,
		Messages:  []llm.Message{llm.UserText(user)},
		MaxTokens: maxTokens,
		Stream:    onText != nil,
	}, llm.Handler{Text: onText})
	if endpoint, ok := errors.AsType[llm.EndpointError](err); ok {
		if t.Provider != "" {
			return "", CloudError{Provider: t.Provider, Kind: endpoint.Kind, Detail: endpoint.Detail, Status: endpoint.Status}
		}

		return "", LocalError{endpoint.Kind, endpoint.Detail}
	}
	if err != nil {
		return "", err
	}

	return response.Message.Text(), nil
}
