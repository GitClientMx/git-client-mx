package services

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"git-client-mx/internal/devtools"
	"git-client-mx/internal/events"
	"git-client-mx/internal/redact"
	"git-client-mx/internal/textutil"
	"git-client-mx/internal/toolchain"
)

// Fouten uit de console en het netwerk van de draaiende app (roadmap 117, stap 2). Een desktopvenster (Electron, Wails)
// met zijn DevTools-poort op {port} volgt de app vanzelf zodra Try this branch het start. Een web-app draait in de browser
// van de gebruiker, waar de app niet bij kan: daar opent WatchAppPage op verzoek het adres van Try in een onzichtbare
// browser met een leeg profiel, en volgt die. Er draait geen code in de pagina; alleen de meldingen gaan aan.

// PageWatcher opent address in een onzichtbare browser en geeft de fouten aan report tot ctx stopt (desktop.WatchPage).
type PageWatcher func(ctx context.Context, address string, report func(devtools.Event)) error

// EnablePageWatch laat WatchAppPage een web-app volgen met watch.
func EnablePageWatch(s *WorktreeService, watch PageWatcher) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.watchPage = watch
}

// appErrorAnnounce is de rust tussen een fout en de melding app-error:changed: een pagina die vastloopt geeft er vaak tien
// tegelijk.
const appErrorAnnounce = 300 * time.Millisecond

// WatchAppPage opent het adres van het startcommando van de worktree op path in een onzichtbare browser en volgt zijn
// console en netwerk, tot het startcommando stopt of Clear list. Volgt de app al mee, dan gebeurt er niets.
func (s *WorktreeService) WatchAppPage(ctx context.Context, root, path string) error {
	wt, err := s.find(ctx, root, path)
	if err != nil {
		return err
	}
	s.mu.Lock()
	watch := s.watchPage
	s.mu.Unlock()
	if watch == nil || s.terminals == nil {
		return &Error{Code: CodeUnsupported, Detail: "watching a page is only possible in the desktop app"}
	}
	info, _, ok := s.terminals.commandOutput(wt.Path)
	if !ok || !info.Running {
		return invalidArgument("start the app with Try this branch first")
	}
	if !webAddress(info.URL) {
		return invalidArgument("the run command has no address on this computer; set the address under Setup and run commands")
	}
	address := info.URL
	s.terminals.watchBrowser(info.ID, func(ctx context.Context, report func(devtools.Event)) error {
		return watch(ctx, address, report)
	})

	return nil
}

// webAddress is of address een pagina op deze computer is die een browser kan openen.
func webAddress(address string) bool {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := strings.ToLower(u.Hostname())

	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".test")
}

// watchBrowser laat watch meekijken met de pagina of het venster van de terminal id, tot die stopt. Kijkt er al iemand
// mee, dan gebeurt er niets.
func (s *TerminalService) watchBrowser(id string, watch func(ctx context.Context, report func(devtools.Event)) error) {
	s.mu.Lock()
	t := s.find(id)
	if t == nil || t.watched {
		s.mu.Unlock()

		return
	}
	t.watched, t.watchProblem = true, ""
	path := t.info.Path
	s.mu.Unlock()
	s.announceAppErrors(path)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-t.exited
		cancel()
	}()
	go func() {
		defer cancel()
		err := watch(ctx, func(event devtools.Event) { s.browserError(t, event) })

		s.mu.Lock()
		t.watched = false
		if err != nil && !errors.Is(err, context.Canceled) && ctx.Err() == nil {
			t.watchProblem = redact.Secrets(err.Error())
		}
		s.mu.Unlock()
		s.announceAppErrors(path)
	}()
}

// browserError bewaart event bij t en meldt het, kort na de laatste van een reeks.
func (s *TerminalService) browserError(t *terminal, event devtools.Event) {
	e := browserAppError(event)

	s.mu.Lock()
	found := false
	for i := range t.browser {
		if t.browser[i].ID == e.ID {
			t.browser[i].Count++
			found = true

			break
		}
	}
	if !found && len(t.browser) < maxAppErrors {
		t.browser = append(t.browser, e)
	}
	announce := !t.announcing
	t.announcing = true
	path := t.info.Path
	s.mu.Unlock()

	if announce {
		time.AfterFunc(appErrorAnnounce, func() {
			s.mu.Lock()
			t.announcing = false
			s.mu.Unlock()
			s.announceAppErrors(path)
		})
	}
}

func (s *TerminalService) announceAppErrors(path string) {
	events.AppErrorChangedEvent.Emit(s.notifier, events.WorktreePath(path))
}

// browserAppError maakt van een melding uit de pagina een AppError, zonder geheimen. Een adres op deze computer wordt een
// pad, zoals /src/cart.ts:12: dat vindt de agent terug in de code.
func browserAppError(event devtools.Event) AppError {
	kind := AppErrorConsole
	if event.Kind == devtools.Network {
		kind = AppErrorNetwork
	}
	e := AppError{
		Kind: kind, Count: 1, Frames: []toolchain.Frame{},
		Message: redact.Secrets(textutil.Clip(withoutLocalServer(event.Message), maxAppErrorText)),
		Where:   redact.Secrets(withoutLocalServer(event.Where)),
	}
	e.ID = appErrorID(e)

	return e
}

var (
	// localServer is het begin van een adres op deze computer, zoals http://localhost:5174 of http://wails.localhost.
	localServer = regexp.MustCompile(`(?i)\b(?:https?|wails)://(?:localhost|127\.0\.0\.1|\[::1\]|[a-z0-9.-]+\.localhost|[a-z0-9.-]+\.test)(?::\d+)?`)
	// addressQuery is de vraag achter een pad, zoals ?v=3f2a of ?t=1712: per keer anders, en soms met een sleutel.
	addressQuery = regexp.MustCompile(`(/[^\s?"')]*)\?[^\s"')]*`)
)

// withoutLocalServer haalt het begin van een lokaal adres weg uit text, en de vraag achter een pad.
func withoutLocalServer(text string) string {
	return addressQuery.ReplaceAllString(localServer.ReplaceAllString(text, ""), "$1")
}
