package services

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

// snapshots geeft de lijst van snapshots.
func (e *env) snapshots() []Snapshot {
	e.t.Helper()

	list, err := NewSnapshotService(e.workspace, nil).List(context.Background(), e.root)
	if err != nil {
		e.t.Fatal(err)
	}

	return list
}

// take maakt met de hand een snapshot en zegt of er een bij kwam.
func (e *env) take() bool {
	e.t.Helper()

	made, err := NewSnapshotService(e.workspace, nil).Take(context.Background(), e.root)
	if err != nil {
		e.t.Fatal(err)
	}

	return made
}

// state is de index en de status van de werkmap, om te zien dat een snapshot niets veranderde.
func (e *env) state() []byte {
	e.t.Helper()

	index, err := os.ReadFile(filepath.Join(e.dir, ".git", "index"))
	if err != nil {
		e.t.Fatal(err)
	}
	out, err := e.workspace.git.Read(context.Background(), e.dir, "status", "--porcelain=v2", "-z", "--untracked-files=all")
	if err != nil {
		e.t.Fatal(err)
	}

	return append(index, out...)
}

func (e *env) assertMissing(file string) {
	e.t.Helper()

	if _, err := os.Lstat(filepath.Join(e.dir, filepath.FromSlash(file))); !errors.Is(err, os.ErrNotExist) {
		e.t.Errorf("%s exists: %v", file, err)
	}
}

func TestSnapshotKeepsChangedStagedAndUntrackedFilesWithoutTouchingThem(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit(".gitignore", "*.log\n")
	e.commit("a.txt", "a\n")
	e.write("a.txt", "gewijzigd\n")
	e.write("gestaged.txt", "gestaged\n")
	e.git("add", "gestaged.txt")
	e.write("nieuw.txt", "niet gevolgd\n")
	e.write("debug.log", "genegeerd\n")

	before := e.state()
	if !e.take() {
		t.Fatal("Take made no snapshot")
	}
	if after := e.state(); !bytes.Equal(before, after) {
		t.Error("the snapshot changed the index or the working tree")
	}

	list := e.snapshots()
	if len(list) != 1 {
		t.Fatalf("snapshots = %+v", list)
	}
	got := list[0]
	if got.Reason != SnapshotManual || !got.Current || got.Branch != "main" || got.Base != e.rev("HEAD") || !samePath(got.Worktree, e.root) {
		t.Errorf("snapshot = %+v", got)
	}
	if want := []string{"a.txt", "gestaged.txt", "nieuw.txt"}; !slices.Equal(got.Files, want) || got.FileCount != 3 {
		t.Errorf("files = %v (%d), want %v", got.Files, got.FileCount, want)
	}
	if time.Since(got.Time) > time.Minute {
		t.Errorf("time = %v", got.Time)
	}

	// De commit is gewoon te bekijken, zoals in Lost & found.
	details, err := NewHistoryService(e.workspace).Commit(context.Background(), e.root, got.Hash)
	if err != nil {
		t.Fatal(err)
	}
	if details.Subject != "Snapshot of uncommitted work" || len(details.Files) != 3 {
		t.Errorf("details = %+v", details)
	}
}

func TestSnapshotOnlyWhenSomethingChanged(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "a\n")

	if e.take() {
		t.Error("a snapshot of a clean working tree")
	}
	e.write("a.txt", "een\n")
	if !e.take() {
		t.Fatal("no snapshot after a change")
	}
	if e.take() {
		t.Error("the same snapshot twice")
	}
	e.write("a.txt", "twee\n")
	if !e.take() {
		t.Error("no snapshot after another change")
	}
	// Terug naar wat er al in een snapshot staat, maar niet de vorige: wel een nieuwe.
	e.write("a.txt", "een\n")
	if !e.take() {
		t.Error("no snapshot when going back to an older state")
	}
	if n := len(e.snapshots()); n != 3 {
		t.Errorf("%d snapshots, want 3", n)
	}
}

func TestHardResetTakesASnapshotThatRestoreBringsBack(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "a\n")
	e.commit("weg.txt", "weg\n")
	head := e.rev("HEAD")
	e.write("a.txt", "eigen werk\n")
	if err := os.Mkdir(filepath.Join(e.dir, "map"), 0o700); err != nil {
		t.Fatal(err)
	}
	e.write("map/nieuw.txt", "nieuw bestand\n")
	if err := os.Remove(filepath.Join(e.dir, "weg.txt")); err != nil {
		t.Fatal(err)
	}

	// Een harde reset in de app gooit het werk weg, maar maakt eerst een snapshot. Daarna ook
	// nog een clean in de terminal: niets meer over.
	if err := e.branches.Reset(ctx, e.root, head, ResetHard); err != nil {
		t.Fatal(err)
	}
	e.git("clean", "--quiet", "-fd")
	e.assertContent("a.txt", "a\n")
	e.assertMissing("map/nieuw.txt")

	list := e.snapshots()
	if len(list) != 1 || list[0].Reason != SnapshotReset {
		t.Fatalf("snapshots = %+v", list)
	}

	restored, err := NewSnapshotService(e.workspace, nil).Restore(ctx, e.root, list[0].Hash)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.txt", "map/nieuw.txt", "weg.txt"}; !slices.Equal(restored, want) {
		t.Errorf("restored = %v, want %v", restored, want)
	}
	e.assertContent("a.txt", "eigen werk\n")
	e.assertContent("map/nieuw.txt", "nieuw bestand\n")
	e.assertMissing("weg.txt")
	if staged, err := e.workspace.git.HasStagedChanges(ctx, e.root); err != nil || staged {
		t.Errorf("staged changes after restore: %v, %v", staged, err)
	}

	// Nog een keer: alles staat er al.
	if again, err := NewSnapshotService(e.workspace, nil).Restore(ctx, e.root, list[0].Hash); err != nil || len(again) != 0 {
		t.Errorf("restore again = %v, %v", again, err)
	}

	// Ongedaan maken zet de werkmap terug zoals vlak voor de Restore.
	e.undoFirst(UndoRestoreSnapshot)
	e.assertContent("a.txt", "a\n")
	e.assertContent("weg.txt", "weg\n")
	e.assertMissing("map/nieuw.txt")
}

func TestRestoreRefusesToOverwriteOwnWork(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "a\n")
	e.commit("b.txt", "b\n")
	e.write("a.txt", "snapshot\n")
	e.write("b.txt", "snapshot\n")
	if !e.take() {
		t.Fatal("no snapshot")
	}
	hash := e.snapshots()[0].Hash

	// a.txt is daarna zelf weer veranderd; b.txt is terug zoals in HEAD.
	e.write("a.txt", "later werk\n")
	e.git("checkout", "--", "b.txt")
	before := e.state()

	_, err := NewSnapshotService(e.workspace, nil).Restore(ctx, e.root, hash)
	assertCode(t, err, CodeSnapshotConflict)
	var serviceErr *Error
	if errors.As(err, &serviceErr) && serviceErr.Detail != "a.txt" {
		t.Errorf("Detail = %q, want only a.txt", serviceErr.Detail)
	}
	if after := e.state(); !bytes.Equal(before, after) {
		t.Error("a refused restore changed the working tree")
	}
	e.assertContent("a.txt", "later werk\n")

	// Zonder dat eigen werk (in de stash) lukt het wel.
	e.git("stash", "push", "--quiet")
	if _, err := NewSnapshotService(e.workspace, nil).Restore(ctx, e.root, hash); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", "snapshot\n")
	e.assertContent("b.txt", "snapshot\n")

	// Onbekende snapshots en opties komen niet bij git.
	_, err = NewSnapshotService(e.workspace, nil).Restore(ctx, e.root, e.rev("HEAD"))
	assertCode(t, err, CodeNotFound)
	_, err = NewSnapshotService(e.workspace, nil).Restore(ctx, e.root, "--force")
	assertCode(t, err, CodeInvalidArgument)
}

func TestRestoreSavesTheCurrentWorkFirst(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "a\n")
	e.write("a.txt", "oud\n")
	if !e.take() {
		t.Fatal("no snapshot")
	}
	old := e.snapshots()[0].Hash

	// Na een reset in de terminal een nieuw, ander bestand: dat mag Restore niet kwijtraken.
	e.git("reset", "--quiet", "--hard")
	e.write("ander.txt", "huidig werk\n")
	if _, err := NewSnapshotService(e.workspace, nil).Restore(ctx, e.root, old); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", "oud\n")
	e.assertContent("ander.txt", "huidig werk\n")

	list := e.snapshots()
	if len(list) != 2 || list[0].Reason != SnapshotRestore || !slices.Equal(list[0].Files, []string{"ander.txt"}) {
		t.Errorf("snapshots = %+v", list)
	}
}

func TestDiscardAndSwitchTakeSnapshots(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "a\n")
	e.git("branch", "ander")

	e.write("a.txt", "weg te gooien\n")
	if err := e.changes.Discard(ctx, e.root, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	e.write("los.txt", "gaat mee\n")
	if err := e.branches.Switch(ctx, e.root, "ander"); err != nil {
		t.Fatal(err)
	}
	// Terug wisselen met dezelfde werkmap: dat staat al in de vorige snapshot.
	if err := e.branches.Switch(ctx, e.root, "main"); err != nil {
		t.Fatal(err)
	}

	var reasons []SnapshotReason
	for _, snapshot := range e.snapshots() {
		reasons = append(reasons, snapshot.Reason)
	}
	if want := []SnapshotReason{SnapshotSwitch, SnapshotDiscard}; !slices.Equal(reasons, want) {
		t.Errorf("reasons = %v, want %v", reasons, want)
	}
}

func TestPruneSnapshotsOlderThanAWeek(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "a\n")
	e.write("a.txt", "een\n")
	e.take()
	// De reflog telt in seconden, van de systeemklok. Wacht op die klok, niet een vaste tijd: zo
	// blijven de twee snapshots ook bij een klok die verspringt (WSL) in verschillende seconden.
	for first := time.Now().Unix(); time.Now().Unix() == first; {
		time.Sleep(50 * time.Millisecond)
	}
	e.write("a.txt", "twee\n")
	e.take()
	list := e.snapshots()
	if len(list) != 2 {
		t.Fatalf("snapshots = %+v", list)
	}
	if !list[0].Time.After(list[1].Time) {
		t.Fatalf("snapshots in dezelfde seconde: %v en %v", list[0].Time, list[1].Time)
	}

	// Nu: niets te oud.
	if err := e.workspace.pruneSnapshots(ctx, e.root, time.Now(), SnapshotDays); err != nil {
		t.Fatal(err)
	}
	if n := len(e.snapshots()); n != 2 {
		t.Fatalf("%d snapshots after pruning nothing", n)
	}

	// Een week na de nieuwste: de oudste is weg.
	if err := e.workspace.pruneSnapshots(ctx, e.root, list[0].Time.AddDate(0, 0, SnapshotDays), SnapshotDays); err != nil {
		t.Fatal(err)
	}
	if got := e.snapshots(); len(got) != 1 || got[0].Hash != list[0].Hash {
		t.Fatalf("after pruning the oldest: %+v", got)
	}

	// Later: alles, met de ref.
	if err := e.workspace.pruneSnapshots(ctx, e.root, time.Now().AddDate(0, 0, SnapshotDays+1), SnapshotDays); err != nil {
		t.Fatal(err)
	}
	if got := e.snapshots(); len(got) != 0 {
		t.Errorf("after pruning everything: %+v", got)
	}
	if refs, err := e.workspace.git.SnapshotRefs(ctx, e.root); err != nil || len(refs) != 0 {
		t.Errorf("refs = %v, %v", refs, err)
	}
}

func TestSnapshotsPerWorktreeAndHiddenAsBranches(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	w.writeIn(one, "agent.txt", "werk van de agent\n")
	w.write("a.txt", "werk in main\n")

	if !w.take() {
		t.Fatal("no snapshot of the main worktree")
	}
	if _, err := w.workspace.takeSnapshot(ctx, one, SnapshotManual); err != nil {
		t.Fatal(err)
	}

	refs, err := w.workspace.git.SnapshotRefs(ctx, w.root)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(refs))
	for ref := range refs {
		names = append(names, strings.TrimPrefix(ref, git.SnapshotRefPrefix))
	}
	slices.Sort(names)
	if len(names) != 2 || names[0] != "main" || !strings.HasPrefix(names[1], "worktrees/one-") {
		t.Errorf("refs = %v, want main and worktrees/one-<hash>", names)
	}

	list := w.snapshots()
	if len(list) != 2 {
		t.Fatalf("snapshots = %+v", list)
	}
	for _, snapshot := range list {
		mine := samePath(snapshot.Worktree, w.root)
		if snapshot.Current != mine || (!mine && !samePath(snapshot.Worktree, one)) {
			t.Errorf("snapshot of %s: Current = %v", snapshot.Worktree, snapshot.Current)
		}
		if !mine && snapshot.Branch != "agent/one" {
			t.Errorf("branch of the agent snapshot = %q", snapshot.Branch)
		}
	}

	// Nergens een branch: niet in de branchlijst, niet in de historie van alle branches en niet in
	// Lost & found.
	branches, err := w.branches.List(ctx, w.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, branch := range branches.Branches {
		if strings.Contains(branch.Name, "snapshots") {
			t.Errorf("branch %q", branch.Name)
		}
	}
	page, err := NewHistoryService(w.workspace).Log(ctx, w.root, HistoryQuery{All: true}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	reflog, err := NewHistoryService(w.workspace).Reflog(ctx, w.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, snapshot := range list {
		if slices.ContainsFunc(page.Entries, func(entry LogEntry) bool { return entry.Hash == snapshot.Hash }) {
			t.Errorf("snapshot %s is in the history of all branches", snapshot.Hash)
		}
		if slices.ContainsFunc(reflog.Entries, func(entry ReflogEntry) bool { return entry.Hash == snapshot.Hash }) {
			t.Errorf("snapshot %s is in Lost & found", snapshot.Hash)
		}
	}
}

func TestRemovingAWorktreeKeepsItsWorkAsASnapshot(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	w.writeIn(one, "agent.txt", "nog niet gecommit\n")

	if err := w.service.Remove(ctx, w.root, one, WorktreeRemoval{Force: true}); err != nil {
		t.Fatal(err)
	}

	list := w.snapshots()
	if len(list) != 1 || list[0].Reason != SnapshotRemoveWorktree || list[0].Current || !slices.Equal(list[0].Files, []string{"agent.txt"}) {
		t.Fatalf("snapshots = %+v", list)
	}

	// Terug te zetten in de hoofdwerkmap.
	if _, err := NewSnapshotService(w.workspace, nil).Restore(ctx, w.root, list[0].Hash); err != nil {
		t.Fatal(err)
	}
	w.assertContent("agent.txt", "nog niet gecommit\n")
}

func TestKeeperSnapshotsOpenRepositoriesOnTime(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "a\n")
	e.write("a.txt", "een\n")
	keeper := newSnapshotKeeper(e.workspace)
	start := time.Now()

	// Kort na het openen.
	keeper.tick(ctx, start)
	if list := e.snapshots(); len(list) != 1 || list[0].Reason != SnapshotOpen {
		t.Fatalf("after opening: %+v", list)
	}

	// Binnen de tien minuten niet, ook niet na een wijziging.
	e.write("a.txt", "twee\n")
	keeper.tick(ctx, start.Add(5*time.Minute))
	if n := len(e.snapshots()); n != 1 {
		t.Errorf("%d snapshots before the interval", n)
	}

	// Daarna wel, en alleen als er iets veranderde.
	keeper.tick(ctx, start.Add(SnapshotMinutes*time.Minute))
	list := e.snapshots()
	if len(list) != 2 || list[0].Reason != SnapshotInterval {
		t.Fatalf("after the interval: %+v", list)
	}
	keeper.tick(ctx, start.Add(2*SnapshotMinutes*time.Minute))
	if n := len(e.snapshots()); n != 2 {
		t.Errorf("%d snapshots without a change", n)
	}

	// Een gesloten repository valt eruit.
	e.repos.Close(e.root)
	keeper.tick(ctx, start.Add(3*SnapshotMinutes*time.Minute))
	if len(keeper.last) != 0 {
		t.Errorf("keeper still tracks %v", keeper.last)
	}
}

func TestSnapshotOfARepositoryWithoutCommits(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.write("eerste.txt", "nog niets gecommit\n")
	if !e.take() {
		t.Fatal("no snapshot")
	}
	list := e.snapshots()
	if len(list) != 1 || list[0].Base != "" || list[0].Branch != "main" {
		t.Fatalf("snapshots = %+v", list)
	}

	if err := os.Remove(filepath.Join(e.dir, "eerste.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := NewSnapshotService(e.workspace, nil).Restore(ctx, e.root, list[0].Hash); err != nil {
		t.Fatal(err)
	}
	e.assertContent("eerste.txt", "nog niets gecommit\n")
}

func TestRefComponent(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"snapshots-66c37e": "snapshots-66c37e",
		"één twee":         "--n-twee",
		"a..b":             "a--b",
		"":                 "worktree",
	} {
		if got := refComponent(name); got != want {
			t.Errorf("refComponent(%q) = %q, want %q", name, got, want)
		}
	}
}

// Namen die refComponent op hetzelfde afbeeldt, mogen niet op dezelfde ref uitkomen.
func TestSnapshotRefDiffersForSimilarWorktreeNames(t *testing.T) {
	t.Parallel()

	seen := map[string]string{}
	for _, name := range []string{"a.b", "a-b", "a_b", "é", "è"} {
		ref := worktreeRefName(name)
		if other, ok := seen[ref]; ok {
			t.Errorf("%q en %q delen ref %q", name, other, ref)
		}
		seen[ref] = name
	}
}

func TestKeeperAlsoSnapshotsOtherWorktrees(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	gone := w.create("gone")
	w.write("a.txt", "werk in main\n")
	w.writeIn(one, "agent.txt", "werk van de agent\n")
	w.writeIn(gone, "weg.txt", "dit gaat verloren\n")

	// De map van "gone" is weg, de vermelding in git nog niet: prunable.
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}

	keeper := newSnapshotKeeper(w.workspace)
	start := time.Now()
	keeper.tick(ctx, start)

	perWorktree := map[string]int{}
	for _, snapshot := range w.snapshots() {
		perWorktree[filepath.Base(snapshot.Worktree)]++
	}
	if perWorktree[filepath.Base(w.root)] != 1 || perWorktree[filepath.Base(one)] != 1 || len(perWorktree) != 2 {
		t.Errorf("snapshots per worktree = %v, want één van main en één van one", perWorktree)
	}

	// Binnen het interval niet nog eens, ook niet na een wijziging in de agent-worktree.
	w.writeIn(one, "agent.txt", "meer werk\n")
	keeper.tick(ctx, start.Add(5*time.Minute))
	if n := len(w.snapshots()); n != 2 {
		t.Errorf("%d snapshots before the interval", n)
	}
	keeper.tick(ctx, start.Add(SnapshotMinutes*time.Minute))
	if n := len(w.snapshots()); n != 3 {
		t.Errorf("%d snapshots after the interval, want 3", n)
	}

	// Een worktree die weggehaald wordt valt uit de lijst van de keeper.
	w.git("worktree", "prune")
	if _, tracked := keeper.last[gone]; tracked {
		t.Errorf("keeper tracks the vanished worktree %s", gone)
	}
}

func TestKeeperReadsIntervalAndRetentionEveryRound(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "a\n")
	e.write("a.txt", "een\n")
	prefs := settings.Snapshots{IntervalMinutes: 30, KeepDays: 7}
	keeper := newSnapshotKeeper(e.workspace)
	keeper.prefs = func() settings.Snapshots { return prefs }
	start := time.Now()

	keeper.tick(ctx, start)
	e.write("a.txt", "twee\n")
	keeper.tick(ctx, start.Add(20*time.Minute))
	if n := len(e.snapshots()); n != 1 {
		t.Fatalf("%d snapshots before the 30 minutes", n)
	}

	// Een korter interval geldt meteen, in dezelfde lus.
	prefs.IntervalMinutes = 15
	keeper.tick(ctx, start.Add(20*time.Minute))
	if n := len(e.snapshots()); n != 2 {
		t.Fatalf("%d snapshots after shortening the interval", n)
	}

	// Een kortere bewaartijd ruimt op bij de volgende ronde (zonder ongecommit werk komt er geen
	// nieuwe snapshot voor in de plaats).
	e.commit("a.txt", "twee\n")
	prefs.KeepDays = 1
	keeper.tick(ctx, start.Add(48*time.Hour))
	if n := len(e.snapshots()); n != 0 {
		t.Errorf("%d snapshots left after a retention of one day", n)
	}
}

func TestSnapshotSettingsAreValidatedAndStored(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	service := NewSnapshotService(e.workspace, settings.NewStore(filepath.Join(t.TempDir(), "settings.json")))

	if got, err := service.Settings(ctx); err != nil || got.IntervalMinutes != 10 || got.KeepDays != 7 {
		t.Fatalf("defaults = %+v, %v", got, err)
	}
	if err := service.SetSettings(ctx, 45, 30); err != nil {
		t.Fatal(err)
	}
	if got, _ := service.Settings(ctx); got.IntervalMinutes != 45 || got.KeepDays != 30 {
		t.Errorf("stored = %+v", got)
	}
	err := service.SetSettings(ctx, 0, 30)
	var serviceErr *Error
	if !errors.As(err, &serviceErr) || serviceErr.Code != CodeInvalidArgument {
		t.Errorf("SetSettings(0, 30) = %v, want an invalid argument", err)
	}
}

func TestDeleteOneSnapshot(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	service := NewSnapshotService(e.workspace, nil)
	e.commit("a.txt", "a\n")

	e.write("a.txt", "een\n")
	if !e.take() {
		t.Fatal("no snapshot")
	}
	e.write("a.txt", "twee\n")
	if !e.take() {
		t.Fatal("no second snapshot")
	}
	list := e.snapshots()
	if len(list) != 2 {
		t.Fatalf("snapshots = %+v", list)
	}
	newest, oldest := list[0].Hash, list[1].Hash

	if err := service.Delete(ctx, e.root, oldest); err != nil {
		t.Fatal(err)
	}
	if list := e.snapshots(); len(list) != 1 || list[0].Hash != newest {
		t.Fatalf("na het weggooien van de oudste = %+v, wil alleen %s", list, newest)
	}

	// De weggegooide kan niet meer terug, en nog eens weggooien ook niet.
	var serviceErr *Error
	if _, err := service.Restore(ctx, e.root, oldest); !errors.As(err, &serviceErr) || serviceErr.Code != CodeNotFound {
		t.Errorf("Restore van een weggegooide snapshot = %v, wil not_found", err)
	}
	if err := service.Delete(ctx, e.root, oldest); !errors.As(err, &serviceErr) || serviceErr.Code != CodeNotFound {
		t.Errorf("Delete van een weggegooide snapshot = %v, wil not_found", err)
	}
	if err := service.Delete(ctx, e.root, "--help"); !errors.As(err, &serviceErr) || serviceErr.Code != CodeInvalidArgument {
		t.Errorf("Delete met een ongeldige hash = %v, wil invalid_argument", err)
	}

	// De werkmap is niet aangeraakt, en de laatste snapshot weggooien laat de lijst leeg.
	e.assertContent("a.txt", "twee\n")
	if err := service.Delete(ctx, e.root, newest); err != nil {
		t.Fatal(err)
	}
	if list := e.snapshots(); len(list) != 0 {
		t.Errorf("snapshots na de laatste = %+v, wil niets", list)
	}
}
