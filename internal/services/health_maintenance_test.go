package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func (e *env) commitFile(path, content string) {
	e.t.Helper()

	full := filepath.Join(e.dir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		e.t.Fatal(err)
	}
	e.write(filepath.ToSlash(path), content)
	e.git("add", "--", path)
	e.git("commit", "--quiet", "--no-gpg-sign", "-m", "add "+path)
}

func TestMaintenanceStatusOfANewRepository(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	env.commitFile("a.txt", "a\n")

	status, err := NewHealthService(env.workspace).Maintenance(context.Background(), env.root)
	if err != nil {
		t.Fatal(err)
	}
	if status.Objects.Loose < 3 || status.Partial || status.FSMonitor.Enabled || status.UntrackedCache.Enabled || status.Background.Registered {
		t.Errorf("status = %+v", status)
	}
	if status.Background.Scheduler == "" || len(status.OptimiseTasks) == 0 {
		t.Errorf("the status explains neither the scheduler nor Optimise: %+v", status)
	}
}

func TestSwitchesGoOnAndOffWithUndo(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	ctx := context.Background()
	service := NewHealthService(env.workspace)
	undo := NewUndoService(env.workspace)

	if err := service.SetUntrackedCache(ctx, env.root, true); err != nil {
		t.Fatal(err)
	}
	status, _ := service.Maintenance(ctx, env.root)
	if !status.UntrackedCache.Enabled {
		t.Fatal("core.untrackedCache did not go on")
	}
	items, err := undo.List(ctx, env.root)
	if err != nil || len(items) != 1 || items[0].Kind != UndoRepoConfig || items[0].Blocked != "" {
		t.Fatalf("undo list = %+v, %v", items, err)
	}
	if err := undo.Undo(ctx, env.root, items[0].ID); err != nil {
		t.Fatal(err)
	}
	if value, _ := env.workspace.git.ScopedConfig(ctx, env.root, "local", "core.untrackedCache"); value != "" {
		t.Errorf("after undo core.untrackedCache = %q, want the key gone", value)
	}

	// Uitzetten haalt de sleutel weg; staat hij elders aan, dan wordt het false.
	if err := service.SetUntrackedCache(ctx, env.root, false); err != nil {
		t.Fatal(err)
	}
	if items, _ = undo.List(ctx, env.root); len(items) != 0 {
		t.Errorf("turning off what was never on left %d undo items", len(items))
	}
	env.git("config", "--local", "core.untrackedCache", "true")
	if err := service.SetUntrackedCache(ctx, env.root, false); err != nil {
		t.Fatal(err)
	}
	if status, _ = service.Maintenance(ctx, env.root); status.UntrackedCache.Enabled {
		t.Error("core.untrackedCache did not go off")
	}
}

func TestSparseWithUndo(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	env.commitFile("root.txt", "r\n")
	env.commitFile("docs/a.md", "a\n")
	env.commitFile("src/app/main.go", "m\n")
	ctx := context.Background()
	service := NewHealthService(env.workspace)
	undo := NewUndoService(env.workspace)

	for _, bad := range []string{"", "../x", "a/../b", ".git", "/", "a\nb"} {
		assertCode(t, service.SetSparse(ctx, env.root, []string{bad}), CodeInvalidArgument)
	}

	// Een map twee keer, en met een slash erachter, telt als één.
	if err := service.SetSparse(ctx, env.root, []string{"src/", "src", "src/app"}); err != nil {
		t.Fatal(err)
	}
	tree, err := service.SparseTree(ctx, env.root)
	if err != nil {
		t.Fatal(err)
	}
	if !tree.Enabled || !tree.Cone || !slices.Equal(tree.Selected, []string{"src"}) {
		t.Errorf("tree = %+v", tree)
	}
	if !slices.Contains(tree.Dirs, "docs") {
		t.Errorf("the tree lacks docs, a folder outside the checkout: %v", tree.Dirs)
	}

	items, _ := undo.List(ctx, env.root)
	if len(items) != 1 || items[0].Kind != UndoSparse {
		t.Fatalf("undo list = %+v", items)
	}
	if err := undo.Undo(ctx, env.root, items[0].ID); err != nil {
		t.Fatal(err)
	}
	if tree, _ = service.SparseTree(ctx, env.root); tree.Enabled {
		t.Errorf("undo of the first choice should switch sparse checkout off: %+v", tree)
	}

	// Uitzetten kan ook terug.
	if err := service.SetSparse(ctx, env.root, []string{"docs"}); err != nil {
		t.Fatal(err)
	}
	if err := service.DisableSparse(ctx, env.root); err != nil {
		t.Fatal(err)
	}
	items, _ = undo.List(ctx, env.root)
	if len(items) == 0 || items[0].Kind != UndoSparse {
		t.Fatalf("undo list = %+v", items)
	}
	if err := undo.Undo(ctx, env.root, items[0].ID); err != nil {
		t.Fatal(err)
	}
	if tree, _ = service.SparseTree(ctx, env.root); !tree.Enabled || !slices.Equal(tree.Selected, []string{"docs"}) {
		t.Errorf("after undoing disable: %+v", tree)
	}
}

func TestMaintenanceStartAndStopWithUndo(t *testing.T) {
	env := openRepo(t)
	env.ownGlobalConfig()
	t.Setenv("GIT_TEST_MAINT_SCHEDULER", "crontab:true,systemd-timer:true,launchctl:true,schtasks:true")
	env.commitFile("a.txt", "a\n")

	ctx := context.Background()
	service := NewHealthService(env.workspace)
	undo := NewUndoService(env.workspace)

	if err := service.StartMaintenance(ctx, env.root); err != nil {
		t.Fatal(err)
	}
	if status, _ := service.Maintenance(ctx, env.root); !status.Background.Registered {
		t.Fatal("start did not register the repository")
	}
	items, _ := undo.List(ctx, env.root)
	if len(items) != 1 || items[0].Kind != UndoMaintenance {
		t.Fatalf("undo list = %+v", items)
	}
	if err := undo.Undo(ctx, env.root, items[0].ID); err != nil {
		t.Fatal(err)
	}
	if status, _ := service.Maintenance(ctx, env.root); status.Background.Registered {
		t.Fatal("undo of start left the repository registered")
	}

	if err := service.StartMaintenance(ctx, env.root); err != nil {
		t.Fatal(err)
	}
	if err := service.StopMaintenance(ctx, env.root); err != nil {
		t.Fatal(err)
	}
	if status, _ := service.Maintenance(ctx, env.root); status.Background.Registered {
		t.Fatal("stop left the repository registered")
	}
	items, _ = undo.List(ctx, env.root)
	if len(items) == 0 || items[0].Kind != UndoMaintenance {
		t.Fatalf("undo list = %+v", items)
	}
	if err := undo.Undo(ctx, env.root, items[0].ID); err != nil {
		t.Fatal(err)
	}
	if status, _ := service.Maintenance(ctx, env.root); !status.Background.Registered {
		t.Fatal("undo of stop did not start the maintenance again")
	}
}

func TestOptimiseKeepsTheObjects(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	env.commitFile("a.txt", "a\n")

	if err := NewHealthService(env.workspace).Optimise(context.Background(), env.root); err != nil {
		t.Fatal(err)
	}
	env.git("fsck", "--strict")
}

func TestIsPartialCloneFollowsTheConfig(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	service := NewHealthService(env.workspace)

	if partial, err := service.IsPartialClone(context.Background(), env.root); err != nil || partial {
		t.Fatalf("a normal repository: partial = %v, err = %v", partial, err)
	}
	env.git("config", "extensions.partialClone", "origin")
	if partial, err := service.IsPartialClone(context.Background(), env.root); err != nil || !partial {
		t.Errorf("partial clone: partial = %v, err = %v", partial, err)
	}
}
