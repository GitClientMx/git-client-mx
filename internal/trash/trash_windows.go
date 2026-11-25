//go:build windows

package trash

import (
	"fmt"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procSHFileOperationW = windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW")

// Waarden uit shellapi.h.
const (
	foDelete           = 0x0003
	fofSilent          = 0x0004
	fofNoConfirmation  = 0x0010
	fofAllowUndo       = 0x0040
	fofNoErrorUI       = 0x0400
	fofWantNukeWarning = 0x4000
)

// shFileOpStruct is SHFILEOPSTRUCTW. Op 64-bit Windows heeft die de gewone uitlijning, die Go
// hier ook kiest.
type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// Move verplaatst de bestanden op paths naar de prullenbak. paths moeten absoluut zijn.
//
// Past een bestand niet in de prullenbak (bijvoorbeeld op een netwerkschijf), dan vraagt
// Windows eerst of het definitief weg mag; zegt de gebruiker nee, dan is de fout ErrAborted.
func Move(paths []string) error {
	if len(paths) == 0 {
		return nil
	}

	// pFrom is een lijst namen, elk afgesloten met een nul, met een extra nul aan het eind.
	var from []uint16
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			return fmt.Errorf("trash: path %q is not absolute", path)
		}
		name, err := windows.UTF16FromString(filepath.Clean(path))
		if err != nil {
			return err
		}
		from = append(from, name...)
	}
	from = append(from, 0)

	op := shFileOpStruct{
		wFunc:  foDelete,
		pFrom:  &from[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI | fofWantNukeWarning,
	}

	result, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	if result != 0 {
		return operationError(result)
	}
	if op.fAnyOperationsAborted != 0 {
		return ErrAborted
	}

	return nil
}

// operationError maakt een fout van wat SHFileOperation teruggaf. Naast de oude DE_-codes uit
// shellapi.h zijn dat gewone Win32-foutcodes. Een map die een ander proces als werkmap heeft,
// geeft ERROR_SHARING_VIOLATION.
func operationError(result uintptr) error {
	switch windows.Errno(result) {
	case windows.ERROR_SHARING_VIOLATION, windows.ERROR_LOCK_VIOLATION:
		return fmt.Errorf("%w (SHFileOperation code 0x%x)", ErrInUse, result)
	default:
		return fmt.Errorf("trash: SHFileOperation failed with code 0x%x", result)
	}
}
