package registry

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// Config verzamelt wat zegt dat een naam niet naar het publieke register mag: een eigen register of
// index in de configuratie van het project of de gebruiker, en pakketten die ergens anders vandaan
// komen (git, een pad, de workspace). Bij twijfel gaat de naam niet: ook een bestand dat niet te lezen
// is, houdt zijn ecosysteem tegen. Eén keer iets eigens ergens is genoeg, de voorrang van de
// pakketbeheerders wordt niet nagebootst. Van de bestanden blijft niets bewaard dan deze uitkomst.
type Config struct {
	blocked   map[Ecosystem]string
	scopes    map[string]string
	packages  map[Ecosystem]map[string]string
	goPrivate []string
}

// NewConfig is een lege Config: alles is publiek.
func NewConfig() *Config {
	return &Config{blocked: map[Ecosystem]string{}, scopes: map[string]string{}, packages: map[Ecosystem]map[string]string{}}
}

// Withheld is waarom name niet naar het publieke register gaat, of "".
func (c *Config) Withheld(eco Ecosystem, name string) string {
	if !ValidName(eco, name) {
		return "not a package name"
	}
	if reason := c.packages[eco][key(eco, name)]; reason != "" {
		return reason
	}
	if eco == NPM {
		if scope, _, ok := strings.Cut(name, "/"); ok {
			if reason := c.scopes[strings.ToLower(scope)]; reason != "" {
				return reason
			}
		}
	}
	if eco == Go {
		if reason := c.withheldModule(name); reason != "" {
			return reason
		}
	}

	return c.blocked[eco]
}

// privateSuffixes zijn de eindes van hostnamen die alleen in een eigen netwerk bestaan.
var privateSuffixes = []string{".local", ".lan", ".internal", ".home", ".corp", ".test", ".localhost", ".arpa"}

// withheldModule houdt modules tegen die GOPRIVATE noemt of die op een eigen host staan.
func (c *Config) withheldModule(name string) string {
	parts := strings.Split(name, "/")
	for _, pattern := range c.goPrivate {
		// Zoals Go: het patroon past op evenveel delen aan het begin van het pad.
		count := strings.Count(pattern, "/") + 1
		if len(parts) < count {
			continue
		}
		if ok, err := path.Match(pattern, strings.Join(parts[:count], "/")); ok || err != nil {
			return "matches GOPRIVATE, GONOPROXY or GONOSUMDB"
		}
	}
	host := strings.ToLower(parts[0])
	own := func(suffix string) bool { return strings.HasSuffix(host, suffix) }
	if !strings.Contains(host, ".") || slices.ContainsFunc(privateSuffixes, own) {
		return "not on a public host"
	}

	return ""
}

func key(eco Ecosystem, name string) string {
	switch eco {
	case PyPI:
		return strings.NewReplacer("_", "-", ".", "-").Replace(strings.ToLower(name))
	case Crates:
		return strings.ReplaceAll(strings.ToLower(name), "_", "-")
	case Packagist, NuGet:
		return strings.ToLower(name)
	case NPM, Go:
	}

	return name
}

// Withhold houdt één pakket tegen.
func (c *Config) Withhold(eco Ecosystem, name, reason string) {
	if c.packages[eco] == nil {
		c.packages[eco] = map[string]string{}
	}
	c.packages[eco][key(eco, name)] = reason
}

func (c *Config) block(eco Ecosystem, reason string) {
	if c.blocked[eco] == "" {
		c.blocked[eco] = reason
	}
}

// Unreadable meldt een bestand dat er wel is maar niet gelezen kon worden.
func (c *Config) Unreadable(file string) {
	base := path.Base(file)
	var eco Ecosystem
	switch strings.ToLower(base) {
	case ".npmrc", "npmrc", ".yarnrc", ".yarnrc.yml", "package.json", "package-lock.json", "npm-shrinkwrap.json",
		"bunfig.toml", ".bunfig.toml", "pnpm-workspace.yaml":
		eco = NPM
	case "pip.conf", "pip.ini", "pyproject.toml", "uv.toml", "poetry.lock", "uv.lock":
		eco = PyPI
	case "nuget.config":
		eco = NuGet
	case "config.toml", "config", "cargo.toml", "cargo.lock":
		eco = Crates
	case "composer.json", "composer.lock", "config.json":
		eco = Packagist
	case "go.mod":
		eco = Go
	default:
		return
	}
	c.block(eco, base+" could not be read")
}

// publicURL zegt of address op een van de publieke hosts wijst.
func publicURL(address string, hosts ...string) bool {
	parsed, err := url.Parse(strings.TrimPrefix(strings.Trim(strings.TrimSpace(address), `"'`), "sparse+"))

	return err == nil && slices.Contains(hosts, strings.ToLower(parsed.Hostname()))
}

func publicNPM(address string) bool {
	return publicURL(address, "registry.npmjs.org", "registry.yarnpkg.com")
}

func publicPyPI(address string) bool {
	return publicURL(address, "pypi.org", "pypi.python.org")
}

// AddFile leest een configuratiebestand, manifest of lockfile; andere namen doen niets. file is het
// pad of de naam; "config.json" is de globale configuratie van Composer.
func (c *Config) AddFile(file string, content []byte) {
	content = withoutBOM(content)
	base := path.Base(file)
	lower := strings.ToLower(base)
	switch {
	case lower == ".npmrc" || lower == "npmrc" || lower == ".yarnrc":
		c.npmrc(base, content)
	case lower == ".yarnrc.yml":
		c.yarnYAML(content)
	case lower == "bunfig.toml" || lower == ".bunfig.toml":
		c.bunfig(content)
	case lower == "pnpm-workspace.yaml":
		c.pnpmWorkspace(content)
	case lower == "pip.conf" || lower == "pip.ini" || (strings.HasPrefix(lower, "requirements") && path.Ext(lower) == ".txt"):
		c.pip(base, content)
	case lower == "nuget.config":
		c.nugetConfig(content)
	case lower == "config.toml" || lower == "config":
		c.cargoConfig(content)
	case lower == "composer.json" || lower == "config.json":
		c.composer(base, content)
	case lower == "composer.lock":
		c.composerLock(content)
	case lower == "package.json":
		c.packageJSON(content)
	case lower == "package-lock.json" || lower == "npm-shrinkwrap.json":
		c.npmLock(content)
	case lower == "pyproject.toml":
		c.pyproject(content)
	case lower == "uv.toml":
		c.uvConfig(content)
	case lower == "poetry.lock" || lower == "uv.lock":
		c.pythonLock(content)
	case base == "Cargo.toml":
		c.cargoManifest(content)
	case base == "Cargo.lock":
		c.cargoLock(content)
	case base == "go.mod":
		c.goMod(content)
	}
}

// withoutBOM haalt de BOM weg die een editor op Windows voor de inhoud kan zetten.
func withoutBOM(content []byte) []byte {
	return bytes.TrimPrefix(content, []byte{0xEF, 0xBB, 0xBF})
}

// bunfig leest het register en de scopes van Bun: een adres, of een tabel met "url".
func (c *Config) bunfig(content []byte) {
	var doc map[string]any
	if _, err := toml.Decode(string(content), &doc); err != nil {
		c.Unreadable("bunfig.toml")

		return
	}
	address := func(value any) string {
		if options, ok := value.(map[string]any); ok {
			value = options["url"]
		}
		text, _ := value.(string)

		return text
	}
	install := table(doc, "install")
	if value, ok := install["registry"]; ok {
		c.npmSetting("bunfig.toml", "registry", address(value))
	}
	for scope, value := range table(install, "scopes") {
		c.npmSetting("bunfig.toml", "@"+strings.TrimPrefix(scope, "@")+":registry", address(value))
	}
}

// pnpmWorkspace leest "registry" en "registries" uit pnpm-workspace.yaml, zonder YAML-lezer zoals bij
// yarnYAML.
func (c *Config) pnpmWorkspace(content []byte) {
	const source = "pnpm-workspace.yaml"
	inRegistries := false
	for line := range strings.SplitSeq(string(content), "\n") {
		trimmed := strings.TrimSpace(line)
		name, value, _ := strings.Cut(trimmed, ":")
		name, value = strings.Trim(name, `"'`), strings.TrimSpace(value)
		switch {
		case trimmed == "" || strings.HasPrefix(trimmed, "#"):
		case !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t"):
			inRegistries = name == "registries"
			if name == "registry" {
				c.npmSetting(source, "registry", value)
			}
			// Op één regel is het zo niet te lezen.
			if inRegistries && value != "" && value != "{}" {
				c.block(NPM, source+" could not be read")
			}
		case inRegistries && name == "default":
			c.npmSetting(source, "registry", value)
		case inRegistries:
			c.npmSetting(source, name+":registry", value)
		}
	}
}

// WorkspacePatterns zijn de mappen die package.json ("workspaces") of pnpm-workspace.yaml ("packages")
// als onderdeel van de workspace noemt, als patroon vanaf de map van dat bestand.
func WorkspacePatterns(file string, content []byte) []string {
	content = withoutBOM(content)
	var patterns []string
	if path.Base(file) == "pnpm-workspace.yaml" {
		inPackages := false
		for line := range strings.SplitSeq(string(content), "\n") {
			trimmed := strings.TrimSpace(line)
			item, listed := strings.CutPrefix(trimmed, "- ")
			switch {
			case trimmed == "" || strings.HasPrefix(trimmed, "#"):
			case listed && inPackages:
				patterns = append(patterns, strings.Trim(strings.TrimSpace(item), `"'`))
			case !strings.HasPrefix(line, " "):
				inPackages = trimmed == "packages:"
			}
		}

		return patterns
	}

	var manifest struct {
		Workspaces json.RawMessage `json:"workspaces"`
	}
	if json.Unmarshal(content, &manifest) != nil {
		return nil
	}
	if json.Unmarshal(manifest.Workspaces, &patterns) == nil {
		return patterns
	}
	// Yarn kent ook {"packages": [...]}.
	var object struct {
		Packages []string `json:"packages"`
	}
	if json.Unmarshal(manifest.Workspaces, &object) != nil {
		return nil
	}

	return object.Packages
}

// AddWorkspaceMember houdt de naam van een pakket uit de workspace tegen.
func (c *Config) AddWorkspaceMember(content []byte) {
	var manifest struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(withoutBOM(content), &manifest) == nil && manifest.Name != "" {
		c.Withhold(NPM, manifest.Name, "part of this project")
	}
}

// AddRequirements leest een requirements-bestand, ook een met een andere naam dat ingesloten wordt.
func (c *Config) AddRequirements(file string, content []byte) {
	c.pip(path.Base(file), withoutBOM(content))
}

// UnreadableRequirements meldt een ingesloten requirements-bestand dat niet te lezen is: daar kan een
// eigen index in staan.
func (c *Config) UnreadableRequirements(file string) {
	c.block(PyPI, path.Base(file)+" could not be read")
}

// RequirementIncludes zijn de bestanden die een requirements-bestand met -r of -c insluit.
func RequirementIncludes(content []byte) []string {
	var includes []string
	for line := range strings.SplitSeq(string(withoutBOM(content)), "\n") {
		line, _, _ = strings.Cut(strings.TrimSpace(line), " #")
		for _, option := range []string{"--requirement", "--constraint", "-r", "-c"} {
			rest, ok := strings.CutPrefix(line, option)
			// Een lange optie eindigt met een spatie of "=", een korte mag eraan vast.
			if !ok || (strings.HasPrefix(option, "--") && !strings.HasPrefix(rest, "=") && strings.TrimLeft(rest, " \t") == rest) {
				continue
			}
			if fields := strings.Fields(strings.TrimLeft(rest, " \t=")); len(fields) > 0 {
				includes = append(includes, fields[0])
			}

			break
		}
	}

	return includes
}

// npmrc leest .npmrc ("registry=…", "@scope:registry=…") en .yarnrc ("registry …").
func (c *Config) npmrc(base string, content []byte) {
	for line := range strings.SplitSeq(string(content), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		separator := "="
		if base == ".yarnrc" {
			separator = " "
		}
		if name, value, ok := strings.Cut(line, separator); ok {
			c.npmSetting(base, strings.Trim(strings.TrimSpace(name), `"`), value)
		}
	}
}

func (c *Config) npmSetting(source, name, value string) {
	if publicNPM(value) {
		return
	}
	reason := "another registry is set in " + source
	if name == "registry" {
		c.block(NPM, reason)
	} else if scope, setting, ok := strings.Cut(name, ":"); ok && setting == "registry" && strings.HasPrefix(scope, "@") {
		c.scopes[strings.ToLower(scope)] = reason
	}
}

// yarnYAML leest npmRegistryServer, ook onder npmScopes. Zonder YAML-lezer: onder welke scope een
// regel staat, volgt uit het inspringen.
func (c *Config) yarnYAML(content []byte) {
	scope, inScopes := "", false
	for line := range strings.SplitSeq(string(content), "\n") {
		trimmed := strings.TrimSpace(line)
		indented := strings.HasPrefix(line, " ")
		name, value, _ := strings.Cut(trimmed, ":")
		name, value = strings.Trim(name, `"'`), strings.TrimSpace(value)
		switch {
		case trimmed == "" || strings.HasPrefix(trimmed, "#"):
		case !indented:
			inScopes, scope = name == "npmScopes", ""
			if name == "npmRegistryServer" && !publicNPM(value) {
				c.block(NPM, "another registry is set in .yarnrc.yml")
			}
			// Een scope op één regel is zo niet te lezen.
			if inScopes && value != "" && value != "{}" {
				c.block(NPM, ".yarnrc.yml could not be read")
			}
		case inScopes && value == "" && name != "":
			scope = "@" + strings.ToLower(name)
		case inScopes && scope != "" && name == "npmRegistryServer" && !publicNPM(value):
			c.scopes[scope] = "another registry is set in .yarnrc.yml"
		}
	}
}

// pip leest de opties van pip.conf en van een requirements-bestand.
func (c *Config) pip(source string, content []byte) {
	reason := "another index is set in " + source
	// In pip.conf mag een waarde op de volgende, ingesprongen regels doorlopen.
	continued := false
	for line := range strings.SplitSeq(string(content), "\n") {
		indented := strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
		line, _, _ = strings.Cut(strings.TrimSpace(line), " #")
		fields := strings.Fields(strings.Replace(line, "=", " ", 1))
		if len(fields) == 0 {
			continue
		}
		if continued && indented {
			if !publicPyPI(fields[0]) {
				c.block(PyPI, reason)
			}

			continue
		}
		continued = false
		// "naam @ adres" of een los adres komt niet van PyPI.
		if name, _, ok := strings.Cut(line, "@"); ok {
			name, _, _ = strings.Cut(strings.TrimSpace(name), "[")
			c.Withhold(PyPI, strings.TrimSpace(name), "not installed from PyPI")
		}
		switch strings.TrimLeft(fields[0], "-") {
		case "index-url", "extra-index-url", "i":
			if len(fields) == 1 {
				continued = true
			} else if !publicPyPI(fields[1]) {
				c.block(PyPI, reason)
			}
		case "find-links", "f", "no-index":
			c.block(PyPI, reason)
		}
	}
}

func (c *Config) nugetConfig(content []byte) {
	decoder := xml.NewDecoder(bytes.NewReader(content))
	sources := false
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			c.block(NuGet, "nuget.config could not be read")

			return
		}
		switch element := token.(type) {
		case xml.StartElement:
			if element.Name.Local == "packageSources" {
				sources = true
			}
			if !sources || element.Name.Local != "add" {
				continue
			}
			for _, attribute := range element.Attr {
				if attribute.Name.Local == "value" && !publicURL(attribute.Value, "api.nuget.org", "www.nuget.org", "nuget.org") {
					c.block(NuGet, "another package source is set in nuget.config")
				}
			}
		case xml.EndElement:
			if element.Name.Local == "packageSources" {
				sources = false
			}
		}
	}
}

func (c *Config) cargoConfig(content []byte) {
	var doc struct {
		Source map[string]map[string]any `toml:"source"`
	}
	if _, err := toml.Decode(string(content), &doc); err != nil {
		c.block(Crates, "the Cargo config could not be read")

		return
	}
	if _, replaced := doc.Source["crates-io"]["replace-with"]; replaced {
		c.block(Crates, "crates.io is replaced in the Cargo config")
	}
}

func (c *Config) composer(base string, content []byte) {
	var doc struct {
		Repositories json.RawMessage `json:"repositories"`
	}
	if json.Unmarshal(content, &doc) != nil {
		c.block(Packagist, base+" could not be read")

		return
	}
	switch strings.Join(strings.Fields(string(doc.Repositories)), "") {
	case "", "null", "[]", "{}":
	default:
		c.block(Packagist, "other repositories are set in "+base)
	}
}

func (c *Config) composerLock(content []byte) {
	type entry struct {
		Name         string `json:"name"`
		Notification string `json:"notification-url"`
	}
	var lock struct {
		Packages []entry `json:"packages"`
		Dev      []entry `json:"packages-dev"`
	}
	if json.Unmarshal(content, &lock) != nil {
		c.Unreadable("composer.lock")

		return
	}
	for _, pkg := range slices.Concat(lock.Packages, lock.Dev) {
		if !publicURL(pkg.Notification, "packagist.org") {
			c.Withhold(Packagist, pkg.Name, "composer.lock does not take it from Packagist")
		}
	}
}

func (c *Config) packageJSON(content []byte) {
	var manifest map[string]json.RawMessage
	if json.Unmarshal(content, &manifest) != nil {
		c.Unreadable("package.json")

		return
	}
	for _, section := range []string{"dependencies", "devDependencies", "optionalDependencies", "peerDependencies"} {
		var entries map[string]string
		if json.Unmarshal(manifest[section], &entries) != nil {
			continue
		}
		for name, spec := range entries {
			if alias := NPMAlias(spec); alias != "" {
				// De eigen naam van een alias bestaat in het register niet.
				if alias != name {
					c.Withhold(NPM, name, "an alias for another package")
				}

				continue
			}
			// Een pad, git, een URL, "eigenaar/repo" of de workspace: niet uit het register.
			if strings.ContainsAny(spec, `/\:`) && !strings.HasPrefix(spec, "catalog:") {
				c.Withhold(NPM, name, "not installed from a registry")
			}
		}
	}
}

// NPMAlias is het pakket achter "npm:naam@versie", of "".
func NPMAlias(spec string) string {
	target, ok := strings.CutPrefix(spec, "npm:")
	if !ok {
		return ""
	}
	if at := strings.LastIndex(target, "@"); at > 0 {
		target = target[:at]
	}

	return target
}

type npmLocked struct {
	Name         string                     `json:"name"`
	Version      string                     `json:"version"`
	Resolved     string                     `json:"resolved"`
	Link         bool                       `json:"link"`
	Dependencies map[string]json.RawMessage `json:"dependencies"`
}

func (c *Config) npmLock(content []byte) {
	var lock struct {
		Packages     map[string]json.RawMessage `json:"packages"`
		Dependencies map[string]json.RawMessage `json:"dependencies"`
	}
	if json.Unmarshal(content, &lock) != nil {
		c.Unreadable("package-lock.json")

		return
	}
	for place, raw := range lock.Packages {
		var entry npmLocked
		if json.Unmarshal(raw, &entry) != nil {
			continue
		}
		i := strings.LastIndex(place, "node_modules/")
		name := entry.Name
		if name == "" && i >= 0 {
			name = place[i+len("node_modules/"):]
		}
		switch {
		case name == "":
		case i < 0 || entry.Link:
			c.Withhold(NPM, name, "part of this project")
		case entry.Resolved != "" && !publicNPM(entry.Resolved):
			c.Withhold(NPM, name, "the lockfile takes it from elsewhere")
		}
	}
	c.npmLockTree(lock.Dependencies)
}

// npmLockTree is de vorm van versie 1 (en de kopie die versie 2 ervan houdt).
func (c *Config) npmLockTree(entries map[string]json.RawMessage) {
	for name, raw := range entries {
		var entry npmLocked
		if json.Unmarshal(raw, &entry) != nil {
			continue
		}
		if entry.Resolved != "" && !publicNPM(entry.Resolved) {
			c.Withhold(NPM, name, "the lockfile takes it from elsewhere")
			// Een alias staat hier als "npm:naam@versie": ook het pakket erachter.
			if alias := NPMAlias(entry.Version); alias != "" {
				c.Withhold(NPM, alias, "the lockfile takes it from elsewhere")
			}
		}
		c.npmLockTree(entry.Dependencies)
	}
}

// table is de tabel onder keys in een gelezen TOML-document, of nil.
func table(doc map[string]any, keys ...string) map[string]any {
	for _, name := range keys {
		doc, _ = doc[name].(map[string]any)
	}

	return doc
}

// elsewhere zegt of de opties van een dependency een andere herkomst noemen.
func elsewhere(value any, keys ...string) bool {
	if list, ok := value.([]map[string]any); ok {
		return slices.ContainsFunc(list, func(item map[string]any) bool { return elsewhere(item, keys...) })
	}
	options, _ := value.(map[string]any)

	return slices.ContainsFunc(keys, func(name string) bool {
		_, ok := options[name]

		return ok
	})
}

// uvIndexKeys zijn de instellingen van uv die een eigen index noemen.
var uvIndexKeys = []string{"index", "index-url", "extra-index-url", "find-links"}

func (c *Config) uvConfig(content []byte) {
	var doc map[string]any
	if _, err := toml.Decode(string(content), &doc); err != nil {
		c.Unreadable("uv.toml")

		return
	}
	for _, name := range uvIndexKeys {
		if _, ok := doc[name]; ok {
			c.block(PyPI, "another index is set in uv.toml")
		}
	}
}

func (c *Config) pyproject(content []byte) {
	var doc map[string]any
	if _, err := toml.Decode(string(content), &doc); err != nil {
		c.Unreadable("pyproject.toml")

		return
	}

	uv, poetry := table(doc, "tool", "uv"), table(doc, "tool", "poetry")
	for _, name := range uvIndexKeys {
		if _, ok := uv[name]; ok {
			c.block(PyPI, "another index is set in pyproject.toml")
		}
	}
	if _, ok := poetry["source"]; ok {
		c.block(PyPI, "another source is set in pyproject.toml")
	}
	for name := range table(uv, "sources") {
		c.Withhold(PyPI, name, "has its own source in pyproject.toml")
	}

	groups := []map[string]any{table(poetry, "dependencies"), table(poetry, "dev-dependencies")}
	for _, group := range table(poetry, "group") {
		values, _ := group.(map[string]any)
		groups = append(groups, table(values, "dependencies"))
	}
	for _, group := range groups {
		for name, value := range group {
			if elsewhere(value, "git", "path", "url", "source") {
				c.Withhold(PyPI, name, "not installed from PyPI")
			}
		}
	}

	// "naam @ adres" in de gewone lijsten.
	lists := []any{table(doc, "project")["dependencies"], table(doc, "build-system")["requires"], uv["dev-dependencies"]}
	for _, group := range table(doc, "project", "optional-dependencies") {
		lists = append(lists, group)
	}
	for _, group := range table(doc, "dependency-groups") {
		lists = append(lists, group)
	}
	for _, list := range lists {
		entries, _ := list.([]any)
		for _, entry := range entries {
			text, _ := entry.(string)
			if name, _, ok := strings.Cut(text, "@"); ok {
				name, _, _ = strings.Cut(strings.TrimSpace(name), "[")
				c.Withhold(PyPI, strings.TrimSpace(name), "not installed from PyPI")
			}
		}
	}
}

func (c *Config) pythonLock(content []byte) {
	var lock struct {
		Package []struct {
			Name   string         `toml:"name"`
			Source map[string]any `toml:"source"`
		} `toml:"package"`
	}
	if _, err := toml.Decode(string(content), &lock); err != nil {
		c.Unreadable("uv.lock")

		return
	}
	for _, pkg := range lock.Package {
		index, _ := pkg.Source["registry"].(string)
		if pkg.Source != nil && !publicPyPI(index) {
			c.Withhold(PyPI, pkg.Name, "the lockfile takes it from elsewhere")
		}
	}
}

func (c *Config) cargoManifest(content []byte) {
	var doc map[string]any
	if _, err := toml.Decode(string(content), &doc); err != nil {
		c.Unreadable("Cargo.toml")

		return
	}
	roots := []map[string]any{doc, table(doc, "workspace")}
	for _, target := range table(doc, "target") {
		values, _ := target.(map[string]any)
		roots = append(roots, values)
	}
	for _, root := range roots {
		for _, section := range []string{"dependencies", "dev-dependencies", "build-dependencies"} {
			for name, value := range table(root, section) {
				if !elsewhere(value, "git", "path", "registry", "registry-index") {
					continue
				}
				if actual, ok := table(map[string]any{"it": value}, "it")["package"].(string); ok {
					name = actual
				}
				c.Withhold(Crates, name, "not installed from crates.io")
			}
		}
	}
}

func (c *Config) cargoLock(content []byte) {
	var lock struct {
		Package []struct {
			Name   string `toml:"name"`
			Source string `toml:"source"`
		} `toml:"package"`
	}
	if _, err := toml.Decode(string(content), &lock); err != nil {
		c.Unreadable("Cargo.lock")

		return
	}
	for _, pkg := range lock.Package {
		if pkg.Source != "registry+https://github.com/rust-lang/crates.io-index" && pkg.Source != "sparse+https://index.crates.io/" {
			c.Withhold(Crates, pkg.Name, "the lockfile takes it from elsewhere")
		}
	}
}

// goMod houdt vervangen modules tegen: die komen niet onder deze naam van de proxy.
func (c *Config) goMod(content []byte) {
	block := false
	for line := range strings.SplitSeq(string(content), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "replace (":
			block = true

			continue
		case block && line == ")":
			block = false

			continue
		case strings.HasPrefix(line, "replace "):
			line = strings.TrimPrefix(line, "replace ")
		case !block:
			continue
		}
		if fields := strings.Fields(line); len(fields) > 1 && !strings.HasPrefix(line, "//") {
			c.Withhold(Go, fields[0], "replaced in go.mod")
		}
	}
}

// AddGoEnv leest één instelling van Go, uit de omgeving of uit het bestand van "go env -w".
func (c *Config) AddGoEnv(name, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	switch name {
	case "GOPRIVATE", "GONOPROXY", "GONOSUMDB":
		for pattern := range strings.SplitSeq(value, ",") {
			if pattern = strings.Trim(strings.TrimSpace(pattern), "/"); pattern != "" && pattern != "none" {
				c.goPrivate = append(c.goPrivate, pattern)
			}
		}
	case "GOPROXY":
		first, _, _ := strings.Cut(strings.ReplaceAll(value, "|", ","), ",")
		if !publicURL(first, "proxy.golang.org") {
			c.block(Go, "GOPROXY names another proxy")
		}
	}
}

// AddEnv leest wat de omgeving over registers zegt. environment is als os.Environ().
func (c *Config) AddEnv(environment []string) {
	for _, entry := range environment {
		name, value, _ := strings.Cut(entry, "=")
		if value == "" {
			continue
		}
		switch upper := strings.ToUpper(name); upper {
		case "GOPRIVATE", "GONOPROXY", "GONOSUMDB", "GOPROXY":
			c.AddGoEnv(upper, value)
		case "NPM_CONFIG_REGISTRY", "YARN_NPM_REGISTRY_SERVER", "YARN_REGISTRY":
			c.npmSetting("the environment", "registry", value)
		case "PIP_INDEX_URL", "PIP_EXTRA_INDEX_URL", "UV_INDEX_URL", "UV_EXTRA_INDEX_URL", "UV_DEFAULT_INDEX", "UV_INDEX":
			if slices.ContainsFunc(strings.Fields(value), func(address string) bool { return !publicPyPI(address) }) {
				c.block(PyPI, "another index is set in the environment")
			}
		case "PIP_FIND_LINKS", "UV_FIND_LINKS", "PIP_NO_INDEX":
			c.block(PyPI, "another index is set in the environment")
		case "CARGO_SOURCE_CRATES_IO_REPLACE_WITH":
			c.block(Crates, "crates.io is replaced in the environment")
		}
	}
}
