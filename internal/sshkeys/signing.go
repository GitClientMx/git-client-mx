package sshkeys

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"golang.org/x/crypto/ssh"
)

// Ondertekenen met SSH (git met gpg.format=ssh): welke sleutel user.signingkey bedoelt, met welke
// sleutel een handtekening gemaakt is, en de regels van een allowed-signers-bestand.

// ErrNoPublicKey betekent dat naast de privésleutel geen .pub staat, zodat de app niet kan zien
// welke sleutel het is.
var ErrNoPublicKey = errors.New("sshkeys: there is no public key next to this private key")

// SigningKey is de sleutel uit user.signingkey.
type SigningKey struct {
	// Path is het bestand met de publieke sleutel; leeg bij een sleutel die letterlijk in de config
	// staat.
	Path string
	// PublicKey is de publieke sleutel zonder commentaar: "ssh-ed25519 AAAA…".
	PublicKey   string
	Fingerprint string
}

// ReadSigningKey leest de sleutel waar user.signingkey naar wijst: letterlijk ("key::ssh-ed25519
// AAAA…", of zonder key:: zoals oudere git het schreef), of een pad naar de publieke of de
// privésleutel; ~ is home. Een pad dat er niet is, geeft een fout met fs.ErrNotExist.
func ReadSigningKey(value, home string) (SigningKey, error) {
	value = strings.TrimSpace(value)
	if literal, ok := strings.CutPrefix(value, "key::"); ok {
		return parseSigningKey(literal, "")
	}
	if strings.HasPrefix(value, "ssh-") || strings.HasPrefix(value, "ecdsa-") || strings.HasPrefix(value, "sk-") {
		return parseSigningKey(value, "")
	}
	if value == "" {
		return SigningKey{}, fmt.Errorf("sshkeys: no signing key: %w", fs.ErrNotExist)
	}

	path := expandPath(value, home)
	if !strings.HasSuffix(strings.ToLower(path), ".pub") {
		if _, err := os.Stat(path); err != nil {
			return SigningKey{}, err
		}
		if _, err := os.Stat(path + ".pub"); err != nil {
			return SigningKey{}, ErrNoPublicKey
		}
		path += ".pub"
	}

	data, err := readLimited(path)
	if err != nil {
		return SigningKey{}, err
	}

	return parseSigningKey(string(data), path)
}

func parseSigningKey(line, path string) (SigningKey, error) {
	public, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		return SigningKey{}, err
	}

	return SigningKey{Path: path, PublicKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(public))), Fingerprint: ssh.FingerprintSHA256(public)}, nil
}

// sshsigMagic staat vooraan in elke SSH-handtekening (PROTOCOL.sshsig van OpenSSH).
const sshsigMagic = "SSHSIG"

// SignatureKey geeft de vingerafdruk van de sleutel waarmee een SSH-handtekening (ssh-keygen -Y
// sign, zoals git hem in een commit zet) gemaakt is. De handtekening zelf controleert het niet: zo
// is ook zonder allowed-signers-bestand te zien welke sleutel het was.
func SignatureKey(armored string) (string, error) {
	body := strings.TrimSpace(armored)
	body, ok := strings.CutPrefix(body, "-----BEGIN SSH SIGNATURE-----")
	if !ok {
		return "", errors.New("sshkeys: not an SSH signature")
	}
	body, _, ok = strings.Cut(body, "-----END SSH SIGNATURE-----")
	if !ok {
		return "", errors.New("sshkeys: the SSH signature has no end")
	}

	blob, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(body), ""))
	if err != nil {
		return "", fmt.Errorf("sshkeys: SSH signature: %w", err)
	}
	// byte[6] "SSHSIG", uint32 versie, string publieke sleutel, …
	if !bytes.HasPrefix(blob, []byte(sshsigMagic)) || len(blob) < len(sshsigMagic)+8 {
		return "", errors.New("sshkeys: not an SSH signature")
	}
	rest := blob[len(sshsigMagic)+4:]
	size := binary.BigEndian.Uint32(rest)
	if uint64(size) > uint64(len(rest)-4) {
		return "", errors.New("sshkeys: the SSH signature is cut off")
	}

	public, err := ssh.ParsePublicKey(rest[4 : 4+size])
	if err != nil {
		return "", fmt.Errorf("sshkeys: SSH signature: %w", err)
	}

	return ssh.FingerprintSHA256(public), nil
}

// AllowedSigner is een regel voor een allowed-signers-bestand (ssh-keygen(1), ALLOWED SIGNERS):
// email mag met publicKey commits ondertekenen.
func AllowedSigner(email, publicKey string) (string, error) {
	if email == "" || strings.ContainsAny(email, " \t\r\n,\"*?!") {
		return "", errors.New("sshkeys: this email address cannot be a principal")
	}
	key, err := parseSigningKey(publicKey, "")
	if err != nil {
		return "", err
	}

	return email + ` namespaces="git" ` + key.PublicKey, nil
}

// HasAllowedSigner zegt of in de inhoud van een allowed-signers-bestand een regel staat voor
// publicKey; met een email alleen een regel waarin die als principal staat.
func HasAllowedSigner(content, email, publicKey string) bool {
	key, err := parseSigningKey(publicKey, "")
	if err != nil {
		return false
	}

	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || !strings.Contains(line+" ", " "+key.PublicKey+" ") {
			continue
		}
		if email == "" {
			return true
		}
		principals, _, _ := strings.Cut(line, " ")
		for _, principal := range strings.Split(principals, ",") {
			if strings.EqualFold(strings.Trim(principal, `"`), email) {
				return true
			}
		}
	}

	return false
}
