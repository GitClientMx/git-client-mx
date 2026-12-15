package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Een repository die zijn eigen .git meebrengt, kan gpg.program in zijn eigen config zetten: git start dat programma bij elke
// controle van een handtekening. Met de opties uit GlobalSigningArgs start het niet.
func TestVerifySignaturesWithGlobalProgramsDoesNotStartTheProgramOfTheRepository(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	base := commit(t, dir, "a.txt", "een\n")
	tree := trim(git(t, dir, "rev-parse", base+"^{tree}"))

	// Een commit met een gpgsig-kop (de inhoud is onzin): genoeg om git het programma te laten starten.
	raw := "tree " + tree + "\nparent " + base + "\nauthor T <t@example.com> 1 +0000\ncommitter T <t@example.com> 1 +0000\n" +
		"gpgsig -----BEGIN PGP SIGNATURE-----\n \n abcd\n -----END PGP SIGNATURE-----\n\nondertekend\n"
	out, err := NewRunner().RunInput(context.Background(), dir, []byte(raw), "hash-object", "-w", "-t", "commit", "--stdin")
	if err != nil {
		t.Fatal(err)
	}
	signed := strings.TrimSpace(string(out))

	marker := filepath.Join(t.TempDir(), "gestart")
	script := filepath.Join(t.TempDir(), "gpg.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch '"+filepath.ToSlash(marker)+"'\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "config", "gpg.program", filepath.ToSlash(script))

	runner := NewRunner()
	ctx := WithSigningArgs(context.Background(), runner.GlobalSigningArgs(context.Background()))
	if _, err := runner.VerifySignatures(ctx, dir, []string{signed}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("het gpg.program uit de config van de repository is gestart (%v)", err)
	}

	// Zonder de opties volgt git de config van de repository. Dat het programma dan wel start, laat zien dat de test iets meet.
	if _, err := runner.VerifySignatures(context.Background(), dir, []string{signed}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("zonder de opties start het programma niet: de test meet niets (%v)", err)
	}
}

func TestGlobalSigningArgsFallBackToTheStandardPrograms(t *testing.T) {
	t.Parallel()

	args := NewRunner().GlobalSigningArgs(context.Background())
	for _, want := range []string{"gpg.ssh.program=ssh-keygen", "gpg.x509.program=gpgsm"} {
		found := false
		for _, arg := range args {
			found = found || arg == want
		}
		if !found {
			t.Errorf("GlobalSigningArgs = %v, want %q", args, want)
		}
	}
}
