//go:build !windows

package settings

import "errors"

// De app is voor Windows; zonder DPAPI bewaart hij geen geheimen, in plaats van ze in platte
// tekst te zetten.
var errNoEncryption = errors.New("secrets can only be stored on Windows")

func protect([]byte) ([]byte, error) { return nil, errNoEncryption }

func unprotect([]byte) ([]byte, error) { return nil, errNoEncryption }
