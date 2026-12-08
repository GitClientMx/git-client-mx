package services

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/forge"
	"git-client-mx/internal/git"
)

// MaxCIHashes is het grootste aantal commits waarvan CIStatuses in één keer de status geeft: ruim
// wat er in beeld past.
const MaxCIHashes = 200

const (
	// remoteTTL is hoe lang de app de remote-URL van een repository onthoudt.
	remoteTTL = time.Minute
	// adapterTTL is hoe lang een gekozen adapter (met zijn token) geldt; daarna kiest de app
	// opnieuw, zodat een verlopen of nieuw token meetelt.
	adapterTTL = 15 * time.Minute
	// finalTTL, runningTTL en noneTTL zijn hoe lang een status in de cache blijft. Een uitslag
	// verandert zelden (alleen als iemand CI opnieuw draait), een lopende CI snel, en een commit
	// zonder status kan er net een krijgen.
	finalTTL   = 10 * time.Minute
	runningTTL = 15 * time.Second
	noneTTL    = 2 * time.Minute
	// noAccessWait is hoe lang de app een forge die hem niet binnenliet met rust laat.
	noAccessWait = 10 * time.Minute
	// ciConcurrency is hoeveel vragen tegelijk naar een forge gaan.
	ciConcurrency = 4
	// ciTimeout is hoe lang alle vragen van één aanroep samen mogen duren.
	ciTimeout = 20 * time.Second
	// maxCIEntries: bij meer statussen in de cache gaan de verlopen eruit.
	maxCIEntries = 5000
)

// TokenFunc geeft het token dat git al heeft voor de remote met adres url, zonder iets te vragen.
type TokenFunc func(ctx context.Context, url string) (string, error)

// ForgeOptions zijn de onderdelen van een ForgeService.
type ForgeOptions struct {
	// Memory onthoudt per host welke forge het is: de instellingen van de app.
	Memory forge.Memory
	// Token geeft het token voor een HTTPS-remote; nil voor zonder token.
	Token TokenFunc
	// HTTP is de client voor de forges; nil voor een standaardclient met een time-out.
	HTTP *http.Client
	// UserAgent gaat mee met elke vraag aan een forge.
	UserAgent string
	// SSHDir geeft de map met SSH-sleutels; nil voor zonder. Voor AddSigningKey.
	SSHDir func() (string, error)
	// Vault bewaart de tokens die de gebruiker per host zet; nil voor zonder. Zo'n token gaat voor op
	// wat git al heeft, en werkt ook voor een SSH-remote.
	Vault TokenVault
	// Notifier meldt aan de frontend dat de activiteit van een forge veranderde (WatchActivity); nil voor zonder.
	Notifier Notifier
	// AllowPrivate beslist of een onbekende host met een privé- of loopbackadres gevraagd mag worden (zie
	// forge.Detector); nil voor alles toestaan.
	AllowPrivate func(host string) bool
}

// ForgeService vraagt de forge achter de remote van een repository (internal/forge) om de
// CI-status van commits. Lukt dat niet (geen forge die de app kent, geen verbinding, geen toegang,
// een rate limit), dan is er geen status en geen foutmelding.
type ForgeService struct {
	workspace *Workspace
	detector  *forge.Detector
	memory    forge.Memory
	vault     TokenVault
	sshDir    func() (string, error)
	token     TokenFunc
	http      *http.Client
	userAgent string
	now       func() time.Time
	notifier  Notifier
	// trackerBase vervangt in tests het adres van de GraphQL-API van Linear; leeg in de app.
	trackerBase string
	// poll is hoe vaak de poller van de tab Repository vraagt; tests zetten hem korter.
	poll activityPoll

	// resolving houdt het kiezen van een adapter op volgorde: herkennen en het token ophalen
	// gebeuren zo één keer per remote.
	resolving sync.Mutex

	mu sync.Mutex
	// remotes is per repository de remote-URL.
	remotes map[string]cachedRemote
	// targets is per remote-URL de adapter, of nil als er geen forge te vragen is.
	targets map[string]*ciTarget
	// statuses is per remote-URL en commit de laatst bekende status.
	statuses map[string]cachedStatus
	// asking zijn de commits waarnaar nu gevraagd wordt; wie hetzelfde wil weten, wacht.
	asking map[string]chan struct{}
	// activity is per remote-URL het laatste antwoord van RepositoryActivity.
	activity map[string]cachedActivity
	// watches zijn de pollers van de tab Repository, per repository (root).
	watches map[string]*activityWatch
}

type cachedRemote struct {
	url     string
	expires time.Time
}

// ciTarget is de forge van één remote.
type ciTarget struct {
	url     string
	kind    forge.Kind
	adapter forge.Adapter
	// hasToken: de app heeft een token voor deze forge (alleen bij een https-remote).
	hasToken bool
	expires  time.Time
	// blocked: tot dan vraagt de app niets (rate limit, geen toegang). Onder ForgeService.mu.
	blocked time.Time
	// user is de gebruikersnaam van het token op deze host, na de eerste vraag (forge.UserLooker). Onder ForgeService.mu.
	user string
}

type cachedStatus struct {
	state   forge.CIState
	expires time.Time
}

// NewForgeService maakt een ForgeService.
func NewForgeService(workspace *Workspace, options ForgeOptions) *ForgeService {
	client := options.HTTP
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}

	return &ForgeService{
		workspace: workspace,
		detector:  &forge.Detector{HTTP: client, Memory: options.Memory, UserAgent: options.UserAgent, AllowPrivate: options.AllowPrivate},
		memory:    options.Memory,
		vault:     options.Vault,
		sshDir:    options.SSHDir,
		token:     options.Token,
		http:      client,
		userAgent: options.UserAgent,
		now:       time.Now,
		notifier:  notifierOrSilent(options.Notifier),
		poll:      defaultActivityPoll,
		remotes:   map[string]cachedRemote{},
		targets:   map[string]*ciTarget{},
		statuses:  map[string]cachedStatus{},
		asking:    map[string]chan struct{}{},
		activity:  map[string]cachedActivity{},
		watches:   map[string]*activityWatch{},
	}
}

// CIStatuses geeft de CI-status van commits, als volledige hashes. Alleen commits met een status
// staan in het antwoord; een commit die nog op geen remote staat, heeft er geen. Fouten van de
// forge geven geen fout, maar geen status.
func (s *ForgeService) CIStatuses(ctx context.Context, root string, hashes []string) (map[string]forge.CIState, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}
	if len(hashes) > MaxCIHashes {
		return nil, invalidArgument("too many commits")
	}
	for _, hash := range hashes {
		if !git.FullHash(hash) {
			return nil, invalidArgument("not a full commit hash")
		}
	}

	result := map[string]forge.CIState{}
	target := s.target(ctx, root)
	if target == nil || len(hashes) == 0 {
		return result, nil
	}

	unpublished, err := s.workspace.git.Unpublished(ctx, root, hashes)
	if err != nil {
		return result, nil
	}

	ctx, cancel := context.WithTimeout(ctx, ciTimeout)
	defer cancel()

	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, ciConcurrency)
	seen := map[string]bool{}
	for _, hash := range hashes {
		if unpublished[hash] || seen[hash] {
			continue
		}
		seen[hash] = true

		if state, ok := s.cached(target.url, hash); ok {
			if state != forge.CINone {
				result[hash] = state
			}
			continue
		}

		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()

			if state := s.ask(ctx, target, hash); state != forge.CINone {
				mu.Lock()
				result[hash] = state
				mu.Unlock()
			}
		})
	}
	wg.Wait()

	return result, nil
}

// target geeft de forge van de remote van root, of nil als er geen te vragen is.
func (s *ForgeService) target(ctx context.Context, root string) *ciTarget {
	url := s.remoteURL(ctx, root)
	if url == "" {
		return nil
	}

	s.resolving.Lock()
	defer s.resolving.Unlock()

	s.mu.Lock()
	target := s.targets[url]
	s.mu.Unlock()

	if target == nil || !s.now().Before(target.expires) {
		next := s.resolve(ctx, url)

		s.mu.Lock()
		if target != nil {
			// Een rate limit of weigering geldt ook voor de nieuwe adapter.
			next.blocked = target.blocked
		}
		s.targets[url] = next
		s.mu.Unlock()
		target = next
	}

	if target.adapter == nil {
		return nil
	}

	return target
}

// hostTarget is resolve voor een host zonder repository: met een denkbeeldige repository erop, genoeg om de forge te
// herkennen en een token te kiezen. host mag ook "dev.azure.com/organisatie" zijn.
func (s *ForgeService) hostTarget(ctx context.Context, host string) *ciTarget {
	if url, ok := forge.AzureOrganizationURL(host); ok {
		return s.resolve(ctx, url)
	}

	return s.resolve(ctx, "https://"+host+"/x/y")
}

// resolve kiest de adapter voor de remote met adres url: herkent de forge en haalt het token dat
// git al heeft, alleen bij https.
func (s *ForgeService) resolve(ctx context.Context, url string) *ciTarget {
	target := &ciTarget{url: url, expires: s.now().Add(adapterTTL)}

	remote, ok := forge.ParseRemote(url)
	if !ok {
		return target
	}

	client := &forge.Client{HTTP: s.http, UserAgent: s.userAgent}
	kind := s.detector.Detect(ctx, remote)
	adapter, err := forge.NewAdapter(kind, remote, client)
	if err != nil {
		return target
	}
	// Een token dat de gebruiker in Instellingen zette, gaat voor; het werkt ook bij een SSH-remote,
	// want de API zit op de webserver. Anders het token dat git al heeft, alleen bij https.
	if token := s.storedToken(remote); token != "" {
		client.Token = token
		target.hasToken = strings.HasPrefix(remote.WebURL(), "https://")
	} else if remote.Scheme == "https" && s.token != nil && kind != forge.Bitbucket && kind != forge.Azure {
		// Niet bij Bitbucket (git bewaart daar een gebruikersnaam die de API niet wil) en Azure DevOps (git kan er
		// een Entra-token hebben, dat niet als wachtwoord werkt): daar alleen de kluis.
		if token, err := s.token(ctx, url); err == nil {
			client.Token = token
			target.hasToken = token != ""
		}
	}
	target.kind = kind
	target.adapter = adapter

	return target
}

// storedToken is het token dat de gebruiker voor de host (of Azure-organisatie) van remote in de kluis zette; leeg als er
// geen is.
func (s *ForgeService) storedToken(remote forge.Remote) string {
	if s.vault == nil {
		return ""
	}
	// Azure DevOps: een token voor de organisatie gaat voor op dat voor de host.
	if key := forge.AzureTokenKey(remote); key != "" {
		if token := s.vault.Get(key); token != "" {
			return token
		}
	}

	return s.vault.Get(remote.WebHost())
}

func (s *ForgeService) remoteURL(ctx context.Context, root string) string {
	s.mu.Lock()
	cached, ok := s.remotes[root]
	s.mu.Unlock()
	if ok && s.now().Before(cached.expires) {
		return cached.url
	}

	url, err := s.workspace.git.RemoteURL(ctx, root)
	if err != nil {
		url = ""
	}

	s.mu.Lock()
	s.remotes[root] = cachedRemote{url: url, expires: s.now().Add(remoteTTL)}
	s.mu.Unlock()

	return url
}

func (s *ForgeService) cached(url, hash string) (forge.CIState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.statuses[url+"\x00"+hash]
	if !ok || !s.now().Before(entry.expires) {
		return forge.CINone, false
	}

	return entry.state, true
}

// ask vraagt de forge om de status van hash, als een ander het niet al vraagt en de forge niet
// even met rust gelaten moet worden.
func (s *ForgeService) ask(ctx context.Context, target *ciTarget, hash string) forge.CIState {
	key := target.url + "\x00" + hash

	for {
		s.mu.Lock()
		if entry, ok := s.statuses[key]; ok && s.now().Before(entry.expires) {
			s.mu.Unlock()
			return entry.state
		}
		if s.now().Before(target.blocked) {
			s.mu.Unlock()
			return forge.CINone
		}
		wait, busy := s.asking[key]
		if !busy {
			break
		}
		s.mu.Unlock()

		select {
		case <-wait:
		case <-ctx.Done():
			return forge.CINone
		}
	}
	done := make(chan struct{})
	s.asking[key] = done
	s.mu.Unlock()

	state, err := target.adapter.CIStatus(ctx, hash)

	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.asking, key)
	close(done)

	var limit *forge.RateLimitError
	switch {
	case errors.As(err, &limit):
		target.blocked = limit.Until
		return forge.CINone
	case errors.Is(err, forge.ErrNoAccess):
		target.blocked = s.now().Add(noAccessWait)
		return forge.CINone
	case ctx.Err() != nil:
		// Afgebroken of te laat: niets onthouden, de volgende keer opnieuw.
		return forge.CINone
	case err != nil:
		state = forge.CINone
	}

	s.remember(key, state)

	return state
}

// remember zet een status in de cache. Onder s.mu.
func (s *ForgeService) remember(key string, state forge.CIState) {
	now := s.now()
	if len(s.statuses) >= maxCIEntries {
		for k, entry := range s.statuses {
			if !now.Before(entry.expires) {
				delete(s.statuses, k)
			}
		}
	}

	ttl := noneTTL
	switch state {
	case forge.CIPassed, forge.CIFailed:
		ttl = finalTTL
	case forge.CIRunning:
		ttl = runningTTL
	}
	s.statuses[key] = cachedStatus{state: state, expires: now.Add(ttl)}
}

// CommitURL geeft de pagina op de forge waar de CI van commit hash te zien is, voor een klik op de
// status. Leeg als de remote geen forge heeft die de app kent. De commit moet gepubliceerd zijn:
// anders kent de forge hem niet.
func (s *ForgeService) CommitURL(ctx context.Context, root, hash string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}
	if !git.FullHash(hash) {
		return "", invalidArgument("not a full commit hash")
	}

	target := s.target(ctx, root)
	if target == nil {
		return "", nil
	}
	remote, ok := forge.ParseRemote(target.url)
	if !ok {
		return "", nil
	}

	return forge.CommitURL(target.kind, remote, hash), nil
}

// FileURL geeft de pagina op de forge van bestand of map item zoals het in commit hash stond, om te delen. Leeg als de
// remote geen forge heeft die de app kent. De commit moet gepubliceerd zijn: anders kent de forge hem niet.
func (s *ForgeService) FileURL(ctx context.Context, root, hash, item string, folder bool) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}
	if !git.FullHash(hash) {
		return "", invalidArgument("not a full commit hash")
	}
	if err := validPath(item); err != nil {
		return "", err
	}

	target := s.target(ctx, root)
	if target == nil {
		return "", nil
	}
	remote, ok := forge.ParseRemote(target.url)
	if !ok {
		return "", nil
	}

	return forge.FileURL(target.kind, remote, hash, item, folder), nil
}
