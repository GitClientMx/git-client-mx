package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

func TestStageFilesResolvesAConflictSoTheMergeCanContinue(t *testing.T) {
	t.Parallel()

	r := conflictedMerge(t)
	r.write("a.txt", "samen\n")

	r.ok("stage_files", `{"paths":["a.txt"]}`)

	if details := strings.Join(r.app.asked[len(r.app.asked)-1].Details, "\n"); !strings.Contains(details, "resolved") {
		t.Errorf("de vraag zegt niet dat dit een conflict oplost: %q", details)
	}
	if text := r.ok("continue_operation", `{}`); !strings.Contains(text, "finished") {
		t.Errorf("continue = %q", text)
	}
}

func TestStageFilesResolvesAConflictByDeletingTheFile(t *testing.T) {
	t.Parallel()

	r := conflictedMerge(t)
	if err := os.Remove(filepath.Join(r.dir, "a.txt")); err != nil {
		t.Fatal(err)
	}

	r.ok("stage_files", `{"paths":["a.txt"]}`)

	if left := r.git("ls-files", "a.txt"); strings.TrimSpace(left) != "" {
		t.Errorf("a.txt staat nog in de index: %q", left)
	}
}

func TestCommitRefusesAMergeWithConflictMarkersStaged(t *testing.T) {
	t.Parallel()

	r := conflictedMerge(t)
	r.app.actions = settings.MCPActions{Stage: true, Commit: true}
	r.write("a.txt", "<<<<<<< HEAD\nvan main\n=======\nvan clash\n>>>>>>> clash\n")
	r.ok("stage_files", `{"paths":["a.txt"]}`)
	asked := len(r.app.asked)

	if text, failed := r.call("commit", `{"message":"Merge"}`); !failed || !strings.Contains(text, "conflict markers") {
		t.Errorf("commit met markeringen: %v, %q", failed, text)
	}
	if len(r.app.asked) != asked {
		t.Error("er is gevraagd om iets dat niet mag")
	}
}
