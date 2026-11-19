package git

import "testing"

// De uitvoer is van git 2.54 (Windows) en 2.43 (Linux), met een echte ed25519-sleutel.
func TestParseTagVerification(t *testing.T) {
	t.Parallel()

	const fingerprint = "SHA256:gbkRHB/BkOfWVRDdcHJQo3mFU36gaen/zP4OVAUdZeU"

	for name, test := range map[string]struct {
		output string
		exit   int
		want   SignatureCheck
	}{
		"goed, sleutel in allowed signers": {
			output: `Good "git" signature for me@example.com with ED25519 key ` + fingerprint + "\n",
			want:   SignatureCheck{Result: "G", Signer: "me@example.com", Key: fingerprint, Fingerprint: fingerprint},
		},
		"goed, sleutel niet in allowed signers": {
			output: `Good "git" signature with ED25519 key ` + fingerprint + "\nNo principal matched.\n",
			exit:   1,
			want:   SignatureCheck{Result: "U", Key: fingerprint, Fingerprint: fingerprint},
		},
		"allowed signers bestaat niet": {
			output: `Good "git" signature with ED25519 key ` + fingerprint + "\nUnable to open allowed keys file \"x\": No such file or directory\nNo principal matched.\n",
			exit:   1,
			want:   SignatureCheck{Result: "U", Key: fingerprint, Fingerprint: fingerprint},
		},
		"veranderd bericht": {
			output: "Could not verify signature.\nSignature verification failed: incorrect signature\n",
			exit:   1,
			want:   SignatureCheck{Result: "B"},
		},
		"allowed signers niet ingesteld": {
			output: "error: gpg.ssh.allowedSignersFile needs to be configured and exist for ssh signature verification\n",
			exit:   1,
			want:   SignatureCheck{Result: "E"},
		},
		"openpgp, goed": {
			output: "gpg: Good signature from \"Jan <jan@example.invalid>\" [ultimate]\n",
			want:   SignatureCheck{Result: "G", Signer: "Jan <jan@example.invalid>"},
		},
		"onbekend": {
			output: "iets in een andere taal\n",
			exit:   1,
			want:   SignatureCheck{Result: "E"},
		},
	} {
		if got := parseTagVerification(test.output, test.exit); got != test.want {
			t.Errorf("%s: parseTagVerification = %+v; want %+v", name, got, test.want)
		}
	}
}

func TestSigningProblemForTags(t *testing.T) {
	t.Parallel()

	for stderr, want := range map[string]SigningProblemKind{
		"error: Couldn't load public key /k/x: No such file or directory?\n\nfatal: unable to sign the tag":     SigningKeyMissing,
		"Load key \"/k\": incorrect passphrase supplied to decrypt private key?\nfatal: unable to sign the tag": SigningPassphrase,
		"error: gpg failed to sign the data\nfatal: unable to sign the tag":                                     SigningOther,
	} {
		if got, ok := FindSigningProblem(stderr); !ok || got.Kind != want {
			t.Errorf("FindSigningProblem(%q) = %+v, %v; want %s", stderr, got, ok, want)
		}
	}
}
