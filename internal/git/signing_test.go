package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/sshkeys"
)

func TestFindSigningProblem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		stderr  string
		kind    SigningProblemKind
		program string
	}{
		{
			name:   "passphrase zonder askpass",
			stderr: "error: Enter passphrase for \"C:/k/enc\": Load key \"C:/k/enc\": incorrect passphrase supplied to decrypt private key?\n\nfatal: failed to write commit object",
			kind:   SigningPassphrase,
		},
		{
			name:   "askpass start niet",
			stderr: "error: ssh_askpass: exec(C:/nope.exe): No such file or directory?\nLoad key \"/k/enc\": incorrect passphrase supplied to decrypt private key?\n\nfatal: failed to write commit object",
			kind:   SigningPassphrase,
		},
		{
			name:   "sleutel weg",
			stderr: "error: Couldn't load public key /k/missing: No such file or directory?\n\nfatal: failed to write commit object",
			kind:   SigningKeyMissing,
		},
		{
			name:   "privésleutel weg",
			stderr: "error: Load key \"/k/id\": No such file or directory\n\nfatal: failed to write commit object",
			kind:   SigningKeyMissing,
		},
		{
			name:   "geen sleutel ingesteld",
			stderr: "error: user.signingKey needs to be set for ssh signing\nfatal: failed to write commit object",
			kind:   SigningKeyMissing,
		},
		{
			name:    "ssh-keygen ontbreekt (Windows)",
			stderr:  "error: cannot spawn ssh-keygen: No such file or directory\nerror: \nfatal: failed to write commit object",
			kind:    SigningProgramMissing,
			program: "ssh-keygen",
		},
		{
			name:    "ssh-keygen ontbreekt (Linux)",
			stderr:  "error: cannot run ssh-keygen: No such file or directory\nerror: \nfatal: failed to write commit object",
			kind:    SigningProgramMissing,
			program: "ssh-keygen",
		},
		{
			name:    "ssh-keygen te oud",
			stderr:  "error: ssh-keygen -Y sign is needed for ssh signing (available in openssh version 8.2p1+)\nerror: usage: ssh-keygen …\nfatal: failed to write commit object",
			kind:    SigningProgramMissing,
			program: "ssh-keygen",
		},
		{
			name:   "gpg",
			stderr: "error: gpg failed to sign the data\nfatal: failed to write commit object",
			kind:   SigningOther,
		},
		{
			name:   "revert",
			stderr: "error: ssh-keygen: something odd\nerror: failed to write commit object",
			kind:   SigningOther,
		},
	}

	for _, tt := range tests {
		problem, ok := FindSigningProblem(tt.stderr)
		if !ok || problem.Kind != tt.kind || problem.Program != tt.program {
			t.Errorf("%s: FindSigningProblem = %+v, %v; want %s %q", tt.name, problem, ok, tt.kind, tt.program)
		}
	}

	for _, other := range []string{
		"fatal: Authentication failed for 'https://example.invalid/r.git/'",
		"error: cannot spawn .git/hooks/pre-commit: No such file or directory",
		"nothing to commit, working tree clean",
	} {
		if problem, ok := FindSigningProblem(other); ok {
			t.Errorf("FindSigningProblem(%q) = %+v; want no problem", other, problem)
		}
	}
}

// requireSSHKeygen slaat de test over als ssh-keygen er niet is: zonder kan git niet met SSH
// ondertekenen.
func requireSSHKeygen(t *testing.T) {
	t.Helper()
	requireGit(t)

	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen is niet geïnstalleerd")
	}
}

// signingRunner is een Runner die nooit bij de ssh-agent van de ontwikkelaar komt: SSH_AUTH_SOCK
// wijst naar een socket die er niet is.
func signingRunner(t *testing.T) *Runner {
	t.Helper()

	runner := NewRunner()
	runner.SetExtraEnv([]string{"SSH_AUTH_SOCK=" + filepath.Join(t.TempDir(), "no-agent")})

	return runner
}

// signingKey maakt een ed25519-sleutel zonder passphrase in een tijdelijke map en geeft het pad
// naar de publieke sleutel.
func signingKey(t *testing.T) (string, sshkeys.Key) {
	t.Helper()

	dir := t.TempDir()
	key, err := sshkeys.Generate(dir, "id_test", "test@example.invalid", nil)
	if err != nil {
		t.Fatal(err)
	}

	return filepath.ToSlash(filepath.Join(dir, "id_test.pub")), key
}

func TestCommitSignatures(t *testing.T) {
	t.Parallel()
	requireSSHKeygen(t)

	ctx := context.Background()
	runner := signingRunner(t)
	dir := newRepo(t)
	pub, key := signingKey(t)

	unsigned := commit(t, dir, "a.txt", "a")
	write(t, dir, "b.txt", "b")
	git(t, dir, "add", "--", "b.txt")
	if _, err := runner.Run(ctx, dir, "-c", "gpg.format=ssh", "-c", "user.signingkey="+pub, "commit", "--quiet", "-S", "-m", "signed"); err != nil {
		t.Fatal(err)
	}
	signed := trim(git(t, dir, "rev-parse", "HEAD"))

	found, err := runner.CommitSignatures(ctx, dir, []string{unsigned, signed})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := found[unsigned]; ok || len(found) != 1 {
		t.Fatalf("CommitSignatures = %+v; want only the signed commit", found)
	}
	signature := found[signed]
	if signature.Format != SignatureSSH || !strings.HasSuffix(signature.Armored, "-----END SSH SIGNATURE-----") {
		t.Errorf("signature = %+v", signature)
	}
	if fingerprint, err := sshkeys.SignatureKey(signature.Armored); err != nil || fingerprint != key.Fingerprint {
		t.Errorf("SignatureKey = %q, %v; want %q", fingerprint, err, key.Fingerprint)
	}

	// Zonder allowed signers kan git niet controleren.
	checks, err := runner.VerifySignatures(ctx, dir, []string{unsigned, signed})
	if err != nil {
		t.Fatal(err)
	}
	if checks[unsigned].Result != "N" || checks[signed].Result == "G" {
		t.Errorf("VerifySignatures zonder allowed signers = %+v", checks)
	}

	// Met de eigen sleutel in allowed signers wel.
	allowed := filepath.Join(t.TempDir(), "allowed_signers")
	line, err := sshkeys.AllowedSigner("test@example.invalid", key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(allowed, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "config", "gpg.ssh.allowedSignersFile", filepath.ToSlash(allowed))

	checks, err = runner.VerifySignatures(ctx, dir, []string{signed, unsigned})
	if err != nil {
		t.Fatal(err)
	}
	check := checks[signed]
	if check.Result != "G" || check.Signer != "test@example.invalid" || check.Fingerprint != key.Fingerprint || check.Trust != "fully" {
		t.Errorf("VerifySignatures(signed) = %+v", check)
	}
	if checks[unsigned].Result != "N" {
		t.Errorf("VerifySignatures(unsigned) = %+v", checks[unsigned])
	}

	if _, err := runner.CommitSignatures(ctx, dir, []string{"--all"}); err == nil {
		t.Error("CommitSignatures hoort een optie te weigeren")
	}
}

func TestParseCommitSignature(t *testing.T) {
	t.Parallel()

	object := "tree 4b825dc642cb6eb9a060e54bf8d69288fbee4904\n" +
		"author A <a@x> 1 +0000\ncommitter A <a@x> 1 +0000\n" +
		"gpgsig -----BEGIN PGP SIGNATURE-----\n \n iQEz\n -----END PGP SIGNATURE-----\n" +
		"\nbericht met gpgsig erin\n"
	signature, ok := parseCommitSignature([]byte(object))
	if !ok || signature.Format != SignatureOpenPGP || signature.Armored != "-----BEGIN PGP SIGNATURE-----\n\niQEz\n-----END PGP SIGNATURE-----" {
		t.Errorf("parseCommitSignature = %+v, %v", signature, ok)
	}

	if _, ok := parseCommitSignature([]byte("tree x\nauthor A <a@x> 1 +0000\n\ngpgsig in het bericht telt niet\n")); ok {
		t.Error("gpgsig in het bericht hoort geen handtekening te zijn")
	}
}

func TestConfigList(t *testing.T) {
	t.Parallel()
	requireGit(t)

	dir := newRepo(t)
	// Een sleutel zonder "=" is voor git waar; zo schrijft git config hem niet zelf.
	config := filepath.Join(dir, ".git", "config")
	data, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, "[commit]\n\tgpgsign\n[gpg \"ssh\"]\n\tallowedSignersFile = ~/allowed signers\n"...)
	if err := os.WriteFile(config, data, 0o600); err != nil {
		t.Fatal(err)
	}

	entries, err := NewRunner().ConfigList(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}

	find := func(key string) (ConfigEntry, bool) {
		for i := len(entries) - 1; i >= 0; i-- {
			if entries[i].Key == key {
				return entries[i], true
			}
		}
		return ConfigEntry{}, false
	}
	if entry, ok := find("user.email"); !ok || entry.Scope != "global" || entry.Value != "test@example.invalid" {
		t.Errorf("user.email = %+v, %v", entry, ok)
	}
	if entry, ok := find("commit.gpgsign"); !ok || entry.Scope != "local" || !entry.NoValue {
		t.Errorf("commit.gpgsign = %+v, %v; want local without value", entry, ok)
	}
	if entry, ok := find("gpg.ssh.allowedsignersfile"); !ok || entry.Value != "~/allowed signers" || entry.NoValue {
		t.Errorf("gpg.ssh.allowedsignersfile = %+v, %v", entry, ok)
	}

	// Buiten een repository: alleen wat daar geldt.
	outside, err := NewRunner().ConfigList(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range outside {
		if entry.Scope == "local" {
			t.Errorf("buiten een repository hoort er geen lokale config te zijn: %+v", entry)
		}
	}
}
