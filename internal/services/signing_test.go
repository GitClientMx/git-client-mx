package services

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/sshkeys"
)

// signingEnv is een geopende repository met een SigningService, een eigen map met SSH-sleutels
// (een ed25519-sleutel "id_test" zonder passphrase) en een eigen map voor de app. Git komt nooit
// bij de ssh-agent van de ontwikkelaar: SSH_AUTH_SOCK wijst naar een socket die er niet is.
type signingEnv struct {
	*env
	signing *SigningService
	sshDir  string
	appDir  string
	key     sshkeys.Key
}

func newSigningEnv(t *testing.T) *signingEnv {
	t.Helper()

	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen is niet geïnstalleerd")
	}

	e := openRepo(t)
	e.workspace.git.SetExtraEnv([]string{"SSH_AUTH_SOCK=" + filepath.Join(t.TempDir(), "no-agent")})

	sshDir := t.TempDir()
	key, err := sshkeys.Generate(sshDir, "id_test", "test@example.invalid", nil)
	if err != nil {
		t.Fatal(err)
	}
	appDir := t.TempDir()

	return &signingEnv{
		env:     e,
		signing: NewSigningService(e.workspace, func() (string, error) { return sshDir, nil }, appDir),
		sshDir:  sshDir,
		appDir:  appDir,
		key:     key,
	}
}

func (e *signingEnv) apply(req SigningRequest) SigningInfo {
	e.t.Helper()

	info, err := e.signing.ApplySigning(context.Background(), e.root, req)
	if err != nil {
		e.t.Fatalf("ApplySigning(%+v): %v", req, err)
	}

	return info
}

// commitFile maakt een commit via CommitService, zoals de app.
func (e *signingEnv) commitFile(file string) (string, error) {
	e.t.Helper()

	e.write(file, file)
	e.git("add", "--", file)
	head, err := e.commits.Commit(context.Background(), e.root, "add "+file, false)

	return head.Commit, err
}

func (e *signingEnv) signatures(hashes ...string) map[string]Signature {
	e.t.Helper()

	signatures, err := e.signing.Signatures(context.Background(), e.root, hashes)
	if err != nil {
		e.t.Fatal(err)
	}

	return signatures
}

func TestSigningInRepository(t *testing.T) {
	t.Parallel()

	e := newSigningEnv(t)
	ctx := context.Background()
	unsigned, err := e.commitFile("a.txt")
	if err != nil {
		t.Fatal(err)
	}

	enable := SigningRequest{Action: SigningEnable, Scope: SigningLocal, Key: "id_test"}
	plan, err := e.signing.PlanSigning(ctx, e.root, enable)
	if err != nil {
		t.Fatal(err)
	}
	pub := filepath.ToSlash(filepath.Join(e.sshDir, "id_test.pub"))
	want := []ConfigChange{{"gpg.format", "", "ssh"}, {"user.signingkey", "", pub}, {"commit.gpgsign", "", "true"}}
	if plan.ReplacesGPG || plan.AllowedSignersLine != "" || !equalChanges(plan.Changes, want) {
		t.Fatalf("PlanSigning = %+v; want %+v", plan, want)
	}

	info := e.apply(enable)
	if info.Method != SigningSSH || info.KeyName != "id_test" || info.KeyFingerprint != e.key.Fingerprint || info.KeyProblem != "" {
		t.Errorf("Signing na aanzetten = %+v", info)
	}
	// testGitConfig zet commit.gpgsign globaal op false; dat blijft zo.
	if info.Local.Format != "ssh" || !info.Local.Sign || info.Global.Format != "" || info.Global.Sign || info.SignScope != "local" {
		t.Errorf("aanzetten in de repository raakte de globale config, of niet de lokale: %+v", info)
	}

	signed, err := e.commitFile("b.txt")
	if err != nil {
		t.Fatal(err)
	}

	// Zonder allowed signers: ondertekend, niet geverifieerd, met de eigen sleutel.
	signatures := e.signatures(unsigned, signed)
	if _, ok := signatures[unsigned]; ok {
		t.Errorf("een niet-ondertekende commit hoort er niet in te staan: %+v", signatures)
	}
	got := signatures[signed]
	if got.State != SignatureUnverified || got.Reason != ReasonNoAllowedSigners || got.Format != "ssh" || got.Key != e.key.Fingerprint || got.OwnKey != "id_test" {
		t.Errorf("zonder allowed signers = %+v", got)
	}

	// Allowed signers van de app: daarna geverifieerd.
	verify := SigningRequest{Action: SigningVerify, Scope: SigningLocal}
	plan, err = e.signing.PlanSigning(ctx, e.root, verify)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.ToSlash(filepath.Join(e.appDir, "allowed_signers"))
	if plan.AllowedSignersFile != file || !strings.HasPrefix(plan.AllowedSignersLine, `test@example.invalid namespaces="git" ssh-ed25519 `) {
		t.Errorf("PlanSigning(verify) = %+v", plan)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("PlanSigning hoort niets te schrijven: %v", err)
	}

	info = e.apply(verify)
	if !info.AllowedSignersExists || !info.AllowedSignersHasKey || info.Local.AllowedSigners != file {
		t.Errorf("Signing na verify = %+v", info)
	}
	got = e.signatures(signed)[signed]
	if got.State != SignatureVerified || got.Signer != "test@example.invalid" || got.Key != e.key.Fingerprint || got.OwnKey != "id_test" {
		t.Errorf("met allowed signers = %+v", got)
	}

	// Nog een keer: de regel staat er al, dus het bestand blijft zoals het is.
	before, _ := os.ReadFile(file)
	if plan, err := e.signing.PlanSigning(ctx, e.root, verify); err != nil || plan.AllowedSignersLine != "" || len(plan.Changes) != 0 {
		t.Errorf("PlanSigning(verify) opnieuw = %+v, %v; want nothing to do", plan, err)
	}
	e.apply(verify)
	if after, _ := os.ReadFile(file); string(after) != string(before) {
		t.Errorf("allowed signers veranderde:\n%s", after)
	}

	// Uitzetten: commit.gpgsign gaat weg, de volgende commit is niet ondertekend.
	info = e.apply(SigningRequest{Action: SigningDisable, Scope: SigningLocal})
	if info.Method != SigningOff || info.Local.SignSet {
		t.Errorf("Signing na uitzetten = %+v", info)
	}
	after, err := e.commitFile("c.txt")
	if err != nil {
		t.Fatal(err)
	}
	if signatures := e.signatures(after, signed); len(signatures) != 1 || signatures[signed].State != SignatureVerified {
		t.Errorf("na uitzetten = %+v", signatures)
	}
}

func TestSigningErrors(t *testing.T) {
	t.Parallel()

	e := newSigningEnv(t)
	ctx := context.Background()
	first, err := e.commitFile("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	e.apply(SigningRequest{Action: SigningEnable, Scope: SigningLocal, Key: "id_test"})

	// Een sleutel die weg is: een eigen foutcode, ook bij revert.
	if err := os.Remove(filepath.Join(e.sshDir, "id_test.pub")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(e.sshDir, "id_test")); err != nil {
		t.Fatal(err)
	}
	if info, err := e.signing.Signing(ctx, e.root); err != nil || info.KeyProblem != "missing" || info.KeyName != "" {
		t.Errorf("Signing met een sleutel die weg is = %+v, %v", info, err)
	}
	if _, err := e.commitFile("b.txt"); errorCode(err) != CodeSigningKeyMissing {
		t.Errorf("Commit met een sleutel die weg is = %v; want %s", err, CodeSigningKeyMissing)
	}
	e.git("reset", "--quiet", "--hard", first)
	if err := e.operations.Revert(ctx, e.root, first); errorCode(err) != CodeSigningKeyMissing {
		t.Errorf("Revert met een sleutel die weg is = %v; want %s", err, CodeSigningKeyMissing)
	}
	// Git ruimt een mislukte revert van één commit zelf op; wat er in de werkmap bleef, gaat weg.
	e.git("reset", "--quiet", "--hard", first)

	// Een sleutel met passphrase, zonder ssh-agent en zonder antwoord: git faalt meteen in plaats
	// van te wachten op een vraag die niemand ziet.
	if _, err := sshkeys.Generate(e.sshDir, "id_secret", "", []byte("geheim")); err != nil {
		t.Fatal(err)
	}
	e.apply(SigningRequest{Action: SigningEnable, Scope: SigningLocal, Key: "id_secret"})
	e.workspace.git.SetExtraEnv([]string{
		"SSH_AUTH_SOCK=" + filepath.Join(t.TempDir(), "no-agent"),
		"SSH_ASKPASS=" + filepath.Join(t.TempDir(), "no-askpass"),
		"SSH_ASKPASS_REQUIRE=force",
	})
	done := make(chan error, 1)
	go func() {
		_, err := e.commitFile("c.txt")
		done <- err
	}()
	select {
	case err := <-done:
		if errorCode(err) != CodeSigningPassphrase {
			t.Errorf("Commit met een passphrase zonder antwoord = %v; want %s", err, CodeSigningPassphrase)
		}
	case <-time.After(time.Minute):
		t.Fatal("git wacht op een passphrase")
	}
}

func TestSigningGlobal(t *testing.T) {
	// Schrijft in de globale config: ownGlobalConfig, dus niet parallel.
	e := newSigningEnv(t)
	e.ownGlobalConfig()
	ctx := context.Background()

	// Wie al met GPG ondertekent, houdt dat tot hij zelf kiest.
	e.git("config", "--global", "user.signingkey", "ABCDEF0123456789")
	e.git("config", "--global", "commit.gpgsign", "true")
	enable := SigningRequest{Action: SigningEnable, Scope: SigningGlobal, Key: "id_test"}
	plan, err := e.signing.PlanSigning(ctx, e.root, enable)
	if err != nil || !plan.ReplacesGPG {
		t.Fatalf("PlanSigning over GPG = %+v, %v; want ReplacesGPG", plan, err)
	}
	if _, err := e.signing.ApplySigning(ctx, e.root, enable); errorCode(err) != CodeSigningGPG {
		t.Fatalf("ApplySigning over GPG = %v; want %s", err, CodeSigningGPG)
	}
	if key, _ := e.workspace.git.ScopedConfig(ctx, e.root, "global", "user.signingkey"); key != "ABCDEF0123456789" {
		t.Errorf("de GPG-sleutel veranderde zonder keuze: %q", key)
	}
	// In de repository geldt de globale GPG ook: ook daar eerst kiezen.
	local := SigningRequest{Action: SigningEnable, Scope: SigningLocal, Key: "id_test"}
	if plan, err := e.signing.PlanSigning(ctx, e.root, local); err != nil || !plan.ReplacesGPG {
		t.Errorf("PlanSigning lokaal over globale GPG = %+v, %v", plan, err)
	}

	enable.ReplaceGPG = true
	enable.AllowedSigners = true
	info := e.apply(enable)
	pub := filepath.ToSlash(filepath.Join(e.sshDir, "id_test.pub"))
	if info.Global.Format != "ssh" || info.Global.Key != pub || !info.Global.Sign || info.SignScope != "global" || info.Local.Format != "" {
		t.Errorf("Signing na globaal aanzetten = %+v", info)
	}
	if !info.AllowedSignersExists || !info.AllowedSignersHasKey || info.Global.AllowedSigners != info.AppAllowedSigners {
		t.Errorf("allowed signers na globaal aanzetten = %+v", info)
	}

	signed, err := e.commitFile("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := e.signatures(signed)[signed]; got.State != SignatureVerified || got.Signer != "test@example.invalid" {
		t.Errorf("globaal ondertekend = %+v", got)
	}

	// Alleen in deze repository uitzetten: de globale config blijft aan, de repository zet hem uit.
	info = e.apply(SigningRequest{Action: SigningDisable, Scope: SigningLocal})
	if info.Method != SigningOff || !info.Global.Sign || !info.Local.SignSet || info.Local.Sign {
		t.Errorf("lokaal uitzetten = %+v", info)
	}
	if unsigned, err := e.commitFile("b.txt"); err != nil || len(e.signatures(unsigned)) != 0 {
		t.Errorf("commit na lokaal uitzetten = %v, %+v", err, e.signatures(unsigned))
	}

	// Globaal uitzetten haalt commit.gpgsign daar weg.
	info = e.apply(SigningRequest{Action: SigningDisable, Scope: SigningGlobal})
	if info.Global.SignSet {
		t.Errorf("globaal uitzetten = %+v", info)
	}
}

func TestSigningRefusals(t *testing.T) {
	t.Parallel()

	e := newSigningEnv(t)
	ctx := context.Background()

	for _, req := range []SigningRequest{
		{Action: SigningEnable, Scope: SigningLocal, Key: "id_none"},
		{Action: SigningEnable, Scope: "system", Key: "id_test"},
		{Action: "other", Scope: SigningLocal},
		{Action: SigningVerify, Scope: SigningLocal},
	} {
		if _, err := e.signing.ApplySigning(ctx, e.root, req); err == nil {
			t.Errorf("ApplySigning(%+v) hoort te weigeren", req)
		}
	}
	if _, err := e.signing.ApplySigning(ctx, "", SigningRequest{Action: SigningEnable, Scope: SigningLocal, Key: "id_test"}); err == nil {
		t.Error("lokaal zonder repository hoort te weigeren")
	}
	if _, err := e.signing.Signatures(ctx, e.root, []string{"HEAD"}); errorCode(err) != CodeInvalidArgument {
		t.Errorf("Signatures(HEAD) = %v", err)
	}
}

func equalChanges(a, b []ConfigChange) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

func errorCode(err error) string {
	var serviceErr *Error
	if errors.As(err, &serviceErr) {
		return serviceErr.Code
	}

	return ""
}

func TestSigningErrorCodes(t *testing.T) {
	t.Parallel()

	for stderr, code := range map[string]string{
		"error: Couldn't load public key /k/x: No such file or directory?\n\nfatal: failed to write commit object":     CodeSigningKeyMissing,
		"error: cannot spawn ssh-keygen: No such file or directory\nerror: \nfatal: failed to write commit object":     CodeSigningProgram,
		"Load key \"/k\": incorrect passphrase supplied to decrypt private key?\nfatal: failed to write commit object": CodeSigningPassphrase,
		"error: gpg failed to sign the data\nfatal: failed to write commit object":                                     CodeSigningFailed,
	} {
		if got := errorCode(toError(&git.Error{ExitCode: 128, Stderr: stderr})); got != code {
			t.Errorf("toError(%q) = %s; want %s", stderr, got, code)
		}
	}
}

func TestConfigBoolAndPath(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		entry git.ConfigEntry
		want  bool
	}{
		{git.ConfigEntry{NoValue: true}, true},
		{git.ConfigEntry{Value: "true"}, true},
		{git.ConfigEntry{Value: "Yes"}, true},
		{git.ConfigEntry{Value: "on"}, true},
		{git.ConfigEntry{Value: "1"}, true},
		{git.ConfigEntry{Value: "false"}, false},
		{git.ConfigEntry{Value: ""}, false},
		{git.ConfigEntry{Value: "0"}, false},
		{git.ConfigEntry{Value: "misschien"}, false},
	} {
		if got := configBool(tt.entry); got != tt.want {
			t.Errorf("configBool(%+v) = %v; want %v", tt.entry, got, tt.want)
		}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	home = filepath.ToSlash(home)
	for in, want := range map[string]string{
		"~/x/allowed": home + "/x/allowed",
		"~":           home,
		"~jan/x":      "~jan/x",
		"C:/x/y":      "C:/x/y",
		"":            "",
	} {
		if got := configPath(in); got != want {
			t.Errorf("configPath(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestSigningWithGPGKey(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	signing := NewSigningService(e.workspace, func() (string, error) { return t.TempDir(), nil }, t.TempDir())
	ctx := context.Background()

	// Een sleutel-ID in kleine letters wordt de vingerafdruk in hoofdletters; de plan toont wat verandert.
	req := SigningRequest{Action: SigningEnableGPG, Scope: SigningLocal, Format: "openpgp", Key: "0123456789abcdef0123456789abcdef01234567"}
	plan, err := signing.PlanSigning(ctx, e.root, req)
	want := []ConfigChange{{"gpg.format", "", "openpgp"}, {"user.signingkey", "", "0123456789ABCDEF0123456789ABCDEF01234567"}, {"commit.gpgsign", "", "true"}}
	if err != nil || !equalChanges(plan.Changes, want) {
		t.Fatalf("PlanSigning = %+v, %v; want %+v", plan, err, want)
	}

	info, err := signing.ApplySigning(ctx, e.root, req)
	if err != nil {
		t.Fatal(err)
	}
	if info.Method != SigningGPG || info.Local.Format != "openpgp" || info.Local.Key != "0123456789ABCDEF0123456789ABCDEF01234567" || !info.Local.Sign {
		t.Errorf("na aanzetten: %+v", info)
	}

	// X.509 met een ander sleutel-ID; wat er stond, verandert.
	req = SigningRequest{Action: SigningEnableGPG, Scope: SigningLocal, Format: "x509", Key: "ABCDEF12"}
	plan, err = signing.PlanSigning(ctx, e.root, req)
	if err != nil || len(plan.Changes) != 2 || plan.Changes[0] != (ConfigChange{"gpg.format", "openpgp", "x509"}) {
		t.Errorf("overstappen op x509 = %+v, %v", plan, err)
	}

	// Alleen een vingerafdruk of sleutel-ID in hexadecimaal, en een bekend formaat: een e-mailadres of een
	// optie zou git (of gpg) anders opvatten.
	for name, bad := range map[string]SigningRequest{
		"e-mailadres": {Action: SigningEnableGPG, Scope: SigningLocal, Format: "openpgp", Key: "jan@example.org"},
		"optie":       {Action: SigningEnableGPG, Scope: SigningLocal, Format: "openpgp", Key: "--all"},
		"te kort":     {Action: SigningEnableGPG, Scope: SigningLocal, Format: "openpgp", Key: "ABC"},
		"ssh":         {Action: SigningEnableGPG, Scope: SigningLocal, Format: "ssh", Key: "ABCDEF12"},
		"zonder":      {Action: SigningEnableGPG, Scope: SigningLocal, Key: "ABCDEF12"},
	} {
		if _, err := signing.PlanSigning(ctx, e.root, bad); errorCode(err) != CodeInvalidArgument {
			t.Errorf("%s: %v; want %s", name, err, CodeInvalidArgument)
		}
	}
}

func TestGPGKeysAsksTheProgramFromTheGlobalConfig(t *testing.T) {
	// Schrijft in de globale config: ownGlobalConfig, dus niet parallel.
	e := openRepo(t)
	e.ownGlobalConfig()
	signing := NewSigningService(e.workspace, func() (string, error) { return t.TempDir(), nil }, t.TempDir())
	ctx := context.Background()

	if _, err := signing.GPGKeys(ctx, "dsa"); errorCode(err) != CodeInvalidArgument {
		t.Errorf("onbekend formaat = %v; want %s", err, CodeInvalidArgument)
	}

	// Een programma dat er niet is, geeft signing_program; de config van de repository telt niet mee.
	missing := filepath.Join(t.TempDir(), "no-such-gpg")
	e.git("config", "--global", "gpg.program", missing)
	if _, err := signing.GPGKeys(ctx, "openpgp"); errorCode(err) != CodeSigningProgram {
		t.Errorf("met een programma dat ontbreekt = %v; want %s", err, CodeSigningProgram)
	}
	e.git("config", "--global", "--unset", "gpg.program")
	e.git("config", "--local", "gpg.program", missing)
	e.git("config", "--global", "gpg.x509.program", missing)
	if _, err := signing.GPGKeys(ctx, "x509"); errorCode(err) != CodeSigningProgram {
		t.Errorf("x509 met een programma dat ontbreekt = %v; want %s", err, CodeSigningProgram)
	}
}
