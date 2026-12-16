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

// submoduleFixes is per git-lijn (major.minor) de eerste patchversie met de fixes voor CVE-2024-32002 en CVE-2025-48384: een
// kloon met --recurse-submodules van een kwaadaardige repository kan anders bestanden buiten de werkmap schrijven, en zo hooks
// uitvoeren. De fixes zijn per lijn teruggezet, dus alleen "2.50.1 of nieuwer" zou een gepatchte 2.47.3 ten onrechte weigeren.
var submoduleFixes = map[int]int{43: 7, 44: 4, 45: 4, 46: 4, 47: 3, 48: 2, 49: 1, 50: 1}

// SafeForSubmoduleClone zegt of deze versie veilig `clone --recurse-submodules` doet van een repository die we niet vertrouwen.
// Een lijn die niet in de tabel staat is te oud, tenzij hij nieuwer is dan de nieuwste lijn erin. Een distro-git die de fix
// onder een ouder nummer heeft (Ubuntu 24.04 meldt 2.43.0) is hier niet van een kwetsbare te onderscheiden en geldt als
// onveilig; de melding van de kloon zegt dat erbij.
func (v Version) SafeForSubmoduleClone() bool {
	if v.Major != 2 {
		return v.Major > 2
	}
	if fix, ok := submoduleFixes[v.Minor]; ok {
		return v.Patch >= fix
	}

	return v.Minor > 50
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
