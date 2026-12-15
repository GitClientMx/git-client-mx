package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
	sig       string // leeg: naar sums berekend
	key       ed25519.PublicKey
	private   ed25519.PrivateKey
	status    int
}

func newForge(t *testing.T) *forge {
	t.Helper()

	f := &forge{installer: []byte("MZ nep-installer"), status: http.StatusOK}
	sum := sha256.Sum256(f.installer)
	f.sums = "# version 0.2.0\n" + hex.EncodeToString(sum[:]) + "  git-client-mx-amd64-installer.exe\n" + strings.Repeat("0", 64) + "  ander.zip\n"
	f.key, f.private, _ = ed25519.GenerateKey(nil)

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
			{"name":"SHA256SUMS","size":100,"browser_download_url":"%[1]s/attachments/sums"},
			{"name":"SHA256SUMS.sig","size":88,"browser_download_url":"%[1]s/attachments/sig"}]}`, base)
	})
	mux.HandleFunc("/attachments/installer", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(f.installer) })
	mux.HandleFunc("/attachments/sums", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(f.sums)) })
	mux.HandleFunc("/attachments/sig", func(w http.ResponseWriter, _ *http.Request) {
		if f.sig != "" {
			_, _ = w.Write([]byte(f.sig))

			return
		}
		_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString(ed25519.Sign(f.private, []byte(f.sums)))))
	})
	mux.HandleFunc("/attachments/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.invalid/installer.exe", http.StatusFound)
	})
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)

	return f
}

func (f *forge) client() *Client {
	return &Client{HTTP: f.server.Client(), Source: Source{Host: "codeberg.org", Owner: "iemand", Repo: "app"}, API: f.server.URL + "/api/v1", Arch: "amd64", PublicKey: f.key, Current: "0.1.0"}
}

// TestLatestKiestInstallerPerArchitectuur: een release met een installer per architectuur geeft elke
// installatie alleen de installer voor zijn eigen architectuur, en een onbekende architectuur er geen.
func TestLatestKiestInstallerPerArchitectuur(t *testing.T) {
	f := newForge(t)

	cases := map[string]string{
		"amd64": "git-client-mx-amd64-installer.exe",
		"arm64": "git-client-mx-arm64-installer.exe",
		"386":   "",
		"":      "",
	}

	for arch, want := range cases {
		client := f.client()
		client.Arch = arch

		release, err := client.Latest(context.Background())
		if err != nil {
			t.Fatalf("Latest(%q): %v", arch, err)
		}
		if release.Installer.Name != want {
			t.Errorf("Arch %q kiest %q, wil %q", arch, release.Installer.Name, want)
		}
		if release.Checksums.Name != ChecksumsName || release.Signature.Name != SignatureName {
			t.Errorf("Arch %q: sums %q en handtekening %q horen er altijd bij", arch, release.Checksums.Name, release.Signature.Name)
		}
	}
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
	f.sums = "# version 0.2.0\n" + strings.Repeat("0", 64) + "  ander.zip\n"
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

func TestDownloadRejectsBadSignature(t *testing.T) {
	f := newForge(t)
	client := f.client()

	release, err := client.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	// Een gemanipuleerde release: installer en sums vervangen, de handtekening is van de oude sums.
	old := base64.StdEncoding.EncodeToString(ed25519.Sign(f.private, []byte(f.sums)))
	f.installer = []byte("MZ kwaadaardig")
	sum := sha256.Sum256(f.installer)
	f.sums = "# version 0.2.0\n" + hex.EncodeToString(sum[:]) + "  git-client-mx-amd64-installer.exe\n"
	f.sig = old

	dir := t.TempDir()
	if _, err := client.Download(context.Background(), release, dir); !errors.Is(err, ErrSignature) {
		t.Fatalf("Download = %v, want ErrSignature", err)
	}

	// Een sleutel van iemand anders, en geen sleutel.
	f.sig = ""
	other, _, _ := ed25519.GenerateKey(nil)
	client.PublicKey = other
	if _, err := client.Download(context.Background(), release, dir); !errors.Is(err, ErrSignature) {
		t.Errorf("verkeerde sleutel: %v", err)
	}
	client.PublicKey = nil
	if _, err := client.Download(context.Background(), release, dir); !errors.Is(err, ErrSignature) {
		t.Errorf("zonder sleutel: %v", err)
	}

	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("er staan %d bestand(en) in dir", len(entries))
	}
}

// De aanval uit #24: een geldige, oude handtekening onder een hoger tagnummer. De API zegt 0.2.0,
// maar de ondertekende SHA256SUMS is van een oudere (of geen) versie.
func TestDownloadRejectsSignedVersionMismatch(t *testing.T) {
	sum := sha256.Sum256([]byte("MZ nep-installer"))
	line := hex.EncodeToString(sum[:]) + "  git-client-mx-amd64-installer.exe\n"

	tests := map[string]struct {
		sums    string
		current string
	}{
		"oudere ondertekende versie":   {"# version 0.1.5\n" + line, "0.1.0"},
		"geen versieregel":             {line, "0.1.0"},
		"twee versieregels":            {"# version 0.2.0\n# version 0.2.0\n" + line, "0.1.0"},
		"lege versie":                  {"# version \n" + line, "0.1.0"},
		"gelijk aan de lopende versie": {"# version 0.2.0\n" + line, "0.2.0"},
		"ouder dan de lopende versie":  {"# version 0.2.0\n" + line, "0.3.0"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newForge(t)
			f.sums = tt.sums // newForge tekent f.sums, dus de handtekening is geldig
			client := f.client()
			client.Current = tt.current

			release, err := client.Latest(context.Background())
			if err != nil {
				t.Fatal(err)
			}

			dir := t.TempDir()
			if _, err := client.Download(context.Background(), release, dir); !errors.Is(err, ErrVersion) {
				t.Fatalf("Download = %v, want ErrVersion", err)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Errorf("er staan %d bestand(en) in dir", len(entries))
			}
		})
	}
}

func TestDownloadNeedsSignature(t *testing.T) {
	f := newForge(t)
	client := f.client()

	release, err := client.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release.Signature = Asset{}

	if _, err := client.Download(context.Background(), release, t.TempDir()); !errors.Is(err, ErrNoInstaller) {
		t.Fatalf("zonder handtekening: %v", err)
	}
}

func TestDownloadRefusesRedirectToOtherHost(t *testing.T) {
	f := newForge(t)
	client := f.client()

	release, err := client.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release.Installer.URL = f.server.URL + "/attachments/redirect"

	if _, err := client.Download(context.Background(), release, t.TempDir()); err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("Download via een redirect = %v", err)
	}
}

func TestConcurrentDownloadsKeepAValidInstaller(t *testing.T) {
	f := newForge(t)
	client := f.client()

	release, err := client.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Op Windows kan een rename over een bestand dat een ander net hernoemde even weigeren;
			// het bestand zelf moet daarna in elk geval heel zijn.
			_, _ = client.Download(context.Background(), release, dir)
		}()
	}
	wg.Wait()

	got, err := os.ReadFile(filepath.Join(dir, "git-client-mx-amd64-installer.exe"))
	if err != nil || string(got) != string(f.installer) {
		t.Fatalf("installer = %q, %v", got, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("er staan %d bestanden in dir, verwacht 1", len(entries))
	}
}

func TestFetchHashCatchesReplacedInstaller(t *testing.T) {
	f := newForge(t)
	client := f.client()

	release, err := client.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	got, err := client.Fetch(context.Background(), release, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyFile(got.Path, got.SHA256); err != nil {
		t.Fatalf("VerifyFile of the fetched installer = %v", err)
	}

	// Een ander proces vervangt het bestand tussen ophalen en starten.
	if err := os.WriteFile(got.Path, []byte("MZ vervangen"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyFile(got.Path, got.SHA256); !errors.Is(err, ErrChecksum) {
		t.Fatalf("VerifyFile of a replaced installer = %v, want ErrChecksum", err)
	}
}
