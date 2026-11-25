package services

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"git-client-mx/internal/settings"
	"git-client-mx/internal/update"
)

// updateEnv is een UpdateService tegen een nagebootste Forgejo met release v0.2.0.
type updateEnv struct {
	service   *UpdateService
	installer []byte
	launched  []string
	quits     int
}

func newUpdateEnv(t *testing.T, version string) *updateEnv {
	t.Helper()

	env := &updateEnv{installer: []byte("MZ installer")}

	pub, private, _ := ed25519.GenerateKey(nil)
	sums := func() string {
		sum := sha256.Sum256([]byte("MZ installer"))

		return "# version 0.2.0\n" + hex.EncodeToString(sum[:]) + "  git-client-mx-amd64-installer.exe\n"
	}

	var server *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/repos/iemand/app/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"tag_name":"v0.2.0","assets":[
			{"name":"git-client-mx-amd64-installer.exe","browser_download_url":"%[1]s/a/installer"},
			{"name":"SHA256SUMS","browser_download_url":"%[1]s/a/sums"},
			{"name":"SHA256SUMS.sig","browser_download_url":"%[1]s/a/sig"}]}`, server.URL)
	})
	mux.HandleFunc("/a/installer", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(env.installer) })
	mux.HandleFunc("/a/sums", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(sums()))
	})
	mux.HandleFunc("/a/sig", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString(ed25519.Sign(private, []byte(sums())))))
	})
	server = httptest.NewServer(mux)
	t.Cleanup(server.Close)

	env.service = NewUpdateService(UpdateOptions{
		Version:  version,
		Settings: settings.NewStore(filepath.Join(t.TempDir(), "settings.json")),
		Client:   &update.Client{HTTP: server.Client(), Source: update.Source{Host: "codeberg.org", Owner: "iemand", Repo: "app"}, API: server.URL + "/api/v1", Arch: "amd64", PublicKey: pub, Current: version},
		Dir:      t.TempDir(),
		Launch: func(path string) error {
			env.launched = append(env.launched, path)

			return nil
		},
		Quit: func() { env.quits++ },
	})

	return env
}

func TestUpdateStatusAndAutomatic(t *testing.T) {
	t.Parallel()

	env := newUpdateEnv(t, "0.1.0")
	ctx := context.Background()

	status, err := env.service.Status(ctx)
	if err != nil || status != (UpdateStatus{Version: "0.1.0", Supported: true, Automatic: true}) {
		t.Fatalf("Status = %+v, %v", status, err)
	}

	if err := env.service.SetAutomatic(ctx, false); err != nil {
		t.Fatal(err)
	}
	if status, _ := env.service.Status(ctx); status.Automatic {
		t.Error("vanzelf zoeken staat nog aan")
	}
}

func TestUpdateCheckAndInstall(t *testing.T) {
	t.Parallel()

	env := newUpdateEnv(t, "0.1.0")
	ctx := context.Background()

	// Installeren kan pas na een Check die iets vond.
	assertCode(t, env.service.Install(ctx), CodeUnsupported)

	release, err := env.service.Check(ctx)
	if err != nil || release == nil || release.Version != "0.2.0" {
		t.Fatalf("Check = %+v, %v", release, err)
	}

	if err := env.service.Install(ctx); err != nil {
		t.Fatal(err)
	}
	if len(env.launched) != 1 || env.quits != 1 {
		t.Fatalf("gestart %v, %d keer afgesloten", env.launched, env.quits)
	}
	if got, _ := os.ReadFile(env.launched[0]); string(got) != "MZ installer" {
		t.Errorf("installer = %q", got)
	}
}

func TestUpdateInstallRefusesWrongChecksum(t *testing.T) {
	t.Parallel()

	env := newUpdateEnv(t, "0.1.0")
	ctx := context.Background()

	if _, err := env.service.Check(ctx); err != nil {
		t.Fatal(err)
	}
	env.installer = []byte("MZ vervalst")

	assertCode(t, env.service.Install(ctx), CodeUpdateChecksum)
	if len(env.launched) != 0 || env.quits != 0 {
		t.Errorf("toch gestart: %v, %d", env.launched, env.quits)
	}
}

func TestUpdateCheckWhenUpToDateOrUnsupported(t *testing.T) {
	t.Parallel()

	for _, version := range []string{"0.2.0", "0.3.0", "dev"} {
		env := newUpdateEnv(t, version)

		release, err := env.service.Check(context.Background())
		if err != nil || release != nil {
			t.Errorf("versie %s: Check = %+v, %v; want nil", version, release, err)
		}
	}

	unsupported := NewUpdateService(UpdateOptions{Version: "0.1.0", Settings: settings.NewStore(filepath.Join(t.TempDir(), "s.json"))})

	if status, _ := unsupported.Status(context.Background()); status.Supported {
		t.Error("zonder client hoort Supported false te zijn")
	}
	_, err := unsupported.Check(context.Background())
	assertCode(t, err, CodeUnsupported)
}

func TestUpdateInstallRefusesConcurrentInstall(t *testing.T) {
	t.Parallel()

	env := newUpdateEnv(t, "0.1.0")
	ctx := context.Background()

	if _, err := env.service.Check(ctx); err != nil {
		t.Fatal(err)
	}

	// Terwijl de eerste Install nog loopt (in Launch), weigert een tweede.
	entered, release := make(chan struct{}), make(chan struct{})
	env.service.options.Launch = func(string) error {
		close(entered)
		<-release

		return nil
	}

	done := make(chan error)
	go func() { done <- env.service.Install(ctx) }()
	<-entered

	assertCode(t, env.service.Install(ctx), CodeUpdateBusy)
	close(release)

	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
