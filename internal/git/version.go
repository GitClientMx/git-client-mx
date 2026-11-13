package git

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// MinimumVersion is de oudste git-versie die de app ondersteunt.
var MinimumVersion = Version{Major: 2, Minor: 40, Raw: "2.40.0"}

// Version is een git-versie zoals `git version` die meldt.
type Version struct {
	Major int
	Minor int
	Patch int
	// Raw is de versie zoals git hem noemt, inclusief een achtervoegsel als ".windows.1".
	Raw string
}

// AtLeast zegt of v gelijk aan of nieuwer dan other is.
func (v Version) AtLeast(other Version) bool {
	if v.Major != other.Major {
		return v.Major > other.Major
	}
	if v.Minor != other.Minor {
		return v.Minor > other.Minor
	}

	return v.Patch >= other.Patch
}

// ParseVersion leest de uitvoer van `git version`, bijvoorbeeld "git version 2.54.0.windows.1"
// of "git version 2.39.3 (Apple Git-146)".
func ParseVersion(output string) (Version, error) {
	fields := strings.Fields(output)
	if len(fields) < 3 || fields[0] != "git" || fields[1] != "version" {
		return Version{}, fmt.Errorf("git: unexpected version output %q", output)
	}

	raw := fields[2]
	parts := strings.Split(raw, ".")
	if len(parts) < 2 {
		return Version{}, fmt.Errorf("git: unexpected version %q", raw)
	}

	numbers := make([]int, 3)
	for i := 0; i < 3 && i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			// Alleen major en minor zijn verplicht; een patch als "rc1" telt als 0.
			if i < 2 {
				return Version{}, fmt.Errorf("git: unexpected version %q", raw)
			}

			break
		}
		numbers[i] = n
	}

	return Version{Major: numbers[0], Minor: numbers[1], Patch: numbers[2], Raw: raw}, nil
}

// Version vraagt de versie van de gevonden git op.
func (r *Runner) Version(ctx context.Context) (Version, error) {
	out, err := r.Read(ctx, "", "version")
	if err != nil {
		return Version{}, err
	}

	return ParseVersion(string(out))
}
