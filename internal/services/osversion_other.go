//go:build !windows

package services

import (
	"os"
	"runtime"
	"strings"
)

// osVersion beschrijft het besturingssysteem voor het diagnosepakket: de naam uit /etc/os-release als die er is, anders
// alleen het soort (darwin, linux).
func osVersion() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return runtime.GOOS
	}

	for _, line := range strings.Split(string(data), "\n") {
		if name, found := strings.CutPrefix(line, "PRETTY_NAME="); found {
			return strings.Trim(name, `"'`)
		}
	}

	return runtime.GOOS
}
