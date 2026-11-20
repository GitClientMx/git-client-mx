//go:build windows

package services

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// osVersion beschrijft het besturingssysteem voor het diagnosepakket, zoals "Windows 10.0 (build 26100)". RtlGetVersion
// start geen proces en liegt niet over de versie, zoals GetVersionEx dat zonder manifest doet.
func osVersion() string {
	version := windows.RtlGetVersion()

	return fmt.Sprintf("Windows %d.%d (build %d)", version.MajorVersion, version.MinorVersion, version.BuildNumber)
}
