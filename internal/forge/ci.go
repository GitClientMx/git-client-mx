package forge

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// CIState is de uitslag van CI op een commit.
type CIState string

// De uitslagen. Een commit zonder CI, of waarvan het niet te zeggen is, heeft CINone.
const (
	CINone    CIState = ""
	CIPassed  CIState = "passed"
	CIFailed  CIState = "failed"
	CIRunning CIState = "running"
)

// combine maakt van de uitslagen van losse checks of pipelines één: gefaald gaat voor bezig,
// bezig voor geslaagd. Zonder uitslag (overgeslagen, geannuleerd) telt een check niet mee.
func combine(states ...CIState) CIState {
	result := CINone
	for _, state := range states {
		switch {
		case state == CIFailed:
			return CIFailed
		case state == CIRunning:
			result = CIRunning
		case state == CIPassed && result == CINone:
			result = CIPassed
		}
	}

	return result
}

// Adapter praat met de API van één forge, voor één repository. Hij levert de CI-status; een forge
// die ook een pull of merge request kan maken, is een PullRequester. Releases komen later.
type Adapter interface {
	// CIStatus geeft de CI-status van commit sha; CINone als er geen CI is of de forge de commit
	// niet kent.
	CIStatus(ctx context.Context, sha string) (CIState, error)
}

var (
	// ErrUnsupported betekent: voor deze forge kan de app het (nog) niet.
	ErrUnsupported = errors.New("forge: not supported yet")
	// ErrNoAccess betekent: de forge liet de app niet binnen, met en zonder token.
	ErrNoAccess = errors.New("forge: no access")
	// errNotFound is een 404 of 422: de forge kent de commit niet. De adapters maken er CINone van.
	errNotFound = errors.New("forge: not found")
)

// RateLimitError betekent: de forge wil tot Until niets meer horen.
type RateLimitError struct {
	Until time.Time
}

func (e *RateLimitError) Error() string {
	return "forge: rate limited until " + e.Until.Format(time.RFC3339)
}

// NewAdapter maakt de adapter voor een remote van dit soort forge. ErrUnsupported voor een forge die de app
// niet kent.
func NewAdapter(kind Kind, remote Remote, client *Client) (Adapter, error) {
	switch kind {
	case GitHub:
		if strings.Count(remote.Path, "/") != 1 {
			return nil, ErrUnsupported
		}
		api := remote.WebURL() + "/api/v3"
		if KnownKind(remote.Host) == GitHub {
			api = "https://api.github.com"
		}

		return &GitHubAdapter{Client: client, API: api, Owner: remote.Owner(), Repo: remote.Name()}, nil
	case GitLab:
		return &GitLabAdapter{Client: client, API: remote.WebURL() + "/api/v4", Project: remote.Path}, nil
	case Forgejo:
		if strings.Count(remote.Path, "/") != 1 {
			return nil, ErrUnsupported
		}

		return &ForgejoAdapter{Client: client, API: remote.WebURL() + "/api/v1", Owner: remote.Owner(), Repo: remote.Name()}, nil
	case Bitbucket:
		// Alleen Bitbucket Cloud: Data Center heeft een andere API en wordt niet herkend.
		if strings.Count(remote.Path, "/") != 1 {
			return nil, ErrUnsupported
		}
		client.AllowBasic = true

		return &BitbucketAdapter{Client: client, API: bitbucketAPI, Owner: remote.Owner(), Repo: remote.Name()}, nil
	case Azure:
		client.PasswordOnly = true

		return newAzureAdapter(remote, client)
	default:
		return nil, ErrUnsupported
	}
}

// maxBody is hoeveel van een antwoord van de API de app leest.
const maxBody = 2 << 20

// defaultRateLimitWait is hoe lang de app wacht na een rate limit zonder tijd erbij.
const defaultRateLimitWait = time.Minute

// Client roept de API van een forge aan, met het token als dat er is. Een Client is veilig voor
// gelijktijdig gebruik.
type Client struct {
	HTTP *http.Client
	// Token gaat mee als Bearer, alleen over https; leeg voor een publieke repository.
	Token string
	// AllowBasic: een token van de vorm "gebruiker:geheim" gaat mee als Basic. Zo werkt een API-token van
	// Bitbucket ("e-mail:token"); een access token zonder dubbele punt blijft Bearer.
	AllowBasic bool
	// PasswordOnly: het token gaat mee als wachtwoord van Basic zonder gebruikersnaam, zoals een personal
	// access token van Azure DevOps.
	PasswordOnly bool
	// UserAgent gaat mee met elk verzoek; GitHub weigert een verzoek zonder.
	UserAgent string

	// rejected: de forge weigerde het token. Daarna gaat het niet meer mee, zodat een publieke
	// repository zonder token blijft werken.
	rejected atomic.Bool
	// now is te vervangen in tests.
	now func() time.Time
}

// getJSON haalt target op en leest het antwoord in into. Weigert de forge het token (401), dan
// probeert hij het één keer zonder.
func (c *Client) getJSON(ctx context.Context, target string, header http.Header, into any) error {
	resp, err := c.fetch(ctx, target, header)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // Alleen gelezen.

	return json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(into)
}

// downloadKey in de context staat toe dat een antwoord naar een ondertekende downloadlink op een andere host verwijst.
type downloadKey struct{}

// optionalKey in de context zegt dat het verzoek een recht vraagt dat een token niet hoeft te hebben.
type optionalKey struct{}

// optionalScope is voor zo'n verzoek, zoals de builds en work items van Azure DevOps. Een 401 zegt daar alleen dat dit
// recht mist: het token blijft meegaan met de andere verzoeken.
func optionalScope(ctx context.Context) context.Context {
	return context.WithValue(ctx, optionalKey{}, true)
}

// getDownload is getText voor een antwoord dat naar een ondertekende downloadlink verwijst: GitHub stuurt de log van een
// job door naar opslag op een andere host. De redirect volgt alleen over hetzelfde schema, nooit naar een privéadres, en
// zonder het token: de link is zelf ondertekend.
func (c *Client) getDownload(ctx context.Context, target string, header http.Header) (string, error) {
	// De waarde is de host van dit verzoek: alleen die mag bij een redirect naar een privé-adres wijzen (zie downloadClient).
	first := ""
	if parsed, err := url.Parse(target); err == nil {
		first = parsed.Hostname()
	}

	return c.getText(context.WithValue(ctx, downloadKey{}, first), target, header)
}

// getText haalt target op als tekst, zoals de log van een job. Is die langer dan maxLogBytes, dan
// blijft het eind over: daar staat meestal wat er faalde.
func (c *Client) getText(ctx context.Context, target string, header http.Header) (string, error) {
	resp, err := c.fetch(ctx, target, header)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close() //nolint:errcheck // Alleen gelezen.

	return readTail(resp.Body, maxLogBytes)
}

// fetch vraagt target op en geeft het antwoord als het een 200 is; de aanroeper sluit de body. Weigert
// de forge het token (401), dan probeert hij het één keer zonder.
func (c *Client) fetch(ctx context.Context, target string, header http.Header) (*http.Response, error) {
	withToken := c.Token != "" && !c.rejected.Load() && strings.HasPrefix(target, "https://")

	resp, err := c.get(ctx, target, header, withToken)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized && withToken && ctx.Value(optionalKey{}) == nil {
		resp.Body.Close() //nolint:errcheck,gosec // Niet gelezen; het verzoek gaat opnieuw.
		c.rejected.Store(true)
		if resp, err = c.get(ctx, target, header, false); err != nil {
			return nil, err
		}
	}

	if resp.StatusCode == http.StatusOK && c.rateLimit(resp) == nil {
		return resp, nil
	}
	defer resp.Body.Close() //nolint:errcheck // Niet gelezen; de fout is al bekend.

	if limit := c.rateLimit(resp); limit != nil {
		return nil, limit
	}

	switch resp.StatusCode {
	// 203 is de inlogpagina die Azure DevOps geeft in plaats van een 401.
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNonAuthoritativeInfo:
		return nil, ErrNoAccess
	case http.StatusNotFound, http.StatusUnprocessableEntity:
		return nil, errNotFound
	default:
		return nil, fmt.Errorf("forge: HTTP %d from %s", resp.StatusCode, target)
	}
}

func (c *Client) get(ctx context.Context, target string, header http.Header, withToken bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return nil, err
	}
	for key, values := range header {
		req.Header[key] = values
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	if withToken {
		req.Header.Set("Authorization", c.authorization())
	}

	client := safeClient(c.HTTP)
	if ctx.Value(downloadKey{}) != nil {
		client = downloadClient(c.HTTP)
	}

	return client.Do(req)
}

// authorization is de waarde van de Authorization-kop voor Token.
func (c *Client) authorization() string {
	if c.PasswordOnly {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(":"+c.Token))
	}
	if c.AllowBasic && strings.Contains(c.Token, ":") {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(c.Token))
	}

	return "Bearer " + c.Token
}

// rateLimit herkent een rate limit: 429, of 403 met nul verzoeken over (GitHub). De tijd komt uit
// Retry-After, of uit X-RateLimit-Reset (GitHub, Forgejo) of RateLimit-Reset (GitLab), in
// Unix-seconden.
func (c *Client) rateLimit(resp *http.Response) *RateLimitError {
	remaining := firstHeader(resp.Header, "X-RateLimit-Remaining", "RateLimit-Remaining")
	limited := resp.StatusCode == http.StatusTooManyRequests ||
		(resp.StatusCode == http.StatusForbidden && (remaining == "0" || resp.Header.Get("Retry-After") != ""))
	if !limited {
		return nil
	}

	now := c.clock()
	if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
		return &RateLimitError{Until: now.Add(time.Duration(seconds) * time.Second)}
	}
	if reset, err := strconv.ParseInt(firstHeader(resp.Header, "X-RateLimit-Reset", "RateLimit-Reset"), 10, 64); err == nil {
		if until := time.Unix(reset, 0); until.After(now) {
			return &RateLimitError{Until: until}
		}
	}

	return &RateLimitError{Until: now.Add(defaultRateLimitWait)}
}

func (c *Client) clock() time.Time {
	if c.now != nil {
		return c.now()
	}

	return time.Now()
}

func firstHeader(header http.Header, names ...string) string {
	for _, name := range names {
		if value := header.Get(name); value != "" {
			return value
		}
	}

	return ""
}
