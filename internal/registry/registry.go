// Package registry vraagt in de publieke pakketregisters naar nieuwe dependencies (104): bestaat het
// pakket, hoe oud is het, hoe vaak wordt het opgehaald en draait het code bij het installeren. Er gaat
// alleen een pakketnaam heen, en wat een register niet zegt, blijft onbekend. De antwoorden zijn niet
// te vertrouwen: ze zijn begrensd in grootte en tijd en een redirect gaat nooit naar een andere host.
//
// Wat niet naar het publieke register mag, staat in config.go.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Ecosystem is het register waar een naam bij hoort.
type Ecosystem string

// De ecosystemen die de wachtrij kent.
const (
	NPM       Ecosystem = "npm"
	PyPI      Ecosystem = "pypi"
	Crates    Ecosystem = "crates"
	Go        Ecosystem = "go"
	Packagist Ecosystem = "packagist"
	NuGet     Ecosystem = "nuget"
)

// Status zegt of het register het pakket kent.
type Status string

// Gevonden, niet gevonden, of niet te zeggen omdat het vragen mislukte.
const (
	StatusFound   Status = "found"
	StatusMissing Status = "missing"
	StatusFailed  Status = "failed"
)

// Scripts zegt of er bij het installeren code van het pakket draait.
type Scripts string

// Ja, nee, of niet uit het register af te leiden.
const (
	ScriptsYes     Scripts = "yes"
	ScriptsNo      Scripts = "no"
	ScriptsUnknown Scripts = "unknown"
)

// Facts is wat een register over een pakket zegt. Wat nil of leeg is, is onbekend.
type Facts struct {
	Status Status `json:"status"`
	// Error is waarom het vragen mislukte (StatusFailed).
	Error string `json:"error"`
	// Created is wanneer het pakket voor het eerst gepubliceerd werd.
	Created *time.Time `json:"created"`
	// Latest is de nieuwste versie, LatestAt de datum die het register daarbij geeft.
	Latest   string     `json:"latest"`
	LatestAt *time.Time `json:"latestAt"`
	// Downloads is het aantal, DownloadsPeriod waarover ("last week", "in total").
	Downloads       *int64  `json:"downloads"`
	DownloadsPeriod string  `json:"downloadsPeriod"`
	Scripts         Scripts `json:"scripts"`
	// ScriptsNote zegt waar Scripts over gaat.
	ScriptsNote string `json:"scriptsNote"`
}

// Endpoints zijn de basisadressen van de registers; tests zetten er een eigen server neer.
type Endpoints struct {
	NPM, NPMDownloads, PyPI, Crates, Go, Packagist, NuGet, NuGetSearch string
}

// Public zijn de publieke registers.
func Public() Endpoints {
	return Endpoints{
		NPM:          "https://registry.npmjs.org",
		NPMDownloads: "https://api.npmjs.org",
		PyPI:         "https://pypi.org",
		Crates:       "https://crates.io",
		Go:           "https://proxy.golang.org",
		Packagist:    "https://packagist.org",
		NuGet:        "https://api.nuget.org",
		NuGetSearch:  "https://azuresearch-usnc.nuget.org",
	}
}

const (
	// userAgent zegt niets over de gebruiker, de repository of de machine.
	userAgent = "package-lookup/1"
	// maxResponse is hoe groot een antwoord mag zijn, na uitpakken.
	maxResponse = 16 << 20
	// requestTimeout is hoe lang één verzoek mag duren.
	requestTimeout = 10 * time.Second
	maxRedirects   = 3
	// cratesPause is de tijd tussen twee verzoeken aan crates.io, dat er één per seconde vraagt.
	cratesPause = time.Second
)

// Client vraagt de registers.
type Client struct {
	endpoints Endpoints
	http      *http.Client
	limit     int64
	pause     time.Duration

	mu         sync.Mutex
	lastCrates time.Time
}

// New maakt een client voor endpoints. Zonder cookies, en een redirect alleen binnen dezelfde host.
func New(endpoints Endpoints) *Client {
	return &Client{
		endpoints: endpoints,
		limit:     maxResponse,
		pause:     cratesPause,
		http: &http.Client{
			Timeout: requestTimeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				first := via[0].URL
				if len(via) > maxRedirects || req.URL.Scheme != first.Scheme || !strings.EqualFold(req.URL.Host, first.Host) {
					return errors.New("the registry redirected elsewhere")
				}
				// Go zet zelf een Referer; die hoeft er niet bij.
				req.Header.Del("Referer")

				return nil
			},
		},
	}
}

// Hosts zijn de hosts waar de naam van een pakket uit eco heen gaat.
func (c *Client) Hosts(eco Ecosystem) []string {
	var bases []string
	switch eco {
	case NPM:
		bases = []string{c.endpoints.NPM, c.endpoints.NPMDownloads}
	case PyPI:
		bases = []string{c.endpoints.PyPI}
	case Crates:
		bases = []string{c.endpoints.Crates}
	case Go:
		bases = []string{c.endpoints.Go}
	case Packagist:
		bases = []string{c.endpoints.Packagist}
	case NuGet:
		bases = []string{c.endpoints.NuGet, c.endpoints.NuGetSearch}
	}

	hosts := []string{}
	for _, base := range bases {
		if parsed, err := url.Parse(base); err == nil {
			hosts = append(hosts, parsed.Host)
		}
	}

	return hosts
}

var namePatterns = map[Ecosystem]*regexp.Regexp{
	NPM:       regexp.MustCompile(`^(@[A-Za-z0-9~_-][A-Za-z0-9._~-]*/)?[A-Za-z0-9~_-][A-Za-z0-9._~-]*$`),
	PyPI:      regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`),
	Crates:    regexp.MustCompile(`^[A-Za-z0-9_-]+$`),
	Go:        regexp.MustCompile(`^[A-Za-z0-9_~+-][A-Za-z0-9._~+-]*(/[A-Za-z0-9_~+-][A-Za-z0-9._~+-]*)*$`),
	Packagist: regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9][A-Za-z0-9_.-]*$`),
	NuGet:     regexp.MustCompile(`^[A-Za-z0-9_]+([.-][A-Za-z0-9_]+)*$`),
}

// maxName is de langste naam die verstuurd wordt.
const maxName = 214

// ValidName zegt of name de vorm heeft van een pakketnaam in eco. Alleen zo'n naam gaat in een URL.
func ValidName(eco Ecosystem, name string) bool {
	pattern := namePatterns[eco]

	return pattern != nil && len(name) <= maxName && pattern.MatchString(name)
}

var (
	errMissing  = errors.New("not found")
	errTooLarge = errors.New("the answer of the registry is too large")
)

// get haalt address op en leest het als JSON in target.
func (c *Client) get(ctx context.Context, address string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", "application/json")

	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()

	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		return errMissing
	default:
		return fmt.Errorf("the registry answered %d", response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, c.limit+1))
	if err != nil {
		return err
	}
	if int64(len(body)) > c.limit {
		return errTooLarge
	}
	if err := json.Unmarshal(body, target); err != nil {
		return errors.New("the answer of the registry could not be read")
	}

	return nil
}

// Lookup vraagt naar één pakket. Een fout staat in het antwoord zelf.
func (c *Client) Lookup(ctx context.Context, eco Ecosystem, name string) Facts {
	facts := Facts{Status: StatusFound, Scripts: ScriptsUnknown}
	if !ValidName(eco, name) {
		return Facts{Status: StatusFailed, Scripts: ScriptsUnknown, Error: "not a package name"}
	}

	var err error
	switch eco {
	case NPM:
		err = c.npm(ctx, name, &facts)
	case PyPI:
		err = c.pypi(ctx, name, &facts)
	case Crates:
		err = c.crates(ctx, name, &facts)
	case Go:
		err = c.goModule(ctx, name, &facts)
	case Packagist:
		err = c.packagist(ctx, name, &facts)
	case NuGet:
		err = c.nuget(ctx, name, &facts)
	}

	switch {
	case errors.Is(err, errMissing):
		return Facts{Status: StatusMissing, Scripts: ScriptsUnknown}
	case err != nil:
		return Facts{Status: StatusFailed, Scripts: ScriptsUnknown, Error: clip(err.Error())}
	}
	facts.Latest = clip(facts.Latest)

	return facts
}

// clip houdt een tekst uit een antwoord kort.
func clip(text string) string {
	const limit = 200
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit]) + "…"
	}

	return text
}

// escapePath maakt van een naam met schuine strepen een veilig pad.
func escapePath(name string) string {
	segments := strings.Split(name, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}

	return strings.Join(segments, "/")
}

// parseTime leest een datum van een register; nil als die er niet is.
func parseTime(text string) *time.Time {
	parsed, err := time.Parse(time.RFC3339Nano, text)
	// NuGet zet 1900 bij een verborgen versie.
	if err != nil || parsed.Year() < 2000 {
		return nil
	}

	return &parsed
}

// earliest is de oudste van de twee; nil telt niet.
func earliest(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.Before(*a)) {
		return b
	}

	return a
}
