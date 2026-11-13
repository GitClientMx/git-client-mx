//go:build !windows

package trash

// Move is op dit platform nog niet beschikbaar. Weggooien mislukt dan in zijn geheel, zodat er
// nooit iets definitief verdwijnt zonder dat de gebruiker dat weet.
func Move(paths []string) error {
	if len(paths) == 0 {
		return nil
	}

	return ErrUnsupported
}
