package services

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"

	"git-client-mx/internal/git"
)

// Nieuwe dependencies apart tonen (100): welke pakketten een branch aan een manifest toevoegt. Agents
// verzinnen soms een naam, die iemand anders dan kan registreren; de gebruiker hoort elk nieuw pakket
// te zien. Alleen de namen in het manifest worden vergeleken, dus een andere versie telt niet, en er
// gaat niets naar een register.

// maxManifestBytes is hoe groot een manifest mag zijn om te lezen.
const maxManifestBytes = 1 << 20

// manifestNames geeft per soort manifest de directe dependencies: naam naar versie.
func manifestNames(file string) func(content []byte) map[string]string {
	base := path.Base(file)
	switch {
	case base == "package.json":
		return jsonDependencies("dependencies", "devDependencies", "optionalDependencies", "peerDependencies")
	case base == "composer.json":
		return jsonDependencies("require", "require-dev")
	case base == "go.mod":
		return goModDependencies
	case strings.HasPrefix(base, "requirements") && path.Ext(base) == ".txt":
		return pipDependencies
	}

	return nil
}

func jsonDependencies(sections ...string) func([]byte) map[string]string {
	return func(content []byte) map[string]string {
		var manifest map[string]json.RawMessage
		if json.Unmarshal(content, &manifest) != nil {
			return nil
		}
		names := map[string]string{}
		for _, section := range sections {
			var entries map[string]string
			if json.Unmarshal(manifest[section], &entries) != nil {
				continue
			}
			for name, version := range entries {
				// php en ext-* in composer.json zijn eisen aan de installatie, geen pakketten.
				if name != "php" && !strings.HasPrefix(name, "ext-") {
					names[name] = version
				}
			}
		}

		return names
	}
}

// goModDependencies zijn de require-regels van go.mod zonder "// indirect".
func goModDependencies(content []byte) map[string]string {
	names := map[string]string{}
	block := false
	for line := range strings.SplitSeq(string(content), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "require (":
			block = true

			continue
		case block && line == ")":
			block = false

			continue
		case strings.HasPrefix(line, "require "):
			line = strings.TrimPrefix(line, "require ")
		case !block:
			continue
		}
		if fields := strings.Fields(line); len(fields) >= 2 && !strings.HasPrefix(line, "//") && !strings.Contains(line, "// indirect") {
			names[fields[0]] = fields[1]
		}
	}

	return names
}

// pipDependencies zijn de pakketregels van een requirements-bestand; opties en commentaar tellen niet.
func pipDependencies(content []byte) map[string]string {
	names := map[string]string{}
	for line := range strings.SplitSeq(string(content), "\n") {
		line, _, _ = strings.Cut(strings.TrimSpace(line), "#")
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "-") {
			continue
		}
		name, version := line, ""
		if i := strings.IndexAny(line, "=<>!~;[ @"); i > 0 {
			name, version = line[:i], strings.TrimSpace(line[i:])
		}
		names[strings.ToLower(name)] = version
	}

	return names
}

// addedDependencies zijn de namen in after die niet in before staan, als smells voor file.
func addedDependencies(file string, before, after []byte) []QueueSmell {
	read := manifestNames(file)
	if read == nil {
		return nil
	}
	old, names := read(before), read(after)

	var smells []QueueSmell
	lines := strings.Split(string(after), "\n")
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if _, ok := old[name]; ok {
			continue
		}
		smell := QueueSmell{Kind: SmellDependency, Pattern: clipSmell(strings.TrimSpace(name + " " + names[name])), File: file}
		for i, line := range lines {
			if strings.Contains(strings.ToLower(line), strings.ToLower(name)) {
				smell.Line, smell.Text = i+1, clipSmell(line)

				break
			}
		}
		smells = append(smells, smell)
	}

	return smells
}

// dependencySmells leest van elk gewijzigd manifest de basis en de proef-merge. Een manifest dat te
// groot is om te lezen, slaat het over.
func dependencySmells(ctx context.Context, runner *git.Runner, root, base, merge string, files []git.CommitFile) ([]QueueSmell, error) {
	var smells []QueueSmell
	for _, file := range files {
		if file.Change == git.ChangeDeleted || ignoredPath(file.Path) || manifestNames(file.Path) == nil {
			continue
		}
		after, err := runner.BlobAt(ctx, root, merge+":"+file.Path, maxManifestBytes)
		if errors.Is(err, git.ErrBlobTooLarge) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var before []byte
		if file.Change != git.ChangeAdded {
			old := file.Path
			if file.OrigPath != "" {
				old = file.OrigPath
			}
			before, err = runner.BlobAt(ctx, root, base+":"+old, maxManifestBytes)
			if errors.Is(err, git.ErrBlobTooLarge) {
				continue
			}
			if err != nil {
				return nil, err
			}
		}
		smells = append(smells, addedDependencies(file.Path, before, after)...)
	}

	return smells, nil
}
