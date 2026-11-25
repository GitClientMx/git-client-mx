package git

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// treeFiles geeft de bestanden in tree met hun inhoud.
func treeFiles(t *testing.T, dir, tree string) map[string]string {
	t.Helper()

	files := map[string]string{}
	for _, line := range strings.Split(trim(git(t, dir, "ls-tree", "-r", "--name-only", "-z", tree)), "\x00") {
		if line != "" {
			files[line] = string(git(t, dir, "cat-file", "blob", tree+":"+line))
		}
	}

	return files
}

func TestWorktreeTreeKeepsEverythingButIgnoredAndTouchesNothing(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	ctx := context.Background()
	runner := NewRunner()
	write(t, dir, ".gitignore", "build/\n")
	commit(t, dir, "a.txt", "a\n")
	commit(t, dir, "weg.txt", "weg\n")
	git(t, dir, "add", ".gitignore")
	git(t, dir, "commit", "--quiet", "-m", "ignore")

	write(t, dir, "a.txt", "a gewijzigd\n")
	write(t, dir, "gestaged.txt", "in de index\n")
	git(t, dir, "add", "gestaged.txt")
	write(t, dir, "map/nieuw.txt", "niet gevolgd\n")
	write(t, dir, "build/uit.o", "genegeerd\n")
	if err := os.Remove(filepath.Join(dir, "weg.txt")); err != nil {
		t.Fatal(err)
	}

	gitDir := filepath.Join(dir, ".git")
	indexBefore, err := os.ReadFile(filepath.Join(gitDir, "index"))
	if err != nil {
		t.Fatal(err)
	}
	statusBefore := git(t, dir, "status", "--porcelain=v2", "-z", "--untracked-files=all")

	tree, skipped, err := runner.WorktreeTree(ctx, dir, gitDir, maxTestFileBytes)
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 0 {
		t.Errorf("skipped = %v", skipped)
	}

	want := map[string]string{
		".gitignore":    "build/\n",
		"a.txt":         "a gewijzigd\n",
		"gestaged.txt":  "in de index\n",
		"map/nieuw.txt": "niet gevolgd\n",
	}
	if got := treeFiles(t, dir, tree); !maps.Equal(got, want) {
		t.Errorf("tree = %v, want %v", got, want)
	}

	// De index en de werkmap van de gebruiker zijn dezelfde gebleven.
	indexAfter, err := os.ReadFile(filepath.Join(gitDir, "index"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(indexBefore, indexAfter) {
		t.Error("the index changed")
	}
	if statusAfter := git(t, dir, "status", "--porcelain=v2", "-z", "--untracked-files=all"); !bytes.Equal(statusBefore, statusAfter) {
		t.Errorf("status changed:\n%q\n%q", statusBefore, statusAfter)
	}
	if _, err := os.Stat(filepath.Join(dir, "weg.txt")); !os.IsNotExist(err) {
		t.Errorf("weg.txt is back: %v", err)
	}
}

// maxTestFileBytes is de grens voor niet-gevolgde bestanden in deze tests.
const maxTestFileBytes = 1 << 20

func TestWorktreeTreeSkipsLargeUntrackedFilesAndWorksWithoutCommits(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	ctx := context.Background()
	runner := NewRunner()
	write(t, dir, "klein.txt", "klein\n")
	write(t, dir, "groot.bin", strings.Repeat("x", 100))

	// Zonder commits en zonder index.
	tree, skipped, err := runner.WorktreeTree(ctx, dir, filepath.Join(dir, ".git"), 50)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(skipped, []string{"groot.bin"}) {
		t.Errorf("skipped = %v", skipped)
	}
	if got := treeFiles(t, dir, tree); !maps.Equal(got, map[string]string{"klein.txt": "klein\n"}) {
		t.Errorf("tree = %v", got)
	}

	// Een snapshot zonder ouder.
	commitHash, err := runner.CommitSnapshot(ctx, dir, tree, "", "Snapshot\n")
	if err != nil {
		t.Fatal(err)
	}
	if parents := trim(git(t, dir, "rev-list", "--parents", "-n", "1", commitHash)); parents != commitHash {
		t.Errorf("parents of %s: %q", commitHash, parents)
	}
}

func TestWorktreeTreeKeepsWhatItCanRead(t *testing.T) {
	t.Parallel()

	// Op Windows maakt chmod een bestand niet onleesbaar, en root leest alles.
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a file this user cannot read")
	}

	dir := newRepo(t)
	commit(t, dir, "a.txt", "a\n")
	write(t, dir, "leesbaar.txt", "ja\n")
	write(t, dir, "geheim.txt", "nee\n")
	secret := filepath.Join(dir, "geheim.txt")
	if err := os.Chmod(secret, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(secret, 0o600) })

	tree, _, err := NewRunner().WorktreeTree(context.Background(), dir, filepath.Join(dir, ".git"), maxTestFileBytes)
	if err != nil {
		t.Fatal(err)
	}
	if got := treeFiles(t, dir, tree); !maps.Equal(got, map[string]string{"a.txt": "a\n", "leesbaar.txt": "ja\n"}) {
		t.Errorf("tree = %v", got)
	}
}

func TestSnapshotReflogListExpireAndDelete(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	ctx := context.Background()
	runner := NewRunner()
	head := commit(t, dir, "a.txt", "a\n")
	gitDir := filepath.Join(dir, ".git")
	ref := SnapshotRefPrefix + "main"

	// De tijd van een reflogregel is de committerdatum, in seconden van de systeemklok. Een vaste
	// slaap garandeert niet dat die klok verder is: Go slaapt op de monotone klok, en in WSL
	// springt de systeemklok soms terug als hij met Windows gelijkloopt. Dan kreeg de tweede
	// snapshot een eerdere tijd dan de eerste en bleef na ExpireSnapshots alles staan. Daarom zet
	// GIT_COMMITTER_DATE de tijden vast, precies een seconde uit elkaar: de kleinste stap die de
	// reflog kent, zodat de grens van ExpireSnapshots op de seconde getest wordt.
	firstAt := time.Date(2020, 1, 1, 12, 0, 0, 0, time.UTC)
	secondAt := firstAt.Add(time.Second)

	snapshot := func(content string, at time.Time) string {
		t.Helper()

		runner.SetExtraEnv([]string{"GIT_COMMITTER_DATE=" + at.Format(time.RFC3339)})
		write(t, dir, "a.txt", content)
		tree, _, err := runner.WorktreeTree(ctx, dir, gitDir, maxTestFileBytes)
		if err != nil {
			t.Fatal(err)
		}
		hash, err := runner.CommitSnapshot(ctx, dir, tree, head, "Snapshot\n\nReason: test\n")
		if err != nil {
			t.Fatal(err)
		}
		if err := runner.StoreSnapshot(ctx, dir, ref, hash, "snapshot: test"); err != nil {
			t.Fatal(err)
		}

		return hash
	}

	first := snapshot("een\n", firstAt)
	write(t, dir, "nieuw.txt", "nieuw\n")
	second := snapshot("twee\n", secondAt)

	refs, err := runner.SnapshotRefs(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[ref] != second {
		t.Fatalf("refs = %v", refs)
	}

	entries, err := runner.Snapshots(ctx, dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Hash != second || entries[1].Hash != first {
		t.Fatalf("entries = %+v", entries)
	}
	if got := entries[0]; got.Ref != ref || got.Parent != head || got.Message != "Snapshot\n\nReason: test" || !slices.Equal(got.Files, []string{"a.txt", "nieuw.txt"}) {
		t.Errorf("newest = %+v", got)
	}
	if !entries[0].Time.Equal(secondAt) || !entries[1].Time.Equal(firstAt) {
		t.Errorf("times: %v, %v, want %v, %v", entries[0].Time, entries[1].Time, secondAt, firstAt)
	}

	// Alleen de oudste regel weg, een seconde voor de grens; die van de grens zelf blijft, en de
	// ref blijft op de nieuwste.
	if err := runner.ExpireSnapshots(ctx, dir, ref, entries[0].Time); err != nil {
		t.Fatal(err)
	}
	entries, err = runner.Snapshots(ctx, dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Hash != second || entries[0].Files != nil {
		t.Fatalf("after expire: %+v", entries)
	}

	// Niet weg als hij intussen ergens anders staat.
	if err := runner.DeleteSnapshotRef(ctx, dir, ref, first); err == nil {
		t.Error("DeleteSnapshotRef with a stale old value: want an error")
	}
	if err := runner.DeleteSnapshotRef(ctx, dir, ref, second); err != nil {
		t.Fatal(err)
	}
	if refs, err := runner.SnapshotRefs(ctx, dir); err != nil || len(refs) != 0 {
		t.Errorf("refs after delete = %v, %v", refs, err)
	}
	if entries, err := runner.Snapshots(ctx, dir, false); err != nil || len(entries) != 0 {
		t.Errorf("entries after delete = %v, %v", entries, err)
	}
}

func TestSnapshotRefsRejectOtherRefs(t *testing.T) {
	t.Parallel()

	runner := NewRunner()
	ctx := context.Background()
	hash := strings.Repeat("a", 40)
	for _, ref := range []string{"refs/heads/main", SnapshotRefPrefix, SnapshotRefPrefix + "../heads/main", SnapshotRefPrefix + "a b"} {
		if err := runner.StoreSnapshot(ctx, t.TempDir(), ref, hash, "x"); !errors.Is(err, ErrInvalidRevision) {
			t.Errorf("StoreSnapshot(%q) = %v, want ErrInvalidRevision", ref, err)
		}
	}
}

func TestSnapshotsStayOutOfHistoryBranchesAndReflog(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	ctx := context.Background()
	runner := NewRunner()
	head := commit(t, dir, "a.txt", "a\n")
	write(t, dir, "a.txt", "ongecommit\n")
	tree, _, err := runner.WorktreeTree(ctx, dir, filepath.Join(dir, ".git"), maxTestFileBytes)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := runner.CommitSnapshot(ctx, dir, tree, head, "Snapshot\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := runner.StoreSnapshot(ctx, dir, SnapshotRefPrefix+"main", hash, "snapshot: test"); err != nil {
		t.Fatal(err)
	}

	commits, err := runner.Log(ctx, dir, LogOptions{All: true})
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(commits, func(c Commit) bool { return c.Hash == hash }) {
		t.Error("the snapshot is in the history of all branches")
	}

	branches, err := runner.Branches(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(branches) != 1 || branches[0].Name != "main" {
		t.Errorf("branches = %+v", branches)
	}

	reflog, err := runner.Reflog(ctx, dir, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(reflog, func(e ReflogEntry) bool { return e.Hash == hash || strings.Contains(e.Ref, "snapshots") }) {
		t.Errorf("the snapshot is in the reflog of Lost & found: %+v", reflog)
	}
}

func TestCheckoutFromTreeAndTreeChanges(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	ctx := context.Background()
	runner := NewRunner()
	head := commit(t, dir, "a.txt", "a\n")
	write(t, dir, "a.txt", "gewijzigd\n")
	write(t, dir, "map/b.txt", "nieuw\n")
	tree, _, err := runner.WorktreeTree(ctx, dir, filepath.Join(dir, ".git"), maxTestFileBytes)
	if err != nil {
		t.Fatal(err)
	}

	changes, err := runner.TreeChanges(ctx, dir, head, tree)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 || changes[0].Path != "a.txt" || changes[0].Old.Hash == "" || changes[1].Path != "map/b.txt" || changes[1].Old.Hash != "" || changes[1].New.Mode != "100644" {
		t.Fatalf("changes = %+v", changes)
	}

	git(t, dir, "reset", "--quiet", "--hard")
	git(t, dir, "clean", "--quiet", "-fd")
	indexBefore := git(t, dir, "ls-files", "--stage")
	if err := runner.CheckoutFromTree(ctx, dir, tree, []string{"a.txt", "map/b.txt"}); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{"a.txt": "gewijzigd\n", "map/b.txt": "nieuw\n"} {
		if got, err := os.ReadFile(filepath.Join(dir, file)); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", file, got, err, want)
		}
	}
	// Alleen de werkmap: map/b.txt blijft niet-gevolgd.
	if indexAfter := git(t, dir, "ls-files", "--stage"); !bytes.Equal(indexBefore, indexAfter) {
		t.Errorf("index changed: %s", indexAfter)
	}
}

func TestDeleteSnapshotTakesOutOneEntry(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	ctx := context.Background()
	runner := NewRunner()
	head := commit(t, dir, "a.txt", "a\n")
	gitDir := filepath.Join(dir, ".git")
	ref := SnapshotRefPrefix + "main"

	snapshot := func(content string) string {
		t.Helper()

		write(t, dir, "a.txt", content)
		tree, _, err := runner.WorktreeTree(ctx, dir, gitDir, maxTestFileBytes)
		if err != nil {
			t.Fatal(err)
		}
		hash, err := runner.CommitSnapshot(ctx, dir, tree, head, "Snapshot\n\nReason: test\n")
		if err != nil {
			t.Fatal(err)
		}
		if err := runner.StoreSnapshot(ctx, dir, ref, hash, "snapshot: test"); err != nil {
			t.Fatal(err)
		}

		return hash
	}
	hashes := func() []string {
		t.Helper()

		entries, err := runner.Snapshots(ctx, dir, false)
		if err != nil {
			t.Fatal(err)
		}
		list := make([]string, 0, len(entries))
		for _, e := range entries {
			list = append(list, e.Hash)
		}

		return list
	}

	first, second, third := snapshot("een\n"), snapshot("twee\n"), snapshot("drie\n")

	// Een middelste: de andere twee blijven, in dezelfde volgorde, en de ref blijft op de nieuwste.
	if err := runner.DeleteSnapshot(ctx, dir, ref, second); err != nil {
		t.Fatal(err)
	}
	if got := hashes(); !slices.Equal(got, []string{third, first}) {
		t.Fatalf("na het weggooien van de middelste = %v, wil [%s %s]", got, third, first)
	}

	// Niet in de reflog (meer): een fout, en er verandert niets.
	if err := runner.DeleteSnapshot(ctx, dir, ref, second); !errors.Is(err, ErrSnapshotNotInRef) {
		t.Errorf("DeleteSnapshot van een snapshot die al weg is = %v, wil ErrSnapshotNotInRef", err)
	}
	if err := runner.DeleteSnapshot(ctx, dir, "refs/heads/main", first); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("DeleteSnapshot op een andere ref = %v, wil ErrInvalidRevision", err)
	}

	// De nieuwste: de ref schuift naar de vorige.
	if err := runner.DeleteSnapshot(ctx, dir, ref, third); err != nil {
		t.Fatal(err)
	}
	if refs, err := runner.SnapshotRefs(ctx, dir); err != nil || refs[ref] != first {
		t.Fatalf("ref na het weggooien van de nieuwste = %v, %v; wil %s", refs, err, first)
	}

	// De laatste: de ref zelf gaat weg.
	if err := runner.DeleteSnapshot(ctx, dir, ref, first); err != nil {
		t.Fatal(err)
	}
	if refs, err := runner.SnapshotRefs(ctx, dir); err != nil || len(refs) != 0 {
		t.Errorf("refs na de laatste = %v, %v", refs, err)
	}
}
