package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

func TestTranscriptExcerpts(t *testing.T) {
	ctx := context.Background()
	e := openRepo(t)
	e.commit("a.txt", "a\n")

	output, err := git.NewRunner().Run(ctx, e.dir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(string(output))

	projects := t.TempDir()
	folder := filepath.Join(projects, regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(filepath.Clean(e.root), "-"))
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	session := fmt.Sprintf(`{"type":"user","message":{"content":"Maak a.txt"}}
{"type":"user","toolUseResult":{"gitOperation":{"commit":{"sha":%q}}},"message":{"content":[{"type":"tool_result","tool_use_id":"t"}]},"timestamp":%q}
`, head[:7], time.Now().UTC().Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(folder, "s.jsonl"), []byte(session), 0o600); err != nil {
		t.Fatal(err)
	}

	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	service := NewTranscriptService(e.workspace, store, t.TempDir(), projects)

	// Standaard uit: er wordt niets gelezen.
	if excerpt, err := service.Excerpt(ctx, e.root, head); err != nil || excerpt != nil {
		t.Fatalf("without permission: %+v, %v", excerpt, err)
	}

	status, err := service.SetEnabled(ctx, true)
	if err != nil || !status.Enabled || status.Count != 1 {
		t.Fatalf("status = %+v, %v", status, err)
	}
	excerpt, err := service.Excerpt(ctx, e.root, head)
	if err != nil || excerpt == nil || excerpt.Turns[0].Text != "Maak a.txt" {
		t.Fatalf("excerpt = %+v, %v", excerpt, err)
	}

	if err := service.Delete(ctx, head); err != nil {
		t.Fatal(err)
	}
	if excerpt, err := service.Excerpt(ctx, e.root, head); err != nil || excerpt != nil {
		t.Fatalf("after delete: %+v, %v", excerpt, err)
	}
}
