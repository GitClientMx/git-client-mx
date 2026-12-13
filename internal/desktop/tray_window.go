package desktop

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// trayRefreshEvery is hoe vaak het menu zich naast de gebeurtenissen vernieuwt: de recente lijst en
// "start met Windows" melden niet dat ze veranderden.
const trayRefreshEvery = 5 * time.Second

// TrayHooks is wat het menu van de app nodig heeft.
type TrayHooks struct {
	// Open haalt het venster tevoorschijn.
	Open func()
	// State geeft de stand waaruit het menu bestaat; het wordt vernieuwd bij elke gebeurtenis en elke paar seconden.
	State func() TrayState
	// Do voert de actie van een klik uit, met het ID uit TrayEntry.
	Do func(id string)
}

// KeepInTray zet het icoon van de app in de tray en laat het kruisje het venster verbergen, zodat
// terminals, agents en het MCP-endpoint doorlopen. Roep dit na PresentWindow aan: hooks lopen op
// volgorde, en de venstermaat moet bewaard zijn voordat deze het sluiten tegenhoudt.
//
// De terugkeerwaarde vernieuwt het menu; roep die aan als er iets verandert wat erin staat.
func KeepInTray(app *application.App, window *application.WebviewWindow, icon []byte, hooks TrayHooks) (refresh func()) {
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
	tray := app.SystemTray.New()
	tray.SetIcon(icon)
	tray.SetTooltip("Git Client MX")
	tray.SetMenu(menu)
	tray.OnClick(hooks.Open)

	var (
		mu    sync.Mutex
		shown string
	)

	run := func(id string) {
		if id == TrayOpenWindow {
			hooks.Open()
		} else {
			hooks.Do(id)
		}
		refresh()
	}

	refresh = func() {
		if quitting.Load() {
			return
		}

		entries := TrayMenu(hooks.State())
		// Een menu dat niet veranderde, laat Wails met rust: opnieuw opbouwen kan een open menu doen knipperen.
		key := fmt.Sprintf("%v", entries)

		mu.Lock()
		defer mu.Unlock()

		if key == shown {
			return
		}
		shown = key

		menu.Clear()
		fill(menu, entries, run)
		menu.Update()
	}

	refresh()

	go func() {
		ticker := time.NewTicker(trayRefreshEvery)
		defer ticker.Stop()

		for range ticker.C {
			if quitting.Load() {
				return
			}
			refresh()
		}
	}()

	return refresh
}

// fill zet entries in menu; een klik roept run aan met het ID van het item.
func fill(menu *application.Menu, entries []TrayEntry, run func(id string)) {
	for _, entry := range entries {
		switch {
		case entry.Separator:
			menu.AddSeparator()
		case len(entry.Children) > 0:
			sub := menu.AddSubmenu(entry.Label)
			fill(sub, entry.Children, run)
		case entry.Checkable:
			item := menu.AddCheckbox(entry.Label, entry.Checked)
			item.OnClick(func(*application.Context) { run(entry.ID) })
		default:
			item := menu.Add(entry.Label)
			item.SetEnabled(!entry.Disabled)

			if entry.ID != "" {
				item.OnClick(func(*application.Context) { run(entry.ID) })
			}
		}
	}
}
