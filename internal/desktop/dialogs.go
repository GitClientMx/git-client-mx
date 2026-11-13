// Package desktop bevat de services die Wails zelf nodig hebben, zoals native dialogen. Alles
// wat zonder venster kan, hoort in internal/services.
package desktop

import "github.com/wailsapp/wails/v3/pkg/application"

// DialogService toont native dialogen van het besturingssysteem.
type DialogService struct{}

// ChooseDirectory toont de mapkiezer. Een lege string betekent dat de gebruiker annuleerde.
func (s *DialogService) ChooseDirectory(title string) (string, error) {
	app := application.Get()
	dialog := app.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		SetTitle(title)

	// Aan het venster vastgemaakt blijft de dialoog erboven en blokkeert hij dat venster.
	if window := app.Window.Current(); window != nil {
		dialog.AttachToWindow(window)
	}

	return dialog.PromptForSingleSelection()
}
