package settings

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// entropy hoort bij deze app: een ander programma dat DPAPI voor dezelfde gebruiker aanroept,
// haalt met alleen het bestand de geheimen er nog niet uit.
var entropy = []byte("git-client-mx/mcp")

func protect(plain []byte) ([]byte, error) {
	return crypt(plain, func(in, salt, out *windows.DataBlob) error {
		return windows.CryptProtectData(in, nil, salt, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	})
}

func unprotect(data []byte) ([]byte, error) {
	return crypt(data, func(in, salt, out *windows.DataBlob) error {
		return windows.CryptUnprotectData(in, nil, salt, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	})
}

func crypt(data []byte, call func(in, salt, out *windows.DataBlob) error) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("nothing to encrypt or decrypt")
	}

	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]} //nolint:gosec // Een geheim van een paar honderd bytes.
	salt := windows.DataBlob{Size: uint32(len(entropy)), Data: &entropy[0]}

	var out windows.DataBlob
	if err := call(&in, &salt, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data))) //nolint:errcheck // Vrijgeven kan hier niet mislukken op een manier die telt.

	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}
