package desktop

import (
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// KeepInTray zet het icoon van de app in de tray en laat het kruisje het venster verbergen, zodat
// terminals, agents en het MCP-endpoint doorlopen. open haalt het venster tevoorschijn. Roep dit na
// PresentWindow aan: hooks lopen op volgorde, en de venstermaat moet bewaard zijn voordat deze het
// sluiten tegenhoudt.
func KeepInTray(app *application.App, window *application.WebviewWindow, icon []byte, open func()) {
	// Afsluiten sluit het venster ook; dat mag de hook niet tegenhouden. Wails (v3.1.0, App.cleanup)
	// draait de OnShutdown-taken voordat het de vensters sluit, dus de vlag staat dan al. Zo geldt dit
	// voor elke weg naar buiten: de knoppen, de updater en het afsluiten van Windows.
	var quitting atomic.Bool
	app.OnShutdown(func() { quitting.Store(true) })

	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if quitting.Load() {
			return
		}
		event.Cancel()
		window.Hide()
	})

	menu := application.NewMenu()
	menu.Add("Open Git Client MX").OnClick(func(*application.Context) { open() })
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { app.Quit() })

	tray := app.SystemTray.New()
	tray.SetIcon(icon)
	tray.SetTooltip("Git Client MX")
	tray.SetMenu(menu)
	tray.OnClick(open)
}
