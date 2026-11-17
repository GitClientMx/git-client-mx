package services

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"git-client-mx/internal/credstore"
	"git-client-mx/internal/git"
)

// oauthUser is de gebruikersnaam die de Git Credential Manager bewaart bij een login via de
// browser (OAuth) bij een host zonder eigen provider, zoals Forgejo of Gitea.
const oauthUser = "OAUTH_USER"

// refreshPrefix staat voor de host in de doelnaam van een OAuth-refresh-token van de Git
// Credential Manager: "git:https://refresh_token.codeberg.org".
const refreshPrefix = "refresh_token."

// signInTimeout is hoe lang aanmelden mag duren: de gebruiker meldt zich misschien in de browser
// aan, met tweestapsverificatie.
const signInTimeout = 10 * time.Minute

// LoginStore is waar de logins van git staan: Windows Referentiebeheer, of een nep-versie in tests.
type LoginStore interface {
	List(prefix string) ([]credstore.Entry, error)
	Delete(target string) error
}

// Login is een opgeslagen login voor een HTTP(S)-host.
type Login struct {
	// ID is de doelnaam in Windows Referentiebeheer; RemoveLogin vraagt hem terug.
	ID string `json:"id"`
	// URL is protocol, host en eventueel pad, zonder gebruikersnaam: "https://github.com".
	URL  string `json:"url"`
	Host string `json:"host"`
	// Username is leeg als er alleen een refresh-token is.
	Username string `json:"username"`
	// OAuth: aangemeld via de browser; de Git Credential Manager vernieuwt het token zelf.
	OAuth   bool      `json:"oauth"`
	Updated time.Time `json:"updated"`

	// refreshID is de doelnaam van het refresh-token van deze host, zoals hij in Referentiebeheer
	// staat; leeg zonder token.
	refreshID string
}

// LoginProblem zegt waarom de app de opgeslagen logins niet kan tonen.
type LoginProblem string

// De problemen.
const (
	LoginProblemNone LoginProblem = ""
	// LoginProblemUnsupported: geen Windows, dus geen Referentiebeheer.
	LoginProblemUnsupported LoginProblem = "unsupported"
	// LoginProblemNoHelper: git heeft geen credential helper en vraagt elke keer opnieuw.
	LoginProblemNoHelper LoginProblem = "noHelper"
	// LoginProblemOtherHelper: de helper bewaart logins ergens anders (store, cache, gpg).
	LoginProblemOtherHelper LoginProblem = "otherHelper"
)

// Logins is wat git met logins voor HTTP(S) doet, en de logins zelf.
type Logins struct {
	// Helpers zijn de credential helpers van git, zoals ["manager"].
	Helpers []string `json:"helpers"`
	// Manager: een van de helpers is de Git Credential Manager.
	Manager bool         `json:"manager"`
	Problem LoginProblem `json:"problem"`
	Logins  []Login      `json:"logins"`
	// GitVersion is de versie van git, zoals "2.54.0.windows.1".
	GitVersion string `json:"gitVersion"`
	// Outdated: deze git mist beveiligingsfixes voor logins. Hij geeft een carriage return uit een
	// URL door aan de helper (CVE-2024-52006), of zijn git-credential-wincred kan overlopen
	// (CVE-2025-48386).
	Outdated bool `json:"outdated"`
}

// CredentialService beheert de logins die git voor HTTP(S)-remotes gebruikt. Ze staan bij de
// credential helper (meestal de Git Credential Manager, in Windows Referentiebeheer); de app
// bewaart zelf niets. Lezen kan uit Referentiebeheer; bewaren en vergeten gaat via
// `git credential`, zodat elke helper meedoet.
type CredentialService struct {
	git   *git.Runner
	store LoginStore

	mu sync.Mutex
	// probed onthoudt per git-versie of git het credential-protocol beschermt; de test start een
	// eigen git-proces, en de versie verandert pas als de gebruiker git bijwerkt.
	probed map[string]bool
}

// NewCredentialService maakt een CredentialService.
func NewCredentialService(runner *git.Runner, store LoginStore) *CredentialService {
	return &CredentialService{git: runner, store: store}
}

// Logins geeft de credential helpers en de opgeslagen logins.
func (s *CredentialService) Logins(ctx context.Context) (Logins, error) {
	helpers, err := s.git.CredentialHelpers(ctx)
	if err != nil {
		return Logins{}, toError(err)
	}

	result := Logins{Helpers: helpers, Logins: []Login{}}
	if result.Helpers == nil {
		result.Helpers = []string{}
	}

	result.GitVersion, result.Outdated, err = s.safety(ctx, helpers)
	if err != nil {
		return Logins{}, toError(err)
	}

	stored := false
	for _, helper := range helpers {
		name := strings.ToLower(helper)
		if strings.Contains(name, "manager") {
			result.Manager = true
		}
		if strings.Contains(name, "manager") || strings.Contains(name, "wincred") {
			stored = true
		}
	}

	switch {
	case len(helpers) == 0:
		result.Problem = LoginProblemNoHelper
		return result, nil
	case !stored:
		result.Problem = LoginProblemOtherHelper
		return result, nil
	}

	// Bij de Git Credential Manager kan de opslag ook iets anders zijn dan Referentiebeheer.
	if result.Manager {
		store, err := s.git.GlobalConfig(ctx, "credential.credentialStore")
		if err != nil {
			return Logins{}, toError(err)
		}
		if store != "" && !strings.EqualFold(store, "wincredman") {
			result.Problem = LoginProblemOtherHelper
			return result, nil
		}
	}

	logins, err := s.list(ctx)
	if errors.Is(err, credstore.ErrUnsupported) {
		result.Problem = LoginProblemUnsupported
		return result, nil
	}
	if err != nil {
		return Logins{}, toError(err)
	}
	result.Logins = logins

	return result, nil
}

// safety geeft de versie van git en of die beveiligingsfixes voor logins mist: de bescherming van
// het credential-protocol (gemeten, niet afgeleid uit het nummer: Git for Windows en
// Linux-distributies brengen fixes ook uit onder een ouder versienummer), en bij
// git-credential-wincred de fix van juli 2025.
func (s *CredentialService) safety(ctx context.Context, helpers []string) (string, bool, error) {
	version, err := s.git.Version(ctx)
	if err != nil {
		return "", false, err
	}

	s.mu.Lock()
	protected, known := s.probed[version.Raw]
	s.mu.Unlock()

	if !known {
		protected, err = s.git.ProtectsCredentialProtocol(ctx)
		if err != nil {
			return "", false, err
		}

		s.mu.Lock()
		if s.probed == nil {
			s.probed = map[string]bool{}
		}
		s.probed[version.Raw] = protected
		s.mu.Unlock()
	}

	wincred := slices.ContainsFunc(helpers, func(helper string) bool { return strings.Contains(strings.ToLower(helper), "wincred") })

	return version.Raw, !protected || (wincred && !version.WincredPatched()), nil
}

// SaveLogin bewaart een gebruikersnaam met een wachtwoord of token voor een host, via de
// credential helpers. Een bestaande login van die gebruiker wordt vervangen.
func (s *CredentialService) SaveLogin(ctx context.Context, rawURL, username, secret string) error {
	target, err := loginURL(rawURL)
	if err != nil {
		return err
	}
	if strings.TrimSpace(username) == "" || secret == "" {
		return invalidArgument("a login needs a username and a password or token")
	}

	return toError(s.git.ApproveCredential(ctx, target, strings.TrimSpace(username), secret))
}

// SignIn meldt aan bij een host zoals git dat bij een fetch zou doen: de Git Credential Manager
// toont zijn eigen venster (aanmelden in de browser, of een token), en anders vraagt de app het in
// een dialoog. Wat werkt, bewaart de helper. Geeft de gebruikersnaam.
func (s *CredentialService) SignIn(ctx context.Context, rawURL, username string) (string, error) {
	target, err := loginURL(rawURL)
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, signInTimeout)
	defer cancel()

	name, err := s.git.SignIn(ctx, target, strings.TrimSpace(username))
	var gitErr *git.Error
	switch {
	case errors.Is(err, git.ErrNoCredential):
		return "", &Error{Code: CodeAborted}
	case errors.As(err, &gitErr) && strings.Contains(gitErr.Stderr, "could not read"):
		// Niemand gaf antwoord: de dialoog is geannuleerd.
		return "", &Error{Code: CodeAborted}
	case err != nil:
		return "", toError(err)
	}

	return name, nil
}

// RemoveLogin verwijdert een opgeslagen login. Het id moet in de lijst van Logins staan: zo kan de
// frontend geen willekeurige referentie verwijderen. Bij een login via de browser gaat het
// refresh-token mee, anders maakt de Git Credential Manager de login er stilletjes weer mee aan.
func (s *CredentialService) RemoveLogin(ctx context.Context, id string) error {
	logins, err := s.list(ctx)
	if err != nil {
		return toError(err)
	}

	index := slices.IndexFunc(logins, func(login Login) bool { return login.ID == id })
	if index < 0 {
		return &Error{Code: CodeNotFound, Detail: "this login is no longer stored"}
	}

	return toError(s.remove(ctx, logins, []Login{logins[index]}))
}

// Forget laat git de login voor een remote vergeten, na een fout waarbij de remote de login
// weigerde. De volgende fetch, pull of push vraagt dan opnieuw. remote is de URL uit die fout;
// staat er een gebruikersnaam in, dan alleen de login van die gebruiker, anders alle logins voor
// de host.
func (s *CredentialService) Forget(ctx context.Context, remote string) error {
	// Een SSH-remote ("git@github.com") heeft geen login om te vergeten; loginURL zou er https van
	// maken.
	lower := strings.ToLower(strings.TrimSpace(remote))
	if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") {
		return invalidArgument("only an HTTP(S) remote has a login to forget")
	}

	target, err := loginURL(remote)
	if err != nil {
		return err
	}

	// Eerst via git, zodat ook een helper die niet in Referentiebeheer bewaart het vergeet.
	if err := s.git.RejectCredential(ctx, target); err != nil {
		return toError(err)
	}

	logins, err := s.list(ctx)
	if errors.Is(err, credstore.ErrUnsupported) {
		return nil
	}
	if err != nil {
		return toError(err)
	}

	parsed, _ := url.Parse(target)
	user := parsed.User.Username()
	base := hostBase(parsed.Scheme, parsed.Host)

	var forget []Login
	for _, login := range logins {
		// Hoofdletters maken bij een host en bij de meeste gebruikersnamen niet uit; liever een
		// login te veel vergeten dan de oude stilletjes houden.
		if loginBase(login) == base && (user == "" || strings.EqualFold(login.Username, user)) {
			forget = append(forget, login)
		}
	}

	return toError(s.remove(ctx, logins, forget))
}

// list leest de logins uit Referentiebeheer, met de refresh-tokens bij hun host. De doelnamen
// beginnen met de namespace: "git", tenzij credential.namespace iets anders zegt.
func (s *CredentialService) list(ctx context.Context) ([]Login, error) {
	namespace, err := s.git.GlobalConfig(ctx, "credential.namespace")
	if err != nil {
		return nil, err
	}
	if namespace == "" {
		namespace = "git"
	}

	entries, err := s.store.List(namespace + ":")
	if err != nil {
		return nil, err
	}

	return parseLogins(namespace, entries), nil
}

// remove verwijdert logins uit Referentiebeheer, met het refresh-token van hun host als het een
// login via de browser was of als er voor die host niets overblijft.
func (s *CredentialService) remove(ctx context.Context, all, logins []Login) error {
	for _, login := range logins {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.store.Delete(login.ID); err != nil {
			return err
		}
	}

	for _, login := range logins {
		if login.refreshID == "" {
			continue
		}
		others := slices.ContainsFunc(all, func(other Login) bool {
			return loginBase(other) == loginBase(login) && !slices.ContainsFunc(logins, func(gone Login) bool { return gone.ID == other.ID })
		})
		if !login.OAuth && others {
			continue
		}
		// Het token mag er al niet meer zijn, bijvoorbeeld na een andere login van dezelfde host.
		if err := s.store.Delete(login.refreshID); err != nil {
			return err
		}
	}

	return nil
}

// parseLogins maakt van de referenties met doelnamen als "git:https://jan@github.com" logins.
// Een refresh-token komt bij de login voor dezelfde host; zonder login wordt het er zelf een, zodat
// het te verwijderen is. Wat geen URL is, valt weg. Host en URL zijn genormaliseerd (kleine
// letters, zonder standaardpoort), zodat ze met een remote te vergelijken zijn; het ID is de
// doelnaam zoals hij in Referentiebeheer staat.
func parseLogins(namespace string, entries []credstore.Entry) []Login {
	var logins []Login
	tokens := map[string]credstore.Entry{}

	for _, entry := range entries {
		rest, ok := strings.CutPrefix(entry.Target, namespace+":")
		if !ok {
			continue
		}
		parsed, err := url.Parse(rest)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			continue
		}

		if host, isToken := strings.CutPrefix(strings.ToLower(parsed.Host), refreshPrefix); isToken {
			tokens[hostBase(parsed.Scheme, host)] = entry
			continue
		}

		username := entry.UserName
		if username == "" {
			username = parsed.User.Username()
		}
		base := hostBase(parsed.Scheme, parsed.Host)
		logins = append(logins, Login{
			ID:       entry.Target,
			URL:      base + strings.TrimSuffix(parsed.EscapedPath(), "/"),
			Host:     strings.TrimPrefix(base, parsed.Scheme+"://"),
			Username: username,
			OAuth:    username == oauthUser,
			Updated:  entry.Written,
		})
	}

	for i, login := range logins {
		if token, ok := tokens[loginBase(login)]; ok {
			logins[i].OAuth = true
			logins[i].refreshID = token.Target
		}
	}
	for base, entry := range tokens {
		if slices.ContainsFunc(logins, func(login Login) bool { return loginBase(login) == base }) {
			continue
		}
		parsed, _ := url.Parse(base)
		logins = append(logins, Login{ID: entry.Target, URL: base, Host: parsed.Host, OAuth: true, Updated: entry.Written})
	}

	slices.SortFunc(logins, func(a, b Login) int {
		return cmp.Or(strings.Compare(a.Host, b.Host), strings.Compare(a.URL, b.URL), strings.Compare(strings.ToLower(a.Username), strings.ToLower(b.Username)))
	})

	return logins
}

// loginBase is protocol en host van een login: "https://github.com".
func loginBase(login Login) string {
	parsed, err := url.Parse(login.URL)
	if err != nil {
		return login.URL
	}

	return hostBase(parsed.Scheme, parsed.Host)
}

// hostBase is protocol en host zoals een host te vergelijken is: in kleine letters, zonder de
// standaardpoort. "https://GitHub.com:443" en "https://github.com" zijn dezelfde.
func hostBase(scheme, host string) string {
	scheme = strings.ToLower(scheme)
	host = strings.ToLower(host)

	if (scheme == "https" && strings.HasSuffix(host, ":443")) || (scheme == "http" && strings.HasSuffix(host, ":80")) {
		host = host[:strings.LastIndex(host, ":")]
	}

	return scheme + "://" + host
}

// loginURL controleert een adres voor een login: http of https, met een host en zonder
// wachtwoord erin. Een pad mag (voor credential.useHttpPath); query en fragment vallen weg.
//
// Een stuurteken, ook gecodeerd ("%0d"), wordt geweigerd: git vóór de fix voor CVE-2024-52006 geeft
// een carriage return in de gebruikersnaam of het pad door aan de helper, en die kan hem lezen als
// een nieuw veld, zoals een andere host.
func loginURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}

	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return "", invalidArgument("enter an address like https://github.com")
	}
	if _, hasPassword := parsed.User.Password(); hasPassword {
		return "", invalidArgument("the address cannot contain a password")
	}
	for _, part := range []string{raw, parsed.User.Username(), parsed.Host, parsed.Path} {
		if strings.ContainsFunc(part, unicode.IsControl) {
			return "", invalidArgument("the address cannot contain control characters")
		}
	}

	parsed.RawQuery = ""
	parsed.Fragment = ""

	return parsed.String(), nil
}
