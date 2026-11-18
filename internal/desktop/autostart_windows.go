package desktop

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// RunKey is een waarde onder een Run-sleutel van de huidige gebruiker: wat Windows start zodra
// die inlogt. Per gebruiker, dus zonder beheerdersrechten.
type RunKey struct {
	// Path is de sleutel onder HKEY_CURRENT_USER.
	Path string
	// Name is de naam van de waarde.
	Name string
}

// DefaultRunKey is de Run-sleutel die Windows bij het inloggen leest, met de waarde van de app.
var DefaultRunKey = RunKey{Path: `Software\Microsoft\Windows\CurrentVersion\Run`, Name: "GitClientMX"}

// Command geeft de opdracht in de waarde, en of die er is.
func (k RunKey) Command() (string, bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, k.Path, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	defer key.Close() //nolint:errcheck // Een leesactie; sluiten kan niet meer misgaan.

	value, _, err := key.GetStringValue(k.Name)
	if errors.Is(err, registry.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}

	return value, true, nil
}

// Set schrijft command als de waarde, en maakt de sleutel als die ontbreekt.
func (k RunKey) Set(command string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, k.Path, registry.SET_VALUE)
	if err != nil {
		return err
	}

	if err := key.SetStringValue(k.Name, command); err != nil {
		key.Close() //nolint:errcheck,gosec // De schrijffout is de fout die telt.
		return err
	}

	return key.Close()
}

// Remove haalt de waarde weg. Een waarde die er niet is, is geen fout.
func (k RunKey) Remove() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, k.Path, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	err = key.DeleteValue(k.Name)
	if errors.Is(err, registry.ErrNotExist) {
		err = nil
	}
	if closeErr := key.Close(); err == nil {
		err = closeErr
	}

	return err
}
