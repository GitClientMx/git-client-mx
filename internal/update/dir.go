package update

import (
	"errors"
	"fmt"
	"os"
	"runtime"
)

// ErrDir zegt dat de map voor de installer niet van de gebruiker alleen is, of geen gewone map.
var ErrDir = errors.New("update directory is not private")

// PrepareDir maakt de map voor de installer en zorgt dat alleen de gebruiker erin kan schrijven.
// MkdirAll herstelt de rechten van een bestaande map niet, dus een map die iemand anders vooraf
// aanmaakte (of een symlink ernaartoe) wordt hier geweigerd of rechtgezet.
//
// Op Windows zeggen de unix-bits niets: daar komt de bescherming van de map in het gebruikersprofiel
// (ACL's), en controleert dit alleen dat het een gewone map is, geen symlink of junction.
func PrepareDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s is not a plain directory", ErrDir, dir)
	}
	if runtime.GOOS == "windows" {
		return nil
	}

	if info.Mode().Perm() != 0o700 {
		// Chmod faalt als de map van iemand anders is: dan is hij niet te vertrouwen.
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("%w: %w", ErrDir, err)
		}
	}

	return nil
}
