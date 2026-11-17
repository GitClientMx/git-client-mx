package credstore

import (
	"errors"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	advapi32           = windows.NewLazySystemDLL("advapi32.dll")
	procCredEnumerateW = advapi32.NewProc("CredEnumerateW")
	procCredDeleteW    = advapi32.NewProc("CredDeleteW")
	procCredFree       = advapi32.NewProc("CredFree")
)

// credTypeGeneric is CRED_TYPE_GENERIC: wat git-helpers gebruiken, geen Windows-aanmeldgegevens.
const credTypeGeneric = 1

// credential is CREDENTIALW uit wincred.h.
type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

func list(prefix string) ([]Entry, error) {
	filter, err := windows.UTF16PtrFromString(prefix + "*")
	if err != nil {
		return nil, err
	}

	var count uint32
	var creds **credential
	ok, _, callErr := procCredEnumerateW.Call(uintptr(unsafe.Pointer(filter)), 0, uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&creds)))
	if ok == 0 {
		// Geen enkele referentie die past is geen fout.
		if errors.Is(callErr, windows.ERROR_NOT_FOUND) {
			return nil, nil
		}

		return nil, callErr
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(creds))) //nolint:errcheck // CredFree geeft niets terug.

	var entries []Entry
	for _, cred := range unsafe.Slice(creds, count) {
		if cred.Type != credTypeGeneric {
			continue
		}
		entries = append(entries, Entry{
			Target:   windows.UTF16PtrToString(cred.TargetName),
			UserName: windows.UTF16PtrToString(cred.UserName),
			Written:  time.Unix(0, cred.LastWritten.Nanoseconds()),
		})
	}

	return entries, nil
}

func remove(target string) error {
	name, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}

	ok, _, callErr := procCredDeleteW.Call(uintptr(unsafe.Pointer(name)), credTypeGeneric, 0)
	if ok == 0 && !errors.Is(callErr, windows.ERROR_NOT_FOUND) {
		return callErr
	}

	return nil
}
