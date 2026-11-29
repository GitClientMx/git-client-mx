//go:build !windows

package voice

import "syscall"

// sysProcAttr is buiten Windows niet nodig.
func sysProcAttr() *syscall.SysProcAttr {
	return nil
}
