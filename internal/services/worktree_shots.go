package services

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"git-client-mx/internal/settings"
)

// Schermbewijs voor en na (99): het startcommando van de repository draait eerst in de hoofdwerkmap en
// dan in de worktree van de agent, en van elk adres komt een schermafbeelding. Na elkaar en niet
// tegelijk, zodat een commando met een vaste poort ook werkt. Niets komt in de repository.

// ScreenshotFunc maakt een PNG van de pagina op url; in de desktop-app met een onzichtbare Edge of
// Chrome.
type ScreenshotFunc func(ctx context.Context, url string) ([]byte, error)

const (
	// shotReady is hoe lang een server de tijd krijgt om te antwoorden: een eerste build duurt even.
	shotReady = 2 * time.Minute
	// shotSettle is de rust na het eerste antwoord: een poort die antwoordt, is nog niet altijd klaar.
	shotSettle = 2 * time.Second
	shotPoll   = 500 * time.Millisecond
	// shotOutput is hoeveel van het eind van de uitvoer er bij een mislukte kant meekomt.
	shotOutput = 1500
)

// shots is wat Screenshots nodig heeft; take is nil zonder (servermodus).
type shots struct {
	take                ScreenshotFunc
	ready, settle, poll time.Duration
	busy                bool
}

// EnableScreenshots geeft worktrees de manier om een pagina te fotograferen. Een functie en geen
// methode: Wails maakt van elke methode van een service een binding.
func EnableScreenshots(worktrees *WorktreeService, take ScreenshotFunc) {
	worktrees.mu.Lock()
	defer worktrees.mu.Unlock()

	worktrees.shots = shots{take: take, ready: shotReady, settle: shotSettle, poll: shotPoll}
}

// Shot is een kant van het schermbewijs: de afbeelding als data-URL, of waarom die er niet is, met
// het eind van de uitvoer van het commando.
type Shot struct {
	Image   string `json:"image"`
	Problem string `json:"problem"`
	Output  string `json:"output"`
}

// Shots is het schermbewijs van een worktree. BasePath en BaseBranch zeggen wat "voor" is: de
// hoofdwerkmap zoals die nu is, met wat daar niet gecommit is.
type Shots struct {
	Before     Shot   `json:"before"`
	After      Shot   `json:"after"`
	BasePath   string `json:"basePath"`
	BaseBranch string `json:"baseBranch"`
}

// Screenshots fotografeert de hoofdwerkmap en de worktree op path, elk met het startcommando van de
// repository. page is een pad op de site, zoals "/login"; leeg is het adres uit de instellingen.
func (s *WorktreeService) Screenshots(ctx context.Context, root, path, page string) (Shots, error) {
	none := Shots{}
	_, main, setup, err := s.setupOf(ctx, root)
	if err != nil {
		return none, err
	}
	wt, err := s.find(ctx, root, path)
	if err != nil {
		return none, err
	}
	if samePath(wt.Path, main) {
		return none, invalidArgument("this is the main folder; choose the worktree of an agent")
	}
	if setup.Run == "" || setup.URL == "" {
		return none, invalidArgument("screenshots need a run command and an address; add them under Setup and run commands")
	}
	if err := validPage(page); err != nil {
		return none, err
	}

	s.mu.Lock()
	options := s.shots
	if options.take == nil || s.terminals == nil {
		s.mu.Unlock()

		return none, &Error{Code: CodeUnsupported, Detail: "screenshots are only possible in the desktop app"}
	}
	if options.busy {
		s.mu.Unlock()

		return none, &Error{Code: CodeBusy, Detail: "screenshots are already being taken"}
	}
	s.shots.busy = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		s.shots.busy = false
	}()

	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return none, toError(err)
	}
	result := Shots{BasePath: main}
	if len(worktrees) > 0 {
		result.BaseBranch = worktrees[0].Branch
	}

	result.Before = s.shoot(ctx, options, main, setup, page)
	if err := copySetupFiles(main, wt.Path, setup.Files); err != nil {
		result.After = Shot{Problem: err.Error()}
	} else {
		result.After = s.shoot(ctx, options, wt.Path, setup, page)
	}
	if ctx.Err() != nil {
		return none, &Error{Code: CodeCancelled, Detail: "screenshots were stopped"}
	}

	return result, nil
}

// shoot start het commando in dir, wacht tot het adres antwoordt, fotografeert en stopt het weer.
func (s *WorktreeService) shoot(ctx context.Context, options shots, dir string, setup settings.WorktreeSetup, page string) Shot {
	line, address := setup.Run, setup.URL
	if strings.Contains(line, portPlaceholder) || strings.Contains(address, portPlaceholder) {
		port := strconv.Itoa(freePort(ctx, dir))
		line = strings.ReplaceAll(line, portPlaceholder, port)
		address = strings.ReplaceAll(address, portPlaceholder, port)
	}
	address, err := pageAddress(address, page)
	if err != nil {
		return Shot{Problem: err.Error()}
	}
	// Antwoordt er al iets, dan zou de foto van een andere server zijn.
	if answers(ctx, address) {
		return Shot{Problem: "something already answers at " + address + "; stop it first"}
	}

	terminal, err := s.terminals.startCommand(dir, filepath.Base(dir)+" · screenshot", line, address)
	if err != nil {
		return Shot{Problem: err.Error()}
	}
	defer s.stopCommand(ctx, options, terminal.ID, address)

	deadline := time.NewTimer(options.ready)
	defer deadline.Stop()
	for !answers(ctx, address) {
		if !s.terminals.commandRunning(terminal.ID) {
			return s.failedShot(terminal.ID, "the run command stopped before the address answered; has Set up worktree been run?")
		}
		select {
		case <-ctx.Done():
			return Shot{Problem: "stopped"}
		case <-deadline.C:
			return s.failedShot(terminal.ID, "nothing answered at "+address+" within "+options.ready.String())
		case <-time.After(options.poll):
		}
	}
	select {
	case <-ctx.Done():
		return Shot{Problem: "stopped"}
	case <-time.After(options.settle):
	}

	image, err := options.take(ctx, address)
	if err != nil {
		return s.failedShot(terminal.ID, "no screenshot: "+err.Error())
	}
	if len(image) > maxImageBytes {
		return Shot{Problem: "the screenshot is too large to show"}
	}

	return Shot{Image: "data:image/png;base64," + base64.StdEncoding.EncodeToString(image)}
}

func (s *WorktreeService) failedShot(id, problem string) Shot {
	return Shot{Problem: problem, Output: s.terminals.tail(id, shotOutput)}
}

// stopCommand sluit de terminal en wacht even tot het adres stil is: bij een vaste poort moet de
// volgende kant erop kunnen.
func (s *WorktreeService) stopCommand(ctx context.Context, options shots, id, address string) {
	_ = s.terminals.Close(id) //nolint:errcheck // Is hij al weg, dan is er niets te stoppen.

	for range 20 {
		if ctx.Err() != nil || !answers(ctx, address) {
			return
		}
		time.Sleep(options.poll)
	}
}

// answers is of er op address een server antwoordt; een foutpagina van 500 of hoger telt niet, want
// een dev-server geeft die soms terwijl hij nog bouwt.
func answers(ctx context.Context, address string) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return false
	}
	// Zonder proxy: het gaat om een server op deze computer.
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	response, err := client.Do(request)
	if err != nil {
		return false
	}
	_ = response.Body.Close() //nolint:errcheck // Alleen de status telt.

	return response.StatusCode < http.StatusInternalServerError
}

func validPage(page string) error {
	if page == "" {
		return nil
	}
	if len(page) > MaxTestCommand || !strings.HasPrefix(page, "/") || strings.HasPrefix(page, "//") || strings.ContainsFunc(page, unicode.IsControl) {
		return invalidArgument("the page must be a path on the site, such as /login")
	}

	return nil
}

// pageAddress zet het pad page achter de server van address.
func pageAddress(address, page string) (string, error) {
	base, err := url.Parse(address)
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		return "", invalidArgument("not a web address: " + address)
	}
	if page == "" {
		return address, nil
	}
	relative, err := url.Parse(page)
	if err != nil {
		return "", invalidArgument("not a path: " + page)
	}

	return base.ResolveReference(relative).String(), nil
}

// terminalEscapes zijn de stuurcodes van een terminal: CSI, OSC en losse escapes.
var terminalEscapes = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(\x07|\x1b\\\\)|\x1b.|\r")

func (s *TerminalService) commandRunning(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	t := s.find(id)

	return t != nil && t.info.Running
}

// tail is het eind van de uitvoer van terminal id als gewone tekst, hooguit size bytes.
func (s *TerminalService) tail(id string, size int) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	t := s.find(id)
	if t == nil {
		return ""
	}
	text := strings.TrimSpace(terminalEscapes.ReplaceAllString(string(t.backlog), ""))
	if len(text) > size {
		text = strings.ToValidUTF8(text[len(text)-size:], "")
	}

	return text
}
