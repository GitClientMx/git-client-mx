package registry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fake is een nep-register: antwoorden per pad, en wat er gevraagd werd.
type fake struct {
	mu       sync.Mutex
	requests []string
	headers  []http.Header
}

func newFake(t *testing.T, answers map[string]string) (*fake, *Client) {
	t.Helper()

	f := &fake{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r.URL.RequestURI())
		f.headers = append(f.headers, r.Header.Clone())
		f.mu.Unlock()

		answer, ok := answers[r.URL.EscapedPath()]
		if !ok {
			http.NotFound(w, r)

			return
		}
		if target, redirect := strings.CutPrefix(answer, "redirect:"); redirect {
			http.Redirect(w, r, target, http.StatusFound)

			return
		}
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(server.Close)

	client := New(Endpoints{
		NPM: server.URL, NPMDownloads: server.URL, PyPI: server.URL, Crates: server.URL,
		Go: server.URL, Packagist: server.URL, NuGet: server.URL, NuGetSearch: server.URL,
	})
	client.pause = 0

	return f, client
}

func day(t *time.Time) string {
	if t == nil {
		return "?"
	}

	return t.Format("2006-01-02")
}

// summary is Facts op één regel.
func summary(facts Facts) string {
	downloads := "?"
	if facts.Downloads != nil {
		downloads = strings.TrimSpace(strings.Repeat("I", int(*facts.Downloads)) + " " + facts.DownloadsPeriod)
	}

	return strings.Join([]string{string(facts.Status), day(facts.Created), facts.Latest, downloads, string(facts.Scripts)}, " | ")
}

func TestLookupPerEcosystem(t *testing.T) {
	t.Parallel()

	_, client := newFake(t, map[string]string{
		"/left-pad": `{"dist-tags":{"latest":"2.0.0"},"time":{"created":"2020-01-02T00:00:00Z","2.0.0":"2021-01-01T00:00:00Z"},
			"versions":{"1.0.0":{},"2.0.0":{"scripts":{"postinstall":"node x.js","test":"x"}}}}`,
		"/downloads/point/last-week/left-pad": `{"downloads":3}`,
		"/@acme%2Fui":                         `{"dist-tags":{"latest":"1.0.0"},"time":{},"versions":{"1.0.0":{}}}`,
		"/gone":                               `{"time":{"unpublished":{}}}`,
		"/pypi/flask/json": `{"info":{"version":"2"},"releases":{"1":[{"upload_time_iso_8601":"2019-05-06T00:00:00Z"}],
			"2":[{"upload_time_iso_8601":"2022-01-01T00:00:00Z"}]},"urls":[{"packagetype":"sdist"}]}`,
		"/api/v1/crates/serde":                  `{"crate":{"created_at":"2015-03-04T00:00:00Z","max_version":"1.0","recent_downloads":2}}`,
		"/github.com/!burnt!sushi/toml/@latest": `{"Version":"v1.5.0","Time":"2025-01-01T00:00:00Z"}`,
		"/packages/acme/plugin.json":            `{"package":{"time":"2018-02-03T00:00:00+00:00","type":"composer-plugin","downloads":{"monthly":4}}}`,
		"/v3/registration5-gz-semver2/serilog/index.json": `{"items":[{"items":[{"catalogEntry":{"published":"1900-01-01T00:00:00Z"}},
			{"catalogEntry":{"published":"2013-03-04T00:00:00Z"}}]}]}`,
		"/query": `{"data":[{"id":"Serilog","version":"4.0","totalDownloads":5}]}`,
	})

	for _, test := range []struct {
		eco  Ecosystem
		name string
		want string
	}{
		{NPM, "left-pad", "found | 2020-01-02 | 2.0.0 | III last week | yes"},
		{NPM, "@acme/ui", "found | ? | 1.0.0 | ? | no"},
		{NPM, "gone", "missing | ? |  | ? | unknown"},
		{NPM, "made-up", "missing | ? |  | ? | unknown"},
		{PyPI, "flask", "found | 2019-05-06 | 2 | ? | yes"},
		{Crates, "serde", "found | 2015-03-04 | 1.0 | II last 90 days | unknown"},
		{Go, "github.com/BurntSushi/toml", "found | ? | v1.5.0 | ? | no"},
		{Packagist, "Acme/Plugin", "found | 2018-02-03 |  | IIII last month | yes"},
		{NuGet, "Serilog", "found | 2013-03-04 | 4.0 | IIIII in total | unknown"},
	} {
		if got := summary(client.Lookup(context.Background(), test.eco, test.name)); got != test.want {
			t.Errorf("%s %s = %q, want %q", test.eco, test.name, got, test.want)
		}
	}
}

// Er gaat niets mee dan de naam: een vaste User-Agent, geen cookie, token of referer.
func TestRequestsCarryNothingElse(t *testing.T) {
	t.Parallel()

	f, client := newFake(t, map[string]string{"/a": "redirect:/b", "/b": `{"dist-tags":{},"versions":{"1":{}}}`})
	client.Lookup(context.Background(), NPM, "a")

	if len(f.requests) < 2 {
		t.Fatalf("requests = %q", f.requests)
	}
	for _, header := range f.headers {
		if got := header.Get("User-Agent"); got != "package-lookup/1" {
			t.Errorf("User-Agent = %q", got)
		}
		for name := range header {
			if !slices.Contains([]string{"User-Agent", "Accept", "Accept-Encoding"}, name) {
				t.Errorf("onverwachte header %s: %q", name, header.Get(name))
			}
		}
	}
}

func TestUntrustedAnswers(t *testing.T) {
	t.Parallel()

	other, _ := newFake(t, nil)
	elsewhere := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		other.mu.Lock()
		defer other.mu.Unlock()
		other.requests = append(other.requests, r.URL.Path)
	}))
	t.Cleanup(elsewhere.Close)
	f, client := newFake(t, map[string]string{
		"/pypi/away/json": "redirect:" + elsewhere.URL + "/x",
		"/pypi/junk/json": "<html>",
		"/pypi/big/json":  `{"info":{"version":"` + strings.Repeat("9", 2000) + `"}}`,
		"/huge":           `{"versions":{"1":{"x":"` + strings.Repeat("9", 2000) + `"}}}`,
		"/huge/latest":    `{"version":"3.0.0","gypfile":true}`,
		"/v3/registration5-gz-semver2/paged/index.json": `{"items":[{"@id":"` + elsewhere.URL + `/page"}]}`,
	})
	client.limit = 1000

	for _, name := range []string{"away", "junk", "big"} {
		if got := client.Lookup(context.Background(), PyPI, name); got.Status != StatusFailed || got.Error == "" {
			t.Errorf("%s = %+v", name, got)
		}
	}
	if got := summary(client.Lookup(context.Background(), NPM, "huge")); got != "found | ? | 3.0.0 | ? | yes" {
		t.Errorf("huge = %q", got)
	}
	client.Lookup(context.Background(), NuGet, "paged")
	if len(other.requests) != 0 {
		t.Errorf("de andere host kreeg %q", other.requests)
	}

	// Wat geen naam is, gaat niet de deur uit.
	before := len(f.requests)
	for _, name := range []string{"../x", "a?b=c", "a#b", "a/b/c", "git+https://user:pw@host/x", "..", ""} {
		if got := client.Lookup(context.Background(), NPM, name); got.Status != StatusFailed {
			t.Errorf("%q = %+v", name, got)
		}
	}
	if len(f.requests) != before {
		t.Errorf("toch verstuurd: %q", f.requests[before:])
	}
}

func TestConfigWithholdsNamesFromThePublicRegistry(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		file, content  string
		eco            Ecosystem
		withheld, sent string
	}{
		{".npmrc", "@acme:registry=https://npm.acme.example/\n//npm.acme.example/:_authToken=x", NPM, "@acme/ui", "react"},
		{".npmrc", "registry = https://nexus.example/npm/", NPM, "react", ""},
		{".npmrc", "registry=https://registry.npmjs.org/\n# registry=https://x.example", NPM, "", "react"},
		{".yarnrc", `"@acme:registry" "https://npm.acme.example"`, NPM, "@acme/ui", "react"},
		{".yarnrc.yml", "npmScopes:\n  acme:\n    npmRegistryServer: \"https://npm.acme.example\"\n", NPM, "@acme/ui", "react"},
		{"package.json", `{"dependencies":{"own":"file:../own","react":"^1","alias":"npm:react@1"}}`, NPM, "own", "react"},
		{"package.json", `{"dependencies":{"alias":"npm:react@1"}}`, NPM, "alias", "react"},
		{"package-lock.json", `{"packages":{"node_modules/own":{"resolved":"https://nexus.example/own.tgz"},
			"node_modules/react":{"resolved":"https://registry.npmjs.org/react.tgz"}}}`, NPM, "own", "react"},
		{"package-lock.json", `{"packages":{"node_modules/@acme/ui":{"link":true}}}`, NPM, "@acme/ui", "react"},
		{"requirements.txt", "--extra-index-url https://pypi.acme.example\nflask", PyPI, "flask", ""},
		{"requirements.txt", "own @ git+https://git.example/own\nflask", PyPI, "own", "flask"},
		{"pip.conf", "[global]\nextra-index-url =\n    https://pypi.acme.example\n", PyPI, "flask", ""},
		{"uv.toml", "index-url = \"https://x.example\"", PyPI, "flask", ""},
		{"pyproject.toml", "[[tool.uv.index]]\nurl = \"https://x.example\"\n", PyPI, "flask", ""},
		{"pyproject.toml", "[tool.poetry.dependencies]\nown = {git = \"https://x.example\"}\nflask = \"1\"\n", PyPI, "own", "flask"},
		{"uv.lock", "[[package]]\nname=\"own\"\nsource={registry=\"https://x.example\"}\n[[package]]\nname=\"flask\"\nsource={registry=\"https://pypi.org/simple\"}\n", PyPI, "own", "flask"},
		{"Cargo.toml", "[dependencies]\nown = {version=\"1\", registry=\"acme\"}\nserde = \"1\"\n", Crates, "own", "serde"},
		{".cargo/config.toml", "[source.crates-io]\nreplace-with = \"mirror\"\n", Crates, "serde", ""},
		{"composer.json", `{"repositories":[{"type":"vcs","url":"https://x.example"}]}`, Packagist, "acme/log", ""},
		{"composer.lock", `{"packages":[{"name":"acme/own"},{"name":"monolog/monolog","notification-url":"https://packagist.org/downloads/"}]}`, Packagist, "acme/own", "monolog/monolog"},
		{"nuget.config", `<configuration><packageSources><add key="a" value="https://nuget.acme.example/v3/index.json"/></packageSources></configuration>`, NuGet, "Serilog", ""},
		{"NuGet.Config", `<configuration><packageSources><add key="n" value="https://api.nuget.org/v3/index.json"/></packageSources></configuration>`, NuGet, "", "Serilog"},
		{"go.mod", "replace github.com/acme/own => ../own\n", Go, "github.com/acme/own", "github.com/spf13/cobra"},
		{"nuget.config", "<broken", NuGet, "Serilog", ""},
		{"bunfig.toml", "[install]\nregistry = \"https://nexus.example\"\n", NPM, "react", ""},
		{".bunfig.toml", "[install.scopes]\nacme = { url = \"https://npm.acme.example\", token = \"x\" }\n", NPM, "@acme/ui", "react"},
		{"bunfig.toml", "[install]\nregistry = \"https://registry.npmjs.org\"\n", NPM, "", "react"},
		{"pnpm-workspace.yaml", "packages:\n  - 'a/*'\nregistries:\n  '@acme': https://npm.acme.example\n", NPM, "@acme/ui", "react"},
		{"pnpm-workspace.yaml", "registries:\n  default: https://nexus.example\n", NPM, "react", ""},
		{"pnpm-workspace.yaml", "registry: https://nexus.example\n", NPM, "react", ""},
		{"pnpm-workspace.yaml", "packages:\n  - 'a/*'\n", NPM, "", "react"},
		{"package.json", "\ufeff{\"dependencies\":{\"own\":\"file:../own\"}}", NPM, "own", "react"},
		{"package-lock.json", `{"dependencies":{"alias":{"version":"npm:own@1.0.0","resolved":"https://nexus.example/own.tgz"}}}`, NPM, "own", "react"},
	} {
		config := NewConfig()
		config.AddFile(test.file, []byte(test.content))
		if test.withheld != "" && config.Withheld(test.eco, test.withheld) == "" {
			t.Errorf("%s %q: %s gaat toch naar het register", test.file, test.content, test.withheld)
		}
		if test.sent != "" {
			if reason := config.Withheld(test.eco, test.sent); reason != "" {
				t.Errorf("%s %q: %s tegengehouden: %s", test.file, test.content, test.sent, reason)
			}
		}
	}
}

func TestConfigFromTheEnvironment(t *testing.T) {
	t.Parallel()

	config := NewConfig()
	config.AddEnv([]string{"GOPRIVATE=github.com/acme/*,*.corp.example", "npm_config_registry=https://nexus.example", "UV_INDEX_URL=https://pypi.org/simple"})

	for _, name := range []string{"github.com/acme/secret", "git.corp.example/x", "forge.thuis.local/a/b", "mymodule/x"} {
		if config.Withheld(Go, name) == "" {
			t.Errorf("%s gaat naar de proxy", name)
		}
	}
	if reason := config.Withheld(Go, "github.com/other/x"); reason != "" {
		t.Error(reason)
	}
	if config.Withheld(NPM, "react") == "" || config.Withheld(PyPI, "flask") != "" {
		t.Error("npm hoort tegengehouden, PyPI niet")
	}

	config = NewConfig()
	config.AddGoEnv("GOPROXY", "https://goproxy.acme.example,direct")
	if config.Withheld(Go, "github.com/other/x") == "" {
		t.Error("een eigen proxy hoort alles tegen te houden")
	}
}

func TestWorkspacePatternsAndIncludes(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ file, content string }{
		{"package.json", `{"workspaces":["a/*","b"]}`},
		{"package.json", `{"workspaces":{"packages":["a/*","b"]}}`},
		{"pnpm-workspace.yaml", "packages:\n  # eigen\n  - 'a/*'\n  - b\ncatalog:\n  - c\n"},
		{"pnpm-workspace.yaml", "packages:\n- \"a/*\"\n- b\n"},
	} {
		if got := WorkspacePatterns(test.file, []byte(test.content)); !slices.Equal(got, []string{"a/*", "b"}) {
			t.Errorf("%s %q = %q", test.file, test.content, got)
		}
	}

	got := RequirementIncludes([]byte("-r a.txt\n-cb.txt\n--requirement=c.txt\n--constraint d.txt # uitleg\n--config-settings x\n# -r e.txt\nflask\n"))
	if want := []string{"a.txt", "b.txt", "c.txt", "d.txt"}; !slices.Equal(got, want) {
		t.Errorf("insluitingen = %q, want %q", got, want)
	}
}
