package devtools

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// fakePage is een pagina op een DevTools-poort die elke opdracht bewaart. Een klik op "#away" begint
// een navigatie naar een andere server.
type fakePage struct {
	mu    sync.Mutex
	calls []string
}

func (p *fakePage) serve(t *testing.T) int {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json/list" {
			if _, err := w.Write([]byte(`[{"type":"page","url":"http://localhost:4300/","webSocketDebuggerUrl":"ws://x/page"}]`)); err != nil {
				t.Log(err)
			}

			return
		}
		connection, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		// De andere kant heeft dan al gesloten: de fout zegt niets.
		defer func() {
			if err := connection.CloseNow(); err != nil {
				t.Log(err)
			}
		}()
		write := func(message map[string]any) {
			if err := wsjson.Write(r.Context(), connection, message); err != nil {
				t.Log(err)
			}
		}

		for {
			var call struct {
				ID     int            `json:"id"`
				Method string         `json:"method"`
				Params map[string]any `json:"params"`
			}
			if wsjson.Read(r.Context(), connection, &call) != nil {
				return
			}
			params, err := json.Marshal(call.Params)
			if err != nil {
				t.Error(err)
			}
			p.mu.Lock()
			p.calls = append(p.calls, call.Method+" "+string(params))
			p.mu.Unlock()

			result := map[string]any{}
			switch call.Method {
			case "Page.getFrameTree":
				result["frameTree"] = map[string]any{"frame": map[string]any{"id": "main"}}
			case "Runtime.evaluate":
				result["result"] = map[string]any{"objectId": "window"}
			case "Runtime.callFunctionOn":
				result["result"] = map[string]any{"value": "ok"}
				if strings.Contains(string(params), `"#away"`) {
					write(map[string]any{"method": "Fetch.requestPaused", "params": map[string]any{
						"requestId": "1", "frameId": "main", "request": map[string]any{"url": "https://elders.example/?token=abc"},
					}})
				}
			case "Page.captureScreenshot":
				result["data"] = base64.StdEncoding.EncodeToString([]byte("png"))
			}
			write(map[string]any{"id": call.ID, "result": result})
		}
	}))
	t.Cleanup(server.Close)

	return server.Listener.Addr().(*net.TCPAddr).Port
}

func (p *fakePage) matching(part string) []string {
	p.mu.Lock()
	defer p.mu.Unlock()

	var found []string
	for _, call := range p.calls {
		if strings.Contains(call, part) {
			found = append(found, call)
		}
	}

	return found
}

// Wat de gebruiker intypte gaat als gegeven mee en komt nooit in broncode.
func TestDriveSendsValuesAsData(t *testing.T) {
	t.Parallel()

	page := &fakePage{}
	value := `x'"); fetch("//elders")//`
	got, err := Drive(context.Background(), page.serve(t), Plan{Steps: []Step{{Action: Fill, Target: "#user", Value: value}}})
	if err != nil || string(got) != "png" {
		t.Fatalf("Drive = %q, %v", got, err)
	}

	quoted := strconv.Quote(value)
	with := page.matching(quoted[1 : len(quoted)-1])
	if len(with) != 1 || !strings.HasPrefix(with[0], "Input.insertText ") {
		t.Errorf("the value went into %v, want only Input.insertText", with)
	}
}

func TestDriveStaysOnItsOrigin(t *testing.T) {
	t.Parallel()

	page := &fakePage{}
	_, err := Drive(context.Background(), page.serve(t), Plan{Steps: []Step{
		{Action: Click, Target: "#away"},
		{Action: Fill, Target: "#user", Value: "secret"},
	}})
	if err == nil || !strings.Contains(err.Error(), "blocked: the page tried to go to https://elders.example") || strings.Contains(err.Error(), "abc") {
		t.Errorf("Drive = %v, want a block that names only the origin", err)
	}
	// De server leest de afbreking misschien pas na het antwoord van Drive.
	for deadline := time.Now().Add(5 * time.Second); len(page.matching("Fetch.failRequest")) == 0 && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if len(page.matching("Fetch.failRequest")) != 1 || len(page.matching("Input.insertText")) != 0 {
		t.Errorf("aborts %d, typed %d", len(page.matching("Fetch.failRequest")), len(page.matching("Input.insertText")))
	}
}

func TestStepsOnlyRunOnThisComputer(t *testing.T) {
	t.Parallel()

	for address, want := range map[string]bool{
		"http://localhost:4300/": true, "http://127.0.0.1/": true, "http://[::1]:80/": true, "http://wails.localhost/": true,
		"http://shop.test/": true, "file:///C:/app/index.html": true, "https://example.com/": false,
		"http://localhost.example.com/": false, "data:text/html,x": false, "about:blank": false,
	} {
		if got := local(address); got != want {
			t.Errorf("local(%q) = %v, want %v", address, got, want)
		}
	}
	if got := originOf("HTTP://LocalHost:80/a"); got != "http://localhost" {
		t.Errorf("originOf = %q", got)
	}

	_, err := DriveBlank(context.Background(), (&fakePage{}).serve(t), Plan{Page: "https://example.com/"})
	if err == nil || !strings.Contains(err.Error(), "only run on an app on this computer") {
		t.Errorf("DriveBlank of a remote address = %v", err)
	}
}
