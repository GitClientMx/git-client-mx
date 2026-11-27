//go:build !windows

package services

import "os"

// linkDirectory maakt van link een verwijzing naar de map target. Verwijderen van link raakt target niet: gebruik os.Remove en nooit
// os.RemoveAll (zie unlinkAll).
func linkDirectory(target, link string) error {
	return os.Symlink(target, link)
}
