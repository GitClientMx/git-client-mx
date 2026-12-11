package desktop

// WindowStart is hoe het hoofdvenster bij het starten in beeld komt.
type WindowStart int

const (
	// StartShown toont het venster, achter het splash screen.
	StartShown WindowStart = iota
	// StartInTaskbar start geminimaliseerd, voor een systeem zonder tray.
	StartInTaskbar
	// StartInTray start verborgen: alleen het icoon in de tray is er.
	StartInTray
)

// HidesToTray zegt of het kruisje het venster in de tray verbergt in plaats van de app te sluiten.
// Alleen op Windows: op Linux is een tray niet gegarandeerd, en een verborgen venster is dan
// onbereikbaar. In de servermodus is er geen venster.
func HidesToTray(goos string, serverMode bool) bool {
	return goos == "windows" && !serverMode
}

// StartFor zegt hoe het venster start. args is os.Args[1:], tray is HidesToTray.
func StartFor(args []string, tray bool) WindowStart {
	switch {
	case !StartMinimised(args):
		return StartShown
	case tray:
		return StartInTray
	default:
		return StartInTaskbar
	}
}
