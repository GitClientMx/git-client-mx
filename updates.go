package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/update"
)

// appVersion is de versie van de app. De release-build zet hem op de tag
// (-ldflags "-X main.appVersion=…"); anders geldt die uit build/config.yml.
var appVersion = "0.1.0"

// updateSource is waar de releases staan, als host/eigenaar/naam. Alleen de release-build zet
// hem (-X main.updateSource=…, de repository op Codeberg, zie release.yml): een eigen build
// zoekt niet naar updates.
var updateSource = ""

// updateKey is de publieke ed25519-sleutel (base64) waarmee SHA256SUMS ondertekend is. De
// release-build zet hem (-X main.updateKey=…); zonder sleutel zoekt de build niet naar updates.
var updateKey = ""

// newUpdateService maakt de UpdateService. Die zoekt alleen in een release-build voor Windows,
// en niet in de servermodus: er is alleen een installer voor Windows.
func newUpdateService(store *settings.Store, quit func()) *services.UpdateService {
	options := services.UpdateOptions{
		Version:  appVersion,
		Settings: store,
		Dir:      updateDir(),
		Launch:   launchInstaller,
		Quit:     quit,
	}

	key, keyErr := base64.StdEncoding.DecodeString(updateKey)
	if source, ok := update.ParseSource(updateSource); ok && keyErr == nil && len(key) == ed25519.PublicKeySize && options.Dir != "" && !serverMode && runtime.GOOS == "windows" {
		options.Client = &update.Client{
			HTTP:      &http.Client{Timeout: 10 * time.Minute},
			Source:    source,
			Arch:      runtime.GOARCH,
			UserAgent: "git-client-mx/" + appVersion,
			PublicKey: key,
			Current:   appVersion,
		}
	}

	return services.NewUpdateService(options)
}

// updateDir is de map voor de installer: in de cache van de gebruiker (%LocalAppData% op Windows,
// niet roamend), niet in het voorspelbare, gedeelde os.TempDir(). Leeg als die map niet bekend is:
// dan zoekt de app niet naar updates.
func updateDir() string {
	cache, err := os.UserCacheDir()
	if err != nil || cache == "" {
		return ""
	}

	return filepath.Join(cache, "git-client-mx", "update")
}

// launchInstaller start de installer los van de app, die meteen daarna sluit. De installer is
// per gebruiker (zonder UAC) en biedt aan het eind aan de app weer te starten.
func launchInstaller(path string) error {
	cmd := exec.CommandContext(context.Background(), path)
	if err := cmd.Start(); err != nil {
		return err
	}

	return cmd.Process.Release()
}
