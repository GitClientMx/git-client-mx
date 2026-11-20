package git

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// GPGKey is een geheime sleutel waarmee git kan ondertekenen, zoals gpg (OpenPGP) of gpgsm
// (X.509) hem meldt.
type GPGKey struct {
	// Fingerprint is de volledige vingerafdruk in hoofdletters: dat is wat in user.signingkey komt.
	Fingerprint string
	// User is de eerste gebruikersnaam (uid) van de sleutel, zoals "Naam <mail@example.org>".
	User string
	// Created is wanneer de sleutel gemaakt werd.
	Created time.Time
	// Expires is wanneer hij verloopt; nul als hij niet verloopt.
	Expires time.Time
}

// gpgListTimeout is hoe lang gpg of gpgsm over het opsommen van sleutels mag doen.
const gpgListTimeout = 20 * time.Second

// ListGPGKeys vraagt program (gpg of gpgsm) om de geheime sleutels, als machineleesbare regels
// (`--with-colons`). Ingetrokken sleutels staan er niet in. Met `--batch` vraagt het programma nooit
// om invoer, en de aanroep stopt na gpgListTimeout.
func ListGPGKeys(ctx context.Context, program string) ([]GPGKey, error) {
	ctx, cancel := context.WithTimeout(ctx, gpgListTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, program, "--batch", "--with-colons", "--with-fingerprint", "--list-secret-keys")
	cmd.SysProcAttr = sysProcAttr()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		// Een gpg zonder sleutelring geeft geen fout maar een lege lijst; een fout is dus echt.
		if text := strings.TrimSpace(stderr.String()); text != "" && !errors.Is(err, exec.ErrNotFound) {
			return nil, errors.New(text)
		}

		return nil, err
	}

	return ParseGPGKeys(stdout.String()), nil
}

// ParseGPGKeys leest de uitvoer van `gpg --with-colons --list-secret-keys` (en van gpgsm): per sleutel
// een `sec`- of `crs`-regel, daarna de `fpr`-regel met de vingerafdruk en de `uid`-regel met de naam.
// Subsleutels (`ssb`) en hun vingerafdrukken tellen niet; ingetrokken sleutels worden overgeslagen.
func ParseGPGKeys(output string) []GPGKey {
	var keys []GPGKey
	var current *GPGKey
	var wantFingerprint, revoked bool

	finish := func() {
		if current != nil && current.Fingerprint != "" && !revoked {
			keys = append(keys, *current)
		}
		current, wantFingerprint, revoked = nil, false, false
	}

	for _, line := range strings.Split(output, "\n") {
		fields := strings.Split(strings.TrimRight(line, "\r"), ":")
		switch fields[0] {
		case "sec", "crs":
			finish()
			current, wantFingerprint = &GPGKey{}, true
			revoked = field(fields, 1) == "r"
			if seconds, err := strconv.ParseInt(field(fields, 5), 10, 64); err == nil {
				current.Created = time.Unix(seconds, 0).UTC()
			}
			if seconds, err := strconv.ParseInt(field(fields, 6), 10, 64); err == nil && seconds > 0 {
				current.Expires = time.Unix(seconds, 0).UTC()
			}
		case "ssb", "ssk", "sub":
			wantFingerprint = false
		case "fpr":
			if current != nil && wantFingerprint {
				current.Fingerprint = strings.ToUpper(field(fields, 9))
				wantFingerprint = false
			}
		case "uid":
			if current != nil && current.User == "" {
				current.User = unescapeColons(field(fields, 9))
			}
		}
	}
	finish()

	return keys
}

func field(fields []string, i int) string {
	if i < len(fields) {
		return fields[i]
	}

	return ""
}

// unescapeColons zet de \xNN van gpg terug in tekens (een dubbele punt wordt \x3a).
func unescapeColons(text string) string {
	if !strings.Contains(text, `\x`) {
		return text
	}

	var out strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] == '\\' && i+3 < len(text) && text[i+1] == 'x' {
			if value, err := strconv.ParseUint(text[i+2:i+4], 16, 8); err == nil {
				out.WriteByte(byte(value))
				i += 3

				continue
			}
		}
		out.WriteByte(text[i])
	}

	return out.String()
}
