package services

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"

	"git-client-mx/internal/sshkeys"
)

// SSHKeys zijn de SSH-sleutels van de gebruiker.
type SSHKeys struct {
	// Dir is de map met de sleutels, zoals C:\Users\jan\.ssh.
	Dir  string        `json:"dir"`
	Keys []sshkeys.Key `json:"keys"`
}

// SSHKeyService toont, maakt en verwijdert de SSH-sleutels van de gebruiker in ~/.ssh.
type SSHKeyService struct {
	dir   func() (string, error)
	trash func([]string) error
}

// NewSSHKeyService maakt een SSHKeyService. dir geeft de map met sleutels; trash zet bestanden in
// de prullenbak.
func NewSSHKeyService(dir func() (string, error), trash func([]string) error) *SSHKeyService {
	return &SSHKeyService{dir: dir, trash: trash}
}

// Keys geeft de sleutels, met per sleutel de hosts waarvoor ~/.ssh/config hem gebruikt.
func (s *SSHKeyService) Keys(_ context.Context) (SSHKeys, error) {
	dir, err := s.dir()
	if err != nil {
		return SSHKeys{}, toError(err)
	}

	keys, err := sshkeys.List(dir)
	if err != nil {
		return SSHKeys{}, toError(err)
	}
	if keys == nil {
		keys = []sshkeys.Key{}
	}

	return SSHKeys{Dir: dir, Keys: keys}, nil
}

// Generate maakt een nieuwe ed25519-sleutel; met een passphrase als die niet leeg is. Een
// bestaande sleutel wordt nooit overschreven.
func (s *SSHKeyService) Generate(_ context.Context, name, comment, passphrase string) (sshkeys.Key, error) {
	dir, err := s.dir()
	if err != nil {
		return sshkeys.Key{}, toError(err)
	}

	key, err := sshkeys.Generate(dir, strings.TrimSpace(name), strings.TrimSpace(comment), []byte(passphrase))
	switch {
	case errors.Is(err, sshkeys.ErrInvalidName):
		return sshkeys.Key{}, &Error{Code: CodeInvalidKeyName}
	case errors.Is(err, sshkeys.ErrExists):
		return sshkeys.Key{}, &Error{Code: CodeKeyExists}
	case err != nil:
		return sshkeys.Key{}, toError(err)
	}

	return key, nil
}

// Remove zet een sleutel (privé en publiek) in de prullenbak; daar is hij terug te halen. Alleen
// een sleutel die Keys toont: zo gaat er geen ander bestand uit ~/.ssh weg dat toevallig een .pub
// naast zich heeft.
func (s *SSHKeyService) Remove(_ context.Context, name string) error {
	dir, err := s.dir()
	if err != nil {
		return toError(err)
	}

	keys, err := sshkeys.List(dir)
	if err != nil {
		return toError(err)
	}
	if !slices.ContainsFunc(keys, func(key sshkeys.Key) bool { return key.Name == name }) {
		return &Error{Code: CodeNotFound, Detail: "this key no longer exists"}
	}

	paths, err := sshkeys.Paths(dir, name)
	switch {
	case errors.Is(err, sshkeys.ErrInvalidName):
		return &Error{Code: CodeInvalidKeyName}
	case errors.Is(err, fs.ErrNotExist):
		return &Error{Code: CodeNotFound, Detail: "this key no longer exists"}
	case err != nil:
		return toError(err)
	}

	return toError(s.trash(paths))
}
