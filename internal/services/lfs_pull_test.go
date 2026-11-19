package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pngBytes is een heel kleine PNG van 1×1 pixel.
var pngBytes = []byte{
	0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0x0d, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0, 0x1f, 0x15, 0xc4, 0x89,
}

// lfsPointerOf is de pointer van content, zoals git-lfs hem schrijft.
func lfsPointerOf(content []byte) (pointer, oid string) {
	sum := sha256.Sum256(content)
	oid = hex.EncodeToString(sum[:])

	return fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", oid, len(content)), oid
}

// lfsImageEnv is een repository met logo.png als pointer in HEAD; het object zelf staat in de
// lokale LFS-opslag als stored, en niet als niet. De pointer staat ook in de werkmap, zoals na een
// kloon zonder git-lfs.
func lfsImageEnv(t *testing.T, stored bool) *env {
	t.Helper()

	e := openRepo(t)
	pointer, oid := lfsPointerOf(pngBytes)
	e.commit(".gitattributes", "*.png filter=lfs diff=lfs merge=lfs -text\n")
	e.commit("logo.png", pointer)

	if stored {
		path, err := e.workspace.git.Read(context.Background(), e.dir, "rev-parse", "--git-path", "lfs/objects/"+oid[:2]+"/"+oid[2:4]+"/"+oid)
		if err != nil {
			t.Fatal(err)
		}
		full := filepath.Join(e.dir, strings.TrimSpace(string(path)))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, pngBytes, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	return e
}

func TestImagesShowTheLFSObjectInsteadOfThePointer(t *testing.T) {
	t.Parallel()

	e := lfsImageEnv(t, true)
	ctx := context.Background()

	// Een commit die de afbeelding toevoegde: de kant erna is de echte PNG, niet de pointer.
	hash := e.rev("HEAD")
	pair, err := NewHistoryService(e.workspace).CommitImages(ctx, e.root, hash, "logo.png", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(pair.After, "data:image/png;base64,iVBORw0KGgo") || pair.Before != "" || pair.LFSMissing {
		t.Errorf("CommitImages = %+v", pair)
	}
}

func TestImagesSayWhenTheLFSObjectIsNotDownloaded(t *testing.T) {
	t.Parallel()

	e := lfsImageEnv(t, false)

	pair, err := NewHistoryService(e.workspace).CommitImages(context.Background(), e.root, e.rev("HEAD"), "logo.png", "")
	if err != nil {
		t.Fatal(err)
	}
	if pair.After != "" || !pair.LFSMissing {
		t.Errorf("CommitImages zonder object = %+v; want een lege kant en LFSMissing", pair)
	}
}

func TestLFSPullPutsTheObjectsInTheWorkingTree(t *testing.T) {
	t.Parallel()

	e := lfsImageEnv(t, true)
	if version, err := e.workspace.git.LFSVersion(context.Background(), e.dir); err != nil || version == "" {
		t.Skip("git-lfs is niet geïnstalleerd")
	}
	e.git("lfs", "install", "--local", "--skip-smudge")

	// In de werkmap staat de pointer; het object is er lokaal al.
	before, err := os.ReadFile(filepath.Join(e.dir, "logo.png"))
	if err != nil || !strings.HasPrefix(string(before), "version https://git-lfs") {
		t.Fatalf("de werkmap hoort de pointer te hebben: %q, %v", before, err)
	}

	if err := NewLFSService(e.workspace).Pull(context.Background(), e.root); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(e.dir, "logo.png"))
	if err != nil || string(after) != string(pngBytes) {
		t.Errorf("na Pull staat in de werkmap %q, %v", after, err)
	}
}
