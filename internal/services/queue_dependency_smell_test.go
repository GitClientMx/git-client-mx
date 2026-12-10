package services

import (
	"context"
	"slices"
	"testing"
)

func TestAddedDependencies(t *testing.T) {
	t.Parallel()

	cases := []struct {
		file, before, after string
		want                []string
	}{
		{
			file:   "web/package.json",
			before: `{"dependencies": {"react": "1"}, "devDependencies": {"vite": "1"}}`,
			after:  `{"dependencies": {"react": "2", "left-pad": "^1.3.0", "vite": "1"}, "scripts": {"x": "y"}}`,
			want:   []string{"left-pad ^1.3.0"},
		},
		{file: "composer.json", before: `{}`, after: `{"require": {"php": "^8", "ext-json": "*", "acme/log": "1.0"}}`, want: []string{"acme/log 1.0"}},
		{
			file:   "go.mod",
			before: "module x\n\nrequire a.io/een v1.0.0\n",
			after:  "module x\n\nrequire (\n\ta.io/een v1.1.0\n\ta.io/twee v0.2.0\n\ta.io/drie v1.0.0 // indirect\n)\n",
			want:   []string{"a.io/twee v0.2.0"},
		},
		{file: "requirements-dev.txt", before: "Flask==1\n", after: "flask==2\n# uitleg\n-r other.txt\nrequests>=2 # http\n", want: []string{"requests >=2"}},
		{
			file:   "api/pyproject.toml",
			before: "[project]\nname = \"api\"\ndependencies = [\"Flask_Cors>=1\"]\n",
			after: "[project]\nname = \"api\"\ndependencies = [\n  \"flask-cors>=2\", # cors\n  \"httpx[http2]>=0.2\",\n]\n" +
				"[project.optional-dependencies]\ntest = [\"api[dev]\", \"pytest\"]\n" +
				"[tool.poetry.dependencies]\npython = \"^3\"\nrich = { version = \"13\" }\nlocal = { path = \"../l\" }\n",
			want: []string{"httpx [http2]>=0.2", "pytest", "rich 13"},
		},
		{
			file:   "Cargo.toml",
			before: "[dependencies]\nserde = \"1\"\n",
			after: "[dependencies]\nserde = \"1.1\"\nown = { path = \"../own\" }\nshared = { workspace = true }\n" +
				"json = { package = \"serde_json\", version = \"1\" }\n[target.'cfg(unix)'.dependencies.libc]\nversion = \"0.2\"\n",
			want: []string{"libc 0.2", "serde_json 1"},
		},
		{
			file:   "src/App.csproj",
			before: `<Project><ItemGroup><PackageReference Include="Serilog" Version="3" /></ItemGroup></Project>`,
			after: "<Project>\n<ItemGroup>\n<PackageReference Include=\"serilog\" Version=\"4\" />\n" +
				"<PackageReference Include=\"Dapper\">\n<Version>2.1</Version>\n</PackageReference>\n" +
				"<ProjectReference Include=\"../Lib.csproj\" />\n</ItemGroup>\n</Project>",
			want: []string{"Dapper 2.1"},
		},
		{
			file:   "Directory.Packages.props",
			before: `<Project />`,
			after:  `<Project><ItemGroup><PackageVersion Include="Polly" Version="8" /></ItemGroup></Project>`,
			want:   []string{"Polly 8"},
		},
		{file: "Cargo.toml", before: "", after: "not [ toml"},
		{file: "yarn.lock", before: "", after: "a@1:\n"},
		{file: "package.json", before: `{}`, after: `not json`},
	}

	for _, test := range cases {
		var got []string
		for _, smell := range smellsOf(test.file, test.before, test.after) {
			// De indirecte pakketten staan in een eigen test.
			if smell.Kind == SmellIndirectDependency {
				continue
			}
			if smell.Kind != SmellDependency || smell.File != test.file || smell.Line == 0 {
				t.Errorf("%s: smell = %+v", test.file, smell)
			}
			got = append(got, smell.Pattern)
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: got %q, want %q", test.file, got, test.want)
		}
	}
}

func smellsOf(file, before, after string) []QueueSmell {
	kind, ok := packageFileFor(file)
	if !ok {
		return nil
	}

	return packageSmells([]packageChange{comparePackages(file, kind, []byte(before), []byte(after))})
}

func TestLockfilePackages(t *testing.T) {
	t.Parallel()

	const cargoHeader = "version = 3\n"
	cases := []struct {
		file, before, after, want string
	}{
		{
			file:   "package-lock.json",
			before: `{"packages": {"": {}, "node_modules/a": {}}}`,
			after: `{"packages": {"": {"dependencies": {"direct": "1"}}, "web": {}, "node_modules/web": {"link": true},
				"node_modules/a": {}, "node_modules/direct": {}, "node_modules/a/node_modules/@s/b": {}, "node_modules/alias": {"name": "real"}}}`,
			want: "2 indirect packages: @s/b, real",
		},
		{
			file:   "package-lock.json",
			before: `{"dependencies": {"a": {"version": "1"}}}`,
			after:  `{"dependencies": {"a": {"version": "2", "dependencies": {"b": {}}}}}`,
			want:   "1 indirect package: b",
		},
		{
			file:   "composer.lock",
			before: `{"packages": []}`,
			after:  `{"packages": [{"name": "a/a"}, {"name": "b/b"}], "packages-dev": [{"name": "c/c"}, {"name": "d/d"}, {"name": "e/e"}, {"name": "f/f"}]}`,
			want:   "6 indirect packages: a/a, b/b, c/c, d/d, e/e, …",
		},
		{
			file:   "Cargo.lock",
			before: cargoHeader,
			after:  cargoHeader + "[[package]]\nname = \"own\"\n[[package]]\nname = \"itoa\"\nsource = \"registry+x\"\n",
			want:   "1 indirect package: itoa",
		},
		{
			file:  "uv.lock",
			after: "[[package]]\nname = \"own\"\nsource = { editable = \".\" }\n[[package]]\nname = \"idna\"\nsource = { registry = \"x\" }\n",
			want:  "1 indirect package: idna",
		},
		{file: "poetry.lock", after: "[[package]]\nname = \"idna\"\n", want: "1 indirect package: idna"},
		{
			file:   "packages.lock.json",
			before: `{"dependencies": {}}`,
			after:  `{"dependencies": {"net8.0": {"Own": {"type": "Project"}, "Top": {"type": "Direct"}, "Deep": {"type": "Transitive"}}}}`,
			want:   "1 indirect package: Deep",
		},
		{file: "go.mod", before: "module x\n", after: "module x\n\nrequire a.io/drie v1.0.0 // indirect\n", want: "1 indirect package: a.io/drie"},
		// Een onleesbare oude lockfile mag niet alles nieuw maken.
		{file: "composer.lock", before: "<<<", after: `{"packages": [{"name": "a/a"}]}`},
	}

	for _, test := range cases {
		var got []string
		for _, smell := range smellsOf(test.file, test.before, test.after) {
			got = append(got, string(smell.Kind)+" "+smell.Pattern)
		}
		var want []string
		if test.want != "" {
			want = []string{string(SmellIndirectDependency) + " " + test.want}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", test.file, got, want)
		}
	}
}

func TestLookalikePackages(t *testing.T) {
	t.Parallel()

	cases := []struct {
		eco        ecosystem
		name, want string
	}{
		{ecoNPM, "lodahs", "lodash"},
		{ecoNPM, "crossenv", "cross-env"},
		{ecoNPM, "expresss", "express"},
		{ecoNPM, "axois", "axios"},
		{ecoNPM, "l0dash", "lodash"},
		{ecoNPM, "@angualr/core", "@angular/core"},
		{ecoPyPI, "request", "requests"},
		{ecoPyPI, "python_dateutl", "python-dateutil"},
		{ecoCargo, "serde_jsno", "serde-json"},
		{ecoComposer, "monlog/monolog", "monolog/monolog"},
		{ecoGo, "github.com/sirupsem/logrus", "github.com/sirupsen/logrus"},
		{ecoNuGet, "Newtonsoft.Jsom", "newtonsoft.json"},
		// Bekend, gewone buren, versies en namen van dezelfde eigenaar.
		{ecoNPM, "lodash", ""},
		{ecoNPM, "preact", ""},
		{ecoNPM, "request", ""},
		{ecoNPM, "enquirer", ""},
		{ecoNPM, "reach", ""},
		{ecoNPM, "lodash-es", ""},
		{ecoNPM, "@types/nodes", ""},
		{ecoPyPI, "psycopg", ""},
		{ecoPyPI, "boto", ""},
		{ecoPyPI, "Flask_SQLAlchemy", ""},
		{ecoCargo, "serde_json", ""},
		{ecoComposer, "symfony/consoles", ""},
		{ecoGo, "github.com/go-chi/chi/v5", ""},
		{ecoGo, "gopkg.in/yaml.v2", ""},
		{ecoNuGet, "Serilog", ""},
	}

	for _, test := range cases {
		if got := lookalike(test.eco, test.name); got != test.want {
			t.Errorf("lookalike(%d, %q) = %q, want %q", test.eco, test.name, got, test.want)
		}
	}
}

// Een lookalike noemt het bekende pakket, ook als hij indirect binnenkomt, en een directe dependency
// telt in de lockfile niet nog eens.
func TestPackageSmellsAcrossFiles(t *testing.T) {
	t.Parallel()

	var changes []packageChange
	for file, content := range map[string]string{
		"composer.json": `{"require": {"monlog/monolog": "1"}}`,
		"composer.lock": `{"packages": [{"name": "monlog/monolog"}, {"name": "guzzlehtp/guzzle"}]}`,
	} {
		kind, _ := packageFileFor(file)
		changes = append(changes, comparePackages(file, kind, nil, []byte(content)))
	}

	var got []string
	for _, smell := range packageSmells(changes) {
		got = append(got, string(smell.Kind)+" "+smell.Pattern)
	}
	slices.Sort(got)
	want := []string{
		"lookalike-package guzzlehtp/guzzle looks like guzzlehttp/guzzle",
		"lookalike-package monlog/monolog looks like monolog/monolog",
		"new-dependency monlog/monolog 1",
		"new-indirect-dependency 1 package in a new file: guzzlehtp/guzzle",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Van een echte proef-merge: alleen wat de agent aan een bestaand en aan een nieuw manifest toevoegde.
func TestQueueListsNewDependencies(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	q.commit("package.json", `{"dependencies": {"react": "1"}}`)
	one := q.create("one")
	q.commitIn(one, "package.json", `{"dependencies": {"react": "1", "left-pad": "1"}}`)
	q.commitIn(one, "composer.json", `{"require": {"acme/log": "2"}}`)

	if err := q.queue.Enqueue(context.Background(), q.root, one); err != nil {
		t.Fatal(err)
	}
	list := q.waitFor("klaar", itemState("one", QueueReady))

	var got []string
	for _, smell := range itemOf(t, list, "one").Smells {
		got = append(got, string(smell.Kind)+" "+smell.File+" "+smell.Pattern)
	}
	slices.Sort(got)
	want := []string{"new-dependency composer.json acme/log 2", "new-dependency package.json left-pad 1"}
	if !slices.Equal(got, want) {
		t.Errorf("Smells = %q, want %q", got, want)
	}
}

// Een BOM, zoals een editor op Windows die zet, verbergt geen pakketten: npm leest het bestand gewoon.
func TestManifestWithByteOrderMark(t *testing.T) {
	t.Parallel()

	const bom = "\ufeff"
	for file, content := range map[string]string{
		"package.json":      `{"dependencies": {"lodahs": "1"}}`,
		"package-lock.json": `{"packages": {"node_modules/lodahs": {"version": "1.0.0"}}}`,
		"requirements.txt":  "reqeusts\n",
	} {
		got := smellsOf(file, "{}", bom+content)
		if !slices.ContainsFunc(got, func(smell QueueSmell) bool { return smell.Kind == SmellLookalike }) {
			t.Errorf("%s: smells = %+v", file, got)
		}
		kind, _ := packageFileFor(file)
		if _, ok := versionChanges(file, kind, nil, []byte(bom+content)); !ok {
			t.Errorf("%s: niet gelezen voor de kwetsbaarheden", file)
		}
	}
}
