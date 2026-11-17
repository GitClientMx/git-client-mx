package sshkeys

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestGenerateAndList(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".ssh")

	plain, err := Generate(dir, "id_ed25519", "jan@example.invalid", nil)
	if err != nil {
		t.Fatal(err)
	}
	if plain.Type != ssh.KeyAlgoED25519 || plain.Encrypted || !plain.HasPrivate || !plain.Default || plain.Comment != "jan@example.invalid" {
		t.Fatalf("Generate = %+v", plain)
	}
	if !strings.HasPrefix(plain.Fingerprint, "SHA256:") || !strings.HasPrefix(plain.PublicKey, "ssh-ed25519 AAAA") || !strings.HasSuffix(plain.PublicKey, " jan@example.invalid") {
		t.Fatalf("Generate = %+v", plain)
	}

	locked, err := Generate(dir, "werk", "", []byte("geheim"))
	if err != nil {
		t.Fatal(err)
	}
	if !locked.Encrypted || locked.Default {
		t.Fatalf("Generate met passphrase = %+v", locked)
	}

	// De privésleutel opent met de passphrase, en hoort bij de publieke.
	data, err := os.ReadFile(filepath.Join(dir, "werk"))
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.ParsePrivateKeyWithPassphrase(data, []byte("geheim"))
	if err != nil {
		t.Fatal(err)
	}
	if ssh.FingerprintSHA256(signer.PublicKey()) != locked.Fingerprint {
		t.Error("de privésleutel hoort niet bij de publieke")
	}

	keys, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[0].Name != "id_ed25519" || keys[1].Name != "werk" {
		t.Fatalf("List = %+v", keys)
	}
}

func TestGenerateNeverOverwrites(t *testing.T) {
	dir := t.TempDir()

	if _, err := Generate(dir, "sleutel", "", nil); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "sleutel"))

	if _, err := Generate(dir, "sleutel", "", nil); !errors.Is(err, ErrExists) {
		t.Fatalf("Generate over een bestaande = %v", err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "sleutel"))
	if string(before) != string(after) {
		t.Error("de bestaande sleutel is overschreven")
	}

	// Een losse .pub zonder privésleutel blijft ook staan.
	if err := os.WriteFile(filepath.Join(dir, "los.pub"), []byte("iets\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(dir, "los", "", nil); !errors.Is(err, ErrExists) {
		t.Fatalf("Generate over een losse .pub = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "los")); !errors.Is(err, os.ErrNotExist) {
		t.Error("er staat toch een privésleutel naast de losse .pub")
	}
}

func TestValidName(t *testing.T) {
	for _, name := range []string{"id_ed25519", "github.com", "werk-2026", "a", "console", "nullable", "com10", "auxiliary"} {
		if !ValidName(name) {
			t.Errorf("ValidName(%q) = false", name)
		}
	}
	for _, name := range []string{
		"", "../id_rsa", `..\x`, "map/sleutel", ".verborgen", "-optie", "sleutel.pub", "met spatie", "C:x", "sleutel.",
		// Apparaten van Windows: een privésleutel in NUL is weg.
		"NUL", "nul", "CON", "aux.key", "COM1", "lpt9.pub", "prn",
	} {
		if ValidName(name) {
			t.Errorf("ValidName(%q) = true", name)
		}
	}
	if _, err := Generate(t.TempDir(), "../uit", "", nil); !errors.Is(err, ErrInvalidName) {
		t.Errorf("Generate met ../ = %v", err)
	}
}

func TestListReadsHostsFromConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := filepath.Join(home, ".ssh")

	for _, name := range []string{"id_ed25519", "codeberg", "werk"} {
		if _, err := Generate(dir, name, "", nil); err != nil {
			t.Fatal(err)
		}
	}
	config := strings.Join([]string{
		"# Persoonlijk",
		"Host codeberg.org",
		"  HostName codeberg.org",
		"  IdentityFile ~/.ssh/codeberg",
		"",
		"Host github.com gitlab.com",
		"  IdentityFile=\"" + filepath.Join(dir, "werk") + "\"",
		"Host *.werk.invalid",
		"  identityfile %d/.ssh/werk",
		"Match host iets",
		"  IdentityFile ~/.ssh/id_ed25519",
	}, "\n")
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	// Geen sleutel: wordt overgeslagen.
	if err := os.WriteFile(filepath.Join(dir, "kapot.pub"), []byte("geen sleutel\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	keys, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}

	hosts := map[string][]string{}
	for _, key := range keys {
		hosts[key.Name] = key.Hosts
	}
	if len(keys) != 3 {
		t.Fatalf("List = %+v", keys)
	}
	if !slices.Equal(hosts["codeberg"], []string{"codeberg.org"}) {
		t.Errorf("codeberg: %v", hosts["codeberg"])
	}
	if !slices.Equal(hosts["werk"], []string{"github.com", "gitlab.com", "*.werk.invalid"}) {
		t.Errorf("werk: %v", hosts["werk"])
	}
	if len(hosts["id_ed25519"]) != 0 {
		t.Errorf("id_ed25519 (alleen in een Match-blok): %v", hosts["id_ed25519"])
	}
}

func TestListWithoutDirectory(t *testing.T) {
	keys, err := List(filepath.Join(t.TempDir(), "bestaat-niet"))
	if err != nil || len(keys) != 0 {
		t.Fatalf("List = %v, %v", keys, err)
	}
}

func TestPaths(t *testing.T) {
	dir := t.TempDir()
	if _, err := Generate(dir, "sleutel", "", nil); err != nil {
		t.Fatal(err)
	}

	paths, err := Paths(dir, "sleutel")
	if err != nil || len(paths) != 2 || paths[0] != filepath.Join(dir, "sleutel") || paths[1] != filepath.Join(dir, "sleutel.pub") {
		t.Fatalf("Paths = %v, %v", paths, err)
	}
	if _, err := Paths(dir, "anders"); err == nil {
		t.Error("Paths van een sleutel die er niet is, gaf geen fout")
	}
	if _, err := Paths(dir, "../sleutel"); !errors.Is(err, ErrInvalidName) {
		t.Errorf("Paths met ../ = %v", err)
	}
}
