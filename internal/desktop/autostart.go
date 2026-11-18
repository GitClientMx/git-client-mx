package desktop

import "slices"

// MinimisedFlag is het argument waarmee Windows de app bij het inloggen start: dan opent het
// venster geminimaliseerd. Een gewone start (startmenu, snelkoppeling) laat hem weg.
const MinimisedFlag = "--minimized"

// AutostartCommand is de opdracht voor de Run-sleutel: het pad tussen aanhalingstekens, zodat
// een pad met spaties werkt (een pad bevat nooit zelf een aanhalingsteken), gevolgd door MinimisedFlag.
func AutostartCommand(executable string) string {
	return `"` + executable + `"` + " " + MinimisedFlag
}

// StartMinimised zegt of de app met MinimisedFlag gestart is. args is os.Args[1:].
func StartMinimised(args []string) bool {
	return slices.Contains(args, MinimisedFlag)
}
