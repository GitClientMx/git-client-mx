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
}

// registryConfig leest wat het project en de gebruiker over registers zeggen. Van het project: de map
// van elk gewijzigd manifest en alles erboven, in de basis, in de proef-merge en op schijf (een .npmrc
// staat vaak niet in git).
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

	return config, nil
}

// addConfigFile leest een bestand van schijf, als het er is; kind is de naam die zegt hoe.
func addConfigFile(config *registry.Config, file, kind string, limit int64) {
	info, err := os.Stat(file)
	// Ook een map die er niet is, of een bestand waar een map verwacht werd.
	if errors.Is(err, fs.ErrNotExist) || info == nil {
		return
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		config.Unreadable(kind)

		return
	}
	handle, err := os.Open(file)
	if err != nil {
		config.Unreadable(kind)

		return
	}
	defer func() { _ = handle.Close() }()
	content, err := io.ReadAll(io.LimitReader(handle, limit))
	if err != nil {
		config.Unreadable(kind)

		return
	}
	config.AddFile(kind, content)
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
			".nuget/NuGet/NuGet.Config", ".cargo/config.toml", ".cargo/config", ".composer/config.json", ".config/uv/uv.toml")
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
