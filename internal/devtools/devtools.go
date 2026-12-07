// Package devtools maakt een schermafbeelding van het venster van een desktop-app die zijn
// DevTools-poort openzet, zoals Electron en WebView2 (Wails) dat kunnen. Het praat alleen met
// 127.0.0.1.
package devtools

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const (
	// maxReply is de grootste boodschap van de app: een foto als base64.
	maxReply = 32 << 20
	timeout  = 30 * time.Second
)

// ErrNoWindow betekent dat er op de poort nog geen venster is.
var ErrNoWindow = errors.New("no window on the debug port")

type target struct {
	Type   string `json:"type"`
	URL    string `json:"url"`
	Socket string `json:"webSocketDebuggerUrl"`
}

// Ready is of er op port een venster is.
func Ready(ctx context.Context, port int) bool {
	_, err := window(ctx, port)

	return err == nil
}

// window is het venster om te fotograferen: de eerste pagina van de app zelf. Vensters van de
// ontwikkelaarshulp, lege vensters en splash screens tellen niet; Ready wacht daar dus voorbij.
func window(ctx context.Context, port int) (target, error) {
	return find(ctx, port, func(address string) bool { return !passing(address) })
}

// find is de eerste pagina op port waarvan het adres door wanted komt.
func find(ctx context.Context, port int, wanted func(string) bool) (target, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	host := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+host+"/json/list", nil)
	if err != nil {
		return target{}, err
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	response, err := client.Do(request)
	if err != nil {
		return target{}, ErrNoWindow
	}
	defer response.Body.Close() //nolint:errcheck // Alleen gelezen.

	var targets []target
	if err := json.NewDecoder(response.Body).Decode(&targets); err != nil {
		return target{}, ErrNoWindow
	}

	var found target
	for _, t := range targets {
		if t.Type == "page" && t.Socket != "" && wanted(t.URL) {
			found = t

			break
		}
	}
	if found.Socket == "" {
		return target{}, ErrNoWindow
	}
	// Het adres komt van de app: alleen het pad telt, de server is altijd deze computer.
	socket, err := url.Parse(found.Socket)
	if err != nil {
		return target{}, err
	}
	socket.Scheme, socket.Host = "ws", host
	found.Socket = socket.String()

	return found, nil
}

// passing is of een venster er maar even is of niet van de app: de ontwikkelaarshulp, een leeg
// venster, of een splash screen (een data:-pagina of een bestand met "splash" in de naam).
func passing(address string) bool {
	if address == "about:blank" || strings.HasPrefix(address, "devtools://") || strings.HasPrefix(address, "data:") {
		return true
	}
	page, err := url.Parse(address)

	return err == nil && strings.Contains(strings.ToLower(path.Base(page.Path)), "splash")
}

// dial verbindt met de pagina, met de functie die de verbinding sluit.
func dial(ctx context.Context, page target) (*websocket.Conn, func(), error) {
	// Zonder Origin-kop: Chromium weigert een websocket van een onbekende herkomst.
	connection, _, err := websocket.Dial(ctx, page.Socket, nil) //nolint:bodyclose // Dial sluit het antwoord zelf.
	if err != nil {
		return nil, nil, err
	}
	connection.SetReadLimit(maxReply)

	return connection, func() { connection.CloseNow() }, nil //nolint:errcheck // Klaar met de verbinding.
}

// Capture maakt een PNG van het venster van de app op port.
func Capture(ctx context.Context, port int) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	page, err := window(ctx, port)
	if err != nil {
		return nil, err
	}
	connection, hangUp, err := dial(ctx, page)
	if err != nil {
		return nil, err
	}
	defer hangUp()

	const id = 1
	call := map[string]any{"id": id, "method": "Page.captureScreenshot", "params": map[string]any{"format": "png"}}
	if err := wsjson.Write(ctx, connection, call); err != nil {
		return nil, err
	}
	for {
		var reply struct {
			ID     int `json:"id"`
			Result struct {
				Data string `json:"data"`
			} `json:"result"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := wsjson.Read(ctx, connection, &reply); err != nil {
			return nil, err
		}
		// Meldingen van de app zelf hebben geen id.
		if reply.ID != id {
			continue
		}
		if reply.Error != nil {
			return nil, errors.New(reply.Error.Message)
		}

		return base64.StdEncoding.DecodeString(reply.Result.Data)
	}
}
