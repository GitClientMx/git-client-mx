package git

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParseCountObjects(t *testing.T) {
	t.Parallel()

	got := parseCountObjects([]byte("count: 12\nsize: 48\nin-pack: 300\npacks: 2\nsize-pack: 1024\nprune-packable: 3\ngarbage: 1\nsize-garbage: 4\nalternate: /elsewhere\n"))
	want := ObjectCounts{Loose: 12, LooseKiB: 48, Packed: 300, Packs: 2, PackKiB: 1024, Prunable: 3, Garbage: 1, GarbageKiB: 4}

	if got != want {
		t.Errorf("parseCountObjects = %+v, want %+v", got, want)
	}
}

func TestCountObjectsOfARealRepository(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "a\n")

	counts, err := NewRunner().CountObjects(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	// Een commit, een boom en een blob: losse objecten.
	if counts.Loose < 3 {
		t.Errorf("Loose = %d, want at least 3", counts.Loose)
	}
}

func TestBoolSettingKnowsLocalCustomAndUnset(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	runner := NewRunner()
	ctx := context.Background()

	setting, err := runner.BoolSetting(ctx, dir, "core.untrackedCache")
	if err != nil {
		t.Fatal(err)
	}
	if setting != (Setting{}) {
		t.Errorf("unset = %+v", setting)
	}

	git(t, dir, "config", "core.untrackedCache", "true")
	if setting, _ = runner.BoolSetting(ctx, dir, "core.untrackedCache"); !setting.Enabled || setting.Local != "true" {
		t.Errorf("true = %+v", setting)
	}

	git(t, dir, "config", "core.untrackedCache", "off")
	if setting, _ = runner.BoolSetting(ctx, dir, "core.untrackedCache"); setting.Enabled || setting.Local != "false" {
		t.Errorf("off = %+v", setting)
	}

	// core.fsmonitor mag het pad van een hook zijn: geen bool, wel aan.
	git(t, dir, "config", "core.fsmonitor", ".git/hooks/query-watchman")
	setting, err = runner.BoolSetting(ctx, dir, "core.fsmonitor")
	if err != nil {
		t.Fatal(err)
	}
	if !setting.Enabled || setting.Custom != ".git/hooks/query-watchman" {
		t.Errorf("hook = %+v", setting)
	}
}

func TestIsPartialClone(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	runner := NewRunner()

	if partial, err := runner.IsPartialClone(context.Background(), dir); err != nil || partial {
		t.Fatalf("a normal repository: partial = %v, err = %v", partial, err)
	}

	git(t, dir, "config", "extensions.partialClone", "origin")
	if partial, err := runner.IsPartialClone(context.Background(), dir); err != nil || !partial {
		t.Errorf("with extensions.partialClone: partial = %v, err = %v", partial, err)
	}
}

func TestSparseSetListAndDisable(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "root.txt", "r\n")
	commit(t, dir, "docs/guide/a.md", "a\n")
	commit(t, dir, "src/app/main.go", "m\n")
	commit(t, dir, "-odd/file.txt", "o\n")

	runner := NewRunner()
	ctx := context.Background()

	if state, err := runner.Sparse(ctx, dir); err != nil || state.Enabled {
		t.Fatalf("before: %+v, err = %v", state, err)
	}

	if err := runner.SparseSet(ctx, dir, []string{"src", "-odd"}); err != nil {
		t.Fatal(err)
	}
	state, err := runner.Sparse(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if !state.Enabled || !state.Cone || !slices.Equal(state.Dirs, []string{"-odd", "src"}) {
		t.Errorf("after set: %+v", state)
	}
	// docs is niet uitgecheckt; src en het bestand in de root wel.
	if exists(dir, "docs/guide/a.md") || !exists(dir, "src/app/main.go") || !exists(dir, "root.txt") {
		t.Error("the working folder does not follow the sparse list")
	}

	// De boom is wat in de repository staat, niet wat is uitgecheckt.
	dirs, truncated, err := runner.SparseTree(ctx, dir)
	if err != nil || truncated {
		t.Fatalf("SparseTree: %v, truncated = %v", err, truncated)
	}
	for _, want := range []string{"docs", "docs/guide", "src", "src/app"} {
		if !slices.Contains(dirs, want) {
			t.Errorf("SparseTree lacks %q: %v", want, dirs)
		}
	}

	if err := runner.SparseDisable(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if state, _ = runner.Sparse(ctx, dir); state.Enabled {
		t.Errorf("after disable: %+v", state)
	}
	if !exists(dir, "docs/guide/a.md") {
		t.Error("disable did not bring the files back")
	}
}

func TestSparseWithPatternsHasNoDirs(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a/b.txt", "b\n")
	git(t, dir, "sparse-checkout", "set", "--no-cone", "/a/")

	state, err := NewRunner().Sparse(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if !state.Enabled || state.Cone || len(state.Dirs) != 0 {
		t.Errorf("patterns: %+v", state)
	}
}

func TestMaintenanceRegistrationAndOptimise(t *testing.T) {
	ownGlobalConfig(t)
	// Zonder dit zet `maintenance start` een echte planning op de machine van wie de tests draait; git
	// gebruikt hier een nepcommando (zoals in zijn eigen tests).
	t.Setenv("GIT_TEST_MAINT_SCHEDULER", "crontab:true,systemd-timer:true,launchctl:true,schtasks:true")

	dir := newRepo(t)
	commit(t, dir, "a.txt", "a\n")
	runner := NewRunner()
	ctx := context.Background()

	if registered, err := runner.MaintenanceRegistered(ctx, dir); err != nil || registered {
		t.Fatalf("before: registered = %v, err = %v", registered, err)
	}
	if err := runner.MaintenanceStart(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if registered, err := runner.MaintenanceRegistered(ctx, dir); err != nil || !registered {
		t.Fatalf("after start: registered = %v, err = %v", registered, err)
	}
	if err := runner.MaintenanceUnregister(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if repos, err := runner.MaintenanceRepos(ctx, dir); err != nil || len(repos) != 0 {
		t.Fatalf("after unregister: %v, err = %v", repos, err)
	}

	if err := runner.Optimise(ctx, dir); err != nil {
		t.Fatalf("Optimise: %v", err)
	}
}

// exists zegt of het bestand rel in dir bestaat.
func exists(dir, rel string) bool {
	_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))

	return err == nil
}
