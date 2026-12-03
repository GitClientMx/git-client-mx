package forge

import "errors"

// orMissing zet de uitslag van een opzoeking om in wat er gevonden is. Een 404 is geen fout: een issue of release die er
// niet is, is gewoon niet gevonden.
func orMissing[T any](err error, value T) (T, bool, error) {
	var none T

	switch {
	case err == nil:
		return value, true, nil
	case errors.Is(err, errNotFound):
		return none, false, nil
	default:
		return none, false, err
	}
}
