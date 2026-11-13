//go:build !windows

package git

import "syscall"

// sysProcAttr is buiten Windows niet nodig.
func sysProcAttr() *syscall.SysProcAttr {
	return nil
}
