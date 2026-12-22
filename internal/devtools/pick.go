package devtools

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"time"
)

// Wijs aan in de preview (roadmap 118): de aanwijsmodus van DevTools zelf (Overlay.setInspectMode) in het venster van de
// app. De gebruiker ziet het element onder de muis oplichten en kiest er een met een klik. Daarna leest een vaste functie
// in de pagina de selector, de tekst en de componenten rond het element, en maakt de browser een uitsnede.

// Picked is het element dat de gebruiker aanwees.
type Picked struct {
	// Selector is een CSS-selector die het element terugvindt, zo kort als het kan.
	Selector string   `json:"selector"`
	Tag      string   `json:"tag"`
	ID       string   `json:"id"`
	Classes  []string `json:"classes"`
	// Text is de zichtbare tekst, ingekort; Label de aria-label, placeholder of title.
	Text  string `json:"text"`
	Label string `json:"label"`
	// Components zijn de eigen elementen (met een streepje in de naam) van binnen naar buiten, zoals app-cart.
	Components []string `json:"components"`
	// Page is het pad van de pagina, met het deel na #.
	Page string `json:"page"`
	// X, Y, Width en Height zijn de plek in CSS-pixels vanaf de linkerbovenhoek van het document.
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	// Image is een PNG van het element met wat ruimte eromheen; leeg als het geen maat heeft.
	Image []byte `json:"-"`
}

const (
	// windowWait is hoe lang Pick op een venster wacht: een browser die net opent, laadt nog.
	windowWait = 15 * time.Second
	// cropMargin is de ruimte rond het element in de uitsnede; maxCropWidth en maxCropHeight de grootste uitsnede.
	cropMargin    = 8
	maxCropWidth  = 1600
	maxCropHeight = 1200
)

// ErrPickStopped betekent dat het venster sloot voor de gebruiker iets aanwees.
var ErrPickStopped = errors.New("the window closed before an element was chosen")

// describe is de enige code die Pick in de pagina draait, op het gekozen element. Hij leest alleen.
const describe = `function () {
  const el = this.nodeType === 1 ? this : this.parentElement;
  if (!el) { return null; }
  const esc = (s) => (globalThis.CSS && CSS.escape) ? CSS.escape(s) : s;
  const own = (c) => !/^(ng-|_ng|cdk-|is-|has-)/.test(c);
  const part = (e) => {
    if (e.id) { return '#' + esc(e.id); }
    let s = e.localName;
    const classes = [...e.classList].filter(own).slice(0, 2);
    if (classes.length) { s += '.' + classes.map(esc).join('.'); }
    const parent = e.parentElement;
    if (parent) {
      const same = [...parent.children].filter((c) => c.localName === e.localName);
      if (same.length > 1) { s += ':nth-of-type(' + (same.indexOf(e) + 1) + ')'; }
    }
    return s;
  };
  const parts = [];
  for (let e = el; e && e.nodeType === 1 && parts.length < 6; e = e.parentElement) {
    parts.unshift(part(e));
    if (e.id || e.localName === 'body') { break; }
  }
  const components = [];
  for (let e = el; e; e = e.parentElement) {
    if (e.localName.includes('-') && !components.includes(e.localName)) { components.push(e.localName); }
  }
  const r = el.getBoundingClientRect();
  const text = (el.innerText || el.textContent || '').trim().replace(/\s+/g, ' ');
  return {
    selector: parts.join(' > '), tag: el.localName, id: el.id || '', classes: [...el.classList].filter(own).slice(0, 8),
    text: text.slice(0, 300), label: el.getAttribute('aria-label') || el.getAttribute('placeholder') || el.getAttribute('title') || '',
    components: components.slice(0, 8), page: location.pathname + location.hash,
    x: r.left + scrollX, y: r.top + scrollY, width: r.width, height: r.height,
  };
}`

// Pick zet de aanwijsmodus aan in het venster van de app op port en wacht tot de gebruiker een element kiest, of ctx stopt.
// Ook een zichtbare browser die net opende, met de pagina van de app.
func Pick(ctx context.Context, port int) (Picked, error) {
	page, err := waitWindow(ctx, port)
	if err != nil {
		return Picked{}, err
	}
	connection, hangUp, err := dial(ctx, page)
	if err != nil {
		return Picked{}, err
	}
	defer hangUp()

	s := &session{connection: connection, done: make(chan struct{}), waiting: map[int]chan message{}, events: make(chan message, 16)}
	go s.read(ctx)

	return s.pick(ctx)
}

// waitWindow is window, maar wacht even als er nog geen is.
func waitWindow(ctx context.Context, port int) (target, error) {
	deadline := time.Now().Add(windowWait)
	for {
		page, err := window(ctx, port)
		if err == nil || time.Now().After(deadline) {
			return page, err
		}
		if err := pause(ctx, 3*stepPoll); err != nil {
			return target{}, err
		}
	}
}

// highlight is hoe het element onder de muis oplicht.
var highlight = map[string]any{
	"showInfo":     true,
	"contentColor": map[string]any{"r": 111, "g": 168, "b": 220, "a": 0.45},
	"borderColor":  map[string]any{"r": 30, "g": 110, "b": 200, "a": 0.9},
	"marginColor":  map[string]any{"r": 246, "g": 178, "b": 107, "a": 0.35},
}

func (s *session) pick(ctx context.Context) (Picked, error) {
	for _, method := range []string{"DOM.enable", "Overlay.enable"} {
		if err := s.call(ctx, method, nil, nil); err != nil {
			return Picked{}, err
		}
	}
	if err := s.call(ctx, "Overlay.setInspectMode", map[string]any{"mode": "searchForNode", "highlightConfig": highlight}, nil); err != nil {
		return Picked{}, err
	}

	node, err := s.chosen(ctx)
	s.inspectOff(ctx)
	if err != nil {
		return Picked{}, err
	}

	return s.element(ctx, node)
}

// inspectOff zet de aanwijsmodus weer uit, ook als ctx al stopte: anders blijft het venster oplichten.
func (s *session) inspectOff(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()

	off := map[string]any{"mode": "none", "highlightConfig": map[string]any{}}
	if err := s.call(ctx, "Overlay.setInspectMode", off, nil); err != nil {
		// Het venster is dicht: er licht niets meer op.
		slog.Debug("devtools inspect off", "error", err)

		return
	}
	if err := s.call(ctx, "Overlay.hideHighlight", nil, nil); err != nil {
		slog.Debug("devtools hide highlight", "error", err)
	}
}

// chosen wacht op de klik van de gebruiker en geeft het backendNodeId van het element.
func (s *session) chosen(ctx context.Context) (int, error) {
	for {
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-s.done:
			return 0, ErrPickStopped
		case got := <-s.events:
			if got.Method != "Overlay.inspectNodeRequested" {
				continue
			}
			var params struct {
				BackendNodeID int `json:"backendNodeId"`
			}
			if err := json.Unmarshal(got.Params, &params); err != nil {
				return 0, err
			}

			return params.BackendNodeID, nil
		}
	}
}

// element leest het element met backendNodeId node en maakt de uitsnede.
func (s *session) element(ctx context.Context, node int) (Picked, error) {
	var resolved struct {
		Object struct {
			ObjectID string `json:"objectId"`
		} `json:"object"`
	}
	if err := s.call(ctx, "DOM.resolveNode", map[string]any{"backendNodeId": node}, &resolved); err != nil {
		return Picked{}, err
	}

	var out struct {
		Result struct {
			Value *Picked `json:"value"`
		} `json:"result"`
		Exception *struct{} `json:"exceptionDetails"`
	}
	err := s.call(ctx, "Runtime.callFunctionOn", map[string]any{
		"objectId": resolved.Object.ObjectID, "functionDeclaration": describe, "returnByValue": true,
	}, &out)
	switch {
	case err != nil:
		return Picked{}, err
	case out.Exception != nil || out.Result.Value == nil:
		return Picked{}, errors.New("that is not an element of the page")
	}
	picked := *out.Result.Value

	if clip, ok := cropOf(picked); ok {
		var shot struct {
			Data string `json:"data"`
		}
		params := map[string]any{"format": "png", "clip": clip, "captureBeyondViewport": true}
		if err := s.call(ctx, "Page.captureScreenshot", params, &shot); err != nil {
			// Zonder uitsnede is er nog genoeg om mee te werken.
			slog.Debug("devtools crop", "error", err)
		} else if image, err := base64.StdEncoding.DecodeString(shot.Data); err == nil {
			picked.Image = image
		}
	}

	return picked, nil
}

// cropOf is het gebied van de uitsnede rond picked, met wat ruimte en hooguit maxCropWidth bij maxCropHeight; niet ok als
// het element geen maat heeft.
func cropOf(picked Picked) (map[string]any, bool) {
	if picked.Width < 1 || picked.Height < 1 || math.IsNaN(picked.X) || math.IsNaN(picked.Y) {
		return nil, false
	}
	x, y := math.Max(0, picked.X-cropMargin), math.Max(0, picked.Y-cropMargin)
	width := math.Min(picked.X+picked.Width+cropMargin-x, maxCropWidth)
	height := math.Min(picked.Y+picked.Height+cropMargin-y, maxCropHeight)

	return map[string]any{"x": x, "y": y, "width": width, "height": height, "scale": 1}, true
}
