// Package credstore leest en verwijdert de logins die git-credential-helpers in Windows
// Referentiebeheer zetten: de Git Credential Manager (met de standaard credentialStore
// wincredman) en git-credential-wincred. Beide bewaren een login als generieke referentie met een
// doelnaam als "git:https://github.com".
//
// Het package leest alleen de doelnaam, de gebruikersnaam en wanneer hij geschreven is; het
// geheim zelf nooit. Nieuwe logins gaan via `git credential approve`, zodat de helper bepaalt hoe
// hij ze bewaart.
package credstore

import (
	"errors"
	"time"
)

// ErrUnsupported betekent dat dit platform geen Windows Referentiebeheer heeft.
var ErrUnsupported = errors.New("credstore: Windows Credential Manager is only available on Windows")

// Entry is één generieke referentie.
type Entry struct {
	Target   string
	UserName string
	Written  time.Time
}

// Store is Windows Referentiebeheer van de gebruiker.
type Store struct{}

// List geeft de generieke referenties waarvan de doelnaam met prefix begint.
func (Store) List(prefix string) ([]Entry, error) {
	return list(prefix)
}

// Delete verwijdert de generieke referentie met deze doelnaam; was hij er al niet, dan is dat goed.
func (Store) Delete(target string) error {
	return remove(target)
}
