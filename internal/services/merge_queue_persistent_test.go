package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

// A3: de tweede ronde op dezelfde repository hergebruikt de map, zet hem precies op de nieuwe
// proef-merge, en laat alleen de caches (trialKeep) staan.
func TestPersistentTrialIsReusedAndLeavesNoLeftovers(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	q.commit(".gitignore", "node_modules/\ndist/\n")
	q.commit("tracked.txt", "one\n")
	first := strings.TrimSpace(q.out("rev-parse", "HEAD"))
	q.commit("later.txt", "two\n")
	second := strings.TrimSpace(q.out("rev-parse", "HEAD"))

	lease, err := q.queue.leaseTrial(ctx, settings.TestEnvironment{}, q.root, q.root, first)
	if err != nil {
		t.Fatal(err)
	}
	if !lease.persistent || lease.reused {
		t.Fatalf("eerste ronde = %+v, wil een nieuwe blijvende map", lease)
	}
	dir := lease.dir

	// Wat een ronde achterlaat: een gewijzigd gevolgd bestand, een nieuw bestand, een build-uitvoer
	// die git negeert, en een cache.
	leftover := func(name, content string) {
		t.Helper()

		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	leftover("tracked.txt", "gewijzigd door een test\n")
	leftover("nieuw.txt", "ongevolgd")
	leftover("dist/bundle.js", "oude build")
	leftover("node_modules/pakket/index.js", "cache")
	lease.release()

	lease, err = q.queue.leaseTrial(ctx, settings.TestEnvironment{}, q.root, q.root, second)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.release()
	if !lease.persistent || !lease.reused || !lease.keptCaches || lease.dir != dir {
		t.Fatalf("tweede ronde = %+v, wil dezelfde map hergebruikt met caches", lease)
	}
	if head := strings.TrimSpace(q.out("-C", dir, "rev-parse", "HEAD")); head != second {
		t.Errorf("HEAD = %s, wil %s", head, second)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "tracked.txt")); string(got) != "one\n" { //nolint:errcheck // Een test.
		t.Errorf("tracked.txt = %q, het gewijzigde bestand hoort teruggezet", got)
	}
	for _, gone := range []string{"nieuw.txt", "dist"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); err == nil {
			t.Errorf("%s overleefde de ronde: een test kan erop slagen", gone)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "node_modules", "pakket", "index.js")); err != nil {
		t.Errorf("de cache node_modules is weg: %v", err)
	}
}

// Verandert een lockfile, dan hoort node_modules van de vorige ronde niet meer bij deze.
func TestPersistentTrialDropsCachesWhenALockfileChanges(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	q.commit(".gitignore", "node_modules/\n")
	q.commit("package-lock.json", "{}\n")
	first := strings.TrimSpace(q.out("rev-parse", "HEAD"))
	q.commit("package-lock.json", `{"v":2}`+"\n")
	second := strings.TrimSpace(q.out("rev-parse", "HEAD"))

	lease, err := q.queue.leaseTrial(ctx, settings.TestEnvironment{}, q.root, q.root, first)
	if err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(lease.dir, "node_modules", "x")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	lease.release()

	lease, err = q.queue.leaseTrial(ctx, settings.TestEnvironment{}, q.root, q.root, second)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.release()
	if !lease.reused || lease.keptCaches {
		t.Errorf("lease = %+v, wil hergebruikt zonder caches", lease)
	}
	if _, err := os.Stat(cache); err == nil {
		t.Error("node_modules bleef staan bij een andere lockfile")
	}
}

// Is de blijvende map bezet (een backport of een tweede proces), dan krijgt de ronde een wegwerpmap die
// daarna weggaat; de blijvende map blijft ongemoeid.
func TestPersistentTrialBusyFallsBackToDisposableDirectory(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	head := strings.TrimSpace(q.out("rev-parse", "HEAD"))

	first, err := q.queue.leaseTrial(ctx, settings.TestEnvironment{}, q.root, q.root, head)
	if err != nil {
		t.Fatal(err)
	}
	second, err := q.queue.leaseTrial(ctx, settings.TestEnvironment{}, q.root, q.root, head)
	if err != nil {
		t.Fatal(err)
	}
	if second.persistent || second.dir == first.dir {
		t.Fatalf("tweede lease = %+v, wil een wegwerpmap naast %s", second, first.dir)
	}
	second.release()
	if _, err := os.Stat(second.dir); err == nil {
		t.Error("de wegwerpmap bleef staan")
	}
	first.release()

	// Vrij na release: weer de blijvende map.
	third, err := q.queue.leaseTrial(ctx, settings.TestEnvironment{}, q.root, q.root, head)
	if err != nil {
		t.Fatal(err)
	}
	defer third.release()
	if !third.persistent || third.dir != first.dir || !third.reused {
		t.Errorf("derde lease = %+v, wil %s hergebruikt", third, first.dir)
	}
}

// Een verdwenen blijvende map wordt vervangen in plaats van de ronde te laten falen, en een slot van een
// proces dat stopte verloopt.
func TestPersistentTrialRecoversFromMissingDirectoryAndStaleLock(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	head := strings.TrimSpace(q.out("rev-parse", "HEAD"))

	lease, err := q.queue.leaseTrial(ctx, settings.TestEnvironment{}, q.root, q.root, head)
	if err != nil {
		t.Fatal(err)
	}
	dir := lease.dir
	lease.release()
	// Zoals een opgeschoonde %TEMP%: de map weg, en git kent hem nog.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+".lock", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-staleTrialAge - time.Minute)
	if err := os.Chtimes(dir+".lock", old, old); err != nil {
		t.Fatal(err)
	}

	lease, err = q.queue.leaseTrial(ctx, settings.TestEnvironment{}, q.root, q.root, head)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.release()
	if !lease.persistent || lease.reused || lease.dir != dir {
		t.Errorf("lease = %+v, wil een nieuwe blijvende map op %s", lease, dir)
	}
	if got := strings.TrimSpace(q.out("-C", dir, "rev-parse", "HEAD")); got != head {
		t.Errorf("HEAD = %s, wil %s", got, head)
	}
}

// Een blijvende map wordt niet als rest opgeruimd zolang hij gebruikt wordt, ook niet als hij ouder is
// dan staleTrialAge; een lang ongebruikte wel.
func TestRemoveStaleTrialsSparesTheRecentPersistentTrial(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	head := strings.TrimSpace(q.out("rev-parse", "HEAD"))

	lease, err := q.queue.leaseTrial(ctx, settings.TestEnvironment{}, q.root, q.root, head)
	if err != nil {
		t.Fatal(err)
	}
	lease.release()

	old := time.Now().Add(-staleTrialAge - time.Minute)
	if err := os.Chtimes(lease.dir, old, old); err != nil {
		t.Fatal(err)
	}
	if removed := removeStaleTrials(q.workspace.git, q.service.trials); removed != 0 {
		t.Errorf("removeStaleTrials = %d, de blijvende map hoort te blijven", removed)
	}
	unused := time.Now().Add(-persistentTrialAge - time.Hour)
	if err := os.Chtimes(lease.dir, unused, unused); err != nil {
		t.Fatal(err)
	}
	if removed := removeStaleTrials(q.workspace.git, q.service.trials); removed != 1 {
		t.Errorf("removeStaleTrials = %d, een lang ongebruikte blijvende map hoort weg", removed)
	}
}

// leftoverTrials zijn de mappen in trials die geen blijvende worktree zijn: wat na een ronde weg moet
// zijn.
func leftoverTrials(t *testing.T, trials string) []string {
	t.Helper()

	entries, err := os.ReadDir(trials)
	if err != nil {
		return nil
	}
	var left []string
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), persistentTrialPrefix) {
			left = append(left, entry.Name())
		}
	}

	return left
}
