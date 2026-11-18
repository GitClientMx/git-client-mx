package desktop

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shlwapi          = windows.NewLazySystemDLL("shlwapi.dll")
	assocQueryString = shlwapi.NewProc("AssocQueryStringW")
)

const (
	// assocfIsProtocol: de naam is een protocol zoals "claude", geen extensie. Zo tellen ook de
	// protocollen van apps uit de Store mee, die niet als gewone sleutel in het register staan.
	assocfIsProtocol        = 0x00001000
	assocstrFriendlyAppName = 4
)

// OpenClaudeDesktop opent in Claude Desktop een nieuwe Claude Code-sessie met dir als werkmap.
// Claude Desktop vraagt eerst of de gebruiker die map vertrouwt, ook als hij dat eerder deed: een
// map uit een link telt daar altijd als onbekend. Kent Windows geen app voor claude://, dan
// wikkelt de fout exec.ErrNotFound in.
//
// De sessie hoort bij Claude Desktop en is geen proces van de app: anders dan bij OpenTerminal
// ziet de app niet wanneer ze stopt.
func OpenClaudeDesktop(dir string) error {
	link, err := claudeDesktopLink(dir)
	if err != nil {
		return err
	}
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return err
	}

	// AssocQueryString en ShellExecute kunnen shell-extensies laden, en die verwachten COM op de
	// thread (zie de documentatie van ShellExecute). Een goroutine heeft dat niet vanzelf, en mag
	// zolang niet naar een andere thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	switch err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); {
	case err == nil, errors.Is(err, syscall.Errno(windows.S_FALSE)):
		defer windows.CoUninitialize()
	case errors.Is(err, syscall.Errno(windows.RPC_E_CHANGED_MODE)):
		// COM draait al op deze thread, in een ander model: dat volstaat ook.
	default:
		return fmt.Errorf("CoInitializeEx: %w", err)
	}

	if !protocolRegistered("claude") {
		return fmt.Errorf("no app for claude:// links (Claude Desktop): %w", exec.ErrNotFound)
	}

	// Niet via cmd /c start: cmd leest een "&" in de link als het einde van het commando.
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

// protocolRegistered zegt of Windows een app kent voor links met het protocol name, zoals Claude
// Desktop voor claude://. Zonder zo'n app vraagt Windows bij ShellExecute om er een in de Store te
// zoeken; de app zegt dan liever zelf dat Claude Desktop ontbreekt.
func protocolRegistered(name string) bool {
	assoc, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return false
	}

	// Zonder buffer geeft AssocQueryString S_FALSE en de lengte van de naam van de app, als er
	// een is; anders een fout (ERROR_NO_ASSOCIATION).
	var size uint32
	hr, _, _ := assocQueryString.Call(assocfIsProtocol, assocstrFriendlyAppName, uintptr(unsafe.Pointer(assoc)), 0, 0, uintptr(unsafe.Pointer(&size)))

	return hr == uintptr(windows.S_OK) || hr == uintptr(windows.S_FALSE)
}
