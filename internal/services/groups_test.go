package services

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

func newGroupService(t *testing.T, e *env, notifier Notifier) (*GroupService, *settings.Store) {
	t.Helper()

	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))

	return NewGroupService(e.workspace, store, NewSyncService(e.workspace, nil), notifier), store
}

// remoteWithACommit maakt een kale repository met een commit op main en geeft het pad, met een tweede werkmap om er later nog iets
// naartoe te pushen.
func remoteWithACommit(t *testing.T) (bare string, pusher *env) {
	t.Helper()

	bare = t.TempDir()
	if _, err := git.NewRunner().Read(context.Background(), bare, "init", "--bare", "-q", "--initial-branch=main", "."); err != nil {
		t.Fatal(err)
	}

	pusher = openRepo(t)
	pusher.commit("a.txt", "1")
	pusher.git("remote", "add", "origin", bare)
	pusher.git("push", "-q", "origin", "main")

	return bare, pusher
}

func TestGroupManagementAndTheStateOfEachFolder(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service, _ := newGroupService(t, e, nil)
	ctx := context.Background()
	gone := filepath.Join(t.TempDir(), "gone")
	plain := t.TempDir()

	if err := service.CreateGroup("Work"); err != nil {
		t.Fatal(err)
	}
	if err := service.CreateGroup("work"); errorCode(toError(err)) != CodeInvalidArgument {
		t.Errorf("a second group with the same name = %v, want invalid_argument", err)
	}
	if err := service.CreateGroup("  "); errorCode(toError(err)) != CodeInvalidArgument {
		t.Errorf("an empty name = %v, want invalid_argument", err)
	}
	if err := service.RenameGroup("Nope", "Other"); errorCode(toError(err)) != CodeNotFound {
		t.Errorf("renaming an unknown group = %v, want not_found", err)
	}

	// Een submap van een repository wordt de repository zelf; een map die geen repository is, kan er niet in.
	if err := service.AddFolder(ctx, "Work", filepath.Join(e.root, ".git", "..")); err != nil {
		t.Fatal(err)
	}
	if err := service.AddFolder(ctx, "Work", plain); errorCode(toError(err)) != CodeNotRepository {
		t.Errorf("adding a plain folder = %v, want not_repository", err)
	}
	if err := service.AddFolder(ctx, "Work", "relative/path"); errorCode(toError(err)) != CodeInvalidArgument {
		t.Errorf("adding a relative path = %v, want invalid_argument", err)
	}

	// Een map die verdwijnt, wordt gemeld en blijft staan tot de gebruiker hem zelf haalt.
	store := service.store
	if err := store.AddToRepositoryGroup("Work", gone); err != nil {
		t.Fatal(err)
	}
	groups, err := service.Groups(ctx)
	if err != nil || len(groups) != 1 || len(groups[0].Folders) != 2 {
		t.Fatalf("Groups = %+v, %v", groups, err)
	}
	if got := groups[0].Folders; got[0].Status != FolderOK || got[1].Status != FolderMissing || got[1].Name != "gone" {
		t.Errorf("folders = %+v, want ok and missing", got)
	}

	if err := service.RemoveFolder("Work", gone); err != nil {
		t.Fatal(err)
	}
	if err := service.RenameGroup("Work", "Office"); err != nil {
		t.Fatal(err)
	}
	if groups, _ = service.Groups(ctx); len(groups) != 1 || groups[0].Name != "Office" || len(groups[0].Folders) != 1 {
		t.Errorf("after rename and remove = %+v", groups)
	}

	if err := service.DeleteGroup("Office"); err != nil {
		t.Fatal(err)
	}
	if groups, _ = service.Groups(ctx); len(groups) != 0 {
		t.Errorf("after delete = %+v", groups)
	}
}

func TestFetchOfAGroupGoesOnWhenOneRepositoryFails(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Eén repository die kan ophalen: er staat een nieuwe commit op de remote.
	bare, pusher := remoteWithACommit(t)
	good := openRepo(t)
	good.git("remote", "add", "origin", bare)
	good.git("fetch", "-q", "origin")
	pusher.commit("a.txt", "2")
	pusher.git("push", "-q", "origin", "main")
	want := pusher.rev("HEAD")

	// Eén waarvan de remote niet bestaat.
	broken := openRepo(t)
	broken.git("remote", "add", "origin", filepath.Join(t.TempDir(), "nowhere"))

	// Eén zonder remotes, en één map die verdwenen is.
	noRemote := openRepo(t)
	gone := filepath.Join(t.TempDir(), "gone")

	notifier := &fakeNotifier{}
	service, store := newGroupService(t, good, notifier)
	if err := store.CreateRepositoryGroup("Work"); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{broken.root, gone, good.root, noRemote.root} {
		if err := store.AddToRepositoryGroup("Work", folder); err != nil {
			t.Fatal(err)
		}
	}

	summary, err := service.Fetch(ctx, "work")
	if err != nil {
		t.Fatal(err)
	}

	states := map[string]GroupFetchResult{}
	for _, result := range summary.Results {
		states[result.Path] = result
	}
	if len(summary.Results) != 4 || summary.Results[0].Path != broken.root || summary.Results[2].Path != good.root {
		t.Fatalf("results = %+v, want one per folder in the order of the group", summary.Results)
	}
	if got := states[good.root]; got.State != FetchDone {
		t.Errorf("good repository = %+v, want done", got)
	}
	if got := states[broken.root]; got.State != FetchFailed || got.Detail == "" {
		t.Errorf("broken repository = %+v, want failed with a reason", got)
	}
	if got := states[gone]; got.State != FetchSkipped || !strings.Contains(got.Detail, "gone") {
		t.Errorf("missing folder = %+v, want skipped because it is gone", got)
	}
	if got := states[noRemote.root]; got.State != FetchSkipped || got.Detail != "no remotes" {
		t.Errorf("repository without remotes = %+v, want skipped", got)
	}
	if summary.Fetched != 1 || summary.Failed != 1 || summary.Skipped != 2 {
		t.Errorf("summary = %d fetched, %d failed, %d skipped, want 1, 1, 2", summary.Fetched, summary.Failed, summary.Skipped)
	}

	// De mislukking van de ene repository stopte de andere niet: de nieuwe commit is binnen.
	if got := good.rev("refs/remotes/origin/main"); got != want {
		t.Errorf("origin/main of the good repository = %s, want %s", got, want)
	}

	// Welke van de drie die tegelijk ophalen als laatste klaar is, ligt niet vast: de teller van de goede repository kan dus
	// onder de 4 zijn. De groep als geheel komt wel tot 4 van 4.
	last := lastGroupProgress(t, notifier, good.root)
	if last.State != FetchDone || last.Total != 4 {
		t.Errorf("last progress of the good repository = %+v, want done, of 4", last)
	}
	if done := mostGroupDone(notifier); done != 4 {
		t.Errorf("highest done count of the group = %d, want 4", done)
	}
}

// mostGroupDone is de hoogste teller die de groep meldde; de meldingen zelf kunnen elkaar inhalen.
func mostGroupDone(notifier *fakeNotifier) int {
	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	most := 0
	for _, event := range notifier.events {
		if progress, ok := event.(GroupFetchProgress); ok {
			most = max(most, progress.Done)
		}
	}

	return most
}

func lastGroupProgress(t *testing.T, notifier *fakeNotifier, path string) GroupFetchProgress {
	t.Helper()

	notifier.mu.Lock()
	defer notifier.mu.Unlock()

	var last GroupFetchProgress
	found := false
	for _, event := range notifier.events {
		if progress, ok := event.(GroupFetchProgress); ok && progress.Path == path {
			last, found = progress, true
		}
	}
	if !found {
		t.Fatalf("no progress for %s in %d events", path, len(notifier.events))
	}

	return last
}

func TestFetchOfAGroupThatDoesNotExist(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service, _ := newGroupService(t, e, nil)

	if _, err := service.Fetch(context.Background(), "Nope"); errorCode(toError(err)) != CodeNotFound {
		t.Errorf("Fetch of an unknown group = %v, want not_found", err)
	}
}

func TestFetchOfAnOpenRepositoryWaitsForNothingWhenSomethingElseRuns(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service, store := newGroupService(t, e, nil)
	if err := store.CreateRepositoryGroup("Work"); err != nil {
		t.Fatal(err)
	}
	if err := store.AddToRepositoryGroup("Work", e.root); err != nil {
		t.Fatal(err)
	}

	release, err := e.workspace.acquire(e.root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	summary, err := service.Fetch(context.Background(), "Work")
	if err != nil || len(summary.Results) != 1 || summary.Results[0].State != FetchSkipped || !strings.Contains(summary.Results[0].Detail, "running") {
		t.Errorf("Fetch = %+v, %v, want skipped because something else is running", summary, err)
	}
}
