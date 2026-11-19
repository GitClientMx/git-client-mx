package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/credstore"
	"git-client-mx/internal/git"
	"git-client-mx/internal/sshkeys"
)

// fakeLogins is Windows Referentiebeheer in het geheugen.
type fakeLogins struct {
	entries     []credstore.Entry
	unsupported bool
	deleted     []string
}

func (f *fakeLogins) List(prefix string) ([]credstore.Entry, error) {
	if f.unsupported {
		return nil, credstore.ErrUnsupported
	}

	var out []credstore.Entry
	for _, entry := range f.entries {
		if strings.HasPrefix(entry.Target, prefix) {
			out = append(out, entry)
		}
	}

	return out, nil
}

func (f *fakeLogins) Delete(target string) error {
	f.deleted = append(f.deleted, target)
	f.entries = slices.DeleteFunc(f.entries, func(entry credstore.Entry) bool { return entry.Target == target })

	return nil
}

func (f *fakeLogins) targets() []string {
	var targets []string
	for _, entry := range f.entries {
		targets = append(targets, entry.Target)
	}

	return targets
}

// zoals ze op een echte machine met de Git Credential Manager staan
func machineLogins() *fakeLogins {
	written := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

	return &fakeLogins{entries: []credstore.Entry{
		{Target: "git:https://github.com", UserName: "jan", Written: written},
		{Target: "git:https://werk-jan@github.com", UserName: "werk-jan", Written: written},
		{Target: "git:https://codeberg.org", UserName: "OAUTH_USER", Written: written},
		{Target: "git:https://refresh_token.codeberg.org", UserName: "OAUTH_USER", Written: written},
		{Target: "git:http://192.168.1.33:3000", UserName: "OAUTH_USER", Written: written},
		{Target: "git:http://refresh_token.192.168.1.33:3000", UserName: "OAUTH_USER", Written: written},
		{Target: "git:https://refresh_token.weg.invalid", UserName: "OAUTH_USER", Written: written},
		{Target: "git:https://dev.azure.com/team", UserName: "jan@example.invalid", Written: written},
		// Geen URL, of van iets anders dan git.
		{Target: "git:geen url", UserName: "x"},
		{Target: "git:ssh://git@github.com", UserName: "x"},
	}}
}

// fakeManager is een helper die niets doet, maar wel "manager" heet. Nooit de echte "manager":
// dat is de Git Credential Manager, en die verwijdert bij reject echte logins uit Windows
// Referentiebeheer, ook met een eigen GIT_CONFIG_GLOBAL.
const fakeManager = "!true manager"

// credentialEnv is een env met een CredentialService op nep-logins. Met een helper staat die in
// een eigen globale config (ownGlobalConfig), dus dan loopt de test niet parallel.
func credentialEnv(t *testing.T, helper string) (*env, *CredentialService, *fakeLogins) {
	t.Helper()

	if helper == "manager" {
		t.Fatal("gebruik fakeManager; de echte manager raakt Windows Referentiebeheer")
	}

	e := newEnv(t)
	if helper != "" {
		e.ownGlobalConfig()
		e.git("config", "--global", "credential.helper", helper)
	}
	store := machineLogins()

	return e, NewCredentialService(git.NewRunner(), store), store
}

func TestParseLogins(t *testing.T) {
	t.Parallel()

	logins := parseLogins("git", machineLogins().entries)

	var got []string
	for _, login := range logins {
		got = append(got, login.URL+" "+login.Username+" "+map[bool]string{true: "oauth", false: "-"}[login.OAuth])
	}
	want := []string{
		"http://192.168.1.33:3000 OAUTH_USER oauth",
		"https://codeberg.org OAUTH_USER oauth",
		"https://dev.azure.com/team jan@example.invalid -",
		"https://github.com jan -",
		"https://github.com werk-jan -",
		"https://weg.invalid  oauth",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("parseLogins =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if logins[4].ID != "git:https://werk-jan@github.com" || logins[4].Host != "github.com" {
		t.Errorf("login met gebruiker in de doelnaam = %+v", logins[4])
	}
}

func TestLoginsReportsHelperProblems(t *testing.T) {
	ctx := context.Background()

	_, service, _ := credentialEnv(t, "")
	logins, err := service.Logins(ctx)
	if err != nil || logins.Problem != LoginProblemNoHelper || len(logins.Logins) != 0 {
		t.Fatalf("zonder helper: %+v, %v", logins, err)
	}

	_, service, _ = credentialEnv(t, "store")
	logins, err = service.Logins(ctx)
	if err != nil || logins.Problem != LoginProblemOtherHelper || logins.Manager {
		t.Fatalf("met store: %+v, %v", logins, err)
	}

	e, service, _ := credentialEnv(t, fakeManager)
	e.git("config", "--global", "credential.credentialStore", "dpapi")
	logins, err = service.Logins(ctx)
	if err != nil || logins.Problem != LoginProblemOtherHelper || !logins.Manager {
		t.Fatalf("manager met dpapi: %+v, %v", logins, err)
	}

	_, service, store := credentialEnv(t, fakeManager)
	store.unsupported = true
	logins, err = service.Logins(ctx)
	if err != nil || logins.Problem != LoginProblemUnsupported {
		t.Fatalf("zonder Referentiebeheer: %+v, %v", logins, err)
	}

	_, service, _ = credentialEnv(t, fakeManager)
	logins, err = service.Logins(ctx)
	if err != nil || logins.Problem != LoginProblemNone || !logins.Manager || len(logins.Logins) != 6 || !slices.Equal(logins.Helpers, []string{fakeManager}) {
		t.Fatalf("met manager: %+v, %v", logins, err)
	}
	if logins.GitVersion == "" {
		t.Error("Logins zonder git-versie")
	}
}

func TestLoginsWarnsAboutAnOldWincred(t *testing.T) {
	ctx := context.Background()
	version, err := git.NewRunner().Version(ctx)
	if err != nil {
		t.Skip("geen git")
	}

	_, service, _ := credentialEnv(t, "!true wincred")
	logins, err := service.Logins(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Met een git die de fix van januari 2025 heeft, hangt het alleen nog af van wincred.
	if protected, _ := git.NewRunner().ProtectsCredentialProtocol(ctx); protected && logins.Outdated != !version.WincredPatched() {
		t.Errorf("Outdated = %v bij git %s met wincred", logins.Outdated, version.Raw)
	}
}

func TestLoginsUsesTheNamespace(t *testing.T) {
	e, service, store := credentialEnv(t, fakeManager)
	e.git("config", "--global", "credential.namespace", "werk")
	store.entries = append(store.entries, credstore.Entry{Target: "werk:https://example.invalid", UserName: "jan"})

	logins, err := service.Logins(context.Background())
	if err != nil || len(logins.Logins) != 1 || logins.Logins[0].ID != "werk:https://example.invalid" {
		t.Fatalf("Logins = %+v, %v", logins, err)
	}
}

func TestRemoveLogin(t *testing.T) {
	_, service, store := credentialEnv(t, fakeManager)
	ctx := context.Background()

	// Alleen wat in de lijst staat.
	var appErr *Error
	if err := service.RemoveLogin(ctx, "git:https://elders.invalid"); !errors.As(err, &appErr) || appErr.Code != CodeNotFound {
		t.Fatalf("RemoveLogin van een onbekend id = %v", err)
	}
	if err := service.RemoveLogin(ctx, "Windows-wachtwoord"); !errors.As(err, &appErr) || appErr.Code != CodeNotFound {
		t.Fatalf("RemoveLogin buiten git = %v", err)
	}
	if len(store.deleted) != 0 {
		t.Fatalf("er is toch iets verwijderd: %v", store.deleted)
	}

	// Een login via de browser: het refresh-token gaat mee.
	if err := service.RemoveLogin(ctx, "git:https://codeberg.org"); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(store.targets(), func(target string) bool { return strings.Contains(target, "codeberg.org") }) {
		t.Errorf("van codeberg.org staat nog iets: %v", store.targets())
	}

	// Een van twee logins voor github.com: de andere blijft.
	if err := service.RemoveLogin(ctx, "git:https://werk-jan@github.com"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(store.targets(), "git:https://github.com") || slices.Contains(store.targets(), "git:https://werk-jan@github.com") {
		t.Errorf("na verwijderen van werk-jan: %v", store.targets())
	}

	// Een los refresh-token is ook te verwijderen.
	if err := service.RemoveLogin(ctx, "git:https://refresh_token.weg.invalid"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(store.targets(), "git:https://refresh_token.weg.invalid") {
		t.Errorf("het losse token staat er nog: %v", store.targets())
	}
}

func TestForget(t *testing.T) {
	ctx := context.Background()

	// Met een gebruiker in de URL alleen die login.
	_, service, store := credentialEnv(t, fakeManager)
	if err := service.Forget(ctx, "https://werk-jan@github.com/team/repo.git/"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(store.deleted, []string{"git:https://werk-jan@github.com"}) {
		t.Errorf("Forget met gebruiker verwijderde %v", store.deleted)
	}

	// Zonder gebruiker alle logins voor de host, en niet die van andere hosts.
	_, service, store = credentialEnv(t, fakeManager)
	if err := service.Forget(ctx, "https://github.com/team/repo.git/"); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(store.targets(), func(target string) bool {
		return strings.HasPrefix(target, "git:https://") && strings.HasSuffix(target, "github.com")
	}) || len(store.entries) != 8 {
		t.Errorf("na Forget van github.com: %v", store.targets())
	}

	// Een login via de browser met poort: het token gaat mee.
	_, service, store = credentialEnv(t, fakeManager)
	if err := service.Forget(ctx, "http://192.168.1.33:3000/jan/repo.git"); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(store.targets(), func(target string) bool { return strings.Contains(target, "192.168.1.33") }) {
		t.Errorf("na Forget van 192.168.1.33: %v", store.targets())
	}

	// Geen HTTP(S): weigeren.
	var appErr *Error
	if err := service.Forget(ctx, "git@github.com"); !errors.As(err, &appErr) || appErr.Code != CodeInvalidArgument {
		t.Errorf("Forget van een SSH-remote = %v", err)
	}

	// Hoofdletters en de standaardpoort in de remote maken niet uit, ook niet bij de gebruiker.
	_, service, store = credentialEnv(t, fakeManager)
	if err := service.Forget(ctx, "https://WERK-JAN@GitHub.com:443/team/repo.git/"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(store.deleted, []string{"git:https://werk-jan@github.com"}) {
		t.Errorf("Forget met hoofdletters en poort verwijderde %v", store.deleted)
	}
}

func TestParseLoginsNormalizesHosts(t *testing.T) {
	t.Parallel()

	logins := parseLogins("git", []credstore.Entry{
		{Target: "git:https://GitHub.com:443", UserName: "jan"},
		{Target: "git:https://refresh_token.GitHub.com", UserName: "OAUTH_USER"},
		{Target: "git:http://Example.invalid:8080", UserName: "piet"},
	})

	if len(logins) != 2 {
		t.Fatalf("parseLogins = %+v", logins)
	}
	if logins[0].Host != "example.invalid:8080" || logins[0].URL != "http://example.invalid:8080" || logins[0].ID != "git:http://Example.invalid:8080" {
		t.Errorf("met poort: %+v", logins[0])
	}
	// Het refresh-token hoort bij de login, met zijn eigen doelnaam om te verwijderen.
	if logins[1].Host != "github.com" || logins[1].URL != "https://github.com" || !logins[1].OAuth || logins[1].refreshID != "git:https://refresh_token.GitHub.com" {
		t.Errorf("zonder poort: %+v", logins[1])
	}
}

func TestForgetAlsoAsksTheHelper(t *testing.T) {
	e := newEnv(t)
	e.ownGlobalConfig()
	file := filepath.Join(t.TempDir(), "credentials")
	e.git("config", "--global", "credential.helper", "store --file "+filepath.ToSlash(file))
	service := NewCredentialService(git.NewRunner(), &fakeLogins{unsupported: true})
	ctx := context.Background()

	if err := service.SaveLogin(ctx, "example.invalid", " jan ", "geheim"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(file); strings.TrimSpace(string(data)) != "https://jan:geheim@example.invalid" {
		t.Fatalf("SaveLogin bewaarde %q", data)
	}

	if err := service.Forget(ctx, "https://example.invalid/team/repo.git"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(file); strings.TrimSpace(string(data)) != "" {
		t.Fatalf("na Forget staat er nog %q", data)
	}
}

func TestLoginValidation(t *testing.T) {
	_, service, _ := credentialEnv(t, fakeManager)
	ctx := context.Background()

	for _, bad := range []string{
		"", "ftp://example.invalid", "https://", "https://jan:geheim@example.invalid", "git@github.com:team/repo.git",
		// Een gecodeerde CR of LF zou bij git vóór de fix voor CVE-2024-52006 een veld voor de helper
		// toevoegen, zoals een andere host.
		"https://x%0dhost=github.com@evil.invalid/", "https://evil.invalid/team%0dhost=github.com", "https://evil.invalid/a%0ab",
		"https://x%09@evil.invalid", "https://evil.invalid/\tx",
	} {
		if err := service.SaveLogin(ctx, bad, "jan", "geheim"); err == nil {
			t.Errorf("SaveLogin(%q) gaf geen fout", bad)
		}
		if _, err := service.SignIn(ctx, bad, ""); err == nil {
			t.Errorf("SignIn(%q) gaf geen fout", bad)
		}
	}
	if err := service.Forget(ctx, "https://x%0dhost=github.com@evil.invalid/team/repo.git"); err == nil {
		t.Error("Forget met een gecodeerde CR gaf geen fout")
	}
	if err := service.SaveLogin(ctx, "https://example.invalid", "  ", "geheim"); err == nil {
		t.Error("SaveLogin zonder gebruikersnaam gaf geen fout")
	}
	if err := service.SaveLogin(ctx, "https://example.invalid", "jan", ""); err == nil {
		t.Error("SaveLogin zonder wachtwoord gaf geen fout")
	}

	if got, err := loginURL(" github.com/team?x=1#y "); err != nil || got != "https://github.com/team" {
		t.Errorf("loginURL = %q, %v", got, err)
	}
}

func TestSignInWithoutAnswerIsAborted(t *testing.T) {
	t.Parallel()

	_, service, _ := credentialEnv(t, "")

	var appErr *Error
	if _, err := service.SignIn(context.Background(), "https://example.invalid", ""); !errors.As(err, &appErr) || appErr.Code != CodeAborted {
		t.Fatalf("SignIn zonder helper en zonder askpass = %v", err)
	}
}

func TestIdentityService(t *testing.T) {
	e := openRepo(t)
	e.ownGlobalConfig()
	service := NewIdentityService(e.workspace)
	ctx := context.Background()

	info, err := service.Identity(ctx, e.root)
	if err != nil || info.Global != (Identity{"Test", "test@example.invalid"}) || info.Local != (Identity{}) || info.NameScope != "global" {
		t.Fatalf("Identity = %+v, %v", info, err)
	}

	info, err = service.SetIdentity(ctx, e.root, IdentityLocal, Identity{" Jan ", "jan@werk.invalid"})
	if err != nil || info.Local != (Identity{"Jan", "jan@werk.invalid"}) || info.Effective != info.Local || info.EmailScope != "local" {
		t.Fatalf("SetIdentity(local) = %+v, %v", info, err)
	}

	// Een commit krijgt de identiteit van de repository.
	e.commit("a.txt", "a\n")
	if author, err := e.workspace.git.Read(ctx, e.root, "log", "-1", "--format=%an <%ae>"); err != nil || strings.TrimSpace(string(author)) != "Jan <jan@werk.invalid>" {
		t.Errorf("auteur = %q, %v", author, err)
	}

	// Leeg in de repository: de globale geldt weer.
	info, err = service.SetIdentity(ctx, e.root, IdentityLocal, Identity{})
	if err != nil || info.Local != (Identity{}) || info.Effective != info.Global {
		t.Fatalf("SetIdentity(local, leeg) = %+v, %v", info, err)
	}

	info, err = service.SetIdentity(ctx, "", IdentityGlobal, Identity{"Jan de Vries", "jan@example.invalid"})
	if err != nil || info.Global != (Identity{"Jan de Vries", "jan@example.invalid"}) || info.Local != (Identity{}) {
		t.Fatalf("SetIdentity(global) = %+v, %v", info, err)
	}

	for _, bad := range []struct {
		scope    IdentityScope
		identity Identity
	}{
		{IdentityGlobal, Identity{"", "jan@example.invalid"}},
		{IdentityGlobal, Identity{"Jan", ""}},
		{IdentityLocal, Identity{"Jan", ""}},
		{IdentityGlobal, Identity{"Jan <x>", "jan@example.invalid"}},
		{IdentityGlobal, Identity{"Jan\nuser.email=x", "jan@example.invalid"}},
		{IdentityGlobal, Identity{"Jan", "geen adres"}},
		{IdentityGlobal, Identity{"Jan", "jan"}},
		{"system", Identity{"Jan", "jan@example.invalid"}},
	} {
		if _, err := service.SetIdentity(ctx, e.root, bad.scope, bad.identity); err == nil {
			t.Errorf("SetIdentity(%s, %+v) gaf geen fout", bad.scope, bad.identity)
		}
	}

	// Een repository die niet open is, niet.
	if _, err := service.Identity(ctx, t.TempDir()); err == nil {
		t.Error("Identity van een repository die niet open is, gaf geen fout")
	}
	if _, err := service.SetIdentity(ctx, t.TempDir(), IdentityLocal, Identity{"Jan", "jan@example.invalid"}); err == nil {
		t.Error("SetIdentity in een repository die niet open is, gaf geen fout")
	}
}

func TestCommitWithoutIdentity(t *testing.T) {
	e := openRepo(t)
	empty := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", empty)
	// Zonder dit raadt git een adres uit de computernaam, en lukt de commit toch.
	e.git("config", "--local", "user.useConfigOnly", "true")
	e.write("a.txt", "a\n")
	e.git("add", "a.txt")

	var appErr *Error
	if _, err := e.commits.Commit(context.Background(), e.root, "eerste", false); !errors.As(err, &appErr) || appErr.Code != CodeNoIdentity {
		t.Fatalf("Commit zonder identiteit = %v", err)
	}
}

func TestSSHKeyService(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), ".ssh")
	trash := &fakeTrash{}
	service := NewSSHKeyService(func() (string, error) { return dir, nil }, trash.move)
	ctx := context.Background()

	keys, err := service.Keys(ctx)
	if err != nil || keys.Dir != dir || keys.Keys == nil || len(keys.Keys) != 0 {
		t.Fatalf("Keys zonder map = %+v, %v", keys, err)
	}

	key, err := service.Generate(ctx, " id_ed25519 ", "jan@example.invalid", "")
	if err != nil || key.Name != "id_ed25519" {
		t.Fatalf("Generate = %+v, %v", key, err)
	}

	var appErr *Error
	if _, err := service.Generate(ctx, "id_ed25519", "", ""); !errors.As(err, &appErr) || appErr.Code != CodeKeyExists {
		t.Errorf("Generate over een bestaande = %v", err)
	}
	if _, err := service.Generate(ctx, "../id", "", ""); !errors.As(err, &appErr) || appErr.Code != CodeInvalidKeyName {
		t.Errorf("Generate met ../ = %v", err)
	}
	if err := service.Remove(ctx, "anders"); !errors.As(err, &appErr) || appErr.Code != CodeNotFound {
		t.Errorf("Remove van een onbekende = %v", err)
	}
	if _, err := service.Generate(ctx, "NUL", "", ""); !errors.As(err, &appErr) || appErr.Code != CodeInvalidKeyName {
		t.Errorf("Generate met de naam NUL = %v", err)
	}

	// Een .pub die geen sleutel is, staat niet in de lijst en blijft staan.
	notes := filepath.Join(dir, "notities")
	for _, path := range []string{notes, notes + ".pub"} {
		if err := os.WriteFile(path, []byte("geen sleutel\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.Remove(ctx, "notities"); !errors.As(err, &appErr) || appErr.Code != CodeNotFound {
		t.Errorf("Remove van iets wat geen sleutel is = %v", err)
	}
	if len(trash.moved) != 0 {
		t.Fatalf("er ging toch iets naar de prullenbak: %v", trash.moved)
	}
	_ = os.Remove(notes)
	_ = os.Remove(notes + ".pub")

	if err := service.Remove(ctx, "id_ed25519"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(trash.moved, []string{filepath.Join(dir, "id_ed25519"), filepath.Join(dir, "id_ed25519.pub")}) {
		t.Errorf("in de prullenbak: %v", trash.moved)
	}
	if keys, _ := sshkeys.List(dir); len(keys) != 0 {
		t.Errorf("na Remove: %+v", keys)
	}
}
