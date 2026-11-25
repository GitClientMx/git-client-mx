package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestSignEnVerify(t *testing.T) {
	pub, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "SHA256SUMS")
	if err := os.WriteFile(path, []byte("abc  installer.exe\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UPDATE_SIGN_KEY", base64.StdEncoding.EncodeToString(private))
	t.Setenv("UPDATE_PUBLIC_KEY", base64.StdEncoding.EncodeToString(pub))

	if err := run([]string{path}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-verify", path}); err != nil {
		t.Fatalf("een goede handtekening wordt afgewezen: %v", err)
	}

	if err := os.WriteFile(path, []byte("abc  ander.exe\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-verify", path}); err == nil {
		t.Fatal("een gewijzigd bestand moet worden afgewezen")
	}
}
