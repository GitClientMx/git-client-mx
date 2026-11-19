package sshkeys

import (
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestReadSigningKey(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	key, err := Generate(dir, "id_sign", "jan@example.invalid", nil)
	if err != nil {
		t.Fatal(err)
	}
	// Zonder commentaar: zo staat hij in allowed signers en vergelijkt de app.
	bare := strings.Join(strings.Fields(key.PublicKey)[:2], " ")

	for name, value := range map[string]string{
		"pub":                filepath.Join(dir, "id_sign.pub"),
		"privé":              filepath.Join(dir, "id_sign"),
		"letterlijk":         "key::" + key.PublicKey,
		"letterlijk zonder":  key.PublicKey,
		"thuismap met tilde": "~/id_sign.pub",
	} {
		got, err := ReadSigningKey(value, dir)
		if err != nil {
			t.Errorf("%s: ReadSigningKey(%q): %v", name, value, err)
			continue
		}
		if got.Fingerprint != key.Fingerprint || got.PublicKey != bare {
			t.Errorf("%s: ReadSigningKey(%q) = %+v; want %s", name, value, got, key.Fingerprint)
		}
	}

	if _, err := ReadSigningKey(filepath.Join(dir, "weg.pub"), dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("een sleutel die er niet is = %v; want fs.ErrNotExist", err)
	}
	if _, err := ReadSigningKey("", dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("geen sleutel = %v; want fs.ErrNotExist", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "alleen_prive"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSigningKey(filepath.Join(dir, "alleen_prive"), dir); !errors.Is(err, ErrNoPublicKey) {
		t.Errorf("een privésleutel zonder .pub = %v; want ErrNoPublicKey", err)
	}
}

func TestSignatureKey(t *testing.T) {
	t.Parallel()

	key, err := Generate(t.TempDir(), "id_sign", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	public, _, _, _, err := ssh.ParseAuthorizedKey([]byte(key.PublicKey))
	if err != nil {
		t.Fatal(err)
	}

	// Een handtekening zoals ssh-keygen -Y sign hem maakt (PROTOCOL.sshsig); de handtekening zelf
	// doet er hier niet toe.
	blob := append([]byte("SSHSIG"), ssh.Marshal(struct {
		Version   uint32
		PublicKey []byte
		Namespace string
		Reserved  string
		Hash      string
		Signature []byte
	}{1, public.Marshal(), "git", "", "sha512", []byte("x")})...)
	encoded := base64.StdEncoding.EncodeToString(blob)
	armored := "-----BEGIN SSH SIGNATURE-----\n" + encoded[:40] + "\n" + encoded[40:] + "\n-----END SSH SIGNATURE-----"

	if got, err := SignatureKey(armored); err != nil || got != key.Fingerprint {
		t.Errorf("SignatureKey = %q, %v; want %q", got, err, key.Fingerprint)
	}

	for _, bad := range []string{
		"-----BEGIN PGP SIGNATURE-----\nx\n-----END PGP SIGNATURE-----",
		"-----BEGIN SSH SIGNATURE-----\n" + encoded,
		"-----BEGIN SSH SIGNATURE-----\n" + base64.StdEncoding.EncodeToString([]byte("SSHSIG\x00\x00\x00\x01\xff\xff\xff\xff")) + "\n-----END SSH SIGNATURE-----",
	} {
		if _, err := SignatureKey(bad); err == nil {
			t.Errorf("SignatureKey(%q) hoort te weigeren", bad)
		}
	}
}

func TestAllowedSigners(t *testing.T) {
	t.Parallel()

	key, err := Generate(t.TempDir(), "id_sign", "commentaar", nil)
	if err != nil {
		t.Fatal(err)
	}
	other, err := Generate(t.TempDir(), "id_other", "", nil)
	if err != nil {
		t.Fatal(err)
	}

	line, err := AllowedSigner("jan@example.invalid", key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(line, `jan@example.invalid namespaces="git" ssh-ed25519 `) || strings.Contains(line, "commentaar") {
		t.Errorf("AllowedSigner = %q", line)
	}

	content := "# eigen bestand\n" + line + "\npiet@example.invalid,Jan@Example.Invalid " + other.PublicKey + "\n"
	switch {
	case !HasAllowedSigner(content, "jan@example.invalid", key.PublicKey):
		t.Error("de eigen regel hoort gevonden te worden")
	case !HasAllowedSigner(content, "", key.PublicKey):
		t.Error("zonder e-mailadres telt alleen de sleutel")
	case HasAllowedSigner(content, "piet@example.invalid", key.PublicKey):
		t.Error("piet staat niet bij deze sleutel")
	case !HasAllowedSigner(content, "jan@example.invalid", other.PublicKey):
		t.Error("een principal in een lijst, ongeacht hoofdletters, hoort te tellen")
	}

	for _, bad := range []string{"", "jan example", "a,b@example.invalid", `"jan"@x`} {
		if _, err := AllowedSigner(bad, key.PublicKey); err == nil {
			t.Errorf("AllowedSigner(%q) hoort te weigeren", bad)
		}
	}
}
