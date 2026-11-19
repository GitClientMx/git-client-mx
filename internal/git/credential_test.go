package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// credentialStore zet de store-helper van git aan met een eigen bestand, en geeft dat pad. De
// helper staat in een eigen globale config (ownGlobalConfig), dus de test loopt niet parallel.
func credentialStore(t *testing.T) string {
	t.Helper()
	requireGit(t)

	dir := t.TempDir()
	ownGlobalConfig(t)
	file := filepath.Join(dir, "credentials")
	// De helper draait via een shell: forward slashes, want een backslash is daar een escape.
	git(t, dir, "config", "--global", "credential.helper", "store --file "+filepath.ToSlash(file))

	return file
}

func TestApproveSignInAndReject(t *testing.T) {
	file := credentialStore(t)
	runner := NewRunner()
	ctx := context.Background()

	if err := runner.ApproveCredential(ctx, "https://example.invalid", "jan", "geheim"); err != nil {
		t.Fatal(err)
	}
	stored, _ := os.ReadFile(file)
	if strings.TrimSpace(string(stored)) != "https://jan:geheim@example.invalid" {
		t.Fatalf("de store-helper bewaarde %q", stored)
	}

	// Aanmelden vindt wat de helper heeft, en bewaart het opnieuw.
	user, err := runner.SignIn(ctx, "https://example.invalid/team/repo.git", "")
	if err != nil || user != "jan" {
		t.Fatalf("SignIn = %q, %v", user, err)
	}

	if err := runner.RejectCredential(ctx, "https://jan@example.invalid"); err != nil {
		t.Fatal(err)
	}
	stored, _ = os.ReadFile(file)
	if strings.TrimSpace(string(stored)) != "" {
		t.Fatalf("na reject staat er nog %q", stored)
	}

	// Niets bewaard en niemand om het te vragen: git geeft het op.
	if _, err := runner.SignIn(ctx, "https://example.invalid", ""); err == nil {
		t.Fatal("SignIn zonder login en zonder askpass gaf geen fout")
	}
}

func TestCredentialHelpers(t *testing.T) {
	credentialStore(t)
	runner := NewRunner()
	ctx := context.Background()

	helpers, err := runner.CredentialHelpers(ctx)
	if err != nil || len(helpers) != 1 || !strings.HasPrefix(helpers[0], "store --file ") {
		t.Fatalf("CredentialHelpers = %q, %v", helpers, err)
	}

	// Een lege waarde wist de helpers die ervoor staan.
	git(t, os.TempDir(), "config", "--global", "--add", "credential.helper", "")
	// Niet de echte "manager": een test die daarna toch git credential aanroept, zou echte logins
	// uit Windows Referentiebeheer halen.
	git(t, os.TempDir(), "config", "--global", "--add", "credential.helper", "!true manager")
	helpers, err = runner.CredentialHelpers(ctx)
	if err != nil || len(helpers) != 1 || helpers[0] != "!true manager" {
		t.Fatalf("CredentialHelpers na een lege waarde = %q, %v", helpers, err)
	}
}

func TestCredentialInputRefusesLineBreaks(t *testing.T) {
	t.Parallel()

	for _, bad := range []string{"jan\nhost=elders", "jan\r", "jan\x00"} {
		if _, err := credentialInput(map[string]string{"url": "https://example.invalid", "username": bad}); err == nil {
			t.Errorf("credentialInput(%q) gaf geen fout", bad)
		}
	}

	input, err := credentialInput(map[string]string{"password": "p=q", "url": "https://example.invalid", "username": "jan"})
	if err != nil || string(input) != "url=https://example.invalid\nusername=jan\npassword=p=q\n\n" {
		t.Fatalf("credentialInput = %q, %v", input, err)
	}

	if err := NewRunner().ApproveCredential(context.Background(), "https://example.invalid", "jan", ""); err == nil {
		t.Error("ApproveCredential zonder wachtwoord gaf geen fout")
	}
}

func TestFindAuthProblem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		stderr string
		remote string
		ssh    bool
	}{
		{
			"remote: Invalid username or password.\nfatal: Authentication failed for 'https://github.com/jan/repo.git/'",
			"https://github.com/jan/repo.git/", false,
		},
		{
			"remote: HTTP Basic: Access denied\nfatal: Authentication failed for 'https://gitlab.com/jan/repo.git/'",
			"https://gitlab.com/jan/repo.git/", false,
		},
		{
			"fatal: could not read Username for 'https://codeberg.org': terminal prompts disabled",
			"https://codeberg.org", false,
		},
		{
			"remote: Permission to team/repo.git denied to jan.\nfatal: unable to access 'https://github.com/team/repo.git/': The requested URL returned error: 403",
			"https://github.com/team/repo.git/", false,
		},
		{
			"git@github.com: Permission denied (publickey).\nfatal: Could not read from remote repository.",
			"git@github.com", true,
		},
		{
			"Permission denied (publickey,password).\r\nfatal: Could not read from remote repository.",
			"", true,
		},
	}

	for _, tt := range tests {
		problem, ok := FindAuthProblem(tt.stderr)
		if !ok || problem.Remote != tt.remote || problem.SSH != tt.ssh {
			t.Errorf("FindAuthProblem(%q) = %+v, %v; want %q, ssh %v", tt.stderr, problem, ok, tt.remote, tt.ssh)
		}
	}

	for _, other := range []string{
		"fatal: unable to access 'https://example.invalid/': Could not resolve host: example.invalid",
		"fatal: repository 'https://github.com/jan/weg.git/' not found",
		"error: failed to push some refs to 'https://github.com/jan/repo.git'",
		"fatal: unable to access 'https://example.invalid/': The requested URL returned error: 500",
	} {
		if problem, ok := FindAuthProblem(other); ok {
			t.Errorf("FindAuthProblem(%q) = %+v, want geen", other, problem)
		}
	}
}

func TestMissingIdentity(t *testing.T) {
	t.Parallel()

	if !MissingIdentity("Author identity unknown\n\n*** Please tell me who you are.\n\nRun\n\n  git config --global user.email \"you@example.com\"") {
		t.Error("de melding van git zonder identiteit wordt niet herkend")
	}
	if MissingIdentity("nothing to commit, working tree clean") {
		t.Error("een andere melding telt als ontbrekende identiteit")
	}
}

func TestIdentityConfig(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	runner := NewRunner()
	ctx := context.Background()

	// TestMain zet een globale naam en adres.
	name, err := runner.IdentityKey(ctx, dir, "user.name")
	if err != nil || name.Value != "Test" || name.Scope != "global" {
		t.Fatalf("IdentityKey = %+v, %v", name, err)
	}

	// Een waarde met een streepje vooraan is geen optie.
	if err := runner.SetScopedConfig(ctx, dir, "local", "user.name", "-Jan de Vries"); err != nil {
		t.Fatal(err)
	}
	name, err = runner.IdentityKey(ctx, dir, "user.name")
	if err != nil || name.Value != "-Jan de Vries" || name.Scope != "local" {
		t.Fatalf("IdentityKey na SetScopedConfig = %+v, %v", name, err)
	}
	if local, err := runner.ScopedConfig(ctx, dir, "local", "user.name"); err != nil || local != "-Jan de Vries" {
		t.Fatalf("ScopedConfig = %q, %v", local, err)
	}

	// Leeg haalt hem weg, ook twee keer.
	for range 2 {
		if err := runner.SetScopedConfig(ctx, dir, "local", "user.name", ""); err != nil {
			t.Fatal(err)
		}
	}
	if local, err := runner.ScopedConfig(ctx, dir, "local", "user.name"); err != nil || local != "" {
		t.Fatalf("ScopedConfig na weghalen = %q, %v", local, err)
	}

	missing, err := runner.IdentityKey(ctx, dir, "user.signingkey")
	if err != nil || missing != (IdentityValue{}) {
		t.Fatalf("IdentityKey van iets wat er niet is = %+v, %v", missing, err)
	}
}

func TestProtectsCredentialProtocolNeverCallsTheRealHelper(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	ownGlobalConfig(t)
	// Een helper die zichtbaar maakt dat hij aangeroepen is; de test mag hem niet bereiken.
	called := filepath.Join(dir, "called")
	git(t, dir, "config", "--global", "credential.helper", "!f() { cat > '"+filepath.ToSlash(called)+"'; }; f")

	runner := NewRunner()
	protected, err := runner.ProtectsCredentialProtocol(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(called); err == nil {
		t.Fatal("de test riep de geconfigureerde helper aan")
	}

	// Vanaf 2.48.1 zit de fix er zeker in; oudere versies kunnen hem als backport hebben.
	version, err := runner.Version(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if version.AtLeast(Version{Major: 2, Minor: 48, Patch: 1}) && !protected {
		t.Errorf("git %s beschermt het credential-protocol niet volgens de test", version.Raw)
	}
}

func TestWincredPatched(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]bool{
		"2.40.1": false, "2.43.6": false, "2.43.7": true, "2.47.2": false, "2.47.3.windows.1": true,
		"2.49.0": false, "2.49.1": true, "2.50.0": false, "2.50.1": true, "2.54.0.windows.1": true, "3.0.0": true,
	} {
		version, err := ParseVersion("git version " + raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := version.WincredPatched(); got != want {
			t.Errorf("WincredPatched(%s) = %v, want %v", raw, got, want)
		}
	}
}
