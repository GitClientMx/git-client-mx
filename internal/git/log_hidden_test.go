package git

import (
	"context"
	"reflect"
	"testing"
)

func TestValidBranchRefRejectsGlobCharacters(t *testing.T) {
	t.Parallel()

	for _, ref := range []string{
		"refs/heads/*", "refs/heads/feat*", "refs/heads/a?b", "refs/heads/[ab]", "refs/heads/a[0-9]",
		"refs/heads/a\\b", "refs/remotes/origin/*", "refs/heads/{a,b}", "refs/heads/a b", "refs/heads/a:b", "refs/heads/a\x00b",
		"refs/heads/x/../y", "refs/heads/-x", "refs/heads/!a", "refs/heads/^a", "refs/heads/@{u}",
	} {
		if ValidBranchRef(ref) {
			t.Errorf("ValidBranchRef(%q) = true", ref)
		}
	}
}

func TestExcludeArgsOnlyPassesValidRefs(t *testing.T) {
	t.Parallel()

	hidden := []string{"refs/heads/a", "refs/heads/*", "refs/remotes/origin/b", "refs/heads/x?", "refs/heads/[a]", "refs/heads/"}

	if got, want := excludeArgs(hidden, "refs/heads/"), []string{"--exclude=a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("excludeArgs heads = %v, want %v", got, want)
	}
	if got, want := excludeArgs(hidden, "refs/remotes/"), []string{"--exclude=origin/b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("excludeArgs remotes = %v, want %v", got, want)
	}
}

func TestLogOnlyTips(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	runner := NewRunner()
	ctx := context.Background()
	base := commit(t, dir, "a.txt", "a\n")

	git(t, dir, "switch", "--quiet", "--create", "side")
	side := commit(t, dir, "s.txt", "s\n")
	// Een branch waarvan de naam met die van een andere begint, hoort er niet bij.
	git(t, dir, "switch", "--quiet", "--create", "sidekick", "main")
	commit(t, dir, "d.txt", "d\n")
	git(t, dir, "switch", "--quiet", "main")

	tips, err := runner.onlyTips(ctx, dir, []string{"refs/heads/side", "refs/heads/weg", "refs/heads/*", "refs/heads/side*", "refs/tags/x", "-x"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tips, []string{side}) {
		t.Errorf("onlyTips = %v, want [%s]", tips, side)
	}

	commits, err := runner.Log(ctx, dir, LogOptions{All: true, Only: []string{"refs/heads/side"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 || commits[0].Hash != side || commits[1].Hash != base {
		t.Errorf("log met Only = %+v", commits)
	}

	// Niets bruikbaars: alleen HEAD en de tags.
	commits, err = runner.Log(ctx, dir, LogOptions{All: true, Only: []string{"refs/heads/*"}})
	if err != nil || len(commits) != 1 || commits[0].Hash != base {
		t.Errorf("log met alleen een glob = %+v, %v", commits, err)
	}
}

func TestLogOnlyLeavesOutHeadAndItsNewerCommits(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	runner := NewRunner()
	ctx := context.Background()
	base := commit(t, dir, "a.txt", "a\n")

	git(t, dir, "switch", "--quiet", "--create", "side")
	side := commit(t, dir, "s.txt", "s\n")
	git(t, dir, "switch", "--quiet", "main")
	newer := commit(t, dir, "m.txt", "m\n")

	// HEAD staat op main, dat een nieuwere commit heeft: bij Only telt die niet mee.
	commits, err := runner.Log(ctx, dir, LogOptions{All: true, Only: []string{"refs/heads/side"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 || commits[0].Hash != side || commits[1].Hash != base {
		t.Errorf("log met Only = %+v, wil [%s %s] zonder %s", commits, side, base, newer)
	}
}
