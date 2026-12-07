package osv

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/registry"
)

func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()

	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, content := range files {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	return buffer.Bytes()
}

// fake is een Store tegen een eigen server die body geeft.
func fake(t *testing.T, body *[]byte, requests *[]string) *Store {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, r.URL.Path)
		w.Header().Set("Last-Modified", "Mon, 07 Dec 2026 14:34:04 GMT")
		_, _ = w.Write(*body)
	}))
	t.Cleanup(server.Close)

	return New(filepath.Join(t.TempDir(), "osv"), server.URL)
}

func ids(advisories []Advisory) string {
	var found []string
	for _, advisory := range advisories {
		found = append(found, advisory.ID)
	}
	slices.Sort(found)

	return strings.Join(found, " ")
}

func TestDownloadAndQuery(t *testing.T) {
	t.Parallel()

	body := archive(t, map[string]string{
		"GHSA-1.json": `{"id":"GHSA-1","summary":"bad\n\u202ething","database_specific":{"severity":"HIGH"},"affected":[
			{"package":{"ecosystem":"npm","name":"lodash"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"4.17.21"}]}]}]}`,
		"MAL-2.json":        `{"id":"MAL-2","affected":[{"package":{"ecosystem":"npm","name":"evil"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"}]}]}]}`,
		"GHSA-3.json":       `{"id":"GHSA-3","withdrawn":"2026-01-01T00:00:00Z","affected":[{"package":{"ecosystem":"npm","name":"lodash"},"versions":["4.0.0"]}]}`,
		"../../GHSA-4.json": `{"id":"../up","affected":[]}`,
		"broken.json":       `{`,
		"notes.txt":         `not read`,
	})
	var requests []string
	store := fake(t, &body, &requests)
	ctx := context.Background()

	if _, err := store.Query(ctx, registry.NPM, []Package{{Name: "lodash", Version: "1.0.0"}}); !errors.Is(err, ErrNotDownloaded) {
		t.Fatalf("without a copy: %v", err)
	}
	if len(requests) != 0 {
		t.Fatal("nothing may be fetched before Update")
	}
	if err := store.Update(ctx, registry.NPM); err != nil {
		t.Fatal(err)
	}
	if want := []string{"/npm/all.zip"}; !slices.Equal(requests, want) {
		t.Errorf("requests = %q", requests)
	}

	database := store.Databases()[0]
	if database.Downloaded == nil || database.Published == nil || database.Records != 2 || database.Skipped != 2 {
		t.Errorf("database = %+v", database)
	}

	matches, err := store.Query(ctx, registry.NPM, []Package{
		{Name: "lodash", Version: "4.17.20"},
		{Name: "lodash", Version: "4.17.21"},
		{Name: "lodash"},
		{Name: "evil"},
		{Name: "lodash", Version: "git+x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, match := range matches {
		got = append(got, ids(match.Affected)+"|"+ids(match.Uncertain))
	}
	want := []string{"GHSA-1|", "|", "|GHSA-1", "MAL-2|", "|GHSA-1"}
	if !slices.Equal(got, want) {
		t.Fatalf("matches = %q, want %q", got, want)
	}
	first := matches[0].Affected[0]
	if first.Summary != "bad thing" || first.Severity != "high" || first.URL != "https://osv.dev/vulnerability/GHSA-1" || !slices.Equal(first.Fixed, []string{"4.17.21"}) {
		t.Errorf("advisory = %+v", first)
	}

	// Alleen de index en zijn gegevens blijven staan.
	files, err := os.ReadDir(store.dir)
	if err != nil || len(files) != 2 {
		t.Errorf("files = %v, %v", files, err)
	}
	if err := store.Delete(); err != nil {
		t.Fatal(err)
	}
	if store.Databases()[0].Downloaded != nil {
		t.Error("Delete left the copy")
	}
}

func TestUpdateRefusesAndKeepsTheOldCopy(t *testing.T) {
	t.Parallel()

	good := archive(t, map[string]string{"A-1.json": `{"id":"A-1","affected":[]}`})
	body := good
	var requests []string
	store := fake(t, &body, &requests)
	ctx := context.Background()
	if err := store.Update(ctx, registry.Go); err != nil {
		t.Fatal(err)
	}

	large := archive(t, map[string]string{"A-1.json": `{"id":"A-1","summary":"` + strings.Repeat("x", 5000) + `"}`})
	for name, test := range map[string]struct {
		body   []byte
		limits limits
	}{
		"not a zip":       {[]byte("hello"), defaultLimits},
		"too large":       {good, limits{zip: 10, entry: 100, unpacked: 100, index: 100, entries: 10}},
		"too many files":  {good, limits{zip: 1000, entry: 100, unpacked: 100, index: 100}},
		"entry too large": {large, limits{zip: 1000, entry: 100, unpacked: 1000, index: 1000, entries: 10}},
		"unpacks too big": {large, limits{zip: 1000, entry: 9000, unpacked: 100, index: 1000, entries: 10}},
	} {
		body, store.limits = test.body, test.limits
		if err := store.Update(ctx, registry.Go); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	files, err := os.ReadDir(store.dir)
	if err != nil || len(files) != 2 || store.Databases()[3].Records != 1 {
		t.Errorf("files = %v, %v", files, err)
	}
}

func TestVersionOrder(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		eco    registry.Ecosystem
		semver bool
		// ordered staat van laag naar hoog.
		ordered []string
	}{
		{registry.NPM, true, []string{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.1", "1.10.0"}},
		{registry.Go, true, []string{"v0.0.0-20200101000000-abcdefabcdef", "v0.0.0-20210101000000-abcdefabcdef", "v0.1.0", "v2.0.0+incompatible"}},
		{registry.PyPI, false, []string{"1.0.dev1", "1.0a1.dev1", "1.0a1", "1.0b2", "1.0rc1", "1.0", "1.0.post1.dev1", "1.0.post1", "1.0-2", "1.1", "1!0.5"}},
		{registry.Packagist, false, []string{"1.0.0-dev", "1.0.0-alpha1", "1.0.0-beta1", "1.0.0-RC1", "v1.0.0", "1.0.0-patch1", "1.0.1"}},
		{registry.NuGet, false, []string{"1.0.0-Alpha", "1.0.0-beta", "1.0.0", "1.0.0.1", "1.0.1"}},
	} {
		for i := 1; i < len(test.ordered); i++ {
			low, okLow := parseVersion(test.eco, test.ordered[i-1], test.semver)
			high, okHigh := parseVersion(test.eco, test.ordered[i], test.semver)
			if !okLow || !okHigh || compare(low, high) >= 0 || compare(high, low) <= 0 {
				t.Errorf("%s: %s should sort before %s", test.eco, test.ordered[i-1], test.ordered[i])
			}
		}
	}
}

func TestJudge(t *testing.T) {
	t.Parallel()

	ranged := func(kind string, events ...[2]string) []span { return []span{{Type: kind, Events: events}} }
	twice := ranged("SEMVER", [2]string{"fixed", "2.1.0"}, [2]string{"introduced", "2.0.0"}, [2]string{"introduced", "0"}, [2]string{"fixed", "1.5.0"})
	last := ranged("ECOSYSTEM", [2]string{"introduced", "1.0"}, [2]string{"last_affected", "1.4"})
	for _, test := range []struct {
		eco     registry.Ecosystem
		found   entry
		version string
		want    verdict
	}{
		{registry.NPM, entry{Ranges: twice}, "1.4.9", hit},
		{registry.NPM, entry{Ranges: twice}, "1.5.0", miss},
		{registry.NPM, entry{Ranges: twice}, "2.0.5", hit},
		{registry.NPM, entry{Ranges: twice}, "2.1.0", miss},
		{registry.PyPI, entry{Ranges: last}, "1.4", hit},
		{registry.PyPI, entry{Ranges: last}, "1.4.1", miss},
		{registry.PyPI, entry{Ranges: last}, "weird", unsure},
		{registry.PyPI, entry{Versions: []string{"weird"}, Ranges: last}, "weird", hit},
		{registry.NuGet, entry{Versions: []string{"1.0.0"}}, "1.0", hit},
		{registry.NuGet, entry{Versions: []string{"1.0.0"}}, "1.1", miss},
		{registry.PyPI, entry{}, "1.0", unsure},
	} {
		if got := judge(test.eco, test.found, test.version); got != test.want {
			t.Errorf("%s %s = %d, want %d", test.eco, test.version, got, test.want)
		}
	}
}
