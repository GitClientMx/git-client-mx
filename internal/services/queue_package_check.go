package services

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/registry"
)

// De nieuwe pakketten van een branch in de publieke registers opzoeken (104). Alleen op verzoek: eerst
// PackageCheckPlan, dat niets verstuurt en zegt welke naam naar welke host zou gaan, en pas na akkoord
// van de gebruiker per naam PackageFacts. PackageFacts verstuurt alleen wat in dat plan stond. Het is
// een hint en houdt niets tegen (21), en er wordt niets van bewaard.

const (
	// maxCheckedPackages is hoeveel namen een plan hoogstens aanbiedt; de directe eerst.
	maxCheckedPackages = 60
	// maxConfigBytes is hoe groot een configuratiebestand mag zijn om te lezen.
	maxConfigBytes = 1 << 20
	// maxRequirementFiles en maxWorkspaceMembers begrenzen hoeveel bestanden er gelezen worden; bij meer
	// gaat er van dat ecosysteem niets weg.
	maxRequirementFiles = 100
	maxWorkspaceMembers = 500
)

// PackageCheckName is een nieuw pakket in het plan.
type PackageCheckName struct {
	Ecosystem registry.Ecosystem `json:"ecosystem"`
	Name      string             `json:"name"`
	// File is het manifest of de lockfile waar het in staat; Direct zegt of een manifest het noemt.
	File   string `json:"file"`
	Direct bool   `json:"direct"`
	// Hosts is waar de naam heen gaat; leeg als hij niet verstuurd mag worden.
	Hosts []string `json:"hosts"`
	// Withheld is waarom de naam niet verstuurd wordt, of "".
	Withheld string `json:"withheld"`
	// Scoped is een npm-naam met een scope: die kan privé zijn zonder dat iets dat zegt, dus de
	// gebruiker vinkt hem zelf aan.
	Scoped bool `json:"scoped"`
}

// PackageCheckPlan is wat er opgezocht kan worden voor de proef-merge Merge.
type PackageCheckPlan struct {
	Merge string             `json:"merge"`
	Names []PackageCheckName `json:"names"`
	// Omitted is hoeveel namen niet in het plan passen.
	Omitted int `json:"omitted"`
}

// packageCheck is wat de wachtrij voor het opzoeken bijhoudt.
type packageCheck struct {
	client *registry.Client
	// user voegt de configuratie van de gebruiker en de omgeving toe.
	user func(*registry.Config)
	// plans is per worktree het laatst gemaakte plan; onder MergeQueue.mu.
	plans map[string]PackageCheckPlan
}

func newPackageCheck() packageCheck {
	return packageCheck{client: registry.New(registry.Public()), user: userRegistryConfig, plans: map[string]PackageCheckPlan{}}
}

var registryEcosystems = map[ecosystem]registry.Ecosystem{
	ecoNPM: registry.NPM, ecoComposer: registry.Packagist, ecoGo: registry.Go,
	ecoPyPI: registry.PyPI, ecoCargo: registry.Crates, ecoNuGet: registry.NuGet,
}

// PackageCheckPlan zegt welke nieuwe pakketten van de branch in worktree opgezocht kunnen worden en
// waar elke naam heen zou gaan. Het leest alleen git en configuratiebestanden en verstuurt niets.
func (q *MergeQueue) PackageCheckPlan(ctx context.Context, root, worktree string) (PackageCheckPlan, error) {
	item, err := q.packageItem(ctx, root, worktree)
	if err != nil {
		return PackageCheckPlan{}, err
	}

	runner := q.workspace.git
	files, err := runner.CommitFiles(ctx, root, item.Merge, []string{item.Base})
	if err != nil {
		return PackageCheckPlan{}, toError(err)
	}
	changes, err := packageChanges(ctx, runner, root, item.Base, item.Merge, files)
	if err != nil {
		return PackageCheckPlan{}, toError(err)
	}
	config, err := q.registryConfig(ctx, root, item, changes)
	if err != nil {
		return PackageCheckPlan{}, toError(err)
	}

	plan := PackageCheckPlan{Merge: item.Merge, Names: []PackageCheckName{}}
	seen := map[string]bool{}
	add := func(eco ecosystem, name, file string, direct bool) {
		target := registryEcosystems[eco]
		id := string(target) + "\n" + canonicalPackage(eco, name)
		// Een regel met een adres is geen naam, en er kan een wachtwoord in staan.
		if seen[id] || strings.Contains(name, ":") {
			return
		}
		seen[id] = true
		if len(plan.Names) == maxCheckedPackages {
			plan.Omitted++

			return
		}
		entry := PackageCheckName{Ecosystem: target, Name: name, File: file, Direct: direct, Hosts: []string{}, Withheld: config.Withheld(target, name)}
		if entry.Withheld == "" {
			entry.Hosts = q.packages.client.Hosts(target)
			entry.Scoped = target == registry.NPM && strings.HasPrefix(name, "@")
		}
		plan.Names = append(plan.Names, entry)
	}
	for _, change := range changes {
		for i, name := range change.names {
			if alias := registry.NPMAlias(change.specs[i]); change.eco == ecoNPM && alias != "" {
				name = alias
			}
			add(change.eco, name, change.file, true)
		}
	}
	for _, change := range changes {
		for _, name := range change.indirect {
			add(change.eco, name, change.file, false)
		}
	}

	q.mu.Lock()
	q.packages.plans[pathKey(item.Path)] = plan
	q.mu.Unlock()

	return plan, nil
}

// PackageFacts zoekt één pakket uit het plan van worktree op. Roep het alleen aan nadat de gebruiker
// met dat plan akkoord ging: de naam gaat naar het publieke register.
func (q *MergeQueue) PackageFacts(ctx context.Context, worktree, merge string, eco registry.Ecosystem, name string) (registry.Facts, error) {
	q.mu.Lock()
	plan := q.packages.plans[pathKey(worktree)]
	q.mu.Unlock()

	allowed := plan.Merge == merge && slices.ContainsFunc(plan.Names, func(entry PackageCheckName) bool {
		return entry.Ecosystem == eco && entry.Name == name && entry.Withheld == ""
	})
	if !allowed {
		return registry.Facts{}, toError(errors.New("this package is not in the list you agreed to; open the check again"))
	}

	return q.packages.client.Lookup(ctx, eco, name), nil
}

// packageItem is het item van worktree, dat een proef-merge moet hebben.
func (q *MergeQueue) packageItem(ctx context.Context, root, worktree string) (QueueItem, error) {
	list, err := q.List(ctx, root)
	if err != nil {
		return QueueItem{}, err
	}
	for _, item := range list.Items {
		if pathKey(item.Path) == pathKey(worktree) && item.Merge != "" {
			return item, nil
		}
	}

	return QueueItem{}, toError(errors.New("this branch has no trial merge to check"))
}

// projectConfigFiles zijn de bestanden die in een map iets over registers of herkomst kunnen zeggen.
var projectConfigFiles = []string{
	".npmrc", ".yarnrc", ".yarnrc.yml", "package.json", "package-lock.json", "pip.conf", "pip.ini", "pyproject.toml", "uv.toml",
	"nuget.config", "NuGet.config", "NuGet.Config", ".cargo/config.toml", ".cargo/config", "Cargo.toml", "composer.json", "go.mod",
	"bunfig.toml", "pnpm-workspace.yaml",
}

// inheritedConfigFiles lezen NuGet en Cargo ook uit elke map boven de repository.
var inheritedConfigFiles = []string{"nuget.config", "NuGet.config", "NuGet.Config", ".cargo/config.toml", ".cargo/config"}

// registryConfig leest wat het project en de gebruiker over registers zeggen. Van het project: de map
// van elk gewijzigd manifest en alles erboven, in de basis, in de proef-merge en op schijf (een .npmrc
// staat vaak niet in git). Verder de requirements-bestanden daar, de pakketten van een workspace en
// de configuratie boven de repository.
func (q *MergeQueue) registryConfig(ctx context.Context, root string, item QueueItem, changes []packageChange) (*registry.Config, error) {
	config := registry.NewConfig()
	q.packages.user(config)

	candidates := map[string]bool{}
	for _, change := range changes {
		candidates[change.file] = true
		for dir := path.Dir(change.file); ; dir = path.Dir(dir) {
			for _, name := range projectConfigFiles {
				candidates[path.Join(dir, name)] = true
			}
			if dir == "." {
				break
			}
		}
	}

	for file := range candidates {
		limit := int64(maxConfigBytes)
		if kind, ok := packageFileFor(file); ok {
			limit = kind.limit()
		}
		for _, commit := range []string{item.Base, item.Merge} {
			content, err := q.workspace.git.BlobAt(ctx, root, commit+":"+file, limit)
			switch {
			case errors.Is(err, git.ErrBlobTooLarge):
				config.Unreadable(file)
			case err != nil:
				return nil, err
			case content != nil:
				config.AddFile(file, content)
			}
		}
		for _, dir := range []string{root, item.Path} {
			addConfigFile(config, filepath.Join(dir, filepath.FromSlash(file)), filepath.Base(file), limit)
		}
	}

	dirs := map[ecosystem]map[string]bool{}
	for _, change := range changes {
		if dirs[change.eco] == nil {
			dirs[change.eco] = map[string]bool{}
		}
		for dir := path.Dir(change.file); ; dir = path.Dir(dir) {
			dirs[change.eco][dir] = true
			if dir == "." {
				break
			}
		}
	}
	if err := q.readRequirements(ctx, config, root, item, dirs[ecoPyPI]); err != nil {
		return nil, err
	}
	if err := q.readWorkspaces(ctx, config, root, item, dirs[ecoNPM]); err != nil {
		return nil, err
	}
	for _, top := range []string{root, item.Path} {
		addInheritedConfig(config, filepath.FromSlash(top))
	}

	return config, nil
}

// addInheritedConfig leest de configuratie uit de mappen boven top.
func addInheritedConfig(config *registry.Config, top string) {
	for dir := filepath.Dir(top); ; dir = filepath.Dir(dir) {
		for _, name := range inheritedConfigFiles {
			file := filepath.Join(dir, filepath.FromSlash(name))
			addConfigFile(config, file, filepath.Base(file), maxConfigBytes)
		}
		if dir == filepath.Dir(dir) {
			return
		}
	}
}

// treeFiles zijn de paden in commit onder dir ("." is alles), met args voor git ls-tree.
func (q *MergeQueue) treeFiles(ctx context.Context, root, commit, dir string, args ...string) ([]string, error) {
	args = append([]string{"ls-tree", "-z", "--name-only", "--full-tree"}, args...)
	args = append(args, "--end-of-options", commit)
	if dir != "." {
		args = append(args, "--", dir+"/")
	}
	out, err := q.workspace.git.Read(ctx, root, args...)
	if err != nil {
		return nil, err
	}

	return strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 }), nil
}

// readRequirements leest elk requirements-bestand in dirs, en wat die met -r of -c insluiten: ook daar
// kan een eigen index staan. Wat niet te vinden of te lezen is, houdt PyPI tegen.
func (q *MergeQueue) readRequirements(ctx context.Context, config *registry.Config, root string, item QueueItem, dirs map[string]bool) error {
	var queue []string
	seen := map[string]bool{}
	add := func(file string) {
		if !seen[file] {
			seen[file] = true
			queue = append(queue, file)
		}
	}
	found := func(file string) {
		if kind, ok := packageFileFor(file); ok && kind.eco == ecoPyPI && path.Ext(file) == ".txt" {
			add(file)
		}
	}
	for dir := range dirs {
		for _, commit := range []string{item.Base, item.Merge} {
			files, err := q.treeFiles(ctx, root, commit, dir)
			if err != nil {
				return err
			}
			for _, file := range files {
				found(file)
			}
		}
		for _, top := range []string{root, item.Path} {
			// Een map die er op schijf niet is, heeft ook geen bestanden.
			entries, _ := os.ReadDir(filepath.Join(top, filepath.FromSlash(dir)))
			for _, entry := range entries {
				found(path.Join(dir, entry.Name()))
			}
		}
	}

	for i := 0; i < len(queue); i++ {
		file := queue[i]
		if i == maxRequirementFiles {
			config.UnreadableRequirements(file)

			break
		}
		contents, unreadable, err := q.versionsOf(ctx, root, item, file)
		if err != nil {
			return err
		}
		if unreadable || len(contents) == 0 {
			config.UnreadableRequirements(file)
		}
		for _, content := range contents {
			config.AddRequirements(file, content)
			for _, include := range registry.RequirementIncludes(content) {
				include = strings.ReplaceAll(include, `\`, "/")
				target := path.Join(path.Dir(file), include)
				// Een adres, een variabele of een pad buiten de repository is hier niet te volgen.
				if path.IsAbs(include) || strings.ContainsAny(include, ":$") || !filepath.IsLocal(filepath.FromSlash(target)) {
					config.UnreadableRequirements(include)

					continue
				}
				add(target)
			}
		}
	}

	return nil
}

// versionsOf is de inhoud van file in de basis, in de proef-merge en op schijf, voor zover het er is.
// unreadable zegt dat het ergens wel staat maar niet te lezen is.
func (q *MergeQueue) versionsOf(ctx context.Context, root string, item QueueItem, file string) (contents [][]byte, unreadable bool, err error) {
	for _, commit := range []string{item.Base, item.Merge} {
		content, err := q.workspace.git.BlobAt(ctx, root, commit+":"+file, maxConfigBytes)
		switch {
		case errors.Is(err, git.ErrBlobTooLarge):
			unreadable = true
		case err != nil:
			return nil, false, err
		case content != nil:
			contents = append(contents, content)
		}
	}
	for _, top := range []string{root, item.Path} {
		content, ok := readConfigFile(filepath.Join(top, filepath.FromSlash(file)), maxConfigBytes)
		unreadable = unreadable || !ok
		if content != nil {
			contents = append(contents, content)
		}
	}

	return contents, unreadable, nil
}

// readWorkspaces houdt de namen van de pakketten uit een workspace tegen: een eis als "*" zegt niet
// dat zo'n pakket uit de repository zelf komt.
func (q *MergeQueue) readWorkspaces(ctx context.Context, config *registry.Config, root string, item QueueItem, dirs map[string]bool) error {
	patterns := map[string]bool{}
	for dir := range dirs {
		for _, name := range []string{"package.json", "pnpm-workspace.yaml"} {
			contents, _, err := q.versionsOf(ctx, root, item, path.Join(dir, name))
			if err != nil {
				return err
			}
			for _, content := range contents {
				for _, pattern := range registry.WorkspacePatterns(name, content) {
					patterns[path.Join(dir, pattern)] = true
				}
			}
		}
	}
	if len(patterns) == 0 {
		return nil
	}

	files, err := q.treeFiles(ctx, root, item.Merge, ".", "-r")
	if err != nil {
		return err
	}
	members := 0
	for _, file := range files {
		if path.Base(file) != "package.json" || ignoredPath(file) || !inWorkspace(path.Dir(file), patterns) {
			continue
		}
		if members++; members > maxWorkspaceMembers {
			config.Unreadable(file)

			break
		}
		content, err := q.workspace.git.BlobAt(ctx, root, item.Merge+":"+file, maxManifestBytes)
		switch {
		case errors.Is(err, git.ErrBlobTooLarge):
			config.Unreadable(file)
		case err != nil:
			return err
		default:
			config.AddWorkspaceMember(content)
		}
	}

	return nil
}

// inWorkspace zegt of dir onder een van de patronen valt. "**" is elke diepte; een uitsluiting ("!")
// telt niet, want een naam te veel tegenhouden kan geen kwaad.
func inWorkspace(dir string, patterns map[string]bool) bool {
	for pattern := range patterns {
		if prefix, _, deep := strings.Cut(pattern, "**"); deep {
			if strings.HasPrefix(dir+"/", prefix) {
				return true
			}
		} else if ok, err := path.Match(pattern, dir); ok && err == nil {
			return true
		}
	}

	return false
}

// addConfigFile leest een bestand van schijf, als het er is; kind is de naam die zegt hoe.
func addConfigFile(config *registry.Config, file, kind string, limit int64) {
	content, ok := readConfigFile(file, limit)
	switch {
	case !ok:
		config.Unreadable(kind)
	case content != nil:
		config.AddFile(kind, content)
	}
}

// readConfigFile is de inhoud van file, nil als het er niet is; ok is onwaar als het er wel is maar niet
// te lezen.
func readConfigFile(file string, limit int64) (content []byte, ok bool) {
	info, err := os.Stat(file)
	// Ook een map die er niet is, of een bestand waar een map verwacht werd.
	if errors.Is(err, fs.ErrNotExist) || info == nil {
		return nil, true
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, false
	}
	handle, err := os.Open(file)
	if err != nil {
		return nil, false
	}
	defer func() { _ = handle.Close() }()
	content, err = io.ReadAll(io.LimitReader(handle, limit))
	if err != nil {
		return nil, false
	}

	return content, true
}

// userRegistryConfig leest de instellingen van de gebruiker en de omgeving van de app.
func userRegistryConfig(config *registry.Config) {
	config.AddEnv(os.Environ())

	add := func(dir string, names ...string) {
		for _, name := range names {
			file := filepath.Join(dir, name)
			addConfigFile(config, file, filepath.Base(file), maxConfigBytes)
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		add(home, ".npmrc", ".yarnrc", ".yarnrc.yml", ".pip/pip.conf", "pip/pip.ini", ".config/pip/pip.conf",
			".nuget/NuGet/NuGet.Config", ".cargo/config.toml", ".cargo/config", ".composer/config.json", ".config/uv/uv.toml", ".bunfig.toml")
	}
	if cargo := os.Getenv("CARGO_HOME"); cargo != "" {
		add(cargo, "config.toml", "config")
	}
	settings, err := os.UserConfigDir()
	if err == nil {
		add(settings, "pip/pip.ini", "pip/pip.conf", "NuGet/NuGet.Config", "Composer/config.json", "composer/config.json", "npm/etc/npmrc", "uv/uv.toml")
	}
	// Bij deze bepaalt de variabele hoe het gelezen wordt, niet de naam van het bestand.
	for variable, kind := range map[string]string{"NPM_CONFIG_USERCONFIG": ".npmrc", "NPM_CONFIG_GLOBALCONFIG": "npmrc", "PIP_CONFIG_FILE": "pip.conf"} {
		if file := os.Getenv(variable); file != "" {
			addConfigFile(config, file, kind, maxConfigBytes)
		}
	}

	goEnv := os.Getenv("GOENV")
	if goEnv == "" && settings != "" {
		goEnv = filepath.Join(settings, "go", "env")
	}
	if content, err := os.ReadFile(goEnv); err == nil && len(content) <= maxConfigBytes {
		for line := range strings.SplitSeq(string(content), "\n") {
			name, value, _ := strings.Cut(strings.TrimSpace(line), "=")
			config.AddGoEnv(name, value)
		}
	}
}
