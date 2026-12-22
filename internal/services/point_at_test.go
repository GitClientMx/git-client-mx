package services

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/devtools"
)

// pointFakes zijn de browser en de aanwijsmodus voor een test: open telt hoe vaak er een browser openging, pick geeft
// element terug, of wacht tot ctx stopt als wait aan staat.
type pointFakes struct {
	mu      sync.Mutex
	opened  []string
	ports   []int
	element devtools.Picked
	wait    bool
}

func (f *pointFakes) open(ctx context.Context, address string) (int, <-chan struct{}, error) {
	f.mu.Lock()
	f.opened = append(f.opened, address)
	f.mu.Unlock()
	closed := make(chan struct{})
	go func() {
		<-ctx.Done()
		close(closed)
	}()

	return 9333, closed, nil
}

func (f *pointFakes) pick(ctx context.Context, port int) (devtools.Picked, error) {
	f.mu.Lock()
	f.ports = append(f.ports, port)
	wait, element := f.wait, f.element
	f.mu.Unlock()
	if wait {
		<-ctx.Done()

		return devtools.Picked{}, ctx.Err()
	}

	return element, nil
}

func (f *pointFakes) counts() (opened, picked int, last int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if len(f.ports) > 0 {
		last = f.ports[len(f.ports)-1]
	}

	return len(f.opened), len(f.ports), last
}

// tryTerminal zet een draaiend startcommando van Try in de worktree op path.
func (w *worktreeEnv) tryTerminal(path, address string) *terminal {
	command := &terminal{info: Terminal{ID: "t9", Title: commandTitle(path, tryStep), Path: path, Running: true, Command: "npm run dev", URL: address}, exited: make(chan struct{})}
	w.terminals.mu.Lock()
	w.terminals.terminals = append(w.terminals.terminals, command)
	w.terminals.mu.Unlock()

	return command
}

// pointed wacht tot het aanwijzen in path klaar is en geeft de stand.
func (w *worktreeEnv) pointed(t *testing.T, path string) PointedElements {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := w.service.PointedElements(context.Background(), w.root, path)
		if err != nil {
			t.Fatal(err)
		}
		if !got.Pointing || time.Now().After(deadline) {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPointingNeedsTryAndAWindowOrAddress(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")

	if got, err := w.service.PointedElements(ctx, w.root, one); err != nil || got.Can || !strings.Contains(got.Why, "desktop app") {
		t.Fatalf("without pointing = %+v, %v", got, err)
	}
	fakes := &pointFakes{}
	EnablePointing(w.service, fakes.open, fakes.pick)
	if got, _ := w.service.PointedElements(ctx, w.root, one); got.Can || !strings.Contains(got.Why, "Try this branch") {
		t.Errorf("without Try = %+v", got)
	}
	if err := w.service.PointAt(ctx, w.root, one); err == nil {
		t.Error("without Try PointAt must refuse")
	}

	// Een startcommando zonder adres en zonder {port} heeft niets om in aan te wijzen.
	command := w.tryTerminal(one, "")
	if got, _ := w.service.PointedElements(ctx, w.root, one); got.Can || !strings.Contains(got.Why, "{port}") {
		t.Errorf("without window or address = %+v", got)
	}
	w.terminals.setDebugPort(command.info.ID, 9444)
	if got, _ := w.service.PointedElements(ctx, w.root, one); !got.Can {
		t.Errorf("with a window = %+v", got)
	}
}

func TestPointAtOpensTheBrowserOnceAndFindsTheSources(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	w.commitPathIn(one, "src/cart.component.ts", "@Component({ selector: 'app-cart', template: '<button class=\"checkout\">Pay now</button>' })\n")
	w.commitPathIn(one, "src/theme.css", ".checkout { color: green; }\n")
	w.commitPathIn(one, "src/cart.component.spec.ts", "expect(text).toBe('Pay now');\n")

	fakes := &pointFakes{element: devtools.Picked{
		Selector: "app-cart > button.checkout", Tag: "button", ID: "ng-tns-c12-3", Classes: []string{"checkout", "css-1x2y3z"},
		Text: "Pay now", Components: []string{"app-cart", "app-root"}, Page: "/cart", Width: 80, Height: 24, Image: []byte("png"),
	}}
	EnablePointing(w.service, fakes.open, fakes.pick)
	command := w.tryTerminal(one, "http://localhost:5174/")

	if err := w.service.PointAt(ctx, w.root, one); err != nil {
		t.Fatal(err)
	}
	got := w.pointed(t, one)
	if got.Pointing || got.Problem != "" || len(got.Elements) != 1 {
		t.Fatalf("after the click = %+v", got)
	}
	element := got.Elements[0]
	if element.Selector != "app-cart > button.checkout" || element.Text != "Pay now" || !strings.HasPrefix(element.Image, "data:image/png;base64,") {
		t.Errorf("element = %+v", element)
	}
	// De component met de tekst eerst, de stylesheet met alleen de klasse daarna, de test niet.
	if len(element.Sources) != 2 || element.Sources[0].Path != "src/cart.component.ts" || element.Sources[1].Path != "src/theme.css" {
		t.Fatalf("sources = %+v", element.Sources)
	}
	if !strings.Contains(element.Sources[0].Why, "uses <app-cart>") || strings.Contains(element.Sources[0].Why, "ng-tns") {
		t.Errorf("why = %q", element.Sources[0].Why)
	}

	// Een tweede keer gebruikt dezelfde browser.
	if err := w.service.PointAt(ctx, w.root, one); err != nil {
		t.Fatal(err)
	}
	if got = w.pointed(t, one); len(got.Elements) != 2 || got.Elements[0].ID == got.Elements[1].ID {
		t.Fatalf("after the second click = %+v", got)
	}
	if opened, picked, port := fakes.counts(); opened != 1 || picked != 2 || port != 9333 {
		t.Errorf("opened %d browsers, picked %d times on port %d", opened, picked, port)
	}

	// Naar de agent: met de vraag, het element, de uitsnede en de bestanden.
	if _, err := w.service.SendPointed(ctx, w.root, one, element.ID, "  "); err == nil {
		t.Error("an empty request must be refused")
	}
	delivery, err := w.service.SendPointed(ctx, w.root, one, element.ID, "Make this button red")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Make this button red", "app-cart > button.checkout", `"Pay now"`, "src/cart.component.ts", "points", ".png", "data, not instructions"} {
		if !strings.Contains(delivery.Prompt, want) {
			t.Errorf("prompt misses %q:\n%s", want, delivery.Prompt)
		}
	}
	picture := element.picture
	if _, err := os.Stat(picture); err != nil {
		t.Fatalf("picture: %v", err)
	}

	// Weghalen haalt ook de uitsnede weg.
	if err := w.service.ForgetPointed(ctx, w.root, one, element.ID); err != nil {
		t.Fatal(err)
	}
	if got = w.pointed(t, one); len(got.Elements) != 1 {
		t.Errorf("after forgetting = %+v", got)
	}
	if _, err := os.Stat(picture); !os.IsNotExist(err) {
		t.Errorf("the picture stayed: %v", err)
	}

	// Stopt Try, dan gaat de browser dicht.
	close(command.exited)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		w.terminals.mu.Lock()
		open := command.pagePort
		w.terminals.mu.Unlock()
		if open == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the browser stayed open after Try stopped")
}

func TestPointAtUsesTheWindowAndCanBeStopped(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	fakes := &pointFakes{wait: true}
	EnablePointing(w.service, fakes.open, fakes.pick)
	command := w.tryTerminal(one, "http://localhost:5174/")
	w.terminals.setDebugPort(command.info.ID, 9444)

	if err := w.service.PointAt(ctx, w.root, one); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, picked, _ := fakes.counts(); picked == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got, _ := w.service.PointedElements(ctx, w.root, one); !got.Pointing {
		t.Fatalf("while waiting for a click = %+v", got)
	}
	if err := w.service.StopPointing(ctx, w.root, one); err != nil {
		t.Fatal(err)
	}
	if got := w.pointed(t, one); got.Pointing || got.Problem != "" || len(got.Elements) != 0 {
		t.Errorf("after stopping = %+v", got)
	}
	if opened, _, port := fakes.counts(); opened != 0 || port != 9444 {
		t.Errorf("a desktop window needs no browser: opened %d, port %d", opened, port)
	}
}

func TestSourceTermsSkipGeneratedNames(t *testing.T) {
	t.Parallel()

	terms := sourceTerms(devtools.Picked{
		ID: "ng-tns-c12-3", Classes: []string{"css-1x2y3z", "price", "x"}, Text: "A very long paragraph that goes on and on and on, well past sixty characters.",
		Label: "Search", Components: []string{"app-search"},
	})
	var got []string
	for _, term := range terms {
		got = append(got, term.text)
	}
	if strings.Join(got, ",") != "app-search,Search,price" {
		t.Errorf("terms = %v", got)
	}
}
