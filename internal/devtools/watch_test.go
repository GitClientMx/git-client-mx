package devtools

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func params(t *testing.T, value map[string]any) json.RawMessage {
	t.Helper()

	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func TestEventOfReadsConsoleExceptionsAndFailedRequests(t *testing.T) {
	t.Parallel()

	requests := map[string]string{}
	frames := map[string]any{"callFrames": []any{map[string]any{"url": "http://localhost:5174/src/cart.ts", "lineNumber": 11}}}

	cases := []struct {
		name, method string
		params       map[string]any
		want         Event
		ok           bool
	}{
		{"console.error", "Runtime.consoleAPICalled", map[string]any{
			"type": "error", "args": []any{map[string]any{"type": "string", "value": "Cart failed:"}, map[string]any{"type": "number", "value": 3, "description": "3"}},
			"stackTrace": frames,
		}, Event{Kind: Console, Message: "Cart failed: 3", Where: "http://localhost:5174/src/cart.ts:12"}, true},
		{"console.log", "Runtime.consoleAPICalled", map[string]any{"type": "log", "args": []any{}}, Event{}, false},
		{"exception", "Runtime.exceptionThrown", map[string]any{"exceptionDetails": map[string]any{
			"text": "Uncaught", "exception": map[string]any{"type": "object", "description": "TypeError: x is undefined\n    at total (cart.ts:12)"},
			"stackTrace": frames,
		}}, Event{Kind: Console, Message: "Uncaught TypeError: x is undefined", Where: "http://localhost:5174/src/cart.ts:12"}, true},
		{"browser error", "Log.entryAdded", map[string]any{"entry": map[string]any{"level": "error", "source": "security", "text": "Refused to load the script", "url": "http://localhost:5174/"}},
			Event{Kind: Console, Message: "Refused to load the script", Where: "http://localhost:5174/"}, true},
		{"network in the log", "Log.entryAdded", map[string]any{"entry": map[string]any{"level": "error", "source": "network", "text": "Failed to load resource"}}, Event{}, false},
		{"request", "Network.requestWillBeSent", map[string]any{"requestId": "7", "request": map[string]any{"method": "POST", "url": "http://localhost:5174/api/cart"}}, Event{}, false},
		{"server error", "Network.responseReceived", map[string]any{"requestId": "7", "response": map[string]any{"url": "http://localhost:5174/api/cart", "status": 500, "statusText": "Internal Server Error"}},
			Event{Kind: Network, Message: "POST http://localhost:5174/api/cart → 500 Internal Server Error", Where: "http://localhost:5174/api/cart"}, true},
		{"fine response", "Network.responseReceived", map[string]any{"requestId": "8", "response": map[string]any{"url": "http://localhost:5174/", "status": 200}}, Event{}, false},
		{"request 2", "Network.requestWillBeSent", map[string]any{"requestId": "9", "request": map[string]any{"method": "GET", "url": "http://localhost:5174/lib/money.ts"}}, Event{}, false},
		{"failed", "Network.loadingFailed", map[string]any{"requestId": "9", "errorText": "net::ERR_CONNECTION_REFUSED"},
			Event{Kind: Network, Message: "GET http://localhost:5174/lib/money.ts → net::ERR_CONNECTION_REFUSED", Where: "http://localhost:5174/lib/money.ts"}, true},
		{"canceled", "Network.loadingFailed", map[string]any{"requestId": "10", "errorText": "net::ERR_ABORTED", "canceled": true}, Event{}, false},
	}
	for _, c := range cases {
		got, ok := eventOf(c.method, params(t, c.params), requests)
		if ok != c.ok || got != c.want {
			t.Errorf("%s: eventOf = %+v, %v; want %+v, %v", c.name, got, ok, c.want, c.ok)
		}
	}
	if _, left := requests["9"]; left {
		t.Error("a failed request must be forgotten")
	}
}

// fakeWatchedPage is een pagina die, zodra de meldingen aanstaan, één fout in de console meldt.
func fakeWatchedPage(t *testing.T, url string) (int, *[]string, *sync.Mutex) {
	t.Helper()

	var mu sync.Mutex
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json/list" {
			if _, err := w.Write([]byte(`[{"type":"page","url":"` + url + `","webSocketDebuggerUrl":"ws://x/page"}]`)); err != nil {
				t.Log(err)
			}

			return
		}
		connection, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() {
			if err := connection.CloseNow(); err != nil {
				t.Log(err)
			}
		}()
		for {
			var call struct {
				ID     int    `json:"id"`
				Method string `json:"method"`
			}
			if wsjson.Read(r.Context(), connection, &call) != nil {
				return
			}
			mu.Lock()
			calls = append(calls, call.Method)
			mu.Unlock()
			if err := wsjson.Write(r.Context(), connection, map[string]any{"id": call.ID, "result": map[string]any{}}); err != nil {
				return
			}
			if call.Method == "Network.enable" {
				event := map[string]any{"method": "Runtime.consoleAPICalled", "params": map[string]any{"type": "error", "args": []any{map[string]any{"type": "string", "value": "boom"}}}}
				if err := wsjson.Write(r.Context(), connection, event); err != nil {
					return
				}
			}
		}
	}))
	t.Cleanup(server.Close)

	return server.Listener.Addr().(*net.TCPAddr).Port, &calls, &mu
}

func TestWatchReportsErrorsOfTheWindow(t *testing.T) {
	t.Parallel()

	port, _, _ := fakeWatchedPage(t, "http://wails.localhost/")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	got := make(chan Event, 1)
	go Watch(ctx, port, func(e Event) {
		select {
		case got <- e:
		default:
		}
	})

	select {
	case e := <-got:
		if e.Kind != Console || e.Message != "boom" {
			t.Errorf("event = %+v", e)
		}
	case <-ctx.Done():
		t.Fatal("no event from the window")
	}
}

func TestWatchBlankOpensOnlyALocalAddress(t *testing.T) {
	t.Parallel()

	port, calls, mu := fakeWatchedPage(t, "about:blank")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for _, address := range []string{"https://shop.example/", "file:///C:/secret.txt", "javascript:alert(1)"} {
		if err := WatchBlank(ctx, port, address, func(Event) {}); err == nil {
			t.Errorf("WatchBlank(%s) must refuse", address)
		}
	}

	got := make(chan Event, 1)
	done := make(chan error, 1)
	go func() {
		done <- WatchBlank(ctx, port, "http://localhost:5174/cart", func(e Event) {
			select {
			case got <- e:
			default:
			}
		})
	}()
	select {
	case <-got:
	case <-ctx.Done():
		t.Fatal("no event from the page")
	}

	navigated := func() bool {
		mu.Lock()
		defer mu.Unlock()

		return len(*calls) >= 4 && (*calls)[3] == "Page.navigate"
	}
	for !navigated() && ctx.Err() == nil {
		time.Sleep(10 * time.Millisecond)
	}
	if !navigated() {
		t.Error("the page must be opened after the events are on")
	}

	// Stoppen beëindigt het meekijken.
	cancel()
	if err := <-done; err == nil {
		t.Error("WatchBlank ends with the reason it stopped")
	}
}
