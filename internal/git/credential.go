package git

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
)

// ErrNoCredential betekent dat git na het vragen geen wachtwoord of token had: de gebruiker
// annuleerde, of er was niemand om het te vragen.
var ErrNoCredential = errors.New("git: no credential was given")

// SignIn vraagt git om een login voor url, zoals een fetch dat zou doen: eerst de credential
// helpers (de Git Credential Manager toont dan zijn eigen venster, bijvoorbeeld om in de browser
// aan te melden), en anders askpass. Wat git kreeg, gaat met approve naar de helpers, die het
// bewaren. Het geheim zelf komt niet terug; alleen de gebruikersnaam.
func (r *Runner) SignIn(ctx context.Context, url, username string) (string, error) {
	request, err := credentialInput(map[string]string{"url": url, "username": username})
	if err != nil {
		return "", err
	}

	out, err := r.RunInput(ctx, credentialDir(), request, "credential", "fill")
	if err != nil {
		return "", err
	}

	fields := parseCredential(out)
	if fields["password"] == "" {
		return "", ErrNoCredential
	}

	// Precies wat fill gaf terug naar approve, zoals `git credential fill | git credential approve`:
	// zo komen ook velden als password_expiry_utc en oauth_refresh_token bij de helper.
	if _, err := r.RunInput(ctx, credentialDir(), out, "credential", "approve"); err != nil {
		return "", err
	}

	return fields["username"], nil
}

// StoredCredential geeft het wachtwoord of token dat de credential helpers al voor url hebben,
// zonder iets te vragen: geen venster van de Git Credential Manager, geen askpass, geen terminal
// (quietEnv). Hebben ze niets, dan ErrNoCredential. Er gaat niets terug naar de helpers: geen
// approve, en vooral geen reject, ook niet als een forge het token later weigert. Een reject zou
// de login ook voor git zelf weggooien.
func (r *Runner) StoredCredential(ctx context.Context, url string) (string, error) {
	request, err := credentialInput(map[string]string{"url": url})
	if err != nil {
		return "", err
	}

	out, err := r.runEnv(ctx, credentialDir(), false, request, []string{"credential", "fill"}, quietEnv)
	var gitErr *Error
	if errors.As(err, &gitErr) {
		// Zonder login vraagt git erom, en dat mag hier niet: "terminal prompts disabled".
		return "", ErrNoCredential
	}
	if err != nil {
		return "", err
	}

	password := parseCredential(out)["password"]
	if password == "" {
		return "", ErrNoCredential
	}

	return password, nil
}

// ApproveCredential bewaart een login voor url bij de credential helpers.
func (r *Runner) ApproveCredential(ctx context.Context, url, username, password string) error {
	if username == "" || password == "" {
		return errors.New("git: a credential needs a username and a password")
	}

	request, err := credentialInput(map[string]string{"url": url, "username": username, "password": password})
	if err != nil {
		return err
	}

	_, err = r.RunInput(ctx, credentialDir(), request, "credential", "approve")

	return err
}

// RejectCredential laat de credential helpers de login voor url vergeten; met een gebruikersnaam
// in url alleen die van die gebruiker.
func (r *Runner) RejectCredential(ctx context.Context, url string) error {
	request, err := credentialInput(map[string]string{"url": url})
	if err != nil {
		return err
	}

	_, err = r.RunInput(ctx, credentialDir(), request, "credential", "reject")

	return err
}

// ProtectsCredentialProtocol zegt of git een carriage return in een veld van het
// credential-protocol weigert. Dat is de fix voor CVE-2024-52006 (git 2.48.1 en de backports van
// januari 2025): oudere git geeft "%0d" uit een URL door aan de helper, en een helper die een losse
// CR als regeleinde leest (zoals de Git Credential Manager) ziet dan een veld dat er niet stond.
// De test gebruikt alleen de helper "!true", zodat er geen echte login bij komt.
func (r *Runner) ProtectsCredentialProtocol(ctx context.Context) (bool, error) {
	probe := []byte("url=https://probe%0d@example.invalid\n\n")
	_, err := r.runEnv(ctx, credentialDir(), false, probe, []string{"-c", "credential.helper=", "-c", "credential.helper=!true", "credential", "reject"}, quietEnv)

	var gitErr *Error
	switch {
	case err == nil:
		return false, nil
	case errors.As(err, &gitErr) && strings.Contains(gitErr.Stderr, "carriage return"):
		return true, nil
	default:
		return false, err
	}
}

// WincredPatched zegt of git-credential-wincred van deze versie de buffer overflow van
// CVE-2025-48386 niet meer heeft: 2.50.1, of een van de backports van juli 2025.
func (v Version) WincredPatched() bool {
	if v.Major != 2 {
		return v.Major > 2
	}

	backports := map[int]int{43: 7, 44: 4, 45: 4, 46: 4, 47: 3, 48: 2, 49: 1, 50: 1}
	if patch, ok := backports[v.Minor]; ok {
		return v.Patch >= patch
	}

	return v.Minor > 50
}

// CredentialHelpers geeft de credential helpers die git gebruikt, in volgorde. Een lege waarde in
// de config maakt de lijst tot dan toe leeg; dat doet git ook.
func (r *Runner) CredentialHelpers(ctx context.Context) ([]string, error) {
	out, err := r.Read(ctx, credentialDir(), "config", "--get-all", "-z", "credential.helper")
	if isExit(err, 1) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var helpers []string
	for _, value := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if value == "" {
			helpers = nil
			continue
		}
		helpers = append(helpers, value)
	}

	return helpers, nil
}

// GlobalConfig geeft een waarde uit de config buiten een repository (globaal, systeem); leeg als
// hij niet ingesteld is.
func (r *Runner) GlobalConfig(ctx context.Context, key string) (string, error) {
	out, err := r.Read(ctx, credentialDir(), "config", "--get", key)
	if isExit(err, 1) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// credentialDir is de map waarin git de credential-commando's draait: buiten elke repository,
// zodat alleen de globale en de systeemconfig gelden, zoals bij een nieuwe clone. De werkmap van
// de app zelf kan in een repository liggen (bij `wails3 dev` is dat deze).
func credentialDir() string {
	return os.TempDir()
}

// credentialInput maakt de invoer voor git credential: regels "sleutel=waarde" en een lege regel.
// Een regeleinde of NUL in een waarde zou een eigen veld kunnen toevoegen, en wordt geweigerd.
func credentialInput(fields map[string]string) ([]byte, error) {
	var b bytes.Buffer

	// Vaste volgorde: url eerst, want git leest velden die daarna komen eroverheen.
	for _, key := range []string{"url", "username", "password"} {
		value := fields[key]
		if value == "" {
			continue
		}
		if strings.ContainsAny(value, "\r\n\x00") {
			return nil, errors.New("git: a credential field cannot contain a line break")
		}
		b.WriteString(key + "=" + value + "\n")
	}
	b.WriteString("\n")

	return b.Bytes(), nil
}

// parseCredential leest de uitvoer van git credential fill.
func parseCredential(out []byte) map[string]string {
	fields := map[string]string{}

	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		key, value, ok := strings.Cut(strings.TrimSuffix(scanner.Text(), "\r"), "=")
		if ok {
			fields[key] = value
		}
	}

	return fields
}

// AuthProblem is een remote die de gebruiker niet binnenliet.
type AuthProblem struct {
	// Remote is de URL bij HTTP(S), of "gebruiker@host" bij SSH; leeg als git het niet noemde.
	Remote string
	// SSH: ssh weigerde de sleutel. Anders weigerde een HTTP(S)-server de login.
	SSH bool
}

var (
	// HTTP(S): de login klopt niet, of er was geen login en niemand om hem te vragen.
	httpAuthFailed = regexp.MustCompile(`(?:Authentication failed for|could not read (?:Username|Password) for) '([^']+)'`)
	// HTTP(S): 401 of 403 zonder de melding hierboven. Bij GitHub is 403 vaak: ingelogd met een
	// ander account dan dat toegang heeft ("Permission to … denied to …").
	httpDenied = regexp.MustCompile(`unable to access '([^']+)': The requested URL returned error: 40[13]`)
	// SSH: "git@github.com: Permission denied (publickey)."
	sshDenied = regexp.MustCompile(`(?m)^(?:([^\s:]+@[^\s:]+): )?Permission denied \((?:publickey|[a-z-]+,publickey)[^)]*\)`)
)

// FindAuthProblem zegt of een melding van git betekent dat de remote de gebruiker niet binnenliet.
// Alleen voor de Engelse meldingen; een vertaalde git valt terug op een gewone fout.
func FindAuthProblem(stderr string) (AuthProblem, bool) {
	if match := httpAuthFailed.FindStringSubmatch(stderr); match != nil {
		return AuthProblem{Remote: match[1]}, true
	}
	if match := httpDenied.FindStringSubmatch(stderr); match != nil {
		return AuthProblem{Remote: match[1]}, true
	}
	if match := sshDenied.FindStringSubmatch(stderr); match != nil {
		return AuthProblem{Remote: match[1], SSH: true}, true
	}

	return AuthProblem{}, false
}

// MissingIdentity zegt of git weigerde te committen omdat user.name of user.email ontbreekt.
func MissingIdentity(stderr string) bool {
	for _, marker := range []string{"Please tell me who you are", "Author identity unknown", "Committer identity unknown", "unable to auto-detect email address", "empty ident name"} {
		if strings.Contains(stderr, marker) {
			return true
		}
	}

	return false
}
