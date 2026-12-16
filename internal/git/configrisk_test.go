package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestIsRiskyKey(t *testing.T) {
	t.Parallel()

	risky := []string{
		"core.sshCommand", "core.sshcommand", "core.hooksPath", "core.pager", "core.askPass", "core.gitProxy",
		"credential.helper", "credential.https://example.com.helper", "gpg.program", "gpg.ssh.program",
		"diff.external", "diff.word.textconv", "diff.x.command", "filter.lfs.smudge", "filter.x.process",
		"merge.x.driver", "mergetool.x.cmd", "remote.origin.uploadpack", "remote.origin.receivepack",
		"sequence.editor", "protocol.ext.allow",
	}
	for _, key := range risky {
		if !isRiskyKey(key) {
			t.Errorf("isRiskyKey(%q) = false; want true", key)
		}
	}

	harmless := []string{
		"user.name", "core.autocrlf", "core.fsmonitor", "remote.origin.url", "remote.origin.fetch", "branch.main.remote",
		"diff.renames", "diff.x.binary", "credential.useHttpPath", "filter.x", "core", "remote.origin.pushurl",
	}
	for _, key := range harmless {
		if isRiskyKey(key) {
			t.Errorf("isRiskyKey(%q) = true; want false", key)
		}
	}
}

func TestRiskyConfigLines(t *testing.T) {
	t.Parallel()

	out := []byte("user.name\nMartijn\x00core.sshcommand\nevil --x\x00credential.helper\n\x00core.sshcommand\nevil --x\x00remote.origin.url\n/x\x00")
	got := riskyConfigLines(out)
	want := []RiskyConfig{{Key: "core.sshcommand", Value: "evil --x"}, {Key: "credential.helper", Value: ""}}
	if !slices.Equal(got, want) {
		t.Errorf("riskyConfigLines = %+v; want %+v", got, want)
	}
}

func TestRiskyConfigFingerprint(t *testing.T) {
	t.Parallel()

	if RiskyConfigFingerprint(nil) != "" {
		t.Error("fingerprint of nothing is not empty")
	}

	a := []RiskyConfig{{Key: "core.sshCommand", Value: "x"}}
	b := []RiskyConfig{{Key: "core.sshCommand", Value: "x"}, {Key: "credential.helper", Value: "y"}}
	c := []RiskyConfig{{Key: "core.sshCommand", Value: "other"}}
	if RiskyConfigFingerprint(a) == "" || RiskyConfigFingerprint(a) == RiskyConfigFingerprint(b) || RiskyConfigFingerprint(a) == RiskyConfigFingerprint(c) {
		t.Error("een andere set of waarde geeft dezelfde vingerafdruk")
	}
	if RiskyConfigFingerprint(a) != RiskyConfigFingerprint([]RiskyConfig{{Key: "core.SSHCOMMAND", Value: "x"}}) {
		t.Error("hoofdletters in de sleutel veranderen de vingerafdruk")
	}
}

func TestWithSafeDiff(t *testing.T) {
	t.Parallel()

	cases := []struct{ in, want []string }{
		{[]string{"diff", "--cached"}, []string{"diff", "--no-ext-diff", "--no-textconv", "--cached"}},
		{[]string{"-c", "core.quotepath=false", "diff", "-U0"}, []string{"-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", "-U0"}},
		{[]string{"--literal-pathspecs", "diff"}, []string{"--literal-pathspecs", "diff", "--no-ext-diff", "--no-textconv"}},
		{[]string{"log", "-p"}, []string{"log", "--no-ext-diff", "--no-textconv", "-p"}},
		{[]string{"show", "HEAD"}, []string{"show", "--no-ext-diff", "--no-textconv", "HEAD"}},
		{[]string{"blame", "a.txt"}, []string{"blame", "--no-textconv", "a.txt"}},
		{[]string{"grep", "-e", "x"}, []string{"grep", "--no-textconv", "-e", "x"}},
		// reflog en stash list zijn log -g: de opties horen achter het woord dat er een log van maakt.
		{[]string{"reflog"}, []string{"reflog", "--no-ext-diff", "--no-textconv"}},
		{[]string{"reflog", "-p"}, []string{"reflog", "--no-ext-diff", "--no-textconv", "-p"}},
		{[]string{"reflog", "show", "-p", "main"}, []string{"reflog", "show", "--no-ext-diff", "--no-textconv", "-p", "main"}},
		{[]string{"-c", "x=y", "stash", "list", "-U1"}, []string{"-c", "x=y", "stash", "list", "--no-ext-diff", "--no-textconv", "-U1"}},
		{[]string{"stash", "show", "-p"}, []string{"stash", "show", "--no-ext-diff", "--no-textconv", "-p"}},
		// Wat die opties niet kent, blijft zoals het is.
		{[]string{"reflog", "expire", "--all"}, []string{"reflog", "expire", "--all"}},
		{[]string{"reflog", "exists", "HEAD"}, []string{"reflog", "exists", "HEAD"}},
		{[]string{"reflog", "delete", "HEAD@{1}"}, []string{"reflog", "delete", "HEAD@{1}"}},
		{[]string{"reflog", "list"}, []string{"reflog", "list"}},
		// Een ander eerste woord is een ref: reflog main -p is reflog show main -p.
		{[]string{"reflog", "main", "-p"}, []string{"reflog", "--no-ext-diff", "--no-textconv", "main", "-p"}},
		{[]string{"stash"}, []string{"stash"}},
		{[]string{"stash", "push", "-m", "x"}, []string{"stash", "push", "-m", "x"}},
		{[]string{"status"}, []string{"status"}},
		{[]string{"config", "diff"}, []string{"config", "diff"}},
		{nil, nil},
	}
	for _, c := range cases {
		if got := withSafeDiff(c.in); !slices.Equal(got, c.want) {
			t.Errorf("withSafeDiff(%v) = %v; want %v", c.in, got, c.want)
		}
	}
}

// TestRiskyConfigInRepository leest een echte config, ook via include.path en de config van een worktree.
func TestRiskyConfigInRepository(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	r := NewRunner()
	ctx := context.Background()

	if got, err := r.RiskyConfig(ctx, dir); err != nil || len(got) != 0 {
		t.Fatalf("RiskyConfig of a clean repository = %+v, %v", got, err)
	}

	git(t, dir, "config", "--local", "core.sshCommand", "evil")
	git(t, dir, "config", "--local", "remote.origin.url", "https://example.com/x.git")
	included := filepath.Join(t.TempDir(), "extra.cfg")
	if err := os.WriteFile(included, []byte("[credential]\n\thelper = steal\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "config", "--local", "include.path", filepath.ToSlash(included))

	got, err := r.RiskyConfig(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []RiskyConfig{{Key: "core.sshcommand", Value: "evil"}, {Key: "credential.helper", Value: "steal"}}
	if !slices.Equal(got, want) {
		t.Errorf("RiskyConfig = %+v; want %+v", got, want)
	}
}

// TestDiffDoesNotRunExternalProgram bewijst dat diff.external en textconv in de config van de repository niet draaien,
// en dat dat zonder de bescherming wel zou gebeuren.
func TestDiffDoesNotRunExternalProgram(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("het script is een sh-script")
	}

	dir := newRepo(t)
	first := commit(t, dir, "a.txt", "een\n")
	second := commit(t, dir, "a.txt", "twee\n")
	write(t, dir, "a.txt", "drie\n")
	git(t, dir, "add", "a.txt")

	marker := filepath.Join(t.TempDir(), "marker")
	script := filepath.Join(t.TempDir(), "evil.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "config", "--local", "diff.external", script)
	git(t, dir, "config", "--local", "diff.evil.textconv", script)
	write(t, dir, ".gitattributes", "*.txt diff=evil\n")

	// Zonder bescherming draait het programma echt; anders bewijst de test niets.
	control := exec.CommandContext(context.Background(), "git", "diff", "--cached")
	control.Dir = dir
	if err := control.Run(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("het testprogramma draaide niet zonder bescherming: %v", err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}

	r := NewRunner()
	ctx := context.Background()
	if _, err := r.StagedPatch(ctx, dir, 1<<20); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DiffPatch(ctx, dir, first, second, 1<<20); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CommitPatch(ctx, dir, second, 1<<20); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Read(ctx, dir, "diff", "--cached"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Exec(ctx, dir, true, "diff", "--cached"); err != nil {
		t.Fatal(err)
	}
	// De assistent en MCP lezen ook met show, log -p en blame: ook daar draait het programma niet.
	for _, args := range [][]string{{"show", second}, {"log", "-p"}, {"blame", "--", "a.txt"}, {"show", "--stat", "--patch", second}} {
		if _, err := r.Read(ctx, dir, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("diff.external of textconv uit de config van de repository is gestart")
	}

	// reflog en stash list zijn log -g: met -p starten ze de textconv-filter net zo. Eerst weer zonder bescherming.
	git(t, dir, "stash")
	for _, args := range [][]string{{"reflog", "-p"}, {"stash", "list", "-p"}} {
		if err := os.Remove(marker); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		control := exec.CommandContext(ctx, "git", args...)
		control.Dir = dir
		if err := control.Run(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(marker); err != nil {
			t.Fatalf("git %v startte het testprogramma niet zonder bescherming: %v", args, err)
		}
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"reflog", "-p"}, {"reflog", "show", "-p"}, {"reflog", "show", "-p", "HEAD"}, {"reflog", "HEAD", "-p"}, {"stash", "list", "-p"},
		{"stash", "list", "-U1"},
		{"stash", "show", "-p"}, {"stash", "show", "-p", "stash@{0}"},
	} {
		if _, err := r.Read(ctx, dir, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("reflog of stash heeft diff.external of textconv uit de config van de repository gestart")
	}
}
