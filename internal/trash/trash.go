// Package trash verplaatst bestanden naar de prullenbak van het besturingssysteem, zodat een
// vergissing bij "wijzigingen weggooien" terug te halen is.
package trash

import "errors"

// ErrUnsupported betekent dat dit platform (nog) geen prullenbak-ondersteuning heeft.
var ErrUnsupported = errors.New("trash: not supported on this platform")

// ErrAborted betekent dat de gebruiker of het systeem de actie halverwege afbrak, bijvoorbeeld
// na de waarschuwing dat een bestand niet in de prullenbak past en definitief weg zou gaan.
var ErrAborted = errors.New("trash: operation aborted")
