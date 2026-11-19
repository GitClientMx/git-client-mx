package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

// withBoundaries geeft w een BoundaryService met een eigen instellingenbestand.
func withBoundaries(w *worktreeEnv, boundaries ...settings.AgentBoundary) (*BoundaryService, *settings.Store) {
	w.t.Helper()

	store := settings.NewStore(filepath.Join(w.t.TempDir(), "settings.json"))
	service := NewBoundaryService(w.workspace, store, w.service)
	if len(boundaries) > 0 {
		if _, err := service.Save(context.Background(), w.root, boundaries); err != nil {
			w.t.Fatal(err)
		}
	}

	return service, store
}

// writeNested zet een bestand in de werkmap dir, met de mappen erboven.
func (w *worktreeEnv) writeNested(dir, file, content string) {
	w.t.Helper()

	path := filepath.Join(dir, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		w.t.Fatal(err)
	}
	w.writeIn(dir, filepath.FromSlash(file), content)
}

func TestBoundaryServiceSavesPerRepository(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	service, store := withBoundaries(w)

	if list, err := service.List(ctx, w.root); err != nil || list == nil || len(list) != 0 {
		t.Fatalf("List zonder grenzen = %#v, %v", list, err)
	}

	saved, err := service.Save(ctx, w.root, []settings.AgentBoundary{
		{Pattern: "  database/migrations/**  ", Reason: " Migrations run on production "},
		{Pattern: "", Reason: ""},
		{Pattern: `.github\**`, Reason: ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []settings.AgentBoundary{
		{Pattern: "database/migrations/**", Reason: "Migrations run on production"},
		{Pattern: `.github\**`, Reason: ""},
	}
	if !reflect.DeepEqual(saved, want) {
		t.Errorf("Save = %#v", saved)
	}
	if list, _ := service.List(ctx, w.root); !reflect.DeepEqual(list, want) {
		t.Errorf("List = %#v", list)
	}
	// Ze horen bij de hoofdwerkmap, in de instellingen van de app.
	if list, _ := store.AgentBoundaries(w.root); !reflect.DeepEqual(list, want) {
		t.Errorf("in de instellingen = %#v", list)
	}

	// Een lege lijst haalt ze weg.
	if _, err := service.Save(ctx, w.root, nil); err != nil {
		t.Fatal(err)
	}
	if list, _ := service.List(ctx, w.root); len(list) != 0 {
		t.Errorf("List na leegmaken = %#v", list)
	}
}

func TestBoundaryServiceRefuses(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	service, store := withBoundaries(w, settings.AgentBoundary{Pattern: "composer.lock", Reason: "Only I update dependencies"})

	tooMany := make([]settings.AgentBoundary, MaxBoundaries+1)
	for i := range tooMany {
		tooMany[i] = settings.AgentBoundary{Pattern: "a.txt"}
	}
	tests := map[string][]settings.AgentBoundary{
		"uitzondering":     {{Pattern: "!vendor/**"}},
		"kapot patroon":    {{Pattern: "[abc"}},
		"alleen een reden": {{Pattern: "  ", Reason: "why"}},
		"lange reden":      {{Pattern: "a.txt", Reason: strings.Repeat("x", MaxBoundaryReason+1)}},
		"reden op regels":  {{Pattern: "a.txt", Reason: "one\ntwo"}},
		"buiten de root":   {{Pattern: "../x"}},
		"te veel":          tooMany,
	}
	for name, boundaries := range tests {
		_, err := service.Save(ctx, w.root, boundaries)
		var appErr *Error
		if !errors.As(err, &appErr) || appErr.Code != CodeInvalidArgument {
			t.Errorf("%s: Save = %v", name, err)
		}
	}

	// Wat er stond, blijft staan.
	if list, _ := store.AgentBoundaries(w.root); len(list) != 1 || list[0].Pattern != "composer.lock" {
		t.Errorf("na geweigerde Save = %#v", list)
	}

	// Alleen voor een repository die open is.
	if _, err := service.List(ctx, t.TempDir()); err == nil {
		t.Error("List van een repository die niet open is, lukte")
	}
}

func TestListMarksWorktreesInsideBoundaries(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	one, two, three := w.create("one"), w.create("two"), w.create("three")

	// one werkt nog aan een migratie; two committe composer.lock en iets vrijs; three heeft een
	// migratie gecommit en verandert hem nog.
	w.writeNested(one, "database/migrations/2026_create_users.sql", "create\n")
	w.commitIn(two, "composer.lock", "{}\n")
	w.commitIn(two, "b.txt", "vrij\n")
	w.writeNested(three, "Database/Migrations/Seed.sql", "seed\n")
	runIn(t, three, "add", "--", "Database/Migrations/Seed.sql")
	runIn(t, three, "commit", "--quiet", "-m", "seed")
	w.writeIn(three, filepath.FromSlash("Database/Migrations/Seed.sql"), "seed 2\n")
	// De gebruiker zelf mag erin: de hoofdwerkmap telt niet.
	w.writeIn(w.root, "composer.lock", "{\"user\":true}\n")

	// Zonder grenzen een lege lijst, geen null: de frontend en list_worktrees rekenen op [].
	if got := findWorktree(t, w.list(), "one").Boundaries; got == nil || len(got) != 0 {
		t.Fatalf("Boundaries zonder grenzen = %#v", got)
	}

	withBoundaries(w,
		settings.AgentBoundary{Pattern: "database/migrations/**", Reason: "Migrations run on production"},
		settings.AgentBoundary{Pattern: "*.sql", Reason: "SQL is reviewed by the DBA"},
		settings.AgentBoundary{Pattern: "composer.lock", Reason: ""},
	)
	list := w.list()

	migration := "Migrations run on production"
	tests := map[string][]BoundaryFile{
		"one": {{File: "database/migrations/2026_create_users.sql", Pattern: "database/migrations/**", Reason: migration, Uncommitted: true}},
		"two": {{File: "composer.lock", Pattern: "composer.lock", Committed: true}},
		// De eerste grens die past, telt; hoofdletters tellen niet mee.
		"three": {{File: "Database/Migrations/Seed.sql", Pattern: "database/migrations/**", Reason: migration, Uncommitted: true, Committed: true}},
	}
	for name, want := range tests {
		if got := findWorktree(t, list, name).Boundaries; !reflect.DeepEqual(got, want) {
			t.Errorf("%s.Boundaries = %#v, wil %#v", name, got, want)
		}
	}
	if got := list.Worktrees[0].Boundaries; !list.Worktrees[0].Main || len(got) != 0 {
		t.Errorf("hoofdwerkmap: Boundaries = %#v", got)
	}
}

func TestWhoEditsNamesTheBoundary(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	withBoundaries(w, settings.AgentBoundary{Pattern: "database/migrations/", Reason: "Migrations run on production"})

	// Met het scheidingsteken van het OS, zoals een agent het geeft: op Windows "\". Op Linux is
	// "\" een gewoon teken in een bestandsnaam, en blijft het staan (zie worktreeFile).
	got, err := w.service.WhoEdits(ctx, one, []string{filepath.FromSlash("database/migrations/x.sql"), "a.txt"})
	if err != nil {
		t.Fatal(err)
	}
	want := []FileEditors{
		{File: "database/migrations/x.sql", Editors: []FileEditor{}, Boundary: &settings.AgentBoundary{Pattern: "database/migrations/", Reason: "Migrations run on production"}},
		{File: "a.txt", Editors: []FileEditor{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("WhoEdits = %#v", got)
	}

	// Ook een agent in de hoofdwerkmap hoort het.
	got, err = w.service.WhoEdits(ctx, w.root, []string{filepath.Join(w.root, "database", "migrations", "y.sql")})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Boundary == nil {
		t.Errorf("WhoEdits vanuit de hoofdwerkmap = %#v", got)
	}
}
