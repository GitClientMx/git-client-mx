package desktop

import (
	"log/slog"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// PresentWindow brengt het hoofdvenster in beeld zoals de gebruiker het achterliet, en onthoudt wat
// er daarna mee gebeurt. Een koude start krijgt eerst het splash screen; een start in de taakbalk of
// de tray wordt pas hersteld als de gebruiker het venster tevoorschijn haalt, want maximaliseren
// toont het.
func PresentWindow(app *application.App, window *application.WebviewWindow, store WindowStore, start WindowStart) {
	restore := rememberWindow(app, window, NewWindowMemory(store))
	switch start {
	case StartInTaskbar:
		window.OnWindowEvent(events.Common.WindowUnMinimise, func(*application.WindowEvent) { restore() })
	case StartInTray:
		window.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) { restore() })
	default:
		ShowSplash(app, window, restore)
	}
}

// rememberWindow koppelt het geheugen aan het venster en geeft de functie die de bewaarde stand
// eenmalig toepast.
func rememberWindow(app *application.App, window *application.WebviewWindow, memory *WindowMemory) func() {
	observe := func(*application.WindowEvent) {
		width, height := window.Size()
		memory.Observe(WindowSnapshot{
			Width:      width,
			Height:     height,
			Maximised:  window.IsMaximised(),
			Minimised:  window.IsMinimised(),
			Fullscreen: window.IsFullscreen(),
		})
	}
	window.OnWindowEvent(events.Common.WindowDidResize, observe)
	window.OnWindowEvent(events.Common.WindowMaximise, observe)
	window.OnWindowEvent(events.Common.WindowUnMaximise, observe)

	// Sluiten en afsluiten allebei: Quit sluit het venster niet altijd eerst.
	window.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) { memory.Save() })
	app.OnShutdown(memory.Save)

	return sync.OnceFunc(func() {
		var areaWidth, areaHeight int
		if screen, err := window.GetScreen(); err != nil {
			slog.Warn("window screen", "error", err)
		} else if screen != nil {
			areaWidth, areaHeight = screen.WorkArea.Width, screen.WorkArea.Height
		}

		width, height, maximised := memory.Fit(areaWidth, areaHeight)
		window.SetSize(width, height)
		window.Center()
		// De maat lezen vóór het maximaliseren: daarna is het de maat van het scherm.
		width, height = window.Size()
		if maximised {
			window.Maximise()
		}
		memory.Track(width, height)
	})
}
