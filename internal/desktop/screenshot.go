package desktop

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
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
	dir, remove, err := tempProfile()
	if err != nil {
		return nil, err
	}
	defer remove()

	ctx, cancel := context.WithTimeout(ctx, screenshotTimeout)
	defer cancel()

	file := filepath.Join(dir, "page.png")
	command := headless(ctx, browser, filepath.Join(dir, "profile"),
		"--window-size=1280,800", "--force-device-scale-factor=1",
		// Laat de scripts van de pagina eerst hun werk doen.
		"--virtual-time-budget=10000",
		"--screenshot="+file, url)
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
	var image []byte
	err := withBlankBrowser(ctx, func(ctx context.Context, port int) error {
		var err error
		image, err = devtools.DriveBlank(ctx, port, plan)

		return err
	})

	return image, err
}

// WatchPage opent address in een onzichtbare Edge of Chrome met een leeg profiel en geeft de fouten uit de console en
// het netwerk aan report, tot ctx stopt (117). Alleen een adres op deze computer.
func WatchPage(ctx context.Context, address string, report func(devtools.Event)) error {
	return withBlankBrowser(ctx, func(ctx context.Context, port int) error {
		return devtools.WatchBlank(ctx, port, address, report)
	})
}

// OpenPage opent address in een zichtbare Edge of Chrome met een leeg profiel en een DevTools-poort die hij zelf kiest, om
// er een element in aan te wijzen (118). Het geeft de poort en een kanaal dat sluit als de browser stopt: als de gebruiker
// het venster sluit, of als ctx stopt. Alleen een web-adres op deze computer.
func OpenPage(ctx context.Context, address string) (int, <-chan struct{}, error) {
	if !strings.HasPrefix(address, "http://") && !strings.HasPrefix(address, "https://") {
		return 0, nil, fmt.Errorf("only a web address can be opened, not %s", address)
	}
	browser, err := findBrowser()
	if err != nil {
		return 0, nil, err
	}
	dir, remove, err := tempProfile()
	if err != nil {
		return 0, nil, err
	}

	ctx, cancel := context.WithCancel(ctx)
	profile := filepath.Join(dir, "profile")
	args := []string{
		"--no-first-run", "--no-default-browser-check", "--disable-extensions", noImplicitSignin, "--user-data-dir=" + profile,
		"--remote-debugging-port=0", "--new-window", "--window-size=1280,860", address,
	}
	command := browserCommand(ctx, browser, args)
	if err := command.Start(); err != nil {
		cancel()
		remove()

		return 0, nil, fmt.Errorf("%s: %w", filepath.Base(browser), err)
	}
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		defer remove()
		defer cancel()
		// Gesloten door de gebruiker of door ctx: allebei gewoon.
		if err := command.Wait(); err != nil {
			slog.Debug("page browser stopped", "error", err)
		}
	}()

	port, err := debugPort(ctx, profile)
	if err != nil {
		cancel()

		return 0, nil, fmt.Errorf("%s: %w", filepath.Base(browser), err)
	}

	return port, closed, nil
}

// withBlankBrowser start een onzichtbare browser met een lege pagina en een DevTools-poort die hij zelf kiest, geeft die
// poort aan use en stopt de browser daarna weer.
func withBlankBrowser(ctx context.Context, use func(ctx context.Context, port int) error) error {
	browser, err := findBrowser()
	if err != nil {
		return err
	}
	dir, remove, err := tempProfile()
	if err != nil {
		return err
	}
	defer remove()

	ctx, cancel := context.WithCancel(ctx)
	profile := filepath.Join(dir, "profile")
	command := headless(ctx, browser, profile, "--window-size=1280,800", "--remote-debugging-port=0", "about:blank")
	if err := command.Start(); err != nil {
		cancel()

		return fmt.Errorf("%s: %w", filepath.Base(browser), err)
	}
	// Eerst stoppen, dan wachten; de map gaat daarna weg.
	defer func() {
		cancel()
		// Zelf gestopt, dus een fout is hier de verwachting.
		if err := command.Wait(); err != nil {
			slog.Debug("headless browser stopped", "error", err)
		}
	}()

	port, err := debugPort(ctx, profile)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(browser), err)
	}

	return use(ctx, port)
}

// debugPort wacht op het bestand waarin de browser zijn gekozen poort schrijft.
func debugPort(ctx context.Context, profile string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, screenshotTimeout)
	defer cancel()

	for {
		if text, err := fs.ReadFile(os.DirFS(profile), "DevToolsActivePort"); err == nil {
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

// noImplicitSignin houdt een leeg profiel leeg: Edge meldt anders het Windows-account er vanzelf in aan en synchroniseert
// het (gezien op 22 dec. 2026, ook met een nieuwe --user-data-dir). Chrome kent de naam niet en negeert hem.
const noImplicitSignin = "--disable-features=msImplicitSignin"

// tempProfile is een lege map voor een browser, met de functie die haar weer weghaalt.
func tempProfile() (string, func(), error) {
	dir, err := os.MkdirTemp("", "git-client-mx-shot-")
	if err != nil {
		return "", nil, err
	}
	// De browser houdt zijn profiel soms nog even vast; wat blijft, ruimt Windows met Temp op.
	return dir, func() { os.RemoveAll(dir) }, nil //nolint:errcheck // Zie hierboven.
}

// headless is een onzichtbare browser met profile als profiel.
func headless(ctx context.Context, browser, profile string, args ...string) *exec.Cmd {
	args = append([]string{
		"--headless=new", "--disable-gpu", "--hide-scrollbars", "--no-first-run", "--disable-extensions", noImplicitSignin,
		"--user-data-dir=" + profile,
	}, args...)

	return browserCommand(ctx, browser, args)
}

// browserCommand start browser met args, zonder shell.
func browserCommand(ctx context.Context, browser string, args []string) *exec.Cmd {
	command := exec.CommandContext(ctx, browser, args...) //nolint:gosec // Een gevonden browser, zonder shell.
	command.WaitDelay = 5 * time.Second

	return command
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
