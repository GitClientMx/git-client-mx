package desktop

import (
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Het klembord van Windows voor de configuratie van het MCP-endpoint, met het token erin.
// Overgenomen van docker-swarm-mx. Het klembord van Wails zet alleen CF_UNICODETEXT: dan houdt de
// klembordgeschiedenis (Win+V) het token vast nadat de app het klembord leegmaakte, en gaat het
// met de cloud-sync naar het Microsoft-account en andere apparaten. Deze versie zet de formaten
// erbij die Windows 10 en later daarvoor kennen, zoals een wachtwoordbeheerder doet.
var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	openClipboard           = user32.NewProc("OpenClipboard")
	closeClipboard          = user32.NewProc("CloseClipboard")
	emptyClipboard          = user32.NewProc("EmptyClipboard")
	setClipboardData        = user32.NewProc("SetClipboardData")
	getClipboardData        = user32.NewProc("GetClipboardData")
	registerClipboardFormat = user32.NewProc("RegisterClipboardFormatW")
	globalAlloc             = kernel32.NewProc("GlobalAlloc")
	globalFree              = kernel32.NewProc("GlobalFree")
	globalLock              = kernel32.NewProc("GlobalLock")
	globalUnlock            = kernel32.NewProc("GlobalUnlock")
	globalSize              = kernel32.NewProc("GlobalSize")
	moveMemory              = kernel32.NewProc("RtlMoveMemory")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

// privateFormats houden de tekst uit de geschiedenis, uit de cloud-sync en weg bij programma's
// die het klembord volgen.
var privateFormats = []string{"ExcludeClipboardContentFromMonitorProcessing", "CanIncludeInClipboardHistory", "CanUploadToCloudClipboard"}

// SecureClipboard is het klembord zonder geschiedenis en cloud.
type SecureClipboard struct{}

// SetText zet tekst op het klembord; leeg maakt het alleen leeg.
func (SecureClipboard) SetText(text string) bool {
	return setClipboardText(text) == nil
}

// Text is de tekst op het klembord.
func (SecureClipboard) Text() (string, bool) {
	text, err := clipboardText()

	return text, err == nil
}

// openClipboardWait: een ander programma kan het klembord even open hebben.
func openClipboardWait() error {
	var err error
	for limit := time.Now().Add(time.Second); time.Now().Before(limit); time.Sleep(10 * time.Millisecond) {
		var ok uintptr
		if ok, _, err = openClipboard.Call(0); ok != 0 {
			return nil
		}
	}

	return err
}

func setClipboardText(text string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := openClipboardWait(); err != nil {
		return err
	}
	defer func() { _, _, _ = closeClipboard.Call() }()

	if ok, _, err := emptyClipboard.Call(); ok == 0 {
		return err
	}
	if text == "" {
		return nil
	}

	data, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	if err := setData(cfUnicodeText, unsafe.Pointer(&data[0]), uintptr(len(data)*2)); err != nil {
		return err
	}

	// Een DWORD 0: "niet in de geschiedenis", "niet naar de cloud"; bij de eerste telt alleen dat
	// hij er is.
	var zero uint32
	for _, name := range privateFormats {
		format, _, err := registerClipboardFormat.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(name))))
		if format == 0 {
			return err
		}
		if err := setData(format, unsafe.Pointer(&zero), unsafe.Sizeof(zero)); err != nil {
			return err
		}
	}

	return nil
}

// setData zet een kopie van size bytes vanaf data op het geopende klembord; Windows wordt
// eigenaar van het geheugen.
func setData(format uintptr, data unsafe.Pointer, size uintptr) error {
	handle, _, err := globalAlloc.Call(gmemMoveable, size)
	if handle == 0 {
		return err
	}

	target, _, err := globalLock.Call(handle)
	if target == 0 {
		_, _, _ = globalFree.Call(handle)
		return err
	}

	_, _, _ = moveMemory.Call(target, uintptr(data), size)
	_, _, _ = globalUnlock.Call(handle)

	if ok, _, err := setClipboardData.Call(format, handle); ok == 0 {
		_, _, _ = globalFree.Call(handle)
		return err
	}

	return nil
}

func clipboardText() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := openClipboardWait(); err != nil {
		return "", err
	}
	defer func() { _, _, _ = closeClipboard.Call() }()

	handle, _, _ := getClipboardData.Call(cfUnicodeText)
	if handle == 0 {
		return "", nil
	}

	size, _, _ := globalSize.Call(handle)
	if size < 2 {
		return "", nil
	}

	source, _, err := globalLock.Call(handle)
	if source == 0 {
		return "", err
	}
	defer func() { _, _, _ = globalUnlock.Call(handle) }()

	data := make([]uint16, size/2)
	_, _, _ = moveMemory.Call(uintptr(unsafe.Pointer(&data[0])), source, size/2*2)

	return windows.UTF16ToString(data), nil
}
