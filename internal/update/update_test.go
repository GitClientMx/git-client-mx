package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSource(t *testing.T) {
	got, ok := ParseSource("codeberg.org/iemand/git-client-mx")
	if !ok || got != (Source{Host: "codeberg.org", Owner: "iemand", Repo: "git-client-mx"}) {
		t.Fatalf("ParseSource = %+v, %v", got, ok)
	}

	for _, bad := range []string{"", "codeberg.org", "codeberg.org/iemand", "a/b/c/d", "codeberg.org//x", "codeberg.org/a b/c"} {
		if _, ok := ParseSource(bad); ok {
			t.Errorf("ParseSource(%q) hoort niet te lukken", bad)
		}
	}
}

func TestNewer(t *testing.T) {
	tests := []struct {
		latest, current string
		want            bool
	}{
		{"0.2.0", "0.1.0", true},
		{"v0.2.0", "0.1.9", true},
		{"0.10.0", "0.9.0", true},
		{"1.0.0", "0.99.99", true},
		{"0.1.0", "0.1.0", false},
		{"0.1.0", "0.2.0", false},
		{"0.2.0", "0.2.0-rc1", true},
		{"0.2.0-rc2", "0.2.0", false},
		{"0.2.0", "dev", false},
		{"nieuw", "0.1.0", false},
		{"0.2", "0.1.0", false},
	}

	for _, tt := range tests {
		if got := Newer(tt.latest, tt.current); got != tt.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", tt.latest, tt.current, got, tt.want)
		}
	}
}

// forge is een nagebootste Forgejo met één release: een installer en SHA256SUMS.
type forge struct {
	server    *httptest.Server
	installer []byte
	sums      string
	status    int
}

func newForge(t *testing.T) *forge {
	t.Helper()

	f := &forge{installer: []byte("MZ nep-installer"), status: http.StatusOK}
	sum := sha256.Sum256(f.installer)
	f.sums = hex.EncodeToString(sum[:]) + "  git-client-mx-amd64-installer.exe\n" + strings.Repeat("0", 64) + "  ander.zip\n"

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/repos/iemand/app/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		if f.status != http.StatusOK {
			w.WriteHeader(f.status)

			return
		}
		base := f.server.URL
		_, _ = fmt.Fprintf(w, `{"tag_name":"v0.2.0","name":"Versie 0.2.0","body":"- nieuw","html_url":"%[1]s/iemand/app/releases/tag/v0.2.0",
			"published_at":"2026-11-14T10:00:00Z","assets":[
			{"name":"git-client-mx-amd64-installer.exe","size":16,"browser_download_url":"%[1]s/attachments/installer"},
			{"name":"git-client-mx-arm64-installer.exe","size":16,"browser_download_url":"%[1]s/attachments/arm"},
			{"name":"SHA256SUMS","size":100,"browser_download_url":"%[1]s/attachments/sums"}]}`, base)
	})
	mux.HandleFunc("/attachments/installer", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(f.installer) })
	mux.HandleFunc("/attachments/sums", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(f.sums)) })
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)

	return f
}

func (f *forge) client() *Client {
	return &Client{HTTP: f.server.Client(), Source: Source{Host: "codeberg.org", Owner: "iemand", Repo: "app"}, API: f.server.URL + "/api/v1", Arch: "amd64"}
}

func TestLatestAndDownload(t *testing.T) {
	f := newForge(t)
	client := f.client()

	release, err := client.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if release.Version != "0.2.0" || release.Name != "Versie 0.2.0" || release.Notes != "- nieuw" || !strings.HasSuffix(release.URL, "/releases/tag/v0.2.0") {
		t.Errorf("release = %+v", release)
	}
	if release.Installer.Name != "git-client-mx-amd64-installer.exe" || release.Checksums.Name != ChecksumsName {
		t.Errorf("assets = %+v / %+v", release.Installer, release.Checksums)
	}

	dir := t.TempDir()
	path, err := client.Download(context.Background(), release, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != string(f.installer) || filepath.Dir(path) != dir {
		t.Errorf("installer %s = %q", path, got)
	}
}

func TestDownloadRejectsWrongChecksum(t *testing.T) {
	f := newForge(t)
	client := f.client()

	release, err := client.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	f.installer = []byte("MZ iets anders")

	dir := t.TempDir()
	if _, err := client.Download(context.Background(), release, dir); !errors.Is(err, ErrChecksum) {
		t.Fatalf("Download = %v, want ErrChecksum", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("na een verkeerde hash staat er nog %d bestand(en)", len(entries))
	}
}

func TestDownloadNeedsInstallerAndChecksum(t *testing.T) {
	f := newForge(t)
	client := f.client()

	release, err := client.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	missing := release
	missing.Checksums = Asset{}
	if _, err := client.Download(context.Background(), missing, t.TempDir()); !errors.Is(err, ErrNoInstaller) {
		t.Errorf("zonder SHA256SUMS: %v", err)
	}

	// Een SHA256SUMS zonder de installer erin.
	f.sums = strings.Repeat("0", 64) + "  ander.zip\n"
	if _, err := client.Download(context.Background(), release, t.TempDir()); !errors.Is(err, ErrNoInstaller) {
		t.Errorf("installer niet in SHA256SUMS: %v", err)
	}
}

func TestDownloadOnlyFromTheSameServer(t *testing.T) {
	f := newForge(t)
	client := f.client()

	release, err := client.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release.Installer.URL = "https://example.invalid/installer.exe"

	if _, err := client.Download(context.Background(), release, t.TempDir()); err == nil || !strings.Contains(err.Error(), "is not on") {
		t.Fatalf("Download van een andere server = %v", err)
	}
}

func TestLatestWithoutRelease(t *testing.T) {
	f := newForge(t)
	f.status = http.StatusNotFound

	if _, err := f.client().Latest(context.Background()); !errors.Is(err, ErrNoRelease) {
		t.Fatalf("Latest = %v, want ErrNoRelease", err)
	}

	f.status = http.StatusBadGateway
	if _, err := f.client().Latest(context.Background()); err == nil || errors.Is(err, ErrNoRelease) {
		t.Fatalf("Latest bij 502 = %v", err)
	}
}

func TestChecksumForReadsBinaryMode(t *testing.T) {
	hash := strings.Repeat("ab", 32)

	got, err := checksumFor(strings.NewReader(hash+" *setup.exe\n"), "setup.exe")
	if err != nil || got != hash {
		t.Fatalf("checksumFor = %q, %v", got, err)
	}
}
