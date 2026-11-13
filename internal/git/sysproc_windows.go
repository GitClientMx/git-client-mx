//go:build windows

package git

import "syscall"

// createNoWindow is CREATE_NO_WINDOW uit de Windows-API.
const createNoWindow = 0x08000000

// sysProcAttr voorkomt dat er bij elke git-aanroep een consolevenster opflitst: de app zelf
// heeft geen console, dus Windows zou er anders voor elk kindproces een openen.
func sysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
