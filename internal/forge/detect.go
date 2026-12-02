package forge

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Kind is het soort forge.
type Kind string

// De soorten forges.
const (
	// Unknown: (nog) niet te zeggen, bijvoorbeeld omdat de server niet te bereiken was.
	Unknown Kind = ""
	GitHub  Kind = "github"
	GitLab  Kind = "gitlab"
	// Forgejo is Forgejo of Gitea, zoals Codeberg: dezelfde API.
	Forgejo   Kind = "forgejo"
	Bitbucket Kind = "bitbucket"
	Azure     Kind = "azure"
	// None: de server gaf antwoord, maar is geen forge die de app kent.
	None Kind = "none"
)

// KnownKind herkent de grote forges aan hun host, zonder iets te vragen; Unknown voor een andere.
func KnownKind(host string) Kind {
	switch strings.ToLower(host) {
	case "github.com", "www.github.com", "ssh.github.com":
		return GitHub
	case "gitlab.com", "altssh.gitlab.com":
		return GitLab
	case "codeberg.org":
		return Forgejo
	case "bitbucket.org", "ssh.bitbucket.org", "altssh.bitbucket.org":
		return Bitbucket
	case "dev.azure.com", "ssh.dev.azure.com":
		return Azure
	}
	if strings.HasSuffix(host, ".visualstudio.com") {
		return Azure
	}

	return Unknown
}

// Memory onthoudt per host welke forge het is, tussen sessies: de instellingen van de app.
type Memory interface {
	// ForgeKind geeft wat er voor host onthouden is; leeg als er niets is.
	ForgeKind(host string) (string, error)
	SetForgeKind(host, kind string) error
}

// probeTimeout is hoe lang de vraag aan een onbekende server mag duren.
const probeTimeout = 8 * time.Second

// retryProbe is hoe lang de app wacht voor hij een server die niet antwoordde opnieuw vraagt.
const retryProbe = 10 * time.Minute

// maxProbeBody is hoeveel van een antwoord op de vraag de app leest; de echte zijn klein.
const maxProbeBody = 64 << 10

// Detector herkent de forge van een remote. Een Detector is veilig voor gelijktijdig gebruik.
type Detector struct {
	HTTP   *http.Client
	Memory Memory
	// UserAgent gaat mee met elke vraag aan een server.
	UserAgent string
	// AllowPrivate beslist of een onbekende host met een privé- of loopbackadres (IsPrivateHost) gevraagd
	// mag worden; een vijandige kloon kan de app zo naar het eigen netwerk laten kijken. Nil: alles mag.
	// Een host waarvan de soort al onthouden is, wordt niet gevraagd en dus ook hier niet gecontroleerd.
	AllowPrivate func(host string) bool

	mu sync.Mutex
	// known is wat deze sessie al vroeg, ook als het geheugen het niet kon bewaren.
	known map[string]Kind
	// failed zijn hosts die geen antwoord gaven, met wanneer de app het weer mag proberen.
	failed map[string]time.Time
	// probing zijn hosts die nu gevraagd worden; wie hetzelfde wil weten, wacht.
	probing map[string]chan struct{}
	// now is te vervangen in tests.
	now func() time.Time
}

// Detect geeft het soort forge van remote: meteen voor een bekende host, anders wat er voor de host
// onthouden is, en anders vraagt hij het één keer aan de server (GitLab /api/v4/version,
// Forgejo en Gitea /api/v1/version, GitHub Enterprise /api/v3/meta) en onthoudt hij het antwoord.
// Unknown als het nu niet te zeggen is; None als de server geen forge is die de app kent.
func (d *Detector) Detect(ctx context.Context, remote Remote) Kind {
	if kind := KnownKind(remote.Host); kind != Unknown {
		return kind
	}

	host := remote.WebHost()
	for {
		if kind := d.remembered(host); kind != Unknown {
			return kind
		}
		if d.AllowPrivate != nil && IsPrivateHost(host) && !d.AllowPrivate(host) {
			return Unknown
		}

		d.mu.Lock()
		if d.failed == nil {
			d.known, d.failed, d.probing = map[string]Kind{}, map[string]time.Time{}, map[string]chan struct{}{}
		}
		if kind, ok := d.known[host]; ok {
			d.mu.Unlock()
			return kind
		}
		if until, ok := d.failed[host]; ok && d.clock().Before(until) {
			d.mu.Unlock()
			return Unknown
		}
		wait, busy := d.probing[host]
		if !busy {
			done := make(chan struct{})
			d.probing[host] = done
			d.mu.Unlock()

			return d.probeAndRemember(ctx, remote, host, done)
		}
		d.mu.Unlock()

		// Een ander vraagt het al; daarna staat het antwoord bij known of bij failed.
		select {
		case <-wait:
		case <-ctx.Done():
			return Unknown
		}
	}
}

func (d *Detector) probeAndRemember(ctx context.Context, remote Remote, host string, done chan struct{}) Kind {
	kind, sure := d.probe(ctx, remote.WebURL())

	d.mu.Lock()
	defer d.mu.Unlock()
	defer close(done)
	delete(d.probing, host)

	if !sure {
		d.failed[host] = d.clock().Add(retryProbe)
		return Unknown
	}
	d.known[host] = kind
	if d.Memory != nil {
		// Lukt bewaren niet, dan geldt het antwoord alleen deze sessie.
		_ = d.Memory.SetForgeKind(host, string(kind))
	}

	return kind
}

func (d *Detector) remembered(host string) Kind {
	if d.Memory == nil {
		return Unknown
	}

	kind, err := d.Memory.ForgeKind(host)
	if err != nil {
		return Unknown
	}

	switch k := Kind(kind); k {
	case GitHub, GitLab, Forgejo, Bitbucket, Azure, None:
		return k
	default:
		return Unknown
	}
}

func (d *Detector) clock() time.Time {
	if d.now != nil {
		return d.now()
	}

	return time.Now()
}

// probeAnswer is wat één vraag aan de server opleverde.
type probeAnswer struct {
	match bool
	// failed: geen antwoord (geen verbinding, time-out). Een HTTP-fout is wel een antwoord.
	failed bool
}

// probe vraagt de drie API's tegelijk. Sure is onwaar als een server niet antwoordde en ook geen
// andere vraag een forge opleverde: dan valt er nu niets te zeggen.
func (d *Detector) probe(ctx context.Context, base string) (kind Kind, sure bool) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	// Op volgorde van voorrang: een server die op meer dan één lijkt, is de eerste.
	probes := []struct {
		kind  Kind
		path  string
		check func(*http.Response, []byte) bool
	}{
		{Forgejo, "/api/v1/version", isForgejoVersion},
		{GitLab, "/api/v4/version", isGitLabVersion},
		{GitHub, "/api/v3/meta", isGitHubMeta},
	}

	answers := make([]probeAnswer, len(probes))
	var wg sync.WaitGroup
	for i, p := range probes {
		wg.Go(func() {
			answers[i] = d.ask(ctx, base+p.path, p.check)
		})
	}
	wg.Wait()

	sure = true
	for i, answer := range answers {
		if answer.match {
			return probes[i].kind, true
		}
		if answer.failed {
			sure = false
		}
	}
	if !sure {
		return Unknown, false
	}

	return None, true
}

func (d *Detector) ask(ctx context.Context, target string, check func(*http.Response, []byte) bool) probeAnswer {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return probeAnswer{failed: true}
	}
	req.Header.Set("Accept", "application/json")
	if d.UserAgent != "" {
		req.Header.Set("User-Agent", d.UserAgent)
	}

	httpClient := d.HTTP
	if d.AllowPrivate != nil {
		// Ook een naam die naar een privéadres wijst, mag de app niet blind laten vragen.
		httpClient = guardPrivate(httpClient, d.AllowPrivate)
	}

	client := safeClient(httpClient)
	resp, err := client.Do(req)
	if err != nil {
		return probeAnswer{failed: true}
	}
	defer resp.Body.Close() //nolint:errcheck // Alleen gelezen.

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProbeBody))
	if err != nil {
		return probeAnswer{failed: true}
	}

	return probeAnswer{match: check(resp, body)}
}

// isForgejoVersion: Forgejo en Gitea geven {"version": "…"}, ook zonder login.
func isForgejoVersion(resp *http.Response, body []byte) bool {
	var answer struct {
		Version string `json:"version"`
	}

	return resp.StatusCode == http.StatusOK && json.Unmarshal(body, &answer) == nil && answer.Version != ""
}

// isGitLabVersion: GitLab geeft de versie alleen met login; zonder login is het een 401 met de
// melding van GitLab zelf.
func isGitLabVersion(resp *http.Response, body []byte) bool {
	var answer struct {
		Version  string `json:"version"`
		Revision string `json:"revision"`
		Message  string `json:"message"`
	}
	if json.Unmarshal(body, &answer) != nil {
		return false
	}

	switch resp.StatusCode {
	case http.StatusOK:
		return answer.Version != "" && answer.Revision != ""
	case http.StatusUnauthorized:
		return answer.Message == "401 Unauthorized"
	default:
		return false
	}
}

// isGitHubMeta: GitHub Enterprise Server noemt zijn versie in een header, ook als de API een login
// wil; anders staat hij in /meta.
func isGitHubMeta(resp *http.Response, body []byte) bool {
	if resp.Header.Get("X-GitHub-Enterprise-Version") != "" {
		return true
	}

	var answer map[string]json.RawMessage
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &answer) != nil {
		return false
	}
	_, installed := answer["installed_version"]
	_, password := answer["verifiable_password_authentication"]

	return installed || password
}
