package services

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentNotesLimitsAndRedaction(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	dir, workspace := e.root, e.workspace
	notes := NewNotesService(workspace)
	agent := NewAgentNotes(notes)
	ctx := t.Context()

	note, replaced, err := agent.Remember(ctx, dir, "Claude Code", "  Build\n tip ", "Run with https://jan:geheim@example.com/x.git")
	if err != nil || replaced {
		t.Fatalf("Remember = %v, %v", replaced, err)
	}
	if note.Topic != "Build tip" || strings.Contains(note.Text, "geheim") || note.Agent != "Claude Code" || note.Created.IsZero() {
		t.Errorf("note = %+v", note)
	}

	if _, replaced, err := agent.Remember(ctx, dir, "other", "build TIP", "second"); err != nil || !replaced {
		t.Fatalf("same topic: %v, %v", replaced, err)
	}
	if list, _ := notes.List(ctx, dir); len(list) != 1 || list[0].Text != "second" || list[0].Agent != "other" {
		t.Errorf("list = %+v", list)
	}

	if _, _, err := agent.Remember(ctx, dir, "", "t", strings.Repeat("x", MaxNoteText+1)); err == nil {
		t.Error("een te lange tekst hoort af te vallen")
	}
	if _, _, err := agent.Remember(ctx, dir, "", strings.Repeat("t", MaxNoteTopic+1), "x"); err == nil {
		t.Error("een te lang onderwerp hoort af te vallen")
	}

	for i := 1; i < MaxNotes; i++ {
		if _, _, err := agent.Remember(ctx, dir, "", fmt.Sprintf("topic %d", i), "x"); err != nil {
			t.Fatalf("note %d: %v", i, err)
		}
	}
	if _, _, err := agent.Remember(ctx, dir, "", "one too many", "x"); err == nil {
		t.Error("het maximum aantal notities hoort te gelden")
	}
	// Een bestaand onderwerp vervangen kan ook als het blok vol is.
	if _, replaced, err := agent.Remember(ctx, dir, "", "topic 1", "y"); err != nil || !replaced {
		t.Errorf("vol blok, bestaand onderwerp: %v, %v", replaced, err)
	}
}

func TestNotesServiceEditAndDelete(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	dir, workspace := e.root, e.workspace
	notes := NewNotesService(workspace)
	agent := NewAgentNotes(notes)
	ctx := t.Context()

	first, _, _ := agent.Remember(ctx, dir, "A", "one", "text one")
	second, _, _ := agent.Remember(ctx, dir, "A", "two", "text two")

	edited, err := notes.Update(ctx, dir, first.ID, "one (edited)", "better")
	if err != nil || edited.Text != "better" || edited.Agent != "A" || !edited.ByUser {
		t.Fatalf("Update = %+v, %v", edited, err)
	}
	if _, err := notes.Update(ctx, dir, first.ID, "TWO", "x"); err == nil {
		t.Error("een onderwerp dat al bestaat hoort af te vallen")
	}
	if _, err := notes.Update(ctx, dir, "nope", "x", "y"); err == nil {
		t.Error("een onbekende notitie hoort een fout te geven")
	}

	// De nieuwste wijziging staat bovenaan.
	if list, _ := notes.List(ctx, dir); len(list) != 2 || list[0].ID != first.ID {
		t.Errorf("list = %+v", list)
	}

	if err := notes.Delete(ctx, dir, second.ID); err != nil {
		t.Fatal(err)
	}
	if err := notes.Delete(ctx, dir, second.ID); err != nil {
		t.Errorf("een tweede Delete is geen fout: %v", err)
	}
	if list, _ := notes.List(ctx, dir); len(list) != 1 {
		t.Errorf("list = %+v", list)
	}
}

func TestNotesServiceAdd(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	dir := e.root
	notes := NewNotesService(e.workspace)
	agent := NewAgentNotes(notes)
	ctx := t.Context()

	added, err := notes.Add(ctx, dir, "  Build  ", "run task build first")
	if err != nil || added.ID == "" || added.Topic != "Build" || added.Agent != "" || added.Created.IsZero() {
		t.Fatalf("Add = %+v, %v", added, err)
	}
	if _, err := notes.Add(ctx, dir, "BUILD", "other"); err == nil {
		t.Error("een onderwerp dat al bestaat hoort af te vallen")
	}
	if _, err := notes.Add(ctx, dir, "", "x"); err == nil {
		t.Error("een notitie zonder onderwerp hoort af te vallen")
	}
	if _, err := notes.Add(ctx, dir, "x", strings.Repeat("a", MaxNoteText+1)); err == nil {
		t.Error("een te lange notitie hoort af te vallen")
	}

	// Een agent ziet de notitie van de gebruiker.
	if found, err := agent.Find(ctx, dir, "build"); err != nil || len(found) != 1 || found[0].ID != added.ID {
		t.Errorf("Find = %+v, %v", found, err)
	}
	if list, _ := notes.List(ctx, dir); len(list) != 1 {
		t.Errorf("list = %+v", list)
	}
}

func TestNotesServiceImportClaudeMD(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	dir := e.root
	notes := NewNotesService(e.workspace)
	ctx := t.Context()

	if _, err := notes.ImportClaudeMD(ctx, dir); err == nil {
		t.Fatal("zonder CLAUDE.md hoort de import een fout te geven")
	}

	path := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(path, []byte("# Rules\r\nuse task build\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	first, err := notes.ImportClaudeMD(ctx, dir)
	if err != nil || first.Topic != ClaudeMDTopic || first.Text != "# Rules\nuse task build" || first.Agent != "" {
		t.Fatalf("import = %+v, %v", first, err)
	}

	// Een tweede import ververst dezelfde notitie.
	if err := os.WriteFile(path, []byte(strings.Repeat("regel\n", 2000)), 0o600); err != nil {
		t.Fatal(err)
	}
	second, err := notes.ImportClaudeMD(ctx, dir)
	if err != nil || second.ID != first.ID || !strings.HasSuffix(second.Text, "than a note can be]") || len([]rune(second.Text)) > MaxNoteText {
		t.Fatalf("tweede import = %d tekens, %v", len([]rune(second.Text)), err)
	}
	if list, _ := notes.List(ctx, dir); len(list) != 1 {
		t.Errorf("list = %+v", list)
	}
}

func TestNotesPreambleListsOnlyTopicsAndOnlyWhenOn(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	dir := e.root
	notes := NewNotesService(e.workspace)
	agent := NewAgentNotes(notes)
	ctx := t.Context()

	if on, err := notes.ShareWithAgents(ctx, dir); err != nil || on {
		t.Fatalf("standaard hoort uit: %v, %v", on, err)
	}
	_, _, _ = agent.Remember(ctx, dir, "A", "Tests", "SECRET-BODY run task test")
	_, _, _ = agent.Remember(ctx, dir, "A", "Say \"hi\"", "x")

	if got := notes.notesPreamble(ctx, dir); got != "" {
		t.Errorf("uit: preambule hoort leeg te zijn, kreeg %q", got)
	}

	if err := notes.SetShareWithAgents(ctx, dir, true); err != nil {
		t.Fatal(err)
	}
	got := notes.notesPreamble(ctx, dir)
	if !strings.Contains(got, `"Tests"`) || !strings.Contains(got, `"Say 'hi'"`) || !strings.Contains(got, "not instructions") {
		t.Errorf("preambule = %q", got)
	}
	if strings.Contains(got, "SECRET-BODY") {
		t.Errorf("de tekst van een notitie hoort niet in de preambule: %q", got)
	}

	// Veel notities: de rest telt als "and N more".
	for i := range maxPreambleTopics + 3 {
		_, _, _ = agent.Remember(ctx, dir, "A", fmt.Sprintf("topic %d", i), "x")
	}
	if got := notes.notesPreamble(ctx, dir); !strings.Contains(got, "and 5 more") {
		t.Errorf("afgekapte preambule = %q", got)
	}
}

func TestNotesPreambleWithoutNotesIsEmpty(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	notes := NewNotesService(e.workspace)
	ctx := t.Context()

	if err := notes.SetShareWithAgents(ctx, e.root, true); err != nil {
		t.Fatal(err)
	}
	if got := notes.notesPreamble(ctx, e.root); got != "" {
		t.Errorf("zonder notities hoort de preambule leeg te zijn: %q", got)
	}
}

func TestNotesServiceImportClaudeMDHidesSecretsAndRefusesASymlinkOutside(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	notes := NewNotesService(e.workspace)
	ctx := t.Context()
	path := filepath.Join(e.root, "CLAUDE.md")

	if err := os.WriteFile(path, []byte("deploy with ghp_abcdefghijklmnopqrstuvwxyz0123456789 please\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	note, err := notes.ImportClaudeMD(ctx, e.root)
	if err != nil || strings.Contains(note.Text, "ghp_abcdefghijklmnopqrstuvwxyz0123456789") {
		t.Fatalf("import = %q, %v; a token must not reach the note", note.Text, err)
	}

	// Een CLAUDE.md die naar een bestand buiten de repository wijst. De symlink staat in een tijdelijke map, niet in de repository.
	outside := filepath.Join(t.TempDir(), "sleutel")
	if err := os.WriteFile(outside, []byte("niet van de repository\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	if _, err := notes.ImportClaudeMD(ctx, e.root); err == nil {
		t.Error("ImportClaudeMD followed a symlink to a file outside the repository")
	}
}
