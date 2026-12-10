package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"git-client-mx/internal/git"
)

// Nieuwe dependencies apart tonen (100, 104): welke pakketten een branch aan een manifest of lockfile
// toevoegt. Agents verzinnen soms een naam, die iemand anders dan kan registreren; de gebruiker hoort
// elk nieuw pakket te zien. Alleen de namen worden vergeleken, dus een andere versie telt niet, en voor
// de smells gaat er niets naar een register. Wat direct in een manifest staat, krijgt een eigen smell; de
// indirecte pakketten van een lockfile samen één per bestand. Opzoeken in een register gebeurt alleen
// op verzoek (queue_package_check.go).

const (
	// maxManifestBytes is hoe groot een manifest mag zijn om te lezen.
	maxManifestBytes = 1 << 20
	// maxLockfileBytes is hetzelfde voor een lockfile, die veel groter wordt.
	maxLockfileBytes = 8 << 20
	// maxIndirectNames is hoeveel namen de samenvatting van de indirecte pakketten noemt.
	maxIndirectNames = 5
)

// ecosystem is het register waar een naam vandaan komt.
type ecosystem int

const (
	ecoNPM ecosystem = iota + 1
	ecoComposer
	ecoGo
	ecoPyPI
	ecoCargo
	ecoNuGet
)

// packageList is wat er uit een manifest of lockfile komt, steeds naam naar versie.
type packageList struct {
	// direct zijn de dependencies van een manifest.
	direct map[string]string
	// indirect zijn de pakketten van een lockfile, en de "// indirect"-regels van go.mod.
	indirect map[string]string
	// roots zijn de namen waarvan een lockfile zelf zegt dat ze direct zijn.
	roots []string
	// resolved zijn per naam de versies die een lockfile vastlegt; "" als die er geen noemt.
	resolved map[string][]string
}

// resolve onthoudt een versie van name uit een lockfile.
func (l *packageList) resolve(name, version string) {
	if l.resolved == nil {
		l.resolved = map[string][]string{}
	}
	if !slices.Contains(l.resolved[name], version) {
		l.resolved[name] = append(l.resolved[name], version)
	}
}

// packageFile zegt hoe een bestand gelezen wordt.
type packageFile struct {
	eco  ecosystem
	lock bool
	// read geeft false als de inhoud niet te lezen is.
	read func(content []byte) (packageList, bool)
}

func (p packageFile) limit() int64 {
	if p.lock {
		return maxLockfileBytes
	}

	return maxManifestBytes
}

// parse leest de inhoud, zonder de BOM die een editor op Windows ervoor kan zetten: npm leest zo'n
// bestand gewoon.
func (p packageFile) parse(content []byte) (packageList, bool) {
	return p.read(bytes.TrimPrefix(content, []byte{0xEF, 0xBB, 0xBF}))
}

// packageFileFor herkent de manifesten en lockfiles aan hun naam.
func packageFileFor(file string) (packageFile, bool) {
	base := path.Base(file)
	switch {
	case base == "package.json":
		return packageFile{eco: ecoNPM, read: jsonDependencies("dependencies", "devDependencies", "optionalDependencies", "peerDependencies")}, true
	case base == "composer.json":
		return packageFile{eco: ecoComposer, read: jsonDependencies("require", "require-dev")}, true
	case base == "go.mod":
		return packageFile{eco: ecoGo, read: goModDependencies}, true
	case strings.HasPrefix(base, "requirements") && path.Ext(base) == ".txt":
		return packageFile{eco: ecoPyPI, read: pipDependencies}, true
	case base == "pyproject.toml":
		return packageFile{eco: ecoPyPI, read: pyprojectDependencies}, true
	case base == "Cargo.toml":
		return packageFile{eco: ecoCargo, read: cargoDependencies}, true
	case path.Ext(base) == ".csproj" || base == "Directory.Packages.props":
		return packageFile{eco: ecoNuGet, read: nugetDependencies}, true
	case base == "package-lock.json" || base == "npm-shrinkwrap.json":
		return packageFile{eco: ecoNPM, lock: true, read: npmLockPackages}, true
	case base == "composer.lock":
		return packageFile{eco: ecoComposer, lock: true, read: composerLockPackages}, true
	case base == "Cargo.lock":
		return packageFile{eco: ecoCargo, lock: true, read: tomlLockPackages(true)}, true
	case base == "poetry.lock" || base == "uv.lock":
		return packageFile{eco: ecoPyPI, lock: true, read: tomlLockPackages(false)}, true
	case base == "packages.lock.json":
		return packageFile{eco: ecoNuGet, lock: true, read: nugetLockPackages}, true
	}

	return packageFile{}, false
}

// canonicalPackage maakt van een naam de vorm waarop zijn register hem vergelijkt.
func canonicalPackage(eco ecosystem, name string) string {
	switch eco {
	case ecoPyPI:
		return strings.NewReplacer("_", "-", ".", "-").Replace(strings.ToLower(name))
	case ecoCargo:
		return strings.ReplaceAll(strings.ToLower(name), "_", "-")
	case ecoComposer, ecoNuGet:
		return strings.ToLower(name)
	case ecoNPM, ecoGo:
	}

	return name
}

// packageChange is wat één bestand erbij kreeg.
type packageChange struct {
	file string
	eco  ecosystem
	// added zijn de nieuwe directe dependencies als smells, names hun namen in dezelfde volgorde.
	added []QueueSmell
	names []string
	// specs is wat er achter elke naam stond, zoals de versie.
	specs []string
	// indirect zijn de nieuwe indirecte pakketten.
	indirect []string
	// direct zijn alle namen die dit bestand direct noemt, ook de oude.
	direct []string
	// newFile zegt dat het bestand er nog niet was.
	newFile bool
}

// comparePackages vergelijkt twee versies van een manifest of lockfile; before is nil voor een nieuw
// bestand.
func comparePackages(file string, kind packageFile, before, after []byte) packageChange {
	change := packageChange{file: file, eco: kind.eco, newFile: before == nil}
	now, ok := kind.parse(after)
	if !ok {
		return change
	}
	var old packageList
	if before != nil {
		old, ok = kind.parse(before)
		// Een onleesbare oude lockfile zou alles nieuw maken.
		if !ok && kind.lock {
			return change
		}
	}

	// Van indirect naar direct is nieuw als directe dependency, andersom niet als indirecte.
	wasDirect, known := map[string]bool{}, map[string]bool{}
	for name := range old.direct {
		wasDirect[canonicalPackage(kind.eco, name)] = true
		known[canonicalPackage(kind.eco, name)] = true
	}
	for name := range old.indirect {
		known[canonicalPackage(kind.eco, name)] = true
	}

	lines := strings.Split(string(after), "\n")
	for _, name := range slices.Sorted(maps.Keys(now.direct)) {
		change.direct = append(change.direct, name)
		if wasDirect[canonicalPackage(kind.eco, name)] {
			continue
		}
		smell := QueueSmell{Kind: SmellDependency, Pattern: clipSmell(strings.TrimSpace(name + " " + now.direct[name])), File: file}
		for i, line := range lines {
			if strings.Contains(strings.ToLower(line), strings.ToLower(name)) {
				smell.Line, smell.Text = i+1, clipSmell(line)

				break
			}
		}
		change.added = append(change.added, smell)
		change.names = append(change.names, name)
		change.specs = append(change.specs, now.direct[name])
	}
	change.direct = append(change.direct, now.roots...)
	for _, name := range slices.Sorted(maps.Keys(now.indirect)) {
		if !known[canonicalPackage(kind.eco, name)] {
			change.indirect = append(change.indirect, name)
		}
	}

	return change
}

// dropDirect haalt bij de indirecte pakketten weg wat een gewijzigd manifest direct noemt.
func dropDirect(changes []packageChange) {
	direct := map[ecosystem]map[string]bool{}
	for _, change := range changes {
		if direct[change.eco] == nil {
			direct[change.eco] = map[string]bool{}
		}
		for _, name := range change.direct {
			direct[change.eco][canonicalPackage(change.eco, name)] = true
		}
	}
	for i, change := range changes {
		changes[i].indirect = slices.DeleteFunc(change.indirect, func(name string) bool {
			return direct[change.eco][canonicalPackage(change.eco, name)]
		})
	}
}

// packageSmells maakt van de wijzigingen de smells.
func packageSmells(changes []packageChange) []QueueSmell {
	dropDirect(changes)
	var smells []QueueSmell
	for _, change := range changes {
		for i, smell := range change.added {
			smells = append(smells, smell)
			if known := lookalike(change.eco, change.names[i]); known != "" {
				smell.Kind, smell.Pattern = SmellLookalike, lookalikePattern(change.names[i], known)
				smells = append(smells, smell)
			}
		}

		indirect := change.indirect
		if len(indirect) == 0 {
			continue
		}
		for _, name := range indirect {
			if known := lookalike(change.eco, name); known != "" {
				smells = append(smells, QueueSmell{Kind: SmellLookalike, Pattern: lookalikePattern(name, known), File: change.file})
			}
		}
		smells = append(smells, QueueSmell{Kind: SmellIndirectDependency, Pattern: indirectSummary(indirect, change.newFile), File: change.file})
	}

	return smells
}

// indirectSummary telt de pakketten en noemt de eerste paar. In een nieuw bestand is niet te zeggen
// welke indirect zijn, alleen dat ze erin staan.
func indirectSummary(names []string, newFile bool) string {
	what := "indirect package"
	if newFile {
		what = "package"
	}
	if len(names) > 1 {
		what += "s"
	}
	if newFile {
		what += " in a new file"
	}
	listed := strings.Join(names[:min(len(names), maxIndirectNames)], ", ")
	if len(names) > maxIndirectNames {
		listed += ", …"
	}

	return clipSmell(fmt.Sprintf("%d %s: %s", len(names), what, listed))
}

// dependencySmells zijn de smells van wat packageChanges vindt.
func dependencySmells(ctx context.Context, runner *git.Runner, root, base, merge string, files []git.CommitFile) ([]QueueSmell, error) {
	changes, err := packageChanges(ctx, runner, root, base, merge, files)
	if err != nil {
		return nil, err
	}

	return packageSmells(changes), nil
}

// packageChanges leest van elk gewijzigd manifest en elke gewijzigde lockfile de basis en de
// proef-merge. Wat te groot is om te lezen, slaat het over.
func packageChanges(ctx context.Context, runner *git.Runner, root, base, merge string, files []git.CommitFile) ([]packageChange, error) {
	var changes []packageChange
	for _, file := range files {
		kind, ok := packageFileFor(file.Path)
		if !ok || file.Change == git.ChangeDeleted || ignoredPath(file.Path) {
			continue
		}
		after, err := runner.BlobAt(ctx, root, merge+":"+file.Path, kind.limit())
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
			before, err = runner.BlobAt(ctx, root, base+":"+old, kind.limit())
			if errors.Is(err, git.ErrBlobTooLarge) {
				continue
			}
			if err != nil {
				return nil, err
			}
			// Een leeg bestand dat er al was, is niet nieuw.
			if before == nil {
				before = []byte{}
			}
		}
		changes = append(changes, comparePackages(file.Path, kind, before, after))
	}
	dropDirect(changes)

	return changes, nil
}
