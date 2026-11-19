package git

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

// remoteSetup maakt een bare repository als remote, met een kloon (work) waarin main gepusht is,
// en een tweede kloon (other) om de remote vanuit "iemand anders" te veranderen.
func remoteSetup(t *testing.T) (work, other string) {
	t.Helper()
	requireGit(t)

	base := t.TempDir()
	bare := filepath.Join(base, "remote.git")
	work = filepath.Join(base, "work")
	other = filepath.Join(base, "other")

	git(t, base, "init", "--quiet", "--bare", "--initial-branch=main", bare)
	git(t, base, "clone", "--quiet", bare, work)
	commit(t, work, "a.txt", "a\n")
	git(t, work, "push", "--quiet", "--set-upstream", "origin", "main")
	git(t, base, "clone", "--quiet", bare, other)

	return work, other
}

func TestParseTrack(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in            string
		ahead, behind int
		gone          bool
	}{
		{"", 0, 0, false},
		{"ahead 2", 2, 0, false},
		{"behind 3", 0, 3, false},
		{"ahead 1, behind 4", 1, 4, false},
		{"gone", 0, 0, true},
	}
	for _, tt := range tests {
		ahead, behind, gone := parseTrack(tt.in)
		if ahead != tt.ahead || behind != tt.behind || gone != tt.gone {
			t.Errorf("parseTrack(%q) = %d, %d, %v", tt.in, ahead, behind, gone)
		}
	}
}

func TestBranchesWithUpstream(t *testing.T) {
	t.Parallel()

	work, other := remoteSetup(t)
	r := NewRunner()
	ctx := context.Background()

	commit(t, other, "b.txt", "b\n")
	git(t, other, "push", "--quiet")
	commit(t, work, "c.txt", "c\n")
	git(t, work, "fetch", "--quiet")
	git(t, work, "branch", "feature/x")

	branches, err := r.Branches(ctx, work)
	if err != nil {
		t.Fatal(err)
	}

	byName := map[string]Branch{}
	for _, b := range branches {
		byName[b.Name] = b
	}
	if _, ok := byName["origin/HEAD"]; ok {
		t.Error("origin/HEAD hoort niet in de lijst")
	}

	main := byName["main"]
	if !main.Current || main.Remote || main.Upstream != "origin/main" || main.Ahead != 1 || main.Behind != 1 || main.Subject != "commit c.txt" {
		t.Errorf("main = %+v", main)
	}
	if feature := byName["feature/x"]; feature.Current || feature.Upstream != "" {
		t.Errorf("feature/x = %+v", feature)
	}
	if remote := byName["origin/main"]; !remote.Remote || remote.Subject != "commit b.txt" {
		t.Errorf("origin/main = %+v", remote)
	}
}

func TestUpstreamGone(t *testing.T) {
	t.Parallel()

	work, _ := remoteSetup(t)
	r := NewRunner()
	git(t, work, "switch", "--quiet", "--create", "tijdelijk")
	git(t, work, "push", "--quiet", "--set-upstream", "origin", "tijdelijk")
	git(t, work, "push", "--quiet", "origin", "--delete", "tijdelijk")
	git(t, work, "fetch", "--quiet", "--prune")

	branches, err := r.Branches(context.Background(), work)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range branches {
		if b.Name == "tijdelijk" && !b.UpstreamGone {
			t.Errorf("tijdelijk = %+v, want UpstreamGone", b)
		}
	}
}

func TestTags(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "a.txt", "a\n")
	git(t, dir, "tag", "licht")
	git(t, dir, "tag", "--annotate", "--message", "Release", "v1.0")

	tags, err := NewRunner().Tags(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 || tags[0].Name != "licht" || tags[1].Name != "v1.0" {
		t.Fatalf("Tags() = %+v", tags)
	}
	for _, tag := range tags {
		if tag.Commit != first {
			t.Errorf("tag %s wijst naar %s, want de commit %s", tag.Name, tag.Commit, first)
		}
	}
}

func TestCheckBranchName(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	r := NewRunner()

	if name, err := r.CheckBranchName(context.Background(), dir, "feature/nieuw"); err != nil || name != "feature/nieuw" {
		t.Errorf("geldig: %q, %v", name, err)
	}
	for _, bad := range []string{"", "-x", "a..b", "met spatie", "eindigt.lock", "a~1", "@"} {
		if _, err := r.CheckBranchName(context.Background(), dir, bad); !errors.Is(err, ErrInvalidBranchName) {
			t.Errorf("CheckBranchName(%q) = %v, want ErrInvalidBranchName", bad, err)
		}
	}
}

func TestBranchOperations(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "a\n")
	r := NewRunner()
	ctx := context.Background()

	if err := r.CreateBranch(ctx, dir, "zonder-wissel", "", false); err != nil {
		t.Fatal(err)
	}
	if head, _ := r.Head(ctx, dir); head.Branch != "main" {
		t.Errorf("na aanmaken zonder wisselen staat HEAD op %q", head.Branch)
	}

	if err := r.CreateBranch(ctx, dir, "feature", "", true); err != nil {
		t.Fatal(err)
	}
	commit(t, dir, "f.txt", "f\n")
	if head, _ := r.Head(ctx, dir); head.Branch != "feature" {
		t.Errorf("HEAD = %q, want feature", head.Branch)
	}

	if err := r.RenameBranch(ctx, dir, "zonder-wissel", "hernoemd"); err != nil {
		t.Fatal(err)
	}
	if err := r.Switch(ctx, dir, "main"); err != nil {
		t.Fatal(err)
	}

	// feature heeft een commit die nergens anders staat.
	if err := r.DeleteBranch(ctx, dir, "feature", false); !errors.Is(err, ErrNotMerged) {
		t.Errorf("DeleteBranch(feature) = %v, want ErrNotMerged", err)
	}
	if err := r.DeleteBranch(ctx, dir, "hernoemd", false); err != nil {
		t.Errorf("DeleteBranch(hernoemd) = %v", err)
	}
	if err := r.DeleteBranch(ctx, dir, "feature", true); err != nil {
		t.Errorf("DeleteBranch(feature, force) = %v", err)
	}

	branches, _ := r.Branches(ctx, dir)
	if len(branches) != 1 || branches[0].Name != "main" {
		t.Errorf("over = %+v", branches)
	}
}

func TestSwitchToRemote(t *testing.T) {
	t.Parallel()

	work, other := remoteSetup(t)
	r := NewRunner()
	ctx := context.Background()
	git(t, other, "switch", "--quiet", "--create", "feature/x")
	commit(t, other, "x.txt", "x\n")
	git(t, other, "push", "--quiet", "--set-upstream", "origin", "feature/x")
	git(t, work, "fetch", "--quiet")

	if err := r.SwitchToRemote(ctx, work, "origin/feature/x", "feature/x"); err != nil {
		t.Fatal(err)
	}

	head, _ := r.Head(ctx, work)
	upstream, remote, err := r.Upstream(ctx, work)
	if head.Branch != "feature/x" || err != nil || upstream != "origin/feature/x" || remote != "origin" {
		t.Errorf("HEAD = %q, upstream = %q, %q, %v", head.Branch, upstream, remote, err)
	}
}
