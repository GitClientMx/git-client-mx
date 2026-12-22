package services

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"git-client-mx/internal/devtools"
	"git-client-mx/internal/settings"
)

// Worktree klaarzetten (97) en Probeer deze branch (96): per repository bestanden die een nieuwe
// agent-worktree uit de hoofdwerkmap meekrijgt, en een setup- en startcommando dat in een terminal
// van de app draait. Alles komt uit de instellingen van de app en niet uit de repository: een
// repository die je kloont, kan zo niet bepalen wat er op je machine draait of gekopieerd wordt.

const (
	// maxSetupFiles is hoeveel bestanden er per repository gekopieerd kunnen worden.
	maxSetupFiles = 20
	// maxSetupFileBytes is hoe groot zo'n bestand mag zijn; het is voor instellingen zoals .env, niet
	// voor mappen als node_modules.
	maxSetupFileBytes = 5 << 20
	// portPlaceholder in het startcommando en het adres wordt de poort van de worktree.
	portPlaceholder = "{port}"
	// De poorten van worktrees liggen in firstPort tot firstPort+portCount.
	firstPort = 4300
	portCount = 500
	// maxSetupWait is de langste wachttijd in seconden voor een schermafbeelding.
	maxSetupWait = 120
)

// WorktreeSetups bewaart per repository hoe een worktree klaargezet en geprobeerd wordt; in de
// desktop-app de instellingen.
type WorktreeSetups interface {
	WorktreeSetup(repository string) (settings.WorktreeSetup, error)
	SetWorktreeSetup(repository string, setup settings.WorktreeSetup) error
}

// GiveSetupsTo geeft worktrees de plek voor die instellingen. Een functie en geen methode: Wails
// maakt van elke methode van een service een binding.
func GiveSetupsTo(worktrees *WorktreeService, setups WorktreeSetups) {
	worktrees.mu.Lock()
	defer worktrees.mu.Unlock()

	worktrees.setups = setups
}

const (
	// setupStep is de naam van het setupcommando in zijn terminal en in meldingen.
	setupStep = "set up"
	// tryStep is de naam van het startcommando (Try) in zijn terminal.
	tryStep = "try"
	// setupLimit is hoe lang het starten van een agent hoogstens op het setupcommando wacht.
	setupLimit = 15 * time.Minute
)

// Setup is hoe een worktree van de repository in root klaargezet en geprobeerd wordt.
func (s *WorktreeService) Setup(ctx context.Context, root string) (settings.WorktreeSetup, error) {
	_, _, setup, err := s.setupOf(ctx, root)

	return setup, err
}

// SetSetup bewaart die instellingen voor de repository in root.
func (s *WorktreeService) SetSetup(ctx context.Context, root string, setup settings.WorktreeSetup) error {
	store, main, _, err := s.setupOf(ctx, root)
	if err != nil {
		return err
	}
	if store == nil {
		return &Error{Code: CodeUnsupported, Detail: "setup commands are only possible in the desktop app"}
	}
	clean, err := validSetup(setup)
	if err != nil {
		return err
	}
	if err := store.SetWorktreeSetup(main, clean); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}

// SetupFile is het bestand waar die instellingen staan, onversleuteld; de dialoog met testgegevens
// noemt het. Leeg als dat er niet is.
func (s *WorktreeService) SetupFile() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	if store, ok := s.setups.(interface{ Path() string }); ok {
		return store.Path()
	}

	return ""
}

// Prepare draait het setupcommando in de worktree op path, in een terminal van de app, nadat de
// gekozen bestanden erin staan.
func (s *WorktreeService) Prepare(ctx context.Context, root, path string) (Terminal, error) {
	return s.runInWorktree(ctx, root, path, setupStep, func(setup settings.WorktreeSetup) string { return setup.Command })
}

// prepareNew start het setupcommando in elk van de nieuwe worktrees op paths, tegelijk en elk in een eigen terminal, als de
// repository er een heeft. Het wacht niet: dat doet het starten van de agent (waitForSetup). Lukt het niet, dan werkt de
// worktree toch, en kan de gebruiker of de agent het zelf doen.
func (s *WorktreeService) prepareNew(ctx context.Context, root string, paths []string) {
	if s.terminals == nil || !s.terminals.runsCommands() {
		return
	}
	_, _, setup, err := s.setupOf(ctx, root)
	if err != nil || setup.Command == "" {
		return
	}
	for _, path := range paths {
		if _, err := s.Prepare(ctx, root, path); err != nil {
			slog.Warn("worktree setup", "path", path, "error", err)
		}
	}
}

// WaitForSetup wacht tot het setupcommando in de worktree op path klaar is, als het loopt. De frontend wacht hiermee voor hij
// een nieuwe agent start, zonder de rest van de weergave zo lang bezet te houden.
func (s *WorktreeService) WaitForSetup(ctx context.Context, root, path string) error {
	wt, err := s.find(ctx, root, path)
	if err != nil {
		return err
	}
	_, err = s.waitForSetup(ctx, wt.Path)

	return err
}

// waitForSetup is WaitForSetup voor een gevonden worktree, en zegt of er gewacht is. Een agent die begint terwijl npm ci nog
// loopt, ziet halve packages en gaat zelf installeren. Duurt het langer dan setupLimit, dan begint de agent toch.
func (s *WorktreeService) waitForSetup(ctx context.Context, path string) (bool, error) {
	if s.terminals == nil {
		return false, nil
	}
	waited, err := s.terminals.waitForCommand(ctx, path, commandTitle(path, setupStep), setupLimit)
	if err != nil {
		return waited, &Error{Code: CodeInternal, Detail: "stopped waiting for the setup command: " + err.Error()}
	}

	return waited, nil
}

// commandTitle is de naam van de terminal waarin what (setupStep of tryStep) in de worktree op path draait.
func commandTitle(path, what string) string {
	return filepath.Base(path) + " · " + what
}

// Try draait het startcommando in de worktree op path, in een terminal van de app. Loopt het daar
// al, dan is het resultaat die terminal.
func (s *WorktreeService) Try(ctx context.Context, root, path string) (Terminal, error) {
	return s.runInWorktree(ctx, root, path, tryStep, func(setup settings.WorktreeSetup) string { return setup.Run })
}

func (s *WorktreeService) runInWorktree(ctx context.Context, root, path, what string, command func(settings.WorktreeSetup) string) (Terminal, error) {
	_, main, setup, err := s.setupOf(ctx, root)
	if err != nil {
		return Terminal{}, err
	}
	wt, err := s.find(ctx, root, path)
	if err != nil {
		return Terminal{}, err
	}
	line := command(setup)
	if line == "" {
		return Terminal{}, invalidArgument("there is no command to " + what + " this repository; add it under Setup and run commands")
	}
	if s.terminals == nil {
		return Terminal{}, &Error{Code: CodeUnsupported, Detail: "terminals are only possible in the desktop app"}
	}

	title := commandTitle(wt.Path, what)
	if running, ok := s.terminals.runningCommand(wt.Path, title); ok {
		return running, nil
	}
	if !samePath(wt.Path, main) {
		if err := copySetupFiles(main, wt.Path, setup.Files); err != nil {
			return Terminal{}, &Error{Code: CodeInternal, Detail: err.Error()}
		}
	}

	line, url, port := fillPlaceholders(ctx, wt.Path, line, setup.URL)
	if what != tryStep {
		url = ""
	}

	terminal, err := s.terminals.startCommand(wt.Path, title, line, url, composeEnv(main, wt.Path, line))
	// Een desktopvenster zet zijn DevTools-poort op {port} (zie WorktreeSetup.Window): dan kijkt de app mee (117).
	if err == nil && what == tryStep && setup.Window && port > 0 {
		s.terminals.setDebugPort(terminal.ID, port)
		s.terminals.watchBrowser(terminal.ID, func(ctx context.Context, report func(devtools.Event)) error {
			devtools.Watch(ctx, port, report)

			return nil
		})
	}

	return terminal, err
}

// fillPlaceholders zet de poort en de projectnaam van de worktree op dir in het commando en het
// adres. Een poort wordt alleen gezocht als er om gevraagd is; port is 0 zonder.
func fillPlaceholders(ctx context.Context, dir, line, url string) (filled, address string, port int) {
	values := []string{projectPlaceholder, composeProject(dir)}
	if strings.Contains(line, portPlaceholder) || strings.Contains(url, portPlaceholder) {
		port = freePort(ctx, dir)
		values = append(values, portPlaceholder, strconv.Itoa(port))
	}
	replacer := strings.NewReplacer(values...)

	return replacer.Replace(line), replacer.Replace(url), port
}

// copyIntoNew zet de gekozen bestanden in een nieuwe worktree. Een fout is hier niet fataal: de
// worktree werkt, en Prepare en Try proberen het opnieuw en melden hem dan.
func (s *WorktreeService) copyIntoNew(main, path string) {
	s.mu.Lock()
	store := s.setups
	s.mu.Unlock()
	if store == nil {
		return
	}
	setup, err := store.WorktreeSetup(main)
	if err != nil {
		return
	}
	_ = copySetupFiles(main, path, setup.Files) //nolint:errcheck // Zie hierboven.
}

func (s *WorktreeService) setupOf(ctx context.Context, root string) (WorktreeSetups, string, settings.WorktreeSetup, error) {
	none := settings.WorktreeSetup{Files: []string{}}
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return nil, "", none, err
	}

	s.mu.Lock()
	store := s.setups
	s.mu.Unlock()
	if store == nil {
		return nil, main, none, nil
	}
	setup, err := store.WorktreeSetup(main)
	if err != nil {
		return nil, "", none, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if setup.Files == nil {
		setup.Files = []string{}
	}

	return store, main, setup, nil
}

// validSetup controleert setup en haalt witruimte en lege bestandsregels weg.
func validSetup(setup settings.WorktreeSetup) (settings.WorktreeSetup, error) {
	clean := settings.WorktreeSetup{
		Command: strings.TrimSpace(setup.Command),
		Run:     strings.TrimSpace(setup.Run),
		URL:     strings.TrimSpace(setup.URL),
		Window:  setup.Window,
		Wait:    setup.Wait,
		Files:   []string{},
	}
	if clean.Wait < 0 || clean.Wait > maxSetupWait {
		return clean, invalidArgument(fmt.Sprintf("the wait before a screenshot must be 0 to %d seconds", maxSetupWait))
	}
	for _, line := range []string{clean.Command, clean.Run, clean.URL} {
		if len(line) > MaxTestCommand || strings.ContainsFunc(line, unicode.IsControl) {
			return clean, invalidArgument(fmt.Sprintf("a command or address must be one line of at most %d characters", MaxTestCommand))
		}
	}
	if clean.URL != "" && !strings.HasPrefix(clean.URL, "http://") && !strings.HasPrefix(clean.URL, "https://") {
		return clean, invalidArgument("the address must start with http:// or https://")
	}
	for _, file := range setup.Files {
		file = strings.TrimSpace(filepath.ToSlash(file))
		if file == "" {
			continue
		}
		first, _, _ := strings.Cut(file, "/")
		if !filepath.IsLocal(filepath.FromSlash(file)) || strings.EqualFold(first, ".git") || strings.ContainsFunc(file, unicode.IsControl) {
			return clean, invalidArgument("not a file inside the repository: " + file)
		}
		clean.Files = append(clean.Files, file)
	}
	if len(clean.Files) > maxSetupFiles {
		return clean, invalidArgument(fmt.Sprintf("at most %d files can be copied", maxSetupFiles))
	}
	routes, err := validRoutes(setup.Routes)
	if err != nil {
		return clean, err
	}
	clean.Routes = routes

	return clean, nil
}

// copySetupFiles kopieert files uit main naar target. Wat daar al staat, blijft. Elk bestand wordt
// geprobeerd; de fout noemt wat niet lukte. os.Root houdt een symlink die naar buiten wijst tegen,
// aan beide kanten: de agent kan in zijn worktree van een map een link gemaakt hebben.
func copySetupFiles(main, target string, files []string) error {
	if len(files) == 0 {
		return nil
	}
	from, err := os.OpenRoot(main)
	if err != nil {
		return err
	}
	defer from.Close() //nolint:errcheck // Alleen gelezen.
	to, err := os.OpenRoot(target)
	if err != nil {
		return err
	}
	defer to.Close() //nolint:errcheck // De bestanden zijn zelf al gesloten.

	var failed []error
	for _, file := range files {
		if err := copySetupFile(from, to, filepath.FromSlash(file)); err != nil {
			failed = append(failed, fmt.Errorf("could not copy %s: %w", file, err))
		}
	}

	return errors.Join(failed...)
}

func copySetupFile(from, to *os.Root, file string) error {
	if _, err := to.Lstat(file); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	info, err := from.Stat(file)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSetupFileBytes {
		return fmt.Errorf("not a file of at most %d MB", maxSetupFileBytes>>20)
	}
	in, err := from.Open(file)
	if err != nil {
		return err
	}
	defer in.Close() //nolint:errcheck // Alleen gelezen.

	if dir := filepath.Dir(file); dir != "." {
		if err := to.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	out, err := to.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)

	return errors.Join(err, out.Close())
}

// freePort is een vrije poort voor de worktree op path: steeds dezelfde zolang die vrij is, zodat
// een tabblad in de browser blijft werken.
func freePort(ctx context.Context, path string) int {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(pathKey(path))) //nolint:errcheck // Een hash geeft geen fout.
	start := int(hash.Sum32() % portCount)

	for i := range portCount {
		port := firstPort + (start+i)%portCount
		listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:"+strconv.Itoa(port))
		if err == nil {
			_ = listener.Close() //nolint:errcheck // Alleen geprobeerd.

			return port
		}
	}

	return firstPort + start
}
