package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// readOrderRepo is een repository met main en een worktree voor agent/one, met een commit die
// productiecode, een test, een lockfile en een herformattering aanraakt.
func readOrderRepo(t *testing.T) (e *env, worktree string) {
	t.Helper()

	e = openRepo(t)
	e.write("fmt.go", "package a\n\nfunc F() {\nreturn\n}\n")
	e.write("package-lock.json", "{}\n")
	e.write("zeta.go", "package a\n")
	e.git("add", "-A")
	e.git("commit", "--quiet", "-m", "basis")
	e.git("branch", "agent/one")
	worktree = filepath.Join(t.TempDir(), "one")
	e.git("worktree", "add", "--quiet", worktree, "agent/one")

	writeIn := func(file, content string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(worktree, file)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(worktree, file), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeIn("zeta.go", "package a\n\nfunc Z() {}\n")
	writeIn("alfa/alfa.go", "package alfa\n")
	writeIn("alfa/alfa_test.go", "package alfa\n")
	writeIn("package-lock.json", "{\"a\":1}\n")
	writeIn("fmt.go", "package a\n\nfunc F() {\n\treturn\n}\n")
	runner := git.NewRunner()
	for _, args := range [][]string{{"add", "-A"}, {"commit", "--quiet", "-m", "alles"}} {
		if _, err := runner.Run(context.Background(), worktree, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}

	return e, worktree
}

func readPaths(order ReadOrder) []string {
	paths := make([]string, 0, len(order.Entries))
	for _, entry := range order.Entries {
		paths = append(paths, entry.Path)
	}

	return paths
}

func TestReadOrderSortsAndMarks(t *testing.T) {
	t.Parallel()

	e, _ := readOrderRepo(t)
	service := NewReadOrderService(e.workspace)
	ctx := context.Background()
	head := e.revParse("agent/one")

	order, err := service.RangeOrder(ctx, e.root, "agent/one", e.revParse("main"), head)
	if err != nil {
		t.Fatal(err)
	}

	// Productiecode (op pad), dan tests, dan lockfiles, dan wat alleen herformatteerd is.
	want := []string{"alfa/alfa.go", "zeta.go", "alfa/alfa_test.go", "package-lock.json", "fmt.go"}
	if got := readPaths(order); !slices.Equal(got, want) {
		t.Fatalf("volgorde = %v, wil %v", got, want)
	}
	if order.Unread != 5 {
		t.Errorf("ongelezen = %d, wil 5", order.Unread)
	}
	if entry := order.Entries[1]; entry.Added != 2 || entry.Deleted != 0 || entry.Change != git.ChangeModified || entry.Read {
		t.Errorf("zeta.go = %+v", entry)
	}

	// Een vinkje zet het bestand op gelezen, op de plek waar het staat.
	zeta := order.Entries[1]
	if err := service.SetRead(ctx, e.root, "agent/one", zeta.Path, zeta.Blob, true); err != nil {
		t.Fatal(err)
	}
	order, err = NewReadOrderService(e.workspace).RangeOrder(ctx, e.root, "agent/one", e.revParse("main"), head)
	if err != nil || !order.Entries[1].Read || order.Entries[1].Changed || order.Unread != 4 {
		t.Fatalf("na het vinkje = %+v, %v", order, err)
	}

	// Het vinkje staat in de .git-map, niet in de werkmap.
	if _, err := os.Stat(filepath.Join(e.dir, ".git", "git-client-mx", "read")); err != nil {
		t.Errorf("de vinkjes staan niet in de .git-map: %v", err)
	}

	// Uitzetten haalt het weer weg.
	if err := service.SetRead(ctx, e.root, "agent/one", zeta.Path, "", false); err != nil {
		t.Fatal(err)
	}
	order, _ = service.RangeOrder(ctx, e.root, "agent/one", e.revParse("main"), head)
	if order.Entries[1].Read || order.Unread != 5 {
		t.Errorf("na het uitzetten = %+v", order.Entries[1])
	}
}

func TestReadOrderChangedSinceReading(t *testing.T) {
	t.Parallel()

	e, worktree := readOrderRepo(t)
	service := NewReadOrderService(e.workspace)
	ctx := context.Background()

	order, err := service.RangeOrder(ctx, e.root, "agent/one", e.revParse("main"), e.revParse("agent/one"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range order.Entries {
		if err := service.SetRead(ctx, e.root, "agent/one", entry.Path, entry.Blob, true); err != nil {
			t.Fatal(err)
		}
	}

	// Een volgende ronde: de agent verandert één bestand.
	reviewCommit(t, worktree, "zeta.go", "package a\n\nfunc Z() {}\n\nfunc Y() {}\n", "ronde twee")

	order, err = service.RangeOrder(ctx, e.root, "agent/one", e.revParse("main"), e.revParse("agent/one"))
	if err != nil {
		t.Fatal(err)
	}
	if order.Unread != 1 {
		t.Fatalf("ongelezen = %d, wil 1: %+v", order.Unread, order.Entries)
	}
	for _, entry := range order.Entries {
		if changed := entry.Path == "zeta.go"; entry.Read == changed || entry.Changed != changed {
			t.Errorf("%s: gelezen %v, veranderd %v", entry.Path, entry.Read, entry.Changed)
		}
	}
}

func TestReadOrderTreeAndErrors(t *testing.T) {
	t.Parallel()

	e, _ := readOrderRepo(t)
	service := NewReadOrderService(e.workspace)
	ctx := context.Background()

	// Compare geeft de twee commits zelf; zonder afsplitspunt is er geen herformattering.
	order, err := service.TreeOrder(ctx, e.root, "agent/one", e.revParse("main"), e.revParse("agent/one"))
	want := []string{"alfa/alfa.go", "fmt.go", "zeta.go", "alfa/alfa_test.go", "package-lock.json"}
	if err != nil || !slices.Equal(readPaths(order), want) {
		t.Fatalf("TreeOrder = %+v, %v", order, err)
	}

	if _, err := service.TreeOrder(ctx, e.root, "-x", "a", "b"); err == nil {
		t.Error("een ongeldige branchnaam is geen fout")
	}
	if err := service.SetRead(ctx, e.root, "agent/one", "a.go", "geen-hash", true); err == nil {
		t.Error("een vinkje zonder blob is geen fout")
	}
	if err := service.SetRead(ctx, e.root, "agent/one", strings.Repeat("a", 600), "", false); err == nil {
		t.Error("een te lang pad is geen fout")
	}
}
