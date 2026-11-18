package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseWorktrees(t *testing.T) {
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

func TestMergeBaseOfUnrelatedHistories(t *testing.T) {
	dir := newRepo(t)
	first := commit(t, dir, "a.txt", "a\n")
	git(t, dir, "switch", "--quiet", "--orphan", "ander")
	other := commit(t, dir, "b.txt", "b\n")

	if _, err := NewRunner().MergeBase(context.Background(), dir, first, other); !errors.Is(err, ErrNoMergeBase) {
		t.Errorf("MergeBase zonder gemeenschappelijke voorouder = %v", err)
	}
}

func TestMergeConflicts(t *testing.T) {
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

func TestAddWorktreeExcludesTheAgentFolder(t *testing.T) {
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
