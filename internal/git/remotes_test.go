package git

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestCheckRemoteName(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"origin", "upstream", "my-fork", "fork_2", "a"} {
		if err := CheckRemoteName(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", "-x", "--upload-pack=x", "a b", "a/b", "../x", ".hidden", "a\nb", "é"} {
		if err := CheckRemoteName(name); !errors.Is(err, ErrInvalidRemoteName) {
			t.Errorf("%q: err = %v, want ErrInvalidRemoteName", name, err)
		}
	}
}

func TestCheckRemoteURL(t *testing.T) {
	t.Parallel()

	for _, address := range []string{
		"https://codeberg.org/me/app.git",
		"https://github.com/o/r",
		"git@github.com:o/r.git",
		"ssh://git@host.example/o/r.git",
		"../sibling.git",
	} {
		if err := CheckRemoteURL(address); err != nil {
			t.Errorf("%q: %v", address, err)
		}
	}

	for _, address := range []string{"https://me:secret@host.example/o/r", "https://ghp_abcdef@github.com/o/r"} {
		if err := CheckRemoteURL(address); !errors.Is(err, ErrCredentialsInURL) {
			t.Errorf("%q: err = %v, want ErrCredentialsInURL", address, err)
		}
	}
	for _, address := range []string{"", "-oProxyCommand=x", "ext::sh -c id", "fd::3", "ftp://host/x", "https://host/x\n"} {
		if err := CheckRemoteURL(address); err == nil {
			t.Errorf("%q must be refused", address)
		}
	}
}

func TestRemotesCanBeAddedRenamedChangedAndRemoved(t *testing.T) {
	dir := newRepo(t)
	commit(t, dir, "a.txt", "a\n")
	runner := NewRunner()
	ctx := context.Background()

	if err := runner.AddRemote(ctx, dir, "origin", "https://codeberg.org/me/app.git"); err != nil {
		t.Fatal(err)
	}
	if err := runner.AddRemote(ctx, dir, "upstream", "https://github.com/org/app.git"); err != nil {
		t.Fatal(err)
	}
	if err := runner.AddRemote(ctx, dir, "origin", "https://example.invalid/x.git"); !errors.Is(err, ErrRemoteExists) {
		t.Errorf("adding a second origin: %v, want ErrRemoteExists", err)
	}

	list, err := runner.RemoteList(ctx, dir)
	if err != nil || len(list) != 2 || list[0].Name != "origin" || list[1].Name != "upstream" || list[1].URL != "https://github.com/org/app.git" || list[1].PushURL != "" {
		t.Fatalf("RemoteList = %+v, %v (sorted by name)", list, err)
	}

	if err := runner.SetRemoteURL(ctx, dir, "upstream", "git@github.com:org/app.git"); err != nil {
		t.Fatal(err)
	}
	if err := runner.RenameRemote(ctx, dir, "upstream", "org"); err != nil {
		t.Fatal(err)
	}
	if err := runner.RenameRemote(ctx, dir, "upstream", "x"); !errors.Is(err, ErrNoSuchRemote) {
		t.Errorf("renaming a remote that is gone: %v, want ErrNoSuchRemote", err)
	}
	if err := runner.RenameRemote(ctx, dir, "org", "origin"); !errors.Is(err, ErrRemoteExists) {
		t.Errorf("renaming onto an existing name: %v, want ErrRemoteExists", err)
	}

	list, err = runner.RemoteList(ctx, dir)
	if err != nil || len(list) != 2 || list[0].Name != "org" || list[0].URL != "git@github.com:org/app.git" {
		t.Fatalf("RemoteList after the changes = %+v, %v", list, err)
	}

	if err := runner.RemoveRemote(ctx, dir, "org"); err != nil {
		t.Fatal(err)
	}
	if names, err := runner.Remotes(ctx, dir); err != nil || len(names) != 1 || names[0] != "origin" {
		t.Errorf("Remotes after removing = %v, %v", names, err)
	}
	if err := runner.RemoveRemote(ctx, dir, "org"); !errors.Is(err, ErrNoSuchRemote) {
		t.Errorf("removing twice: %v, want ErrNoSuchRemote", err)
	}
}

func TestRemoteListShowsASeparatePushAddressAndHidesPasswords(t *testing.T) {
	dir := newRepo(t)
	runner := NewRunner()
	ctx := context.Background()

	git(t, dir, "remote", "add", "origin", "https://me:secret@codeberg.org/me/app.git")
	git(t, dir, "remote", "set-url", "--push", "origin", "ssh://git@codeberg.org/me/app.git")

	list, err := runner.RemoteList(ctx, dir)
	if err != nil || len(list) != 1 {
		t.Fatalf("RemoteList = %+v, %v", list, err)
	}
	if list[0].URL != "https://codeberg.org/me/app.git" || list[0].PushURL != "ssh://git@codeberg.org/me/app.git" {
		t.Errorf("remote = %+v, want the password gone and the push address shown", list[0])
	}
}

func TestRemoveRemoteForgetsItsBranchesAndUpstreams(t *testing.T) {
	dir := newRepo(t)
	head := commit(t, dir, "a.txt", "a\n")
	runner := NewRunner()
	ctx := context.Background()

	git(t, dir, "remote", "add", "origin", "https://example.invalid/x.git")
	git(t, dir, "update-ref", "refs/remotes/origin/main", head)
	git(t, dir, "branch", "--set-upstream-to=origin/main", "main")

	if err := runner.RemoveRemote(ctx, dir, "origin"); err != nil {
		t.Fatal(err)
	}

	if out, err := runner.Run(ctx, dir, "for-each-ref", "refs/remotes"); err != nil || len(out) != 0 {
		t.Errorf("remote branches after removing = %q, %v", out, err)
	}
	if _, _, err := runner.Upstream(ctx, dir); err == nil {
		t.Error("the upstream must be gone with the remote")
	}
}

func TestSetRemotePushURLSetsAndClearsTheOwnPushAddress(t *testing.T) {
	dir := newRepo(t)
	runner := NewRunner()
	ctx := context.Background()

	git(t, dir, "remote", "add", "origin", "https://codeberg.org/me/app.git")

	if err := runner.SetRemotePushURL(ctx, dir, "origin", "git@codeberg.org:me/app.git"); err != nil {
		t.Fatal(err)
	}
	if list, err := runner.RemoteList(ctx, dir); err != nil || list[0].PushURL != "git@codeberg.org:me/app.git" {
		t.Fatalf("RemoteList = %+v, %v, want the push address", list, err)
	}

	for range 2 {
		if err := runner.SetRemotePushURL(ctx, dir, "origin", ""); err != nil {
			t.Fatalf("clearing: %v (twice is fine)", err)
		}
	}
	if list, err := runner.RemoteList(ctx, dir); err != nil || list[0].PushURL != "" {
		t.Errorf("RemoteList = %+v, %v, want no push address", list, err)
	}
	if err := runner.SetRemotePushURL(ctx, dir, "origin", "https://me:secret@codeberg.org/me/app.git"); !errors.Is(err, ErrCredentialsInURL) {
		t.Errorf("a password in the push address: %v", err)
	}
}

func TestProbeRemoteCountsBranchesAndFindsTheDefault(t *testing.T) {
	server := newRepo(t)
	commit(t, server, "a.txt", "a\n")
	git(t, server, "branch", "feature/x")
	git(t, server, "tag", "v1")
	here := newRepo(t)

	probe, err := NewRunner().ProbeRemote(context.Background(), here, server)
	if err != nil {
		t.Fatal(err)
	}
	if probe.Branches != 2 || probe.DefaultBranch != "main" {
		t.Errorf("ProbeRemote = %+v, want 2 branches and main", probe)
	}

	if _, err := NewRunner().ProbeRemote(context.Background(), here, "ext::sh -c x"); !errors.Is(err, ErrUnsafeURL) {
		t.Errorf("an unsafe address: %v", err)
	}
}

func TestParseProbe(t *testing.T) {
	t.Parallel()

	probe := parseProbe("ref: refs/heads/trunk\tHEAD\r\nabc\tHEAD\nabc\trefs/heads/trunk\nabc\trefs/heads/a/b\n")
	if probe.Branches != 2 || probe.DefaultBranch != "trunk" {
		t.Errorf("parseProbe = %+v", probe)
	}
}

func TestDefaultRemoteFollowsRenameAndGoesWithRemove(t *testing.T) {
	dir := newRepo(t)
	runner := NewRunner()
	ctx := context.Background()

	git(t, dir, "remote", "add", "origin", "https://codeberg.org/me/app.git")
	git(t, dir, "remote", "add", "github", "https://github.com/me/app.git")

	if err := runner.SetDefaultRemote(ctx, dir, "nope"); !errors.Is(err, ErrNoSuchRemote) {
		t.Errorf("a default that does not exist: %v", err)
	}
	if err := runner.SetDefaultRemote(ctx, dir, "github"); err != nil {
		t.Fatal(err)
	}
	if out := trim(git(t, dir, "config", "--get", "checkout.defaultRemote")); out != "github" {
		t.Errorf("checkout.defaultRemote = %q", out)
	}

	list, err := runner.RemoteList(ctx, dir)
	if err != nil || !list[0].Default || list[1].Default {
		t.Fatalf("RemoteList = %+v, %v, want github as the default", list, err)
	}

	if err := runner.RenameRemote(ctx, dir, "github", "gh"); err != nil {
		t.Fatal(err)
	}
	if name, _ := runner.DefaultRemote(ctx, dir); name != "gh" {
		t.Errorf("default after rename = %q, want gh", name)
	}

	if err := runner.RemoveRemote(ctx, dir, "gh"); err != nil {
		t.Fatal(err)
	}
	if name, err := runner.DefaultRemote(ctx, dir); name != "" || err != nil {
		t.Errorf("default after remove = %q, %v, want none", name, err)
	}
}

func TestPushAllPushesEveryBranchAndTagAndNeverForces(t *testing.T) {
	here := newRepo(t)
	commit(t, here, "a.txt", "a\n")
	git(t, here, "branch", "feature")
	git(t, here, "tag", "v1")
	server := t.TempDir()
	git(t, server, "init", "--quiet", "--bare", "--initial-branch=main")
	runner := NewRunner()
	ctx := context.Background()

	result, err := runner.PushAll(ctx, here, server, "origin")
	if err != nil || result.Branches != 2 || result.Tags != 1 || len(result.Rejected) != 0 {
		t.Fatalf("PushAll = %+v, %v, want 2 branches and 1 tag", result, err)
	}

	// Iemand anders zet main op de server verder; dan weigert de server main, en de rest staat er al.
	other := t.TempDir()
	git(t, other, "clone", "--quiet", server, ".")
	commit(t, other, "b.txt", "b\n")
	git(t, other, "push", "--quiet", "origin", "main")
	commit(t, here, "c.txt", "c\n")

	result, err = runner.PushAll(ctx, here, server, "origin")
	if err != nil || len(result.Rejected) != 1 || result.Rejected[0] != "main" || result.Branches != 1 || result.Tags != 1 {
		t.Errorf("PushAll after the server moved on = %+v, %v, want main rejected", result, err)
	}
}

func TestPushAllTakesAlongWhatOnlyTheOldRemoteHas(t *testing.T) {
	old := newRepo(t)
	commit(t, old, "a.txt", "a\n")
	git(t, old, "branch", "behind")
	git(t, old, "branch", "split")
	here := t.TempDir()
	git(t, here, "clone", "--quiet", old, ".")
	git(t, here, "branch", "behind", "origin/behind")
	git(t, here, "branch", "split", "origin/split")
	for _, branch := range []string{"behind", "split"} {
		git(t, old, "switch", "--quiet", branch)
		commit(t, old, branch+".txt", "old\n")
	}
	git(t, old, "switch", "--quiet", "-c", "only-there")
	git(t, here, "fetch", "--quiet")
	git(t, here, "switch", "--quiet", "split")
	commit(t, here, "here.txt", "here\n")
	server := t.TempDir()
	git(t, server, "init", "--quiet", "--bare", "--initial-branch=main")

	result, err := NewRunner().PushAll(context.Background(), here, server, "origin")
	if err != nil || result.Branches != 4 || len(result.Rejected) != 0 || !slices.Equal(result.Diverged, []string{"split"}) {
		t.Fatalf("PushAll = %+v, %v, want 4 branches and split diverged", result, err)
	}
	for _, branch := range []string{"behind", "only-there"} {
		if got, want := string(git(t, server, "rev-parse", branch)), string(git(t, old, "rev-parse", branch)); got != want {
			t.Errorf("%s on the server = %s, want %s", branch, got, want)
		}
	}
}
