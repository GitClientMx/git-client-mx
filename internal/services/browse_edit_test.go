package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestBrowseSaveFileWritesTheWorkingTreeAndCanBeUndone(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", utf8BOM+"een\r\n")
	service := NewBrowseService(e.workspace, nil)
	ctx := context.Background()

	opened, err := service.WorkingFile(ctx, e.root, "a.txt")
	if err != nil || opened.Text != "een\r\n" || opened.Version == "" {
		t.Fatalf("opened = %+v, %v; want the text without BOM", opened, err)
	}
	saved, err := service.SaveFile(ctx, e.root, "a.txt", "twee\r\n", opened.Version)
	if err != nil || saved.Text != "twee\r\n" || saved.Version == opened.Version {
		t.Fatalf("saved = %+v, %v", saved, err)
	}
	e.assertContent("a.txt", utf8BOM+"twee\r\n")

	// De oude versie is nu verouderd: het bestand blijft zoals het is.
	_, err = service.SaveFile(ctx, e.root, "a.txt", "drie\r\n", opened.Version)
	assertCode(t, err, CodeStaleFile)
	e.assertContent("a.txt", utf8BOM+"twee\r\n")

	// Meteen nog eens opslaan hoort bij dezelfde bewerking.
	if _, err := service.SaveFile(ctx, e.root, "a.txt", "vier\r\n", saved.Version); err != nil {
		t.Fatal(err)
	}

	undo := NewUndoService(e.workspace)
	items, err := undo.List(ctx, e.root)
	if err != nil || len(items) != 1 || items[0].Title != "Edited \"a.txt\"" {
		t.Fatalf("undo list = %+v, %v", items, err)
	}
	if err := undo.Undo(ctx, e.root, items[0].ID); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", utf8BOM+"een\r\n")
}

func TestBrowseEditRefusesWhatGitDoesNotTrackAsAPlainFile(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.write("los.txt", "niet gevolgd\n")
	e.commit("latin1.txt", "caf\xe9\n")
	service := NewBrowseService(e.workspace, nil)
	ctx := context.Background()

	for path, code := range map[string]string{"los.txt": CodeNotFound, ".git/config": CodeNotFound, "../buiten": CodeInvalidArgument} {
		_, err := service.WorkingFile(ctx, e.root, path)
		assertCode(t, err, code)
		_, err = service.SaveFile(ctx, e.root, path, "x", "")
		assertCode(t, err, code)
	}

	content, err := service.WorkingFile(ctx, e.root, "latin1.txt")
	if err != nil || !content.Binary || content.Text != "" {
		t.Errorf("latin1.txt = %+v, %v; want it refused as not editable", content, err)
	}

	outside := filepath.Join(t.TempDir(), "buiten.txt")
	if err := os.WriteFile(outside, []byte("buiten\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(e.dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(e.dir, "a.txt")); err != nil {
		t.Skip("symlinks are not available:", err)
	}
	_, err = service.WorkingFile(ctx, e.root, "a.txt")
	assertCode(t, err, CodeInvalidArgument)
}
