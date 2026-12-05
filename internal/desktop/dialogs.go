// Package desktop bevat de services die Wails zelf nodig hebben, zoals native dialogen. Alles
// wat zonder venster kan, hoort in internal/services.
package desktop

import (
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// cancelledMessage is de melding van cfd.ErrorCancelled in Wails. Dat package is intern en dus
// niet te importeren; de tekst is het enige houvast.
const cancelledMessage = "cancelled by user"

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

	path, err := dialog.PromptForSingleSelection()
	if isCancelled(err) {
		return "", nil
	}

	return path, err
}

// saveFilter is het filter van de opslaan-dialoog bij de voorgestelde naam.
func saveFilter(name string) (label, pattern string) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".zip", ".tar", ".gz", ".tgz":
		return "Archives", "*.zip;*.tar;*.tar.gz;*.tgz"
	case ".bundle":
		return "Git bundles", "*.bundle"
	case ".patch", ".diff", ".mbox":
		return "Patch files", "*.patch;*.diff;*.mbox"
	default:
		return "All files", "*.*"
	}
}

// ChooseSaveFile toont de opslaan-dialoog, met name als voorgestelde bestandsnaam. Het geeft het gekozen pad, of een
// lege string als de gebruiker annuleerde. De dialoog vraagt zelf of een bestaand bestand overschreven mag worden.
func (s *DialogService) ChooseSaveFile(title, name string) (string, error) {
	app := application.Get()
	dialog := app.Dialog.SaveFile().
		SetMessage(title).
		SetFilename(name).
		CanCreateDirectories(true).
		AddFilter(saveFilter(name))

	// Aan het venster vastgemaakt blijft de dialoog erboven en blokkeert hij dat venster.
	if window := app.Window.Current(); window != nil {
		dialog.AttachToWindow(window)
	}

	path, err := dialog.PromptForSingleSelection()
	if isCancelled(err) {
		return "", nil
	}

	return path, err
}

// ChooseOpenFile toont de open-dialoog voor een patchbestand. Een lege string betekent dat de gebruiker annuleerde.
func (s *DialogService) ChooseOpenFile(title string) (string, error) {
	app := application.Get()
	dialog := app.Dialog.OpenFile().
		CanChooseFiles(true).
		CanChooseDirectories(false).
		SetTitle(title).
		AddFilter("Patch files", "*.patch;*.diff;*.mbox").
		AddFilter("All files", "*.*")

	// Aan het venster vastgemaakt blijft de dialoog erboven en blokkeert hij dat venster.
	if window := app.Window.Current(); window != nil {
		dialog.AttachToWindow(window)
	}

	path, err := dialog.PromptForSingleSelection()
	if isCancelled(err) {
		return "", nil
	}

	return path, err
}

// isCancelled zegt of err betekent dat de gebruiker de dialoog annuleerde. Dat is geen fout.
func isCancelled(err error) bool {
	return err != nil && err.Error() == cancelledMessage
}
