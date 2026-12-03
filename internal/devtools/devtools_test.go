package devtools

import (
	"context"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// fakeApp doet zich voor als een app met een DevTools-poort; de "foto" is het pad van het venster.
func fakeApp(t *testing.T, list string) int {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json/list" {
			_, _ = w.Write([]byte(list)) //nolint:errcheck // Test.

			return
		}
		connection, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer connection.CloseNow() //nolint:errcheck // Test.

		var call map[string]any
		if wsjson.Read(r.Context(), connection, &call) != nil {
			return
		}
		// Eerst een melding zonder id, zoals een echte app die ook stuurt.
		_ = wsjson.Write(r.Context(), connection, map[string]any{"method": "Page.loadEventFired"}) //nolint:errcheck // Test.
		data := base64.StdEncoding.EncodeToString([]byte(r.URL.Path))
		_ = wsjson.Write(r.Context(), connection, map[string]any{"id": call["id"], "result": map[string]any{"data": data}}) //nolint:errcheck // Test.
		_, _, _ = connection.Read(r.Context())                                                                              //nolint:errcheck // Wacht op het sluiten.
	}))
	t.Cleanup(server.Close)

	return server.Listener.Addr().(*net.TCPAddr).Port
}

func TestCaptureTakesTheWindowWithContent(t *testing.T) {
	t.Parallel()

	// Het adres in de lijst wijst ergens anders heen: alleen het pad wordt gevolgd.
	port := fakeApp(t, `[
		{"type":"page","url":"devtools://x","webSocketDebuggerUrl":"ws://elders.example/devtools"},
		{"type":"page","url":"about:blank","webSocketDebuggerUrl":"ws://elders.example/leeg"},
		{"type":"page","url":"data:text/html,x","webSocketDebuggerUrl":"ws://elders.example/data"},
		{"type":"page","url":"file:///C:/app/Splash.html?v=1","webSocketDebuggerUrl":"ws://elders.example/splash"},
		{"type":"worker","url":"http://x","webSocketDebuggerUrl":"ws://elders.example/worker"},
		{"type":"page","url":"http://wails.localhost/","webSocketDebuggerUrl":"ws://elders.example/venster"}
	]`)

	got, err := Capture(context.Background(), port)
	if err != nil || string(got) != "/venster" {
		t.Errorf("Capture = %q, %v, want /venster", got, err)
	}
}

// Alleen een splash screen is nog geen venster om op te wachten.
func TestASplashScreenIsNotTheWindow(t *testing.T) {
	t.Parallel()

	port := fakeApp(t, `[{"type":"page","url":"data:text/html,x","webSocketDebuggerUrl":"ws://elders.example/data"}]`)
	if Ready(context.Background(), port) {
		t.Error("Ready = true with only a splash screen")
	}
}

func TestNoWindow(t *testing.T) {
	t.Parallel()

	port := fakeApp(t, `[]`)
	if Ready(context.Background(), port) {
		t.Error("Ready = true without a window")
	}
	if _, err := Capture(context.Background(), port); !errors.Is(err, ErrNoWindow) {
		t.Errorf("Capture = %v, want ErrNoWindow", err)
	}
}
