package desktop

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// MinimisedFlag is het argument waarmee Windows de app bij het inloggen start: dan blijft het
// venster in de tray (zonder tray: geminimaliseerd). Een gewone start (startmenu, snelkoppeling) laat
// hem weg.
const MinimisedFlag = "--minimized"

// AutostartCommand is de opdracht voor de Run-sleutel: het pad tussen aanhalingstekens, zodat
// een pad met spaties werkt (een pad bevat nooit zelf een aanhalingsteken), gevolgd door MinimisedFlag.
func AutostartCommand(executable string) string {
	return `"` + executable + `"` + " " + MinimisedFlag
}

// Temporary zegt of executable in de tijdelijke map staat, zoals een build van `go run`. Zo'n pad
// hoort niet in de Run-sleutel: het verdwijnt bij het opruimen.
func Temporary(executable string) bool {
	return within(os.TempDir(), executable)
}

// AutostartReplaceable zegt of de opdracht in de Run-sleutel overschreven mag worden: alleen als
// de binary waar hij naar wijst weg of tijdelijk is. Een andere build die toevallig start, zoals
// een ontwikkelversie, neemt de autostart van een bestaande app zo niet over.
func AutostartReplaceable(command string) bool {
	return autostartReplaceable(command, os.TempDir())
}

func autostartReplaceable(command, tempDir string) bool {
	executable := strings.TrimSuffix(command, " "+MinimisedFlag)
	executable = strings.Trim(executable, `"`)
	if within(tempDir, executable) {
		return true
	}

	_, err := os.Stat(executable)

	return errors.Is(err, fs.ErrNotExist)
}

func within(dir, path string) bool {
	relative, err := filepath.Rel(dir, path)

	return err == nil && filepath.IsLocal(relative)
}

// StartMinimised zegt of de app met MinimisedFlag gestart is. args is os.Args[1:].
func StartMinimised(args []string) bool {
	return slices.Contains(args, MinimisedFlag)
}
