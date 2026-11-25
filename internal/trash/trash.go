// Package trash verplaatst bestanden naar de prullenbak van het besturingssysteem, zodat een
// vergissing bij "wijzigingen weggooien" terug te halen is.
package trash

import "errors"

// ErrUnsupported betekent dat dit platform (nog) geen prullenbak-ondersteuning heeft.
var ErrUnsupported = errors.New("trash: not supported on this platform")

// ErrAborted betekent dat de gebruiker of het systeem de actie halverwege afbrak, bijvoorbeeld
// na de waarschuwing dat een bestand niet in de prullenbak past en definitief weg zou gaan.
var ErrAborted = errors.New("trash: operation aborted")

// ErrInUse betekent dat een ander programma een bestand of map open heeft, zoals een terminal of
// een agent die erin werkt. Windows verplaatst die dan niet; na het sluiten lukt het wel.
var ErrInUse = errors.New("trash: a file or folder is in use by another program")
