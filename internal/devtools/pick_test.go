package devtools

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// pickPage is een venster op een DevTools-poort waarin de gebruiker een knop aanwijst zodra de aanwijsmodus aangaat. Met
// leave sluit het venster in plaats daarvan.
type pickPage struct {
	leave bool

	mu    sync.Mutex
	calls []string
}

func (p *pickPage) serve(t *testing.T) int {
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
			case "Overlay.setInspectMode":
				if call.Params["mode"] != "searchForNode" {
					break
				}
				write(map[string]any{"id": call.ID, "result": result})
				if p.leave {
					return
				}
				// Eerst wat anders, dan de klik.
				write(map[string]any{"method": "DOM.childNodeInserted", "params": map[string]any{}})
				write(map[string]any{"method": "Overlay.inspectNodeRequested", "params": map[string]any{"backendNodeId": 42}})

				continue
			case "DOM.resolveNode":
				result["object"] = map[string]any{"objectId": "node-42"}
			case "Runtime.callFunctionOn":
				result["result"] = map[string]any{"value": map[string]any{
					"selector": "app-cart > button.checkout", "tag": "button", "id": "", "classes": []string{"checkout"},
					"text": "Pay now", "label": "", "components": []string{"app-cart", "app-root"}, "page": "/cart",
					"x": 4, "y": 100, "width": 80, "height": 24,
				}}
			case "Page.captureScreenshot":
				result["data"] = base64.StdEncoding.EncodeToString([]byte("png"))
			}
			write(map[string]any{"id": call.ID, "result": result})
		}
	}))
	t.Cleanup(server.Close)

	return server.Listener.Addr().(*net.TCPAddr).Port
}

func (p *pickPage) matching(part string) []string {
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

func TestPickReadsTheChosenElement(t *testing.T) {
	page := &pickPage{}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	picked, err := Pick(ctx, page.serve(t))
	if err != nil {
		t.Fatal(err)
	}
	if picked.Selector != "app-cart > button.checkout" || picked.Text != "Pay now" || picked.Page != "/cart" || string(picked.Image) != "png" {
		t.Errorf("picked = %+v", picked)
	}
	if len(picked.Components) != 2 || picked.Components[0] != "app-cart" {
		t.Errorf("components = %v", picked.Components)
	}
	// De functie draait op het gekozen element, en de uitsnede begint 8 pixels ervoor, niet voor de rand van de pagina.
	if len(page.matching(`"objectId":"node-42"`)) != 1 {
		t.Errorf("describe did not run on the chosen node: %v", page.matching("Runtime"))
	}
	shots := page.matching("Page.captureScreenshot")
	if len(shots) != 1 || !strings.Contains(shots[0], `"x":0`) || !strings.Contains(shots[0], `"y":92`) || !strings.Contains(shots[0], `"width":92`) {
		t.Errorf("screenshot = %v", shots)
	}
	if len(page.matching(`"mode":"none"`)) != 1 {
		t.Error("the inspect mode stayed on")
	}
}

func TestPickStopsWhenTheWindowCloses(t *testing.T) {
	page := &pickPage{leave: true}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := Pick(ctx, page.serve(t)); !errors.Is(err, ErrPickStopped) {
		t.Errorf("err = %v, want ErrPickStopped", err)
	}
}

func TestCropOf(t *testing.T) {
	if _, ok := cropOf(Picked{Width: 0, Height: 10}); ok {
		t.Error("an element without size has no picture")
	}
	clip, ok := cropOf(Picked{X: 100, Y: 50, Width: 4000, Height: 20})
	if !ok || clip["x"] != 92.0 || clip["y"] != 42.0 || clip["width"] != float64(maxCropWidth) || clip["height"] != 36.0 {
		t.Errorf("clip = %v", clip)
	}
}
