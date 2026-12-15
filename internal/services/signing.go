package services

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/sshkeys"
)

// Foutcodes rond ondertekende commits (SigningService). Git ondertekent zelf; bij elk commando dat
// een commit maakt (commit, revert, cherry-pick, merge, rebase) zet toError een mislukte
// ondertekening om naar een van deze codes.
const (
	// CodeSigningPassphrase: de sleutel heeft een passphrase en die kwam er niet (geannuleerd of
	// fout), en ssh-agent had hem niet.
	CodeSigningPassphrase = "signing_passphrase"
	// CodeSigningProgram: git kon ssh-keygen (of gpg) niet starten, of de versie is te oud.
	CodeSigningProgram = "signing_program"
	// CodeSigningKeyMissing: user.signingkey staat niet ingesteld of wijst naar een sleutel die er
	// niet meer is.
	CodeSigningKeyMissing = "signing_key_missing"
	// CodeSigningFailed: ondertekenen mislukte om een andere reden; Detail is de melding van git.
	CodeSigningFailed = "signing_failed"
	// CodeSigningGPG: er wordt al met GPG (of X.509) ondertekend; overstappen op SSH vraagt een
	// eigen keuze (SigningRequest.ReplaceGPG).
	CodeSigningGPG = "signing_gpg"
)

// signingError is de *Error bij een mislukte ondertekening.
func signingError(problem git.SigningProblem, stderr string) *Error {
	code := CodeSigningFailed
	switch problem.Kind {
	case git.SigningPassphrase:
		code = CodeSigningPassphrase
	case git.SigningProgramMissing:
		code = CodeSigningProgram
	case git.SigningKeyMissing:
		code = CodeSigningKeyMissing
	}

	return &Error{Code: code, Detail: stderr}
}

// SigningScope is waar de instellingen voor ondertekenen komen te staan.
type SigningScope string

// De scopes.
const (
	SigningGlobal SigningScope = "global"
	SigningLocal  SigningScope = "local"
)

// SigningConfig zijn de instellingen voor ondertekenen in één scope, of zoals git ze gebruikt.
type SigningConfig struct {
	// Format is gpg.format: "" (dan openpgp), "openpgp", "ssh" of "x509".
	Format string `json:"format"`
	// Key is user.signingkey: bij SSH een pad of een letterlijke sleutel, bij GPG een sleutel-ID.
	Key string `json:"key"`
	// Sign is commit.gpgsign; SignSet zegt of hij er staat.
	Sign    bool `json:"sign"`
	SignSet bool `json:"signSet"`
	// AllowedSigners is gpg.ssh.allowedSignersFile.
	AllowedSigners string `json:"allowedSigners"`
}

// GPGKey is een geheime sleutel waarmee git kan ondertekenen: OpenPGP (gpg) of X.509 (gpgsm).
type GPGKey struct {
	// Fingerprint komt in user.signingkey.
	Fingerprint string `json:"fingerprint"`
	// User is de eerste naam van de sleutel, zoals "Naam <mail@example.org>".
	User    string    `json:"user"`
	Created time.Time `json:"created"`
	// Expires is wanneer hij verloopt; nul als hij niet verloopt. Expired: dat is al gebeurd.
	Expires time.Time `json:"expires"`
	Expired bool      `json:"expired"`
}

// gpgFingerprint is wat de app als user.signingkey aanneemt bij GPG: de vingerafdruk of een sleutel-ID,
// hexadecimaal. Een ander woord, zoals een e-mailadres, zou git als zoekterm opvatten.
var gpgFingerprint = regexp.MustCompile(`^[0-9A-Fa-f]{8,64}$`)

// SigningMethod is hoe commits ondertekend worden.
type SigningMethod string

// De manieren.
const (
	SigningOff SigningMethod = "off"
	SigningSSH SigningMethod = "ssh"
	// SigningGPG is GPG of X.509 (gpgsm).
	SigningGPG SigningMethod = "gpg"
)

// SigningInfo is hoe commits ondertekend worden, globaal en in een repository.
type SigningInfo struct {
	Global SigningConfig `json:"global"`
	// Local is leeg zonder repository.
	Local SigningConfig `json:"local"`
	// Effective is wat git in de repository (of daarbuiten) gebruikt, ook uit includeIf of de
	// systeemconfig. SignScope zegt waar commit.gpgsign vandaan komt.
	Effective SigningConfig `json:"effective"`
	SignScope string        `json:"signScope"`
	Method    SigningMethod `json:"method"`
	// KeyName is de sleutel in ~/.ssh die user.signingkey bedoelt; leeg als het er geen van is.
	KeyName string `json:"keyName"`
	// KeyFingerprint is de vingerafdruk van die sleutel, ook als hij niet in ~/.ssh staat.
	KeyFingerprint string `json:"keyFingerprint"`
	// KeyProblem: bij SSH is de sleutel niet te lezen. "missing" (bestand weg of niet ingesteld),
	// "no_public" (geen .pub naast de privésleutel) of "invalid"; leeg als hij goed is.
	KeyProblem string `json:"keyProblem"`
	// AllowedSignersExists: het bestand uit gpg.ssh.allowedSignersFile bestaat.
	AllowedSignersExists bool `json:"allowedSignersExists"`
	// AllowedSignersHasKey: de sleutel om mee te ondertekenen staat in dat bestand, met het
	// e-mailadres van de committer.
	AllowedSignersHasKey bool `json:"allowedSignersHasKey"`
	// AppAllowedSigners is het allowed-signers-bestand dat de app maakt als de gebruiker dat kiest.
	AppAllowedSigners string `json:"appAllowedSigners"`
	// Email is user.email, voor de regel in allowed signers.
	Email string `json:"email"`
}

// SigningAction is wat een SigningRequest doet.
type SigningAction string

// De acties.
const (
	// SigningEnable zet gpg.format=ssh, user.signingkey en commit.gpgsign=true.
	SigningEnable SigningAction = "enable"
	// SigningDisable zet commit.gpgsign uit; gpg.format en user.signingkey blijven, voor tags en
	// om te controleren.
	SigningDisable SigningAction = "disable"
	// SigningVerify maakt alleen het allowed-signers-bestand van de app, met de eigen sleutel.
	SigningVerify SigningAction = "verify"
	// SigningEnableGPG zet gpg.format=openpgp of x509, user.signingkey (de vingerafdruk van een
	// sleutel uit GPGKeys) en commit.gpgsign=true.
	SigningEnableGPG SigningAction = "enable-gpg"
)

// SigningRequest is een wijziging aan het ondertekenen.
type SigningRequest struct {
	Action SigningAction `json:"action"`
	Scope  SigningScope  `json:"scope"`
	// Key is bij SigningEnable de naam van de sleutel in ~/.ssh, zoals "id_ed25519"; bij
	// SigningEnableGPG de vingerafdruk van de sleutel (hexadecimaal).
	Key string `json:"key"`
	// Format is bij SigningEnableGPG "openpgp" (gpg) of "x509" (gpgsm).
	Format string `json:"format"`
	// ReplaceGPG: de gebruiker koos ervoor om GPG-ondertekenen in deze scope te vervangen door SSH.
	ReplaceGPG bool `json:"replaceGPG"`
	// AllowedSigners: bij SigningEnable ook het allowed-signers-bestand van de app maken, zodat de
	// eigen commits als geverifieerd in Historie staan.
	AllowedSigners bool `json:"allowedSigners"`
}

// ConfigChange is één waarde in de git-config die verandert. New leeg: hij gaat weg.
type ConfigChange struct {
	Key string `json:"key"`
	Old string `json:"old"`
	New string `json:"new"`
}

// SigningPlan is wat een SigningRequest verandert, om vooraf te tonen.
type SigningPlan struct {
	Scope   SigningScope   `json:"scope"`
	Changes []ConfigChange `json:"changes"`
	// AllowedSignersFile en AllowedSignersLine: de app zet deze regel in dit bestand; leeg als
	// het niet hoeft.
	AllowedSignersFile string `json:"allowedSignersFile"`
	AllowedSignersLine string `json:"allowedSignersLine"`
	// ReplacesGPG: in deze scope wordt nu met GPG ondertekend; Apply vraagt dan ReplaceGPG.
	ReplacesGPG bool `json:"replacesGPG"`
}

// SignatureState is wat Historie van de handtekening van een commit zegt.
type SignatureState string

// De toestanden. Een commit zonder handtekening staat niet in het antwoord van Signatures.
const (
	SignatureVerified   SignatureState = "verified"
	SignatureUnverified SignatureState = "unverified"
	SignatureBad        SignatureState = "bad"
	SignatureExpired    SignatureState = "expired"
	SignatureRevoked    SignatureState = "revoked"
)

// SignatureReason is waarom een handtekening niet geverifieerd is.
type SignatureReason string

// De redenen.
const (
	// ReasonNoAllowedSigners: een SSH-handtekening, maar git heeft geen allowed-signers-bestand.
	ReasonNoAllowedSigners SignatureReason = "no_allowed_signers"
	// ReasonUnknownKey: de sleutel staat niet in allowed signers, of GPG vertrouwt hem niet.
	ReasonUnknownKey SignatureReason = "unknown_key"
	// ReasonCannotCheck: git kon het niet controleren (geen gpg of ssh-keygen, geen publieke sleutel).
	ReasonCannotCheck SignatureReason = "cannot_check"
)

// Signature is de handtekening van een commit.
type Signature struct {
	State SignatureState `json:"state"`
	// Format is "ssh", "openpgp" of "x509".
	Format string          `json:"format"`
	Reason SignatureReason `json:"reason"`
	// Signer is wie ondertekende: bij SSH het e-mailadres uit allowed signers, bij GPG de naam.
	Signer string `json:"signer"`
	// Key is de sleutel: bij SSH de vingerafdruk, bij GPG de sleutel-ID.
	Key string `json:"key"`
	// OwnKey is de naam van de sleutel in ~/.ssh als het een eigen sleutel is.
	OwnKey string `json:"ownKey"`
}

// MaxSignatureHashes is het grootste aantal commits waarvan Signatures in één keer de handtekening
// geeft: ruim wat er in beeld past.
const MaxSignatureHashes = 200

const (
	// signatureTTL is hoe lang een uitslag in de cache blijft. Een nieuwe sleutel bij GPG ziet de app
	// pas daarna; wat de app zelf verandert (ApplySigning), wist de cache meteen.
	signatureTTL = 10 * time.Minute
	// maxSignatureEntries: bij meer uitslagen in de cache gaan de verlopen eruit.
	maxSignatureEntries = 5000
	// verifyTimeout is hoe lang het controleren van één aanroep mag duren.
	verifyTimeout = 30 * time.Second
	// allowedSignersName is de naam van het allowed-signers-bestand in de map van de app.
	allowedSignersName = "allowed_signers"
)

// SigningService stelt het ondertekenen van commits in (met een SSH-sleutel uit ~/.ssh) en zegt
// per commit of hij ondertekend en geverifieerd is.
type SigningService struct {
	workspace *Workspace
	sshDir    func() (string, error)
	// appDir is de map van de app; daar komt het allowed-signers-bestand als de gebruiker dat kiest.
	appDir string
	now    func() time.Time

	mu    sync.Mutex
	cache map[string]cachedSignature
}

type cachedSignature struct {
	signature Signature
	signed    bool
	expires   time.Time
}

// NewSigningService maakt een SigningService. sshDir geeft de map met SSH-sleutels; appDir is de map
// van de app.
func NewSigningService(workspace *Workspace, sshDir func() (string, error), appDir string) *SigningService {
	return &SigningService{workspace: workspace, sshDir: sshDir, appDir: appDir, now: time.Now, cache: map[string]cachedSignature{}}
}

// Signing geeft hoe commits ondertekend worden; met een root (een open repository) ook in die
// repository.
func (s *SigningService) Signing(ctx context.Context, root string) (SigningInfo, error) {
	dir, err := s.dir(root)
	if err != nil {
		return SigningInfo{}, err
	}

	info, err := s.read(ctx, dir, root != "")

	return info, toError(err)
}

// PlanSigning zegt wat ApplySigning met req zou veranderen, zonder iets te veranderen.
func (s *SigningService) PlanSigning(ctx context.Context, root string, req SigningRequest) (SigningPlan, error) {
	dir, err := s.scopeDir(root, req.Scope)
	if err != nil {
		return SigningPlan{}, err
	}

	plan, err := s.plan(ctx, dir, req)

	return plan, toError(err)
}

// ApplySigning voert req uit: precies wat PlanSigning toont, in de gekozen scope. Globaal alleen
// als de gebruiker dat koos; overstappen van GPG op SSH alleen met ReplaceGPG.
func (s *SigningService) ApplySigning(ctx context.Context, root string, req SigningRequest) (SigningInfo, error) {
	dir, err := s.scopeDir(root, req.Scope)
	if err != nil {
		return SigningInfo{}, err
	}

	plan, err := s.plan(ctx, dir, req)
	if err != nil {
		return SigningInfo{}, toError(err)
	}
	if plan.ReplacesGPG && !req.ReplaceGPG {
		return SigningInfo{}, &Error{Code: CodeSigningGPG, Detail: "commits are signed with GPG here; choose to replace it with SSH"}
	}

	if plan.AllowedSignersLine != "" {
		if err := appendAllowedSigner(plan.AllowedSignersFile, plan.AllowedSignersLine); err != nil {
			return SigningInfo{}, toError(err)
		}
	}
	for _, change := range plan.Changes {
		if err := s.workspace.git.SetScopedConfig(ctx, dir, string(req.Scope), change.Key, change.New); err != nil {
			return SigningInfo{}, toError(err)
		}
	}
	s.forget()

	if req.Scope == SigningGlobal {
		root = ""
	}

	return s.Signing(ctx, root)
}

// dir is de map waarin git de config leest: de repository, of zonder repository een map erbuiten.
func (s *SigningService) dir(root string) (string, error) {
	if root == "" {
		return os.TempDir(), nil
	}
	if err := s.workspace.require(root); err != nil {
		return "", err
	}

	return root, nil
}

func (s *SigningService) scopeDir(root string, scope SigningScope) (string, error) {
	switch scope {
	case SigningGlobal:
		// Ook globaal in de repository lezen: wat daar effectief geldt, telt mee voor het plan.
		if root == "" {
			return os.TempDir(), nil
		}
		return s.dir(root)
	case SigningLocal:
		if root == "" {
			return "", invalidArgument("open a repository to change its settings")
		}
		return s.dir(root)
	default:
		return "", invalidArgument("unknown scope")
	}
}

// read leest de instellingen in dir; local alleen in een repository.
func (s *SigningService) read(ctx context.Context, dir string, local bool) (SigningInfo, error) {
	state, err := s.state(ctx, dir)
	if err != nil {
		return SigningInfo{}, err
	}

	info := SigningInfo{
		Global:            state.global,
		Effective:         state.effective,
		SignScope:         state.signScope,
		Method:            SigningOff,
		AppAllowedSigners: filepath.ToSlash(filepath.Join(s.appDir, allowedSignersName)),
		Email:             state.email,
	}
	if local {
		info.Local = state.local
	}

	switch {
	case !state.effective.Sign:
	case state.effective.Format == "ssh":
		info.Method = SigningSSH
	default:
		info.Method = SigningGPG
	}

	if state.effective.Format == "ssh" {
		s.describeKey(&info)
	}

	return info, nil
}

// describeKey vult bij SSH in welke sleutel user.signingkey is, en of allowed signers hem kent.
func (s *SigningService) describeKey(info *SigningInfo) {
	home, _ := os.UserHomeDir()
	key, err := sshkeys.ReadSigningKey(info.Effective.Key, home)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		info.KeyProblem = "missing"
	case errors.Is(err, sshkeys.ErrNoPublicKey):
		info.KeyProblem = "no_public"
	case err != nil:
		info.KeyProblem = "invalid"
	default:
		info.KeyFingerprint = key.Fingerprint
		info.KeyName = s.ownKeys()[key.Fingerprint]
	}

	if info.Effective.AllowedSigners == "" {
		return
	}
	content, err := os.ReadFile(info.Effective.AllowedSigners)
	if err != nil {
		return
	}
	info.AllowedSignersExists = true
	info.AllowedSignersHasKey = key.PublicKey != "" && sshkeys.HasAllowedSigner(string(content), info.Email, key.PublicKey)
}

// ownKeys geeft per vingerafdruk de naam van de sleutels in ~/.ssh; leeg als die niet te lezen zijn.
func (s *SigningService) ownKeys() map[string]string {
	own := map[string]string{}
	dir, err := s.sshDir()
	if err != nil {
		return own
	}
	keys, _ := sshkeys.List(dir)
	for _, key := range keys {
		own[key.Fingerprint] = key.Name
	}

	return own
}

// signingState is wat er voor ondertekenen in de config staat, uit één git-aanroep.
type signingState struct {
	global, local, effective SigningConfig
	// signScope is waar commit.gpgsign vandaan komt.
	signScope string
	email     string
	entries   []git.ConfigEntry
}

// state leest de config in dir en zet hem om zoals git hem leest: per scope de waarde, en de
// laatste waarde als wat geldt.
func (s *SigningService) state(ctx context.Context, dir string) (signingState, error) {
	entries, err := s.workspace.git.ConfigList(ctx, dir)
	if err != nil {
		return signingState{}, err
	}

	state := signingState{entries: entries}
	for _, entry := range entries {
		targets := []*SigningConfig{&state.effective}
		switch entry.Scope {
		case "global":
			targets = append(targets, &state.global)
		case "local":
			targets = append(targets, &state.local)
		}

		for _, target := range targets {
			switch entry.Key {
			case "gpg.format":
				target.Format = strings.ToLower(entry.Value)
			case "user.signingkey":
				target.Key = entry.Value
			case "gpg.ssh.allowedsignersfile":
				target.AllowedSigners = entry.Value
			case "commit.gpgsign":
				target.Sign = configBool(entry)
				target.SignSet = true
			}
		}
		switch entry.Key {
		case "commit.gpgsign":
			state.signScope = entry.Scope
		case "user.email":
			state.email = entry.Value
		}
	}
	// Zoals git config --type=path: ~ vooraan is de thuismap.
	state.effective.AllowedSigners = configPath(state.effective.AllowedSigners)

	return state, nil
}

// signsWithout zegt of commit.gpgsign aan zou staan zonder de waarden uit scope: de laatste
// waarde uit een andere scope telt.
func (st signingState) signsWithout(scope string) bool {
	sign := false
	for _, entry := range st.entries {
		if entry.Key == "commit.gpgsign" && entry.Scope != scope {
			sign = configBool(entry)
		}
	}

	return sign
}

// configBool leest een ja/nee-waarde zoals git: true, yes, on, een getal anders dan 0, of de
// sleutel zonder waarde.
func configBool(entry git.ConfigEntry) bool {
	if entry.NoValue {
		return true
	}
	switch value := strings.ToLower(strings.TrimSpace(entry.Value)); value {
	case "true", "yes", "on":
		return true
	case "false", "no", "off", "":
		return false
	default:
		number, err := strconv.Atoi(value)
		return err == nil && number != 0
	}
}

// configPath zet ~ vooraan een pad om naar de thuismap, zoals git config --type=path.
func configPath(path string) string {
	rest, ok := strings.CutPrefix(path, "~")
	if !ok || (rest != "" && rest[0] != '/' && rest[0] != '\\') {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}

	return filepath.ToSlash(home) + rest
}

// usesGPG zegt of een config met GPG (of X.509) ondertekent: een ander formaat dan ssh, en een
// sleutel of commit.gpgsign aan.
func usesGPG(config SigningConfig) bool {
	return config.Format != "ssh" && (config.Key != "" || config.Sign)
}

// plan rekent uit wat req in dir verandert.
func (s *SigningService) plan(ctx context.Context, dir string, req SigningRequest) (SigningPlan, error) {
	state, err := s.state(ctx, dir)
	if err != nil {
		return SigningPlan{}, err
	}
	current := state.global
	if req.Scope == SigningLocal {
		current = state.local
	}
	effective := state.effective

	plan := SigningPlan{Scope: req.Scope, Changes: []ConfigChange{}}
	change := func(key, old, value string) {
		if old != value {
			plan.Changes = append(plan.Changes, ConfigChange{Key: key, Old: old, New: value})
		}
	}
	signText := func(config SigningConfig) string {
		if !config.SignSet {
			return ""
		}
		return fmt.Sprint(config.Sign)
	}

	switch req.Action {
	case SigningEnable:
		key, err := s.signingKey(req.Key)
		if err != nil {
			return SigningPlan{}, err
		}
		// GPG in deze scope, of (in de repository) GPG uit een andere scope dat hier nu geldt.
		plan.ReplacesGPG = usesGPG(current) || (req.Scope == SigningLocal && usesGPG(effective))
		change("gpg.format", current.Format, "ssh")
		change("user.signingkey", current.Key, key.Path)
		change("commit.gpgsign", signText(current), "true")

		if req.AllowedSigners {
			if err := s.planAllowedSigners(state, current, key.PublicKey, &plan, change); err != nil {
				return SigningPlan{}, err
			}
		}
	case SigningEnableGPG:
		if req.Format != "openpgp" && req.Format != "x509" {
			return SigningPlan{}, invalidArgument("the format is openpgp or x509")
		}
		if !gpgFingerprint.MatchString(req.Key) {
			return SigningPlan{}, invalidArgument("the key is a fingerprint: hexadecimal digits only")
		}
		key := strings.ToUpper(req.Key)
		change("gpg.format", current.Format, req.Format)
		change("user.signingkey", current.Key, key)
		change("commit.gpgsign", signText(current), "true")
	case SigningDisable:
		if !effective.Sign && !current.Sign {
			return plan, nil
		}
		// Globaal gaat commit.gpgsign weg. In de repository ook, tenzij hij dan uit een andere scope
		// (globaal, systeem, een include) nog zou gelden: dan zet de repository hem op false.
		next := ""
		if req.Scope == SigningLocal && state.signsWithout("local") {
			next = "false"
		}
		change("commit.gpgsign", signText(current), next)
	case SigningVerify:
		if effective.Format != "ssh" {
			return SigningPlan{}, invalidArgument("commits are not signed with SSH here")
		}
		home, _ := os.UserHomeDir()
		key, err := sshkeys.ReadSigningKey(effective.Key, home)
		if err != nil {
			return SigningPlan{}, &Error{Code: CodeSigningKeyMissing, Detail: err.Error()}
		}
		if err := s.planAllowedSigners(state, current, key.PublicKey, &plan, change); err != nil {
			return SigningPlan{}, err
		}
	default:
		return SigningPlan{}, invalidArgument("unknown action")
	}

	return plan, nil
}

// planAllowedSigners voegt aan plan toe: de regel voor de eigen sleutel in het bestand van de app,
// en gpg.ssh.allowedSignersFile naar dat bestand in de scope. Een ander bestand dat de gebruiker
// zelf instelde, verandert de app niet; dan weigert het.
func (s *SigningService) planAllowedSigners(state signingState, current SigningConfig, publicKey string, plan *SigningPlan, change func(key, old, value string)) error {
	if state.email == "" {
		return &Error{Code: CodeNoIdentity, Detail: "set your email address first; it goes into the allowed signers file"}
	}
	line, err := sshkeys.AllowedSigner(state.email, publicKey)
	if err != nil {
		return invalidArgument(err.Error())
	}

	file := filepath.ToSlash(filepath.Join(s.appDir, allowedSignersName))
	if other := state.effective.AllowedSigners; other != "" && !samePath(other, file) {
		if _, err := os.Stat(other); err == nil {
			return invalidArgument("git already uses another allowed signers file: " + other)
		}
	}

	content, _ := os.ReadFile(file)
	if !sshkeys.HasAllowedSigner(string(content), state.email, publicKey) {
		plan.AllowedSignersFile = file
		plan.AllowedSignersLine = line
	}
	change("gpg.ssh.allowedSignersFile", current.AllowedSigners, file)

	return nil
}

// signingKey geeft de sleutel name uit ~/.ssh, met het pad naar zijn .pub voor user.signingkey: met
// de publieke sleutel ondertekent ssh-keygen via ssh-agent als die hem heeft, en anders met de
// privésleutel ernaast.
func (s *SigningService) signingKey(name string) (sshkeys.SigningKey, error) {
	dir, err := s.sshDir()
	if err != nil {
		return sshkeys.SigningKey{}, err
	}
	keys, err := sshkeys.List(dir)
	if err != nil {
		return sshkeys.SigningKey{}, err
	}
	if !slices.ContainsFunc(keys, func(key sshkeys.Key) bool { return key.Name == name }) {
		return sshkeys.SigningKey{}, &Error{Code: CodeNotFound, Detail: "this key no longer exists"}
	}

	key, err := sshkeys.ReadSigningKey(filepath.Join(dir, name+".pub"), "")
	if err != nil {
		return sshkeys.SigningKey{}, err
	}
	key.Path = filepath.ToSlash(key.Path)

	return key, nil
}

// appendAllowedSigner zet line in het bestand path, en maakt het (en de map) als het er niet is.
func appendAllowedSigner(path, line string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	content, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if len(content) > 0 && !strings.HasSuffix(string(content), "\n") {
		content = append(content, '\n')
	}
	if len(content) == 0 {
		content = []byte("# Allowed signers for git, made by Git Client MX (gpg.ssh.allowedSignersFile).\n")
	}
	content = append(content, line+"\n"...)

	return os.WriteFile(path, content, 0o600)
}

// Signatures geeft de handtekening van commits (volledige hashes). Commits zonder handtekening
// staan niet in het antwoord. Alleen voor de commits in beeld: per ondertekende commit start git
// ssh-keygen of gpg. Een SSH-handtekening zonder allowed-signers-bestand controleert de app niet;
// dan is hij "unverified" met de vingerafdruk van de sleutel. Fouten geven geen fout, maar geen
// uitslag.
func (s *SigningService) Signatures(ctx context.Context, root string, hashes []string) (map[string]Signature, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}
	if len(hashes) > MaxSignatureHashes {
		return nil, invalidArgument("too many commits")
	}
	for _, hash := range hashes {
		if !git.FullHash(hash) {
			return nil, invalidArgument("not a full commit hash")
		}
	}

	result := map[string]Signature{}
	runner := s.workspace.git
	allowed, err := runner.EffectiveConfig(ctx, root, "gpg.ssh.allowedSignersFile", "path")
	if err != nil {
		return result, nil
	}
	// Een ander allowed-signers-bestand (of het bestand veranderd) geeft andere uitslagen.
	stamp := allowedSignersStamp(allowed.Value)
	scope := root + "\x00" + stamp

	var unknown []string
	seen := map[string]bool{}
	for _, hash := range hashes {
		if seen[hash] {
			continue
		}
		seen[hash] = true
		if entry, ok := s.cached(scope, hash); ok {
			if entry.signed {
				result[hash] = entry.signature
			}
			continue
		}
		unknown = append(unknown, hash)
	}
	if len(unknown) == 0 {
		return result, nil
	}

	signed, err := runner.CommitSignatures(ctx, root, unknown)
	if err != nil {
		return result, nil
	}

	var verify []string
	found := map[string]Signature{}
	own := s.ownKeys()
	for _, hash := range unknown {
		signature, ok := signed[hash]
		if !ok {
			continue
		}
		if signature.Format == git.SignatureSSH && stamp == "" {
			found[hash] = unverifiedSSH(signature.Armored, own)
			continue
		}
		verify = append(verify, hash)
	}

	if len(verify) > 0 {
		verifyCtx, cancel := context.WithTimeout(ctx, verifyTimeout)
		checks, err := runner.VerifySignatures(s.workspace.signingContext(verifyCtx, root), root, verify)
		cancel()
		if err != nil {
			// Niet onthouden: de volgende keer opnieuw.
			for hash, signature := range found {
				result[hash] = signature
			}
			return result, nil
		}
		for _, hash := range verify {
			found[hash] = fromCheck(signed[hash], checks[hash], own)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	expires := s.now().Add(signatureTTL)
	for _, hash := range unknown {
		signature, ok := found[hash]
		s.cache[scope+"\x00"+hash] = cachedSignature{signature: signature, signed: ok, expires: expires}
		if ok {
			result[hash] = signature
		}
	}

	return result, nil
}

// unverifiedSSH is een SSH-handtekening die git zonder allowed signers niet kan controleren. own
// is per vingerafdruk de naam van een eigen sleutel (ownKeys).
func unverifiedSSH(armored string, own map[string]string) Signature {
	signature := Signature{State: SignatureUnverified, Format: string(git.SignatureSSH), Reason: ReasonNoAllowedSigners}
	if fingerprint, err := sshkeys.SignatureKey(armored); err == nil {
		signature.Key = fingerprint
		signature.OwnKey = own[fingerprint]
	}

	return signature
}

// fromCheck zet de uitslag van git om. Zonder uitslag (git sloeg de commit over) of met N bij een
// commit die wel een handtekening heeft, kon git hem niet controleren.
func fromCheck(signed git.CommitSignature, check git.SignatureCheck, own map[string]string) Signature {
	signature := Signature{Format: string(signed.Format), Signer: check.Signer, Key: check.Key}
	if signed.Format == git.SignatureSSH {
		if signature.Key == "" {
			signature.Key, _ = sshkeys.SignatureKey(signed.Armored)
		}
		signature.OwnKey = own[signature.Key]
	}

	switch check.Result {
	case "G":
		signature.State = SignatureVerified
		// Bij SSH: goed, maar de sleutel staat niet in allowed signers (oudere git geeft dan G).
		if check.Trust == "undefined" || check.Trust == "never" {
			signature.State = SignatureUnverified
			signature.Reason = ReasonUnknownKey
		}
	case "U":
		signature.State = SignatureUnverified
		signature.Reason = ReasonUnknownKey
	case "B":
		signature.State = SignatureBad
	case "X", "Y":
		signature.State = SignatureExpired
	case "R":
		signature.State = SignatureRevoked
	default:
		signature.State = SignatureUnverified
		signature.Reason = ReasonCannotCheck
	}

	return signature
}

// allowedSignersStamp is een kenmerk van het allowed-signers-bestand: pad, grootte en tijd. Leeg
// als het niet ingesteld is of niet bestaat; dan kan git een SSH-handtekening niet controleren.
func allowedSignersStamp(path string) string {
	if path == "" {
		return ""
	}
	stat, err := os.Stat(path)
	if err != nil || stat.IsDir() {
		return ""
	}

	return fmt.Sprintf("%s\x00%d\x00%d", path, stat.Size(), stat.ModTime().UnixNano())
}

func (s *SigningService) cached(scope, hash string) (cachedSignature, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.cache[scope+"\x00"+hash]
	if !ok || !s.now().Before(entry.expires) {
		return cachedSignature{}, false
	}

	return entry, true
}

// prune haalt verlopen uitslagen weg als de cache groot wordt. Onder s.mu.
func (s *SigningService) prune() {
	if len(s.cache) < maxSignatureEntries {
		return
	}
	now := s.now()
	for key, entry := range s.cache {
		if !now.Before(entry.expires) {
			delete(s.cache, key)
		}
	}
}

// forget wist de cache: na een andere instelling kan elke uitslag anders zijn.
func (s *SigningService) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.cache = map[string]cachedSignature{}
}

// TagSignatures geeft de handtekening van tags (op naam), zoals Signatures dat voor commits doet.
// Alleen ondertekende tags staan in het antwoord; lichte tags en geannoteerde tags zonder
// handtekening niet. Een SSH-handtekening zonder allowed-signers-bestand controleert de app niet
// ("unverified" met de vingerafdruk). Fouten geven geen fout, maar geen uitslag.
func (s *SigningService) TagSignatures(ctx context.Context, root string, names []string) (map[string]Signature, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}
	if len(names) > MaxSignatureHashes {
		return nil, invalidArgument("too many tags")
	}

	result := map[string]Signature{}
	runner := s.workspace.git
	allowed, err := runner.EffectiveConfig(ctx, root, "gpg.ssh.allowedSignersFile", "path")
	if err != nil {
		return result, nil
	}
	stamp := allowedSignersStamp(allowed.Value)
	scope := root + "\x00" + stamp

	signed, err := runner.SignedTags(ctx, root)
	if err != nil {
		return result, nil
	}

	own := s.ownKeys()
	seen := map[string]bool{}
	for _, name := range names {
		tag, ok := signed[name]
		if !ok || seen[name] {
			continue
		}
		seen[name] = true

		// Het tag-object in de sleutel: een tag die opnieuw gemaakt is, is een andere uitslag waard.
		key := "tag\x00" + tag.Object
		if entry, ok := s.cached(scope, key); ok {
			if entry.signed {
				result[name] = entry.signature
			}
			continue
		}

		signature, ok := s.checkTag(ctx, root, name, tag, stamp, own)
		if !ok {
			// Niet onthouden: de volgende keer opnieuw.
			continue
		}
		result[name] = signature

		s.mu.Lock()
		s.prune()
		s.cache[scope+"\x00"+key] = cachedSignature{signature: signature, signed: true, expires: s.now().Add(signatureTTL)}
		s.mu.Unlock()
	}

	return result, nil
}

// checkTag controleert één ondertekende tag. ok is onwaar als git hem niet kon laten controleren
// (time-out of een fout): dan is er geen uitslag.
func (s *SigningService) checkTag(ctx context.Context, root, name string, tag git.SignedTag, stamp string, own map[string]string) (Signature, bool) {
	if tag.Format == git.SignatureSSH && stamp == "" {
		return unverifiedSSH(tag.Armored, own), true
	}

	verifyCtx, cancel := context.WithTimeout(ctx, verifyTimeout)
	defer cancel()
	check, err := s.workspace.git.VerifyTag(s.workspace.signingContext(verifyCtx, root), root, name)
	if err != nil {
		return Signature{}, false
	}

	return fromCheck(git.CommitSignature{Format: tag.Format, Armored: tag.Armored}, check, own), true
}

// GPGKeys geeft de geheime sleutels waarmee git kan ondertekenen: voor format "openpgp" die van gpg, voor
// "x509" die van gpgsm. Het programma is gpg.program of gpg.x509.program uit de globale config van de
// gebruiker, en anders gpg of gpgsm. Nooit de config van een repository: die zou het programma kunnen
// kiezen dat de app dan zelf start.
func (s *SigningService) GPGKeys(ctx context.Context, format string) ([]GPGKey, error) {
	program, configKey := "gpg", "gpg.program"
	switch format {
	case "openpgp":
	case "x509":
		program, configKey = "gpgsm", "gpg.x509.program"
	default:
		return nil, invalidArgument("the format is openpgp or x509")
	}

	dir, err := s.dir("")
	if err != nil {
		return nil, err
	}
	entries, err := s.workspace.git.ConfigList(ctx, dir)
	if err != nil {
		return nil, toError(err)
	}
	for _, entry := range entries {
		if entry.Scope == "global" && entry.Key == configKey && entry.Value != "" && !strings.HasPrefix(entry.Value, "-") {
			program = entry.Value
		}
	}

	listed, err := git.ListGPGKeys(ctx, program)
	if err != nil {
		return nil, &Error{Code: CodeSigningProgram, Detail: err.Error()}
	}

	keys := make([]GPGKey, 0, len(listed))
	for _, key := range listed {
		keys = append(keys, GPGKey{
			Fingerprint: key.Fingerprint,
			User:        key.User,
			Created:     key.Created,
			Expires:     key.Expires,
			Expired:     !key.Expires.IsZero() && key.Expires.Before(s.now()),
		})
	}

	return keys, nil
}
