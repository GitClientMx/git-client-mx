package services

import (
	"context"
	"testing"
)

func TestOpenQuietlyLeavesTheRecentListAndTheWatcherAlone(t *testing.T) {
	t.Parallel()

	env := newEnv(t)
	env.git("init", "--quiet", "--initial-branch=main")
	ctx := context.Background()

	root, err := OpenQuietly(ctx, env.repos, env.dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(env.recent.list) != 0 {
		t.Errorf("de recente lijst is aangeraakt: %+v", env.recent.list)
	}
	if len(env.watcher.watched) != 0 {
		t.Errorf("er startte een watcher: %v", env.watcher.watched)
	}
	// De backend kent de repository wel: de bronnen van de scheduler werken erop.
	if _, err := env.changes.Status(ctx, root); err != nil {
		t.Errorf("Status na OpenQuietly: %v", err)
	}

	if _, err := OpenQuietly(ctx, env.repos, "relatief/pad"); err == nil {
		t.Error("een relatief pad geeft een fout")
	}
}
