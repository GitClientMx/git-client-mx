package desktop

import (
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// ShowSplash toont het splash screen en geeft het hoofdvenster pas vrij als de frontend geladen
// is en het splash screen er minstens SplashMinimum stond. Het hoofdvenster moet met
// `Hidden: true` gemaakt zijn. beforeShow zet het venster klaar vlak voordat het verschijnt; het mag
// vaker aangeroepen worden. Niet eerder, want maximaliseren toont een verborgen venster al.
//
// Komt het hoofdvenster eerder naar voren (een tweede start haalt het naar voren) of gaat het
// dicht, dan hoeft het splash screen er ook niet meer te staan. Meldt de frontend zich niet, dan
// verschijnt het venster na SplashTimeout toch.
func ShowSplash(app *application.App, window *application.WebviewWindow, beforeShow func()) {
	splash := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "splash",
		Title:            "Git Client MX",
		Width:            SplashWidth,
		Height:           SplashHeight,
		Frameless:        true,
		DisableResize:    true,
		AlwaysOnTop:      true,
		InitialPosition:  application.WindowCentered,
		BackgroundType:   application.BackgroundTypeTransparent,
		BackgroundColour: application.NewRGBA(0, 0, 0, 0),
		HTML:             SplashHTML(),
		Windows: application.WindowsWindow{
			// Zonder dit tekent Windows 11 een schaduw en eigen hoeken om de doorzichtige kaart.
			DisableFramelessWindowDecorations: true,
		},
	})

	shownAt := time.Now()
	var once sync.Once
	closeSplash := func() { once.Do(splash.Close) }

	reveal := func() {
		time.AfterFunc(SplashRemaining(shownAt, time.Now()), func() {
			closeSplash()
			beforeShow()
			window.Show()
			window.Focus()
		})
	}

	var ready sync.Once
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		ready.Do(reveal)
	})
	time.AfterFunc(SplashTimeout, func() { ready.Do(reveal) })

	window.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		closeSplash()
		beforeShow()
	})
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { closeSplash() })
}
