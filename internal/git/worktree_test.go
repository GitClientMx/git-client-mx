package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseWorktrees(t *testing.T) {
	t.Parallel()

	out := "worktree C:/repo\x00HEAD 1111111111111111111111111111111111111111\x00branch refs/heads/main\x00\x00" +
		"worktree C:/repo/.claude/worktrees/a\x00HEAD 2222222222222222222222222222222222222222\x00branch refs/heads/agent/a\x00locked claude agent a\x00\x00" +
		"worktree C:/elders\x00HEAD 3333333333333333333333333333333333333333\x00detached\x00prunable gitdir file points to non-existent location\x00\x00" +
		"worktree C:/leeg\x00HEAD 0000000000000000000000000000000000000000\x00branch refs/heads/nieuw\x00\x00"

	got, err := ParseWorktrees([]byte(out))
	if err != nil {
		t.Fatal(err)
	}

	want := []Worktree{
		{Path: filepath.FromSlash("C:/repo"), Head: "1111111111111111111111111111111111111111", Branch: "main"},
		{
			Path: filepath.FromSlash("C:/repo/.claude/worktrees/a"), Head: "2222222222222222222222222222222222222222", Branch: "agent/a",
			Locked: true, LockReason: "claude agent a",
		},
		{
			Path: filepath.FromSlash("C:/elders"), Head: "3333333333333333333333333333333333333333", Detached: true,
			Prunable: true, PrunableReason: "gitdir file points to non-existent location",
		},
		// Een branch zonder commits: geen HEAD.
		{Path: filepath.FromSlash("C:/leeg"), Branch: "nieuw"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseWorktrees =\n%+v\nwant\n%+v", got, want)
	}

	if _, err := ParseWorktrees([]byte("HEAD 1111\x00\x00")); err == nil {
		t.Error("een regel zonder worktree ervoor hoort een fout te zijn")
	}
}

// agentRepo maakt main met een agent-worktree op branch agent/a, die a.txt anders verandert dan
// main: samenvoegen geeft een conflict in a.txt.
func agentRepo(t *testing.T) (dir, worktree, main, agent string) {
	t.Helper()

	dir = newRepo(t)
	base := commit(t, dir, "a.txt", "a\n")
	worktree = filepath.Join(dir, ".claude", "worktrees", "a")

	r := NewRunner()
	if err := r.AddWorktree(context.Background(), dir, worktree, "agent/a", base); err != nil {
		t.Fatal(err)
	}

	main = commit(t, dir, "a.txt", "main\n")
	commit(t, worktree, "b.txt", "b\n")
	agent = commit(t, worktree, "a.txt", "agent\n")

	return dir, worktree, main, agent
}

func TestWorktreesOfARepository(t *testing.T) {
	t.Parallel()

	dir, worktree, main, agent := agentRepo(t)
	r := NewRunner()
	ctx := context.Background()

	git(t, dir, "worktree", "lock", "--reason", "agent loopt", worktree)

	list, err := r.Worktrees(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("Worktrees = %+v", list)
	}
	if !samePath(t, list[0].Path, dir) || list[0].Branch != "main" || list[0].Head != main {
		t.Errorf("hoofdwerkmap = %+v", list[0])
	}
	if !samePath(t, list[1].Path, worktree) || list[1].Branch != "agent/a" || list[1].Head != agent || !list[1].Locked || list[1].LockReason != "agent loopt" {
		t.Errorf("agent-worktree = %+v", list[1])
	}

	// Vanuit de gekoppelde werkmap is de lijst hetzelfde.
	again, err := r.Worktrees(ctx, worktree)
	if err != nil || len(again) != 2 || !samePath(t, again[0].Path, dir) {
		t.Errorf("vanuit de agent-worktree = %+v, %v", again, err)
	}
}

func TestDivergenceAndRangeFiles(t *testing.T) {
	t.Parallel()

	dir, _, main, agent := agentRepo(t)
	r := NewRunner()
	ctx := context.Background()

	ahead, behind, err := r.Divergence(ctx, dir, main, agent)
	if err != nil || ahead != 2 || behind != 1 {
		t.Errorf("Divergence = %d, %d, %v; want 2, 1", ahead, behind, err)
	}

	// Alleen wat de agent veranderde, niet de commit op main.
	files, err := r.RangeFiles(ctx, dir, main, agent)
	want := []CommitFile{{Path: "a.txt", Change: ChangeModified}, {Path: "b.txt", Change: ChangeAdded}}
	if err != nil || !reflect.DeepEqual(files, want) {
		t.Errorf("RangeFiles = %+v, %v", files, err)
	}

	stat, err := r.RangeStat(ctx, dir, main, agent)
	if err != nil || stat.Files != 2 || stat.Added < 2 {
		t.Errorf("RangeStat = %+v, %v", stat, err)
	}

	lines, err := r.RangeFileStats(ctx, dir, main, agent)
	if err != nil || len(lines) != 2 || lines["a.txt"].Added+lines["b.txt"].Added != stat.Added {
		t.Errorf("RangeFileStats = %+v, %v", lines, err)
	}

	diff, err := r.RangeDiff(ctx, dir, main, agent, "a.txt", "", DiffOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Hunks) != 1 || diff.Hunks[0].Lines[0].Content != "a" || diff.Hunks[0].Lines[1].Content != "agent" {
		t.Errorf("RangeDiff = %+v", diff)
	}

	if _, _, err := r.Divergence(ctx, dir, "main", agent); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("een branchnaam in plaats van een hash: %v", err)
	}
}

func TestParseNumstat(t *testing.T) {
	t.Parallel()

	// Een gewijzigd bestand, een binair bestand en een hernoeming met een regel erbij.
	out := "3\t1\ta.txt\x00-\t-\tlogo.png\x001\t0\t\x00old name.txt\x00new\tname.txt\x00"

	stat, err := parseNumstat([]byte(out))
	want := DiffStat{Files: 3, Added: 4, Deleted: 1}
	if err != nil || stat != want {
		t.Errorf("parseNumstat = %+v, %v; want %+v", stat, err, want)
	}

	_, files, err := parseNumstatFiles([]byte(out))
	wantFiles := map[string]LineStat{"a.txt": {Added: 3, Deleted: 1}, "logo.png": {Binary: true}, "new\tname.txt": {Added: 1}}
	if err != nil || !reflect.DeepEqual(files, wantFiles) {
		t.Errorf("parseNumstatFiles = %+v, %v; want %+v", files, err, wantFiles)
	}

	if _, err := parseNumstat([]byte("x\x00")); err == nil {
		t.Error("een kapotte regel hoort een fout te geven")
	}
	if stat, err := parseNumstat(nil); err != nil || stat != (DiffStat{}) {
		t.Errorf("leeg = %+v, %v", stat, err)
	}
}

func TestMergeBaseOfUnrelatedHistories(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "a.txt", "a\n")
	git(t, dir, "switch", "--quiet", "--orphan", "ander")
	other := commit(t, dir, "b.txt", "b\n")

	if _, err := NewRunner().MergeBase(context.Background(), dir, first, other); !errors.Is(err, ErrNoMergeBase) {
		t.Errorf("MergeBase zonder gemeenschappelijke voorouder = %v", err)
	}
}

func TestMergeConflicts(t *testing.T) {
	t.Parallel()

	dir, worktree, main, agent := agentRepo(t)
	r := NewRunner()
	ctx := context.Background()
	before := trim(git(t, dir, "status", "--porcelain"))

	files, err := r.MergeConflicts(ctx, dir, main, agent)
	if err != nil || !reflect.DeepEqual(files, []string{"a.txt"}) {
		t.Errorf("MergeConflicts met conflict = %v, %v", files, err)
	}

	// Terug naar het afsplitspunt, en dan alleen een eigen bestand.
	git(t, worktree, "reset", "--quiet", "--hard", "HEAD~2")
	clean := commit(t, worktree, "c.txt", "c\n")

	files, err = r.MergeConflicts(ctx, dir, main, clean)
	if err != nil || files == nil || len(files) != 0 {
		t.Errorf("MergeConflicts zonder conflict = %v, %v", files, err)
	}

	// Niets in de werkmap veranderd.
	if after := trim(git(t, dir, "status", "--porcelain")); after != before {
		t.Errorf("status na MergeConflicts = %q, ervoor %q", after, before)
	}
}

func TestTrialMergeAndFastForward(t *testing.T) {
	t.Parallel()

	dir, worktree, main, agent := agentRepo(t)
	r := NewRunner()
	ctx := context.Background()

	// Met conflict: geen commit, wel de bestanden.
	commitHash, conflicts, err := r.TrialMerge(ctx, dir, main, agent, "Merge branch 'agent/a'")
	if err != nil || commitHash != "" || !reflect.DeepEqual(conflicts, []string{"a.txt"}) {
		t.Fatalf("TrialMerge met conflict = %q, %v, %v", commitHash, conflicts, err)
	}

	// Zonder conflict: een merge-commit met main en de agent als ouders, en de tree die git merge
	// --no-ff ook zou maken. Niets aan de werkmap of de branches veranderd.
	git(t, worktree, "reset", "--quiet", "--hard", "HEAD~2")
	clean := commit(t, worktree, "c.txt", "c\n")
	before := trim(git(t, dir, "status", "--porcelain"))

	trial, conflicts, err := r.TrialMerge(ctx, dir, main, clean, "Merge branch 'agent/a'")
	if err != nil || len(conflicts) != 0 || !ValidHash(trial) {
		t.Fatalf("TrialMerge zonder conflict = %q, %v, %v", trial, conflicts, err)
	}
	if parents := trim(git(t, dir, "rev-list", "--parents", "-n", "1", trial)); parents != trial+" "+main+" "+clean {
		t.Errorf("ouders = %q", parents)
	}
	if subject := trim(git(t, dir, "log", "-1", "--format=%s", trial)); subject != "Merge branch 'agent/a'" {
		t.Errorf("bericht = %q", subject)
	}
	if head := trim(git(t, dir, "rev-parse", "HEAD")); head != main {
		t.Errorf("HEAD na TrialMerge = %s, hoort %s te blijven", head, main)
	}
	if after := trim(git(t, dir, "status", "--porcelain")); after != before {
		t.Errorf("status na TrialMerge = %q, ervoor %q", after, before)
	}

	git(t, dir, "merge", "--quiet", "--no-ff", "--no-edit", clean)
	if real, want := trim(git(t, dir, "rev-parse", "HEAD^{tree}")), trim(git(t, dir, "rev-parse", trial+"^{tree}")); real != want {
		t.Errorf("tree van git merge = %s, van TrialMerge %s", real, want)
	}
	git(t, dir, "reset", "--quiet", "--hard", main)

	// De proef-merge in een losse werkmap, en weer weg, ook met bestanden van de tests erin.
	trialDir := filepath.Join(t.TempDir(), "trial")
	if err := r.AddDetachedWorktree(ctx, dir, trialDir, trial); err != nil {
		t.Fatal(err)
	}
	if head := trim(git(t, trialDir, "rev-parse", "HEAD")); head != trial {
		t.Errorf("HEAD van de proefwerkmap = %s", head)
	}
	if err := os.WriteFile(filepath.Join(trialDir, "build.log"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.ForceRemoveWorktree(ctx, dir, trialDir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(trialDir); !os.IsNotExist(err) {
		t.Errorf("proefwerkmap bestaat nog: %v", err)
	}

	// Doorschuiven naar precies de geteste commit; weigeren als main intussen verder is.
	if err := r.FastForward(ctx, dir, trial); err != nil {
		t.Fatal(err)
	}
	if head := trim(git(t, dir, "rev-parse", "HEAD")); head != trial {
		t.Errorf("HEAD na FastForward = %s, hoort %s te zijn", head, trial)
	}
	other := commit(t, worktree, "d.txt", "d\n")
	if err := r.FastForward(ctx, dir, other); err == nil {
		t.Error("FastForward naar een commit die er niet op volgt, hoort te weigeren")
	}
}

func TestAddWorktreeExcludesTheAgentFolder(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	base := commit(t, dir, "a.txt", "a\n")
	r := NewRunner()
	ctx := context.Background()
	worktree := filepath.Join(dir, ".claude", "worktrees", "a")

	if err := r.AddWorktree(ctx, dir, worktree, "agent/a", base); err != nil {
		t.Fatal(err)
	}
	if status := trim(git(t, dir, "status", "--porcelain")); status != "?? .claude/" {
		t.Fatalf("status zonder exclude = %q", status)
	}

	for range 2 {
		if err := r.ExcludeLocally(ctx, dir, "/.claude/worktrees/"); err != nil {
			t.Fatal(err)
		}
	}

	if status := trim(git(t, dir, "status", "--porcelain")); status != "" {
		t.Errorf("status met exclude = %q", status)
	}
	exclude, err := os.ReadFile(filepath.Join(dir, ".git", "info", "exclude"))
	if err != nil || strings.Count(string(exclude), "/.claude/worktrees/") != 1 {
		t.Errorf("info/exclude = %q, %v; de regel hoort er precies één keer in te staan", exclude, err)
	}

	if err := r.AddWorktree(ctx, dir, filepath.Join(dir, "b"), "-x", base); !errors.Is(err, ErrInvalidBranchName) {
		t.Errorf("AddWorktree met een ongeldige branch = %v", err)
	}
	if err := r.AddWorktree(ctx, dir, "relatief", "agent/b", base); err == nil {
		t.Error("AddWorktree met een relatief pad hoort te weigeren")
	}
}

func TestRemoveAndPruneWorktrees(t *testing.T) {
	t.Parallel()

	dir, worktree, _, _ := agentRepo(t)
	r := NewRunner()
	ctx := context.Background()

	// Met een wijziging weigert git.
	write(t, worktree, "d.txt", "d\n")
	if err := r.RemoveWorktree(ctx, dir, worktree); err == nil {
		t.Fatal("RemoveWorktree met een niet-gevolgd bestand hoort te weigeren")
	}

	if err := os.Remove(filepath.Join(worktree, "d.txt")); err != nil {
		t.Fatal(err)
	}
	if err := r.RemoveWorktree(ctx, dir, worktree); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(worktree); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("de map bestaat nog: %v", err)
	}

	// Een map die buiten git om verdween: prunable, tot prune.
	other := filepath.Join(dir, ".claude", "worktrees", "b")
	git(t, dir, "worktree", "add", "--quiet", "-b", "agent/b", other)
	if err := os.RemoveAll(other); err != nil {
		t.Fatal(err)
	}

	list, err := r.Worktrees(ctx, dir)
	if err != nil || len(list) != 2 || !list[1].Prunable {
		t.Fatalf("Worktrees na verdwijnen = %+v, %v", list, err)
	}
	if err := r.PruneWorktrees(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if list, err := r.Worktrees(ctx, dir); err != nil || len(list) != 1 {
		t.Errorf("Worktrees na prune = %+v, %v", list, err)
	}
}

func TestLockAndUnlockWorktree(t *testing.T) {
	t.Parallel()

	dir, worktree, _, _ := agentRepo(t)
	r := NewRunner()
	ctx := context.Background()
	reason := "Claude Code (pid 42, 2026-11-18T10:33:05.1234567Z)"

	if err := r.LockWorktree(ctx, dir, worktree, reason); err != nil {
		t.Fatal(err)
	}
	if list, err := r.Worktrees(ctx, dir); err != nil || !list[1].Locked || list[1].LockReason != reason {
		t.Fatalf("Worktrees na lock = %+v, %v", list, err)
	}

	// Een tweede lock weigert git, en zolang hij er is ook remove.
	if err := r.LockWorktree(ctx, dir, worktree, "nog een"); err == nil {
		t.Error("een tweede lock hoort te weigeren")
	}
	if err := r.RemoveWorktree(ctx, dir, worktree); err == nil {
		t.Error("RemoveWorktree met een lock hoort te weigeren")
	}

	if err := r.UnlockWorktree(ctx, dir, worktree); err != nil {
		t.Fatal(err)
	}
	if list, err := r.Worktrees(ctx, dir); err != nil || list[1].Locked {
		t.Errorf("Worktrees na unlock = %+v, %v", list, err)
	}
}

// unreadableLock maakt een repository met een gekoppelde werkmap, en zet in de beheermap daarvan
// (.git/worktrees/<id>) een map "locked" in plaats van een bestand. Git ziet dan een lock die het
// niet kan lezen: dezelfde fout als wanneer `git worktree add` zijn lock weghaalt terwijl
// `git worktree list` hem leest.
func unreadableLock(t *testing.T) (dir, lock string) {
	t.Helper()

	dir = newRepo(t)
	head := commit(t, dir, "a.txt", "a\n")
	worktree := filepath.Join(dir, ".claude", "worktrees", "proef")

	r := NewRunner()
	ctx := context.Background()
	if err := r.AddDetachedWorktree(ctx, dir, worktree, head); err != nil {
		t.Fatal(err)
	}
	gitDir, _, err := r.GitDirs(ctx, worktree)
	if err != nil {
		t.Fatal(err)
	}

	lock = filepath.Join(gitDir, "locked")
	if err := os.Mkdir(lock, 0o755); err != nil {
		t.Fatal(err)
	}

	return dir, lock
}

func TestWorktreesRetriesWhenALockVanishesWhileGitReadsIt(t *testing.T) {
	t.Parallel()

	dir, lock := unreadableLock(t)

	// Tijdens het eerste wachten verdwijnt de lock, zoals bij `git worktree add` die klaar is.
	var waits []time.Duration
	r := NewRunner()
	r.pause = func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		if len(waits) == 1 {
			return os.Remove(lock)
		}

		return nil
	}

	list, err := r.Worktrees(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[1].Locked {
		t.Errorf("Worktrees = %+v", list)
	}
	if !reflect.DeepEqual(waits, []time.Duration{20 * time.Millisecond}) {
		t.Errorf("gewacht: %v, want één keer 20ms", waits)
	}
}

// halfAddedWorktree maakt de administratie van een werkmap zoals `git worktree add` die even achterlaat: met een
// commondir dat nog leeg is. Geeft de repository en dat bestand.
func halfAddedWorktree(t *testing.T) (dir, commondir string) {
	t.Helper()

	dir = newRepo(t)
	commit(t, dir, "a.txt", "a\n")

	admin := filepath.Join(dir, ".git", "worktrees", "half")
	if err := os.MkdirAll(admin, 0o700); err != nil {
		t.Fatal(err)
	}
	commondir = filepath.Join(admin, "commondir")
	for path, content := range map[string]string{
		filepath.Join(admin, "gitdir"): filepath.ToSlash(filepath.Join(t.TempDir(), ".git")) + "\n",
		filepath.Join(admin, "HEAD"):   "ref: refs/heads/half\n",
		commondir:                      "",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir, commondir
}

func TestWorktreesRetriesWhileAWorktreeIsBeingAdded(t *testing.T) {
	t.Parallel()

	dir, commondir := halfAddedWorktree(t)

	waits := 0
	r := NewRunner()
	// Tijdens het wachten komt git klaar met schrijven.
	r.pause = func(context.Context, time.Duration) error {
		waits++

		return os.WriteFile(commondir, []byte("../..\n"), 0o600)
	}

	list, err := r.Worktrees(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || waits != 1 {
		t.Errorf("Worktrees = %+v na %d keer wachten", list, waits)
	}
}

func TestWorktreesGivesUpOnALockItCannotRead(t *testing.T) {
	t.Parallel()

	dir, _ := unreadableLock(t)

	waits := 0
	r := NewRunner()
	r.pause = func(context.Context, time.Duration) error {
		waits++

		return nil
	}

	_, err := r.Worktrees(context.Background(), dir)
	var gitErr *Error
	if !errors.As(err, &gitErr) || !listRaced(err) {
		t.Fatalf("Worktrees = %v, want de fout van git over de lock", err)
	}
	if waits != worktreeListAttempts-1 {
		t.Errorf("%d keer gewacht, want %d", waits, worktreeListAttempts-1)
	}
}

func TestWorktreesStopsWaitingWhenCanceled(t *testing.T) {
	t.Parallel()

	dir, _ := unreadableLock(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Afbreken tijdens het wachten; daarna wacht de echte wait, die meteen moet stoppen.
	r := NewRunner()
	r.pause = func(ctx context.Context, _ time.Duration) error {
		cancel()

		return (&Runner{}).wait(ctx, time.Hour)
	}

	if _, err := r.Worktrees(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Errorf("Worktrees = %v, want context.Canceled", err)
	}
}

func TestWorktreesDoesNotRetryOtherErrors(t *testing.T) {
	t.Parallel()

	requireGit(t)
	dir := t.TempDir()

	r := NewRunner()
	r.pause = func(context.Context, time.Duration) error {
		t.Error("bij een andere fout hoort Worktrees niet opnieuw te proberen")

		return nil
	}

	if _, err := r.Worktrees(context.Background(), dir); err == nil {
		t.Fatal("Worktrees buiten een repository hoort te falen")
	}
}

func TestLockVanished(t *testing.T) {
	t.Parallel()

	gitErr := func(code int, stderr string) error {
		return &Error{Args: []string{"worktree", "list"}, ExitCode: code, Stderr: stderr}
	}
	vanished := gitErr(128, "fatal: failed to read '.git/worktrees/3f9a1c/locked': No such file or directory")

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"lock verdwenen", vanished, true},
		{"verpakt", fmt.Errorf("worktrees: %w", vanished), true},
		{"lock is een map, op Linux", gitErr(128, "fatal: failed to read '/repo/.git/worktrees/a/locked': Is a directory"), true},
		{"commondir nog leeg", gitErr(128, "fatal: failed to read .git/worktrees/persist-1-s1/commondir: Success"), true},
		{"ander bestand", gitErr(128, "fatal: failed to read '.git/worktrees/a/gitdir': No such file or directory"), false},
		{"andere exitcode", gitErr(1, "fatal: failed to read '.git/worktrees/a/locked': No such file or directory"), false},
		{"geen repository", gitErr(128, "fatal: not a git repository (or any of the parent directories): .git"), false},
		{"geen git-fout", errors.New("failed to read '.git/worktrees/a/locked'"), false},
		{"geen fout", nil, false},
	}
	for _, tt := range tests {
		if got := listRaced(tt.err); got != tt.want {
			t.Errorf("%s: listRaced = %v, want %v", tt.name, got, tt.want)
		}
	}
}
