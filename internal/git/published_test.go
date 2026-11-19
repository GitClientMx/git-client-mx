package git

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestUnpublished(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "a.txt", "1")
	second := commit(t, dir, "a.txt", "2")
	third := commit(t, dir, "a.txt", "3")
	runner := NewRunner()
	ctx := context.Background()
	all := []string{first, second, third}

	keys := func(m map[string]bool) []string {
		return slices.Sorted(maps.Keys(m))
	}

	// Zonder remote branches en tags staat nog niets op een remote.
	got, err := runner.Unpublished(ctx, dir, all)
	if err != nil || !slices.Equal(keys(got), keys(map[string]bool{first: true, second: true, third: true})) {
		t.Fatalf("zonder remotes: %v, %v", keys(got), err)
	}

	// origin/main staat op de tweede: alleen de derde is nog niet gepusht.
	git(t, dir, "update-ref", "refs/remotes/origin/main", second)
	got, err = runner.Unpublished(ctx, dir, all)
	if err != nil || !slices.Equal(keys(got), []string{third}) {
		t.Fatalf("met origin/main op de tweede: %v, %v", keys(got), err)
	}

	// Een tag telt ook: een release-tag staat op de forge.
	git(t, dir, "tag", "v1.0", third)
	got, err = runner.Unpublished(ctx, dir, all)
	if err != nil || len(got) != 0 {
		t.Fatalf("met een tag op de derde: %v, %v", keys(got), err)
	}

	if got, err := runner.Unpublished(ctx, dir, nil); err != nil || len(got) != 0 {
		t.Errorf("zonder hashes: %v, %v", got, err)
	}
	for _, bad := range []string{"HEAD", "--all", first[:7], strings.ToUpper(first)} {
		if _, err := runner.Unpublished(ctx, dir, []string{bad}); err == nil {
			t.Errorf("Unpublished(%q) gaf geen fout", bad)
		}
	}
}

func TestStoredCredentialAsksNothing(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	ownGlobalConfig(t)
	runner := NewRunner()
	ctx := context.Background()

	// Geen helper en niemand om het te vragen: geen login, en geen wachten op een prompt.
	if _, err := runner.StoredCredential(ctx, "https://example.invalid/team/app.git"); !errors.Is(err, ErrNoCredential) {
		t.Fatalf("zonder helper: %v", err)
	}

	// Een helper die bijhoudt wat git hem vraagt. Hij mag alleen "get" horen: een "erase" (reject)
	// zou de login ook voor git zelf weggooien.
	calls := filepath.ToSlash(filepath.Join(dir, "calls"))
	git(t, dir, "config", "--global", "credential.helper", "!f() { echo \"$1\" >> '"+calls+"'; echo username=jan; echo password=geheim; }; f")

	token, err := runner.StoredCredential(ctx, "https://example.invalid/team/app.git")
	if err != nil || token != "geheim" {
		t.Fatalf("StoredCredential = %q, %v", token, err)
	}
	asked, _ := os.ReadFile(filepath.FromSlash(calls))
	if !slices.Equal(strings.Fields(string(asked)), []string{"get"}) {
		t.Errorf("de helper hoorde %q", asked)
	}
}
