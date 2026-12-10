package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"git-client-mx/internal/registry"
)

// Het plan verstuurt niets, houdt eigen namen tegen, en daarna gaat alleen wat erin stond de deur uit.
func TestPackageCheckAsksOnlyWhatThePlanListed(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, r.URL.EscapedPath())
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)

	q := newQueueEnv(t, nil)
	q.queue.packages.client = registry.New(registry.Endpoints{NPM: server.URL, NPMDownloads: server.URL})
	// Nooit de echte configuratie van wie de test draait.
	q.queue.packages.user = func(*registry.Config) {}

	q.commit("package.json", `{"dependencies": {"react": "1"}}`)
	one := q.create("one")
	q.commitIn(one, "package.json", `{"dependencies": {"react": "1", "left-pad": "1", "@acme/ui": "1", "@open/kit": "1", "own": "file:../own"}}`)
	// Niet in git, zoals een .npmrc vaak is.
	if err := os.WriteFile(filepath.Join(q.root, ".npmrc"), []byte("@acme:registry=https://npm.acme.example/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	item := itemOf(t, q.waitFor("klaar", itemState("one", QueueReady)), "one")

	if _, err := q.queue.PackageFacts(ctx, one, item.Merge, registry.NPM, "left-pad"); err == nil {
		t.Error("zonder plan mag er niets weg")
	}
	plan, err := q.queue.PackageCheckPlan(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, name := range plan.Names {
		state := "send"
		switch {
		case name.Withheld != "":
			state = "keep"
		case name.Scoped:
			state = "ask"
		}
		got = append(got, name.Name+" "+state+" "+strings.Repeat("host", len(name.Hosts)))
	}
	slices.Sort(got)
	want := []string{"@acme/ui keep ", "@open/kit ask hosthost", "left-pad send hosthost", "own keep "}
	if !slices.Equal(got, want) {
		t.Errorf("plan = %q, want %q", got, want)
	}
	if len(requests) != 0 {
		t.Fatalf("het plan verstuurde %q", requests)
	}

	for _, refused := range []struct{ merge, name string }{{item.Merge, "@acme/ui"}, {item.Merge, "own"}, {item.Merge, "react"}, {"oud", "left-pad"}} {
		if _, err := q.queue.PackageFacts(ctx, one, refused.merge, registry.NPM, refused.name); err == nil {
			t.Errorf("%+v hoort geweigerd te worden", refused)
		}
	}
	if len(requests) != 0 {
		t.Fatalf("geweigerd en toch verstuurd: %q", requests)
	}

	facts, err := q.queue.PackageFacts(ctx, one, plan.Merge, registry.NPM, "left-pad")
	if err != nil || facts.Status != registry.StatusMissing {
		t.Errorf("facts = %+v, %v", facts, err)
	}
	if !slices.Equal(requests, []string{"/left-pad"}) {
		t.Errorf("requests = %q", requests)
	}
}

// withheldNames zet base op main, branch in een worktree, en geeft per nieuwe naam in het plan of hij
// tegengehouden wordt. above komt in de map boven de repository.
func withheldNames(t *testing.T, base, branch, above map[string]string) map[string]bool {
	t.Helper()

	q := newQueueEnv(t, nil)
	q.queue.packages.user = func(*registry.Config) {}
	write := func(dir, file, content string) {
		full := filepath.Join(dir, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(dir string, files map[string]string) {
		for file, content := range files {
			write(dir, file, content)
		}
		runIn(t, dir, "add", "--all", "--", ".")
		runIn(t, dir, "commit", "--quiet", "--allow-empty", "-m", "bestanden")
	}
	commit(q.root, base)
	for file, content := range above {
		write(filepath.Dir(q.root), file, content)
	}
	one := q.create("one")
	commit(one, branch)

	ctx := context.Background()
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("klaar", itemState("one", QueueReady))
	plan, err := q.queue.PackageCheckPlan(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	withheld := map[string]bool{}
	for _, name := range plan.Names {
		withheld[name.Name] = name.Withheld != ""
	}

	return withheld
}

// Een eigen index in een ander requirements-bestand, of in een bestand dat ingesloten wordt, houdt ook
// de namen tegen; zo ook een insluiting die niet te lezen is.
func TestPackageCheckReadsOtherRequirementsFiles(t *testing.T) {
	t.Parallel()

	const index = "--index-url https://pypi.acme.example/simple\n"
	for name, test := range map[string]struct {
		base, branch map[string]string
		withheld     bool
	}{
		"ernaast": {
			base:     map[string]string{"requirements.txt": index},
			branch:   map[string]string{"requirements-dev.txt": "acme-internal\n"},
			withheld: true,
		},
		"ingesloten met een andere naam": {
			base:     map[string]string{"deps/base.txt": index},
			branch:   map[string]string{"requirements.txt": "-r deps/base.txt\nacme-internal\n"},
			withheld: true,
		},
		"verder ingesloten": {
			base:     map[string]string{"deps/base.txt": "--constraint=pins.txt\n", "deps/pins.txt": index},
			branch:   map[string]string{"requirements.txt": "-rdeps/base.txt\nacme-internal\n"},
			withheld: true,
		},
		"insluiting ontbreekt": {
			branch:   map[string]string{"requirements.txt": "-r ../elders.txt\nacme-internal\n"},
			withheld: true,
		},
		"gewone insluiting": {
			base:   map[string]string{"deps/base.txt": "flask\n"},
			branch: map[string]string{"requirements.txt": "-r deps/base.txt\nacme-internal\n"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := withheldNames(t, test.base, test.branch, nil)
			if withheld, listed := got["acme-internal"]; !listed || withheld != test.withheld {
				t.Errorf("plan = %v, tegengehouden hoort %t", got, test.withheld)
			}
		})
	}
}

// NuGet en Cargo lezen ook de configuratie van de mappen boven de repository.
func TestPackageCheckReadsConfigAboveTheRepository(t *testing.T) {
	t.Parallel()

	got := withheldNames(t, nil,
		map[string]string{
			"App.csproj": `<Project><ItemGroup><PackageReference Include="Acme.Internal" Version="1" /></ItemGroup></Project>`,
			"Cargo.toml": "[dependencies]\nacme-core = \"1\"\n",
		},
		map[string]string{
			"nuget.config":       `<configuration><packageSources><add key="a" value="https://nuget.acme.example/v3/index.json"/></packageSources></configuration>`,
			".cargo/config.toml": "[source.crates-io]\nreplace-with = \"mirror\"\n",
		})
	if !got["Acme.Internal"] || !got["acme-core"] {
		t.Errorf("plan = %v", got)
	}
}

// Een ander pakket uit dezelfde workspace komt niet uit het register, ook al zegt de eis dat niet.
func TestPackageCheckKeepsWorkspaceMembers(t *testing.T) {
	t.Parallel()

	got := withheldNames(t,
		map[string]string{
			"package.json":            `{"private": true, "workspaces": ["packages/*"]}`,
			"yarn.lock":               "",
			"packages/a/package.json": `{"name": "acme-app"}`,
			"packages/b/package.json": `{"name": "acme-utils", "version": "1.0.0"}`,
		},
		map[string]string{"packages/a/package.json": `{"name": "acme-app", "dependencies": {"acme-utils": "*", "left-pad": "^1"}}`},
		nil)
	if !got["acme-utils"] || got["left-pad"] {
		t.Errorf("plan = %v", got)
	}
}
