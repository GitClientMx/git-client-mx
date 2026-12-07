package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"git-client-mx/internal/devtools"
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

// ScreenshotSteps is Screenshot met stappen vooraf: de browser start met een lege pagina en een
// DevTools-poort die hij zelf kiest, en devtools bestuurt hem. Ook hier een leeg profiel.
func ScreenshotSteps(ctx context.Context, plan devtools.Plan) ([]byte, error) {
	browser, err := findBrowser()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "git-client-mx-shot-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // Zie Screenshot.

	ctx, cancel := context.WithCancel(ctx)
	profile := filepath.Join(dir, "profile")
	command := exec.CommandContext(ctx, browser, //nolint:gosec // Een gevonden browser, zonder shell.
		"--headless=new", "--disable-gpu", "--hide-scrollbars", "--no-first-run", "--disable-extensions",
		"--user-data-dir="+profile, "--window-size=1280,800", "--remote-debugging-port=0", "about:blank")
	command.WaitDelay = 5 * time.Second
	if err := command.Start(); err != nil {
		cancel()

		return nil, fmt.Errorf("%s: %w", filepath.Base(browser), err)
	}
	// Eerst stoppen, dan wachten; de map gaat daarna weg.
	defer func() {
		cancel()
		_ = command.Wait() //nolint:errcheck // Zelf gestopt.
	}()

	port, err := debugPort(ctx, filepath.Join(profile, "DevToolsActivePort"))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(browser), err)
	}

	return devtools.DriveBlank(ctx, port, plan)
}

// debugPort wacht op het bestand waarin de browser zijn gekozen poort schrijft.
func debugPort(ctx context.Context, file string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, screenshotTimeout)
	defer cancel()

	for {
		if text, err := os.ReadFile(file); err == nil { //nolint:gosec // In de eigen tijdelijke map.
			line, _, complete := strings.Cut(string(text), "\n")
			if port, err := strconv.Atoi(strings.TrimSpace(line)); complete && err == nil {
				return port, nil
			}
		}
		select {
		case <-ctx.Done():
			return 0, errors.New("the browser did not open its debug port")
		case <-time.After(100 * time.Millisecond):
		}
	}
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
