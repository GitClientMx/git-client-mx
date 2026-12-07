package services

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

func TestPageAddress(t *testing.T) {
	t.Parallel()

	got, err := pageAddress("http://localhost:4300/start", "/login?x=1")
	if err != nil || got != "http://localhost:4300/login?x=1" {
		t.Errorf("pageAddress = %q, %v", got, err)
	}
	for _, page := range []string{"login", "//elders.example", "/a\nb"} {
		if validPage(page) == nil {
			t.Errorf("validPage(%q) = nil, want an error", page)
		}
	}
}

func TestSettleFor(t *testing.T) {
	t.Parallel()

	options := shots{settle: 2 * time.Second, windowSettle: 5 * time.Second}
	for setup, want := range map[*settings.WorktreeSetup]time.Duration{
		{}:                      2 * time.Second,
		{Window: true}:          5 * time.Second,
		{Window: true, Wait: 9}: 9 * time.Second,
		{Wait: 1}:               time.Second,
	} {
		if got := options.settleFor(*setup); got != want {
			t.Errorf("settleFor(%+v) = %v, want %v", *setup, got, want)
		}
	}
	for _, wait := range []int{-1, maxSetupWait + 1} {
		if _, err := validSetup(settings.WorktreeSetup{Wait: wait}); err == nil {
			t.Errorf("validSetup(wait %d) = nil, want an error", wait)
		}
	}
}

type shotSetups struct{ setup settings.WorktreeSetup }

func (s shotSetups) WorktreeSetup(string) (settings.WorktreeSetup, error) { return s.setup, nil }

func (s shotSetups) SetWorktreeSetup(string, settings.WorktreeSetup) error { return nil }

// serverPTY is een "commando" dat een webserver is: op de poort uit de regel "serve <poort>", met de
// map als pagina. "fail" stopt meteen met uitvoer.
type serverPTY struct {
	io.Reader
	server *http.Server
	once   sync.Once
	done   chan struct{}
}

func startServerPTY(dir, command string, _ []string, _, _ int) (PTY, error) {
	port, ok := strings.CutPrefix(command, "serve ")
	if !ok {
		done := make(chan struct{})
		close(done)

		return &serverPTY{Reader: strings.NewReader("\x1b[31mnpm: not found\x1b[0m\r\n"), done: done}, nil
	}
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:"+port)
	if err != nil {
		return nil, err
	}
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, filepath.Base(dir)+r.URL.Path) //nolint:errcheck // Test.
	})}
	go server.Serve(listener) //nolint:errcheck // Stopt bij Kill.

	return &serverPTY{Reader: strings.NewReader(""), server: server, done: make(chan struct{})}, nil
}

func (p *serverPTY) Write(data []byte) (int, error) { return len(data), nil }
func (p *serverPTY) Resize(int, int) error          { return nil }
func (p *serverPTY) PID() int                       { return 1 }
func (p *serverPTY) Started() time.Time             { return time.Time{} }
func (p *serverPTY) Close()                         {}

func (p *serverPTY) Wait() int {
	<-p.done

	return 0
}

func (p *serverPTY) Kill() error {
	p.once.Do(func() {
		if p.server != nil {
			_ = p.server.Close() //nolint:errcheck // Test.
			close(p.done)
		}
	})

	return nil
}

// De "foto" is wat de server zegt: zo is te zien welke map en welke pagina er gefotografeerd is.
func takeText(ctx context.Context, address string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close() //nolint:errcheck // Test.

	return io.ReadAll(response.Body)
}

// Een desktop-app zonder venster op zijn poort: de foto zelf test internal/devtools.
func TestScreenshotsOfAWindowNeedThePortAndAWindow(t *testing.T) {
	t.Parallel()

	e := newWorktreeEnv(t)
	path := e.create("one")
	terminals := NewTerminalService(nil, &fakeNotifier{})
	EnableCommandTerminals(terminals, startServerPTY)
	e.service.terminals = terminals
	EnableScreenshots(e.service, takeText, nil)
	e.service.shots.poll = 10 * time.Millisecond

	GiveSetupsTo(e.service, shotSetups{settings.WorktreeSetup{Run: "fail", Window: true}})
	if _, err := e.service.Screenshots(context.Background(), e.root, path, ""); err == nil {
		t.Fatal("Screenshots without {port} = nil, want an error")
	}

	// Geen adres nodig, en een pad als "login" telt bij een venster niet mee.
	GiveSetupsTo(e.service, shotSetups{settings.WorktreeSetup{Run: "fail {port}", Window: true}})
	got, err := e.service.Screenshots(context.Background(), e.root, path, "login")
	if err != nil {
		t.Fatal(err)
	}
	if after := got.Routes[0].After; after.Image != "" || !strings.Contains(after.Problem, "before a window appeared") || after.Output != "npm: not found" {
		t.Errorf("shot = %+v", after)
	}
}

func TestScreenshotsShootTheMainFolderAndTheWorktree(t *testing.T) {
	t.Parallel()

	e := newWorktreeEnv(t)
	path := e.create("one")
	terminals := NewTerminalService(nil, &fakeNotifier{})
	EnableCommandTerminals(terminals, startServerPTY)
	e.service.terminals = terminals
	GiveSetupsTo(e.service, shotSetups{settings.WorktreeSetup{Run: "serve {port}", URL: "http://127.0.0.1:{port}/"}})

	if _, err := e.service.Screenshots(context.Background(), e.root, path, ""); err == nil {
		t.Fatal("Screenshots without a screenshot function = nil, want an error")
	}
	EnableScreenshots(e.service, takeText, nil)
	e.service.shots.settle, e.service.shots.poll = time.Millisecond, 10*time.Millisecond
	// De hoofdwerkmap gaat een commit verder dan de worktree.
	e.commit("b.txt", "b\n")

	got, err := e.service.Screenshots(context.Background(), e.root, path, "/login")
	if err != nil {
		t.Fatal(err)
	}
	for side, want := range map[Shot]string{got.Routes[0].Before: filepath.Base(e.root) + "/login", got.Routes[0].After: "one/login"} {
		if side.Problem != "" || decode(t, side.Image) != want {
			t.Errorf("shot = %q (%q), want %q", side.Image, side.Problem, want)
		}
	}
	if got.BaseBranch == "" || got.Behind != 1 || len(terminals.List()) != 0 {
		t.Errorf("base %q, behind %d, terminals left: %+v", got.BaseBranch, got.Behind, terminals.List())
	}

	// Een commando dat meteen stopt: geen foto, wel de uitvoer zonder stuurcodes.
	GiveSetupsTo(e.service, shotSetups{settings.WorktreeSetup{Run: "fail {port}", URL: "http://127.0.0.1:{port}/"}})
	got, err = e.service.Screenshots(context.Background(), e.root, path, "")
	if err != nil {
		t.Fatal(err)
	}
	if failed := got.Routes[0].After; failed.Image != "" || failed.Problem == "" || failed.Output != "npm: not found" {
		t.Errorf("failed shot = %+v", failed)
	}

	if _, err := e.service.Screenshots(context.Background(), e.root, e.root, ""); !errors.As(err, new(*Error)) {
		t.Errorf("Screenshots of the main folder = %v, want an error", err)
	}
}
