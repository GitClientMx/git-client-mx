package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// screenshotTimeout is hoe lang de browser over een pagina mag doen.
const screenshotTimeout = time.Minute

// Screenshot maakt een PNG van de pagina op url met een onzichtbare Edge of Chrome. Elke keer met een
// leeg profiel: zonder cookies of aanmeldingen van de gebruiker.
func Screenshot(ctx context.Context, url string) ([]byte, error) {
	browser, err := findBrowser()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "git-client-mx-shot-")
	if err != nil {
		return nil, err
	}
	// De browser houdt zijn profiel soms nog even vast; wat blijft, ruimt Windows met Temp op.
	defer os.RemoveAll(dir) //nolint:errcheck // Zie hierboven.

	ctx, cancel := context.WithTimeout(ctx, screenshotTimeout)
	defer cancel()

	file := filepath.Join(dir, "page.png")
	command := exec.CommandContext(ctx, browser, //nolint:gosec // Een gevonden browser, zonder shell.
		"--headless=new", "--disable-gpu", "--hide-scrollbars", "--no-first-run", "--disable-extensions",
		"--user-data-dir="+filepath.Join(dir, "profile"),
		"--window-size=1280,800", "--force-device-scale-factor=1",
		// Laat de scripts van de pagina eerst hun werk doen.
		"--virtual-time-budget=10000",
		"--screenshot="+file, url)
	command.WaitDelay = 5 * time.Second
	if err := command.Run(); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(browser), err)
	}

	image, err := os.ReadFile(file) //nolint:gosec // Net door de browser geschreven, in een eigen map.
	if err != nil {
		return nil, fmt.Errorf("%s wrote no image", filepath.Base(browser))
	}

	return image, nil
}

// findBrowser zoekt Edge of Chrome (op Linux ook Chromium).
func findBrowser() (string, error) {
	if runtime.GOOS == "windows" {
		for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
			for _, name := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
				if base == "" {
					continue
				}
				path := filepath.Join(base, name)
				if info, err := os.Stat(path); err == nil && !info.IsDir() {
					return path, nil
				}
			}
		}
	} else {
		for _, name := range []string{"google-chrome", "chromium", "chromium-browser", "microsoft-edge"} {
			if path, err := exec.LookPath(name); err == nil {
				return path, nil
			}
		}
	}

	return "", errors.New("no Edge or Chrome found on this computer")
}
