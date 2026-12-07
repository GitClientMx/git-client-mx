package services

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"git-client-mx/internal/devtools"
	"git-client-mx/internal/settings"
)

// Schermbewijs voor en na (99): het startcommando van de repository draait eerst in de hoofdwerkmap en
// dan in de worktree van de agent, en van elk adres komt een schermafbeelding. Na elkaar en niet
// tegelijk, zodat een commando met een vaste poort ook werkt. Niets komt in de repository.

// ScreenshotFunc maakt een PNG van de pagina op url; in de desktop-app met een onzichtbare Edge of
// Chrome.
type ScreenshotFunc func(ctx context.Context, url string) ([]byte, error)

// DriveFunc is ScreenshotFunc met stappen vooraf; in de desktop-app een onzichtbare Edge of Chrome
// die via zijn DevTools-poort bestuurd wordt.
type DriveFunc func(ctx context.Context, plan devtools.Plan) ([]byte, error)

const (
	// shotReady is hoe lang een server de tijd krijgt om te antwoorden: een eerste build duurt even.
	shotReady = 2 * time.Minute
	// shotWindowReady is dat voor een desktop-app: die wordt vaak eerst gecompileerd.
	shotWindowReady = 5 * time.Minute
	// shotSettle is de rust na het eerste antwoord: een poort die antwoordt, is nog niet altijd klaar.
	shotSettle = 2 * time.Second
	// shotWindowSettle is die rust voor een venster: dat haalt na het verschijnen pas zijn gegevens op.
	shotWindowSettle = 5 * time.Second
	shotPoll         = 500 * time.Millisecond
	// shotOutput is hoeveel van het eind van de uitvoer er bij een mislukte kant meekomt.
	shotOutput = 1500
)

// shots is wat Screenshots nodig heeft; take is nil zonder (servermodus).
type shots struct {
	take                ScreenshotFunc
	drive               DriveFunc
	ready, settle, poll time.Duration
	windowReady         time.Duration
	windowSettle        time.Duration
	busy                bool
}

// EnableScreenshots geeft worktrees de manier om een pagina te fotograferen. Een functie en geen
// methode: Wails maakt van elke methode van een service een binding.
func EnableScreenshots(worktrees *WorktreeService, take ScreenshotFunc, drive DriveFunc) {
	worktrees.mu.Lock()
	defer worktrees.mu.Unlock()

	worktrees.shots = shots{take: take, drive: drive, ready: shotReady, windowReady: shotWindowReady, settle: shotSettle, windowSettle: shotWindowSettle, poll: shotPoll}
}

// Shot is een kant van het schermbewijs: de afbeelding als data-URL, of waarom die er niet is, met
// het eind van de uitvoer van het commando.
type Shot struct {
	Image   string `json:"image"`
	Problem string `json:"problem"`
	Output  string `json:"output"`
}

// settleFor is hoe lang er voor de foto gewacht wordt: wat de gebruiker instelde, anders de standaard.
func (o shots) settleFor(setup settings.WorktreeSetup) time.Duration {
	switch {
	case setup.Wait > 0:
		return time.Duration(setup.Wait) * time.Second
	case setup.Window:
		return o.windowSettle
	default:
		return o.settle
	}
}

// RouteShots is het voor en na van één route. Page is leeg voor het adres uit de instellingen; Steps
// is hoeveel stappen eraan voorafgingen (de waarden zelf gaan niet mee).
type RouteShots struct {
	Page   string `json:"page"`
	Steps  int    `json:"steps"`
	Before Shot   `json:"before"`
	After  Shot   `json:"after"`
}

// Shots is het schermbewijs van een worktree. BasePath en BaseBranch zeggen wat "voor" is: de
// hoofdwerkmap zoals die nu is, met wat daar niet gecommit is. Behind is hoeveel commits van daar de
// worktree mist: verschillen kunnen ook daarvandaan komen.
type Shots struct {
	Routes     []RouteShots `json:"routes"`
	BasePath   string       `json:"basePath"`
	BaseBranch string       `json:"baseBranch"`
	Behind     int          `json:"behind"`
}

// Screenshots fotografeert de hoofdwerkmap en de worktree op path, elk met het startcommando van de
// repository. page is een pad op de site, zoals "/login"; leeg zijn de routes uit de instellingen, of
// zonder routes het adres. Bij een desktopvenster (zie settings.WorktreeSetup.Window) telt page niet.
// Alleen hier draaien de stappen van een route: als de gebruiker om de foto's vraagt.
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
	switch {
	case setup.Window && !strings.Contains(setup.Run, portPlaceholder):
		return none, invalidArgument("screenshots of a window need {port} in the run command: the debug port of the app")
	case !setup.Window && (setup.Run == "" || setup.URL == ""):
		return none, invalidArgument("screenshots need a run command and an address; add them under Setup and run commands")
	}
	if setup.Window {
		page = ""
	}
	routes, err := shotRoutes(setup, page)
	if err != nil {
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
		// Lukt het tellen niet, dan blijft alleen de melding weg.
		if _, behind, err := s.workspace.git.Divergence(ctx, root, worktrees[0].Head, wt.Head); err == nil {
			result.Behind = behind
		}
	}

	before := s.shoot(ctx, options, main, main, setup, routes)
	var after []Shot
	if err := copySetupFiles(main, wt.Path, setup.Files); err != nil {
		after = allShots(len(routes), Shot{Problem: err.Error()})
	} else {
		after = s.shoot(ctx, options, main, wt.Path, setup, routes)
	}
	if ctx.Err() != nil {
		return none, &Error{Code: CodeCancelled, Detail: "screenshots were stopped"}
	}
	for i, route := range routes {
		result.Routes = append(result.Routes, RouteShots{Page: route.Page, Steps: len(route.Steps), Before: before[i], After: after[i]})
	}

	return result, nil
}

// shotRoutes zijn de routes om te fotograferen: de ingevulde pagina zonder stappen, anders die uit de
// instellingen, anders alleen het adres.
func shotRoutes(setup settings.WorktreeSetup, page string) ([]settings.ShotRoute, error) {
	if err := validPage(page); err != nil {
		return nil, err
	}
	// Ook wat al bewaard is, wordt gecontroleerd: het bestand kan met de hand veranderd zijn.
	routes, err := validRoutes(setup.Routes)
	if err != nil {
		return nil, err
	}
	if page != "" || len(routes) == 0 {
		return []settings.ShotRoute{{Page: page}}, nil
	}

	return routes, nil
}

// allShots is n keer dezelfde kant: wat misging, geldt voor elke route.
func allShots(n int, shot Shot) []Shot {
	return slices.Repeat([]Shot{shot}, n)
}

// shoot start het commando in dir, wacht tot het adres antwoordt, fotografeert elke route en stopt het
// weer.
func (s *WorktreeService) shoot(ctx context.Context, options shots, main, dir string, setup settings.WorktreeSetup, routes []settings.ShotRoute) []Shot {
	if setup.Window {
		return s.shootWindow(ctx, options, main, dir, setup, routes)
	}

	line, address := fillPlaceholders(ctx, dir, setup.Run, setup.URL)
	settle := options.settleFor(setup)
	takes := make([]func(context.Context) ([]byte, error), 0, len(routes))
	for _, route := range routes {
		page, err := pageAddress(address, route.Page)
		if err != nil {
			return allShots(len(routes), Shot{Problem: err.Error()})
		}
		takes = append(takes, func(ctx context.Context) ([]byte, error) {
			if len(route.Steps) == 0 {
				return options.take(ctx, page)
			}
			if options.drive == nil {
				return nil, errors.New("steps are only possible in the desktop app")
			}

			return options.drive(ctx, devtools.Plan{Page: page, Steps: devtoolsSteps(route.Steps), Settle: settle})
		})
	}
	// Antwoordt er al iets, dan zou de foto van een andere server zijn.
	if answers(ctx, address) {
		return allShots(len(routes), Shot{Problem: "something already answers at " + address + "; stop it first"})
	}

	return s.shootRunning(ctx, options, dir, line, composeEnv(main, dir, line), shotTarget{
		name:  address,
		up:    func(ctx context.Context) bool { return answers(ctx, address) },
		takes: takes,
		ready: options.ready, settle: settle,
		early: "the run command stopped before the address answered; has Set up worktree been run?",
	})
}

// shootWindow is shoot voor een desktopvenster: {port} in het commando is de DevTools-poort. De routes
// draaien na elkaar in hetzelfde venster; het pad van een route is daar de eerste stap.
func (s *WorktreeService) shootWindow(ctx context.Context, options shots, main, dir string, setup settings.WorktreeSetup, routes []settings.ShotRoute) []Shot {
	port := freePort(ctx, dir)
	line := strings.NewReplacer(portPlaceholder, strconv.Itoa(port), projectPlaceholder, composeProject(dir)).Replace(setup.Run)

	takes := make([]func(context.Context) ([]byte, error), 0, len(routes))
	for _, route := range routes {
		steps := devtoolsSteps(route.Steps)
		if route.Page != "" {
			steps = append([]devtools.Step{{Action: devtools.Goto, Target: route.Page}}, steps...)
		}
		takes = append(takes, func(ctx context.Context) ([]byte, error) {
			if len(steps) == 0 {
				return devtools.Capture(ctx, port)
			}

			return devtools.Drive(ctx, port, devtools.Plan{Steps: steps, Settle: options.settleFor(setup)})
		})
	}

	return s.shootRunning(ctx, options, dir, line, composeEnv(main, dir, line), shotTarget{
		name:  "debug port " + strconv.Itoa(port),
		up:    func(ctx context.Context) bool { return devtools.Ready(ctx, port) },
		takes: takes,
		ready: options.windowReady, settle: options.settleFor(setup),
		early: "the run command stopped before a window appeared; has Set up worktree been run, and is no other copy of the app open?",
	})
}

// shotTarget is waar de foto's van komen: een adres of een venster.
type shotTarget struct {
	name  string
	up    func(ctx context.Context) bool
	takes []func(ctx context.Context) ([]byte, error)
	ready time.Duration
	// settle is de rust tussen "er is iets" en de eerste foto.
	settle time.Duration
	// early is de melding als het commando stopt voor er iets te fotograferen is.
	early string
}

// shootRunning start line in dir, wacht op target, fotografeert en stopt het weer.
func (s *WorktreeService) shootRunning(ctx context.Context, options shots, dir, line string, env []string, target shotTarget) []Shot {
	all := func(shot Shot) []Shot { return allShots(len(target.takes), shot) }
	terminal, err := s.terminals.startCommand(dir, filepath.Base(dir)+" · screenshot", line, "", env)
	if err != nil {
		return all(Shot{Problem: err.Error()})
	}
	defer s.stopCommand(ctx, options, terminal.ID, target.up)

	deadline := time.NewTimer(target.ready)
	defer deadline.Stop()
	for !target.up(ctx) {
		if !s.terminals.commandRunning(terminal.ID) {
			return all(s.failedShot(terminal.ID, target.early))
		}
		select {
		case <-ctx.Done():
			return all(Shot{Problem: "stopped"})
		case <-deadline.C:
			return all(s.failedShot(terminal.ID, "nothing answered at "+target.name+" within "+target.ready.String()))
		case <-time.After(options.poll):
		}
	}
	select {
	case <-ctx.Done():
		return all(Shot{Problem: "stopped"})
	case <-time.After(target.settle):
	}

	taken := make([]Shot, 0, len(target.takes))
	for _, take := range target.takes {
		image, err := take(ctx)
		switch {
		case err != nil:
			taken = append(taken, s.failedShot(terminal.ID, "no screenshot: "+err.Error()))
		case len(image) > maxImageBytes:
			taken = append(taken, Shot{Problem: "the screenshot is too large to show"})
		default:
			taken = append(taken, Shot{Image: "data:image/png;base64," + base64.StdEncoding.EncodeToString(image)})
		}
	}

	return taken
}

func (s *WorktreeService) failedShot(id, problem string) Shot {
	return Shot{Problem: problem, Output: s.terminals.tail(id, shotOutput)}
}

// stopCommand sluit de terminal en wacht even tot up niet meer geldt: bij een vaste poort moet de
// volgende kant erop kunnen, en een app met één instantie moet weg zijn.
func (s *WorktreeService) stopCommand(ctx context.Context, options shots, id string, up func(ctx context.Context) bool) {
	_ = s.terminals.Close(id) //nolint:errcheck // Is hij al weg, dan is er niets te stoppen.

	for range 20 {
		if ctx.Err() != nil || !up(ctx) {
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
