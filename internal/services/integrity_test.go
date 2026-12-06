package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

func TestCheckIntegrityFindsAMissingObject(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	ctx := context.Background()
	service := NewHealthService(e.workspace)

	report, err := service.CheckIntegrity(ctx, e.root)
	if err != nil || !report.OK || len(report.Lines) != 0 {
		t.Fatalf("schone repository: %+v, %v", report, err)
	}

	out, err := git.NewRunner().Read(ctx, e.root, "rev-parse", "HEAD:a.txt")
	if err != nil {
		t.Fatal(err)
	}
	blob := strings.TrimSpace(string(out))
	if err := os.Remove(filepath.Join(e.root, ".git", "objects", blob[:2], blob[2:])); err != nil {
		t.Fatal(err)
	}

	report, err = service.CheckIntegrity(ctx, e.root)
	if err != nil || report.OK || !strings.Contains(strings.Join(report.Lines, "\n"), blob) {
		t.Errorf("met een ontbrekend object: %+v, %v", report, err)
	}
}
