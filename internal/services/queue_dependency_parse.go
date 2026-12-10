package services

import (
	"encoding/json"
	"encoding/xml"
	"maps"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"git-client-mx/internal/registry"
)

// De manifesten en lockfiles lezen voor queue_dependency_smell.go (100, 104). Een lezer geeft false
// als de inhoud niet te lezen is.

func jsonDependencies(sections ...string) func([]byte) (packageList, bool) {
	return func(content []byte) (packageList, bool) {
		var manifest map[string]json.RawMessage
		if json.Unmarshal(content, &manifest) != nil {
			return packageList{}, false
		}
		names := map[string]string{}
		for _, section := range sections {
			var entries map[string]string
			if json.Unmarshal(manifest[section], &entries) != nil {
				continue
			}
			for name, version := range entries {
				if !platformRequirement(name) {
					names[name] = version
				}
			}
		}

		return packageList{direct: names}, true
	}
}

// platformRequirement zijn php en ext-* in composer.json: eisen aan de installatie, geen pakketten.
func platformRequirement(name string) bool {
	return name == "php" || strings.HasPrefix(name, "ext-")
}

// goModDependencies zijn de require-regels van go.mod, met "// indirect" apart.
func goModDependencies(content []byte) (packageList, bool) {
	list := packageList{direct: map[string]string{}, indirect: map[string]string{}}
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
		fields := strings.Fields(line)
		switch {
		case len(fields) < 2 || strings.HasPrefix(line, "//"):
		case strings.Contains(line, "// indirect"):
			list.indirect[fields[0]] = fields[1]
		default:
			list.direct[fields[0]] = fields[1]
		}
	}

	return list, true
}

// pipDependencies zijn de pakketregels van een requirements-bestand; opties en commentaar tellen niet.
func pipDependencies(content []byte) (packageList, bool) {
	names := map[string]string{}
	for line := range strings.SplitSeq(string(content), "\n") {
		line, _, _ = strings.Cut(strings.TrimSpace(line), "#")
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "-") {
			continue
		}
		name, version := requirement(line)
		names[name] = version
	}

	return packageList{direct: names}, true
}

// requirement splitst een eis als "Flask[async]>=2" in de naam en de rest.
func requirement(text string) (name, version string) {
	name = strings.TrimSpace(text)
	if i := strings.IndexAny(name, "=<>!~;[( @"); i > 0 {
		name, version = name[:i], strings.TrimSpace(name[i:])
	}

	return strings.ToLower(name), version
}

// tomlTable is de tabel onder keys in een gelezen TOML-document, of nil.
func tomlTable(doc map[string]any, keys ...string) map[string]any {
	for _, key := range keys {
		doc, _ = doc[key].(map[string]any)
	}

	return doc
}

// pyprojectDependencies leest de eisen volgens PEP 621 en 735, van de bouw, van Poetry en van uv.
func pyprojectDependencies(content []byte) (packageList, bool) {
	var doc map[string]any
	if _, err := toml.Decode(string(content), &doc); err != nil {
		return packageList{}, false
	}

	names := map[string]string{}
	self, _ := tomlTable(doc, "project")["name"].(string)
	requirements := func(value any) {
		entries, _ := value.([]any)
		for _, entry := range entries {
			// Een tabel, zoals {include-group = "x"}, is geen pakket.
			text, ok := entry.(string)
			if !ok {
				continue
			}
			// "zelf[test]" haalt alleen de extra's van het eigen project erbij.
			if name, version := requirement(text); canonicalPackage(ecoPyPI, name) != canonicalPackage(ecoPyPI, self) {
				names[name] = version
			}
		}
	}
	requirements(tomlTable(doc, "project")["dependencies"])
	requirements(tomlTable(doc, "build-system")["requires"])
	requirements(tomlTable(doc, "tool", "uv")["dev-dependencies"])
	for _, group := range tomlTable(doc, "project", "optional-dependencies") {
		requirements(group)
	}
	for _, group := range tomlTable(doc, "dependency-groups") {
		requirements(group)
	}
	poetryDependencies(doc, names)

	return packageList{direct: names}, true
}

// poetryDependencies voegt de tabellen van Poetry aan names toe; python zelf en eigen paden niet.
func poetryDependencies(doc map[string]any, names map[string]string) {
	tables := []map[string]any{tomlTable(doc, "tool", "poetry", "dependencies"), tomlTable(doc, "tool", "poetry", "dev-dependencies")}
	for _, group := range tomlTable(doc, "tool", "poetry", "group") {
		values, _ := group.(map[string]any)
		tables = append(tables, tomlTable(values, "dependencies"))
	}
	for _, entries := range tables {
		for name, value := range entries {
			version, _ := value.(string)
			options, _ := value.(map[string]any)
			if version == "" {
				version, _ = options["version"].(string)
			}
			if _, local := options["path"]; !local && !strings.EqualFold(name, "python") {
				names[strings.ToLower(name)] = version
			}
		}
	}
}

// cargoDependencies leest alle dependency-tabellen van Cargo.toml, ook per doel en van de workspace.
// Een eigen crate (alleen een pad) en een verwijzing naar de workspace tellen niet.
func cargoDependencies(content []byte) (packageList, bool) {
	var doc map[string]any
	if _, err := toml.Decode(string(content), &doc); err != nil {
		return packageList{}, false
	}

	roots := []map[string]any{doc, tomlTable(doc, "workspace")}
	for _, target := range tomlTable(doc, "target") {
		values, _ := target.(map[string]any)
		roots = append(roots, values)
	}

	names := map[string]string{}
	for _, root := range roots {
		for _, section := range []string{"dependencies", "dev-dependencies", "build-dependencies"} {
			for name, value := range tomlTable(root, section) {
				cargoDependency(names, name, value)
			}
		}
	}

	return packageList{direct: names}, true
}

func cargoDependency(names map[string]string, name string, value any) {
	version, _ := value.(string)
	if options, ok := value.(map[string]any); ok {
		_, local := options["path"]
		_, remote := options["git"]
		version, _ = options["version"].(string)
		if options["workspace"] == true || (local && !remote && version == "") {
			return
		}
		// Onder een andere naam: het pakket is wat er uit het register komt.
		if actual, ok := options["package"].(string); ok {
			name = actual
		}
	}
	names[name] = version
}

// nugetDependencies zijn de PackageReference-, PackageVersion- en GlobalPackageReference-elementen
// van een project of van Directory.Packages.props. Update= wijzigt alleen een bestaande verwijzing.
func nugetDependencies(content []byte) (packageList, bool) {
	var project struct {
		Groups []struct {
			Items []struct {
				XMLName xml.Name
				Include string `xml:"Include,attr"`
				Version string `xml:"Version,attr"`
				Child   string `xml:"Version"`
			} `xml:",any"`
		} `xml:"ItemGroup"`
	}
	if xml.Unmarshal(content, &project) != nil {
		return packageList{}, false
	}

	names := map[string]string{}
	for _, group := range project.Groups {
		for _, item := range group.Items {
			switch item.XMLName.Local {
			case "PackageReference", "PackageVersion", "GlobalPackageReference":
				if item.Include != "" && !strings.Contains(item.Include, "$(") {
					names[item.Include] = strings.TrimSpace(item.Version + item.Child)
				}
			}
		}
	}

	return packageList{direct: names}, true
}

// npmLockEntry is een pakket onder "packages" in package-lock.json.
type npmLockEntry struct {
	Name     string            `json:"name"`
	Version  string            `json:"version"`
	Link     bool              `json:"link"`
	Direct   map[string]string `json:"dependencies"`
	Dev      map[string]string `json:"devDependencies"`
	Optional map[string]string `json:"optionalDependencies"`
	Peer     map[string]string `json:"peerDependencies"`
}

// npmLockPackages leest package-lock.json: "packages" (versie 2 en 3), anders de geneste
// "dependencies" van versie 1.
func npmLockPackages(content []byte) (packageList, bool) {
	var lock struct {
		Packages     map[string]npmLockEntry    `json:"packages"`
		Dependencies map[string]json.RawMessage `json:"dependencies"`
	}
	if json.Unmarshal(content, &lock) != nil {
		return packageList{}, false
	}

	list := packageList{indirect: map[string]string{}}
	if len(lock.Packages) == 0 {
		npmLockTree(lock.Dependencies, &list)
	}
	for key, entry := range lock.Packages {
		i := strings.LastIndex(key, "node_modules/")
		switch {
		case i < 0:
			// Het project zelf of een workspace: wat daar staat, is direct.
			for _, names := range []map[string]string{entry.Direct, entry.Dev, entry.Optional, entry.Peer} {
				list.roots = slices.AppendSeq(list.roots, maps.Keys(names))
			}
		case entry.Link:
		default:
			name := entry.Name
			if name == "" {
				name = key[i+len("node_modules/"):]
			}
			list.indirect[name] = ""
			list.resolve(name, entry.Version)
		}
	}

	return list, true
}

func npmLockTree(entries map[string]json.RawMessage, list *packageList) {
	for name, raw := range entries {
		var entry struct {
			Version      string                     `json:"version"`
			Dependencies map[string]json.RawMessage `json:"dependencies"`
		}
		if json.Unmarshal(raw, &entry) != nil {
			continue
		}
		version := entry.Version
		// Versie 1 schrijft een alias als "npm:naam@versie": het gaat om het pakket erachter.
		if alias := registry.NPMAlias(version); alias != "" {
			name, version = alias, version[strings.LastIndex(version, "@")+1:]
		}
		list.indirect[name] = ""
		list.resolve(name, version)
		npmLockTree(entry.Dependencies, list)
	}
}

func composerLockPackages(content []byte) (packageList, bool) {
	type entry struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	var lock struct {
		Packages []entry `json:"packages"`
		Dev      []entry `json:"packages-dev"`
	}
	if json.Unmarshal(content, &lock) != nil {
		return packageList{}, false
	}

	list := packageList{indirect: map[string]string{}}
	for _, pkg := range slices.Concat(lock.Packages, lock.Dev) {
		list.indirect[pkg.Name] = ""
		list.resolve(pkg.Name, pkg.Version)
	}

	return list, true
}

// tomlLockPackages leest de [[package]]-tabellen van Cargo.lock, poetry.lock en uv.lock. De eigen
// crates en projecten vallen weg: in uv.lock hebben die een lokale source, in Cargo.lock geen
// (needsSource).
func tomlLockPackages(needsSource bool) func([]byte) (packageList, bool) {
	return func(content []byte) (packageList, bool) {
		var lock struct {
			Package []struct {
				Name    string `toml:"name"`
				Version string `toml:"version"`
				Source  any    `toml:"source"`
			} `toml:"package"`
		}
		if _, err := toml.Decode(string(content), &lock); err != nil {
			return packageList{}, false
		}

		list := packageList{indirect: map[string]string{}}
		for _, pkg := range lock.Package {
			source, _ := pkg.Source.(map[string]any)
			_, editable := source["editable"]
			_, virtual := source["virtual"]
			_, directory := source["directory"]
			if editable || virtual || directory || (needsSource && pkg.Source == nil) {
				continue
			}
			list.indirect[pkg.Name] = ""
			list.resolve(pkg.Name, pkg.Version)
		}

		return list, true
	}
}

// nugetLockPackages leest packages.lock.json: per framework de pakketten, zonder de eigen projecten.
func nugetLockPackages(content []byte) (packageList, bool) {
	var lock struct {
		Dependencies map[string]map[string]struct {
			Type     string `json:"type"`
			Resolved string `json:"resolved"`
		} `json:"dependencies"`
	}
	if json.Unmarshal(content, &lock) != nil {
		return packageList{}, false
	}

	list := packageList{indirect: map[string]string{}}
	for _, framework := range lock.Dependencies {
		for name, pkg := range framework {
			if pkg.Type == "Project" {
				continue
			}
			if pkg.Type == "Direct" {
				list.roots = append(list.roots, name)
			}
			list.indirect[name] = ""
			list.resolve(name, pkg.Resolved)
		}
	}

	return list, true
}
