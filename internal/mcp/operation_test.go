package mcp

import (
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

// conflictedMerge geeft een repository midden in een merge met een conflict in a.txt.
func conflictedMerge(t *testing.T) *repo {
	t.Helper()

	r := mergeRepo(t)
	r.write("a.txt", "een\n")
	r.git("add", "a.txt")
	r.git("commit", "--quiet", "--allow-empty", "-m", "Basis")
	r.branchWith("clash", "a.txt", "van clash\n")
	r.write("a.txt", "van main\n")
	r.git("commit", "--quiet", "-am", "Kant main")
	r.call("merge", `{"ref":"clash"}`)
	r.git("rev-parse", "-q", "--verify", "MERGE_HEAD")
	r.app.actions = settings.MCPActions{Operation: true, Stage: true}

	return r
}

func TestContinueOperationRefusesUntilTheConflictIsResolved(t *testing.T) {
	t.Parallel()

	r := conflictedMerge(t)
	asked := len(r.app.asked)

	if text, failed := r.call("continue_operation", `{}`); !failed || !strings.Contains(text, "a.txt") {
		t.Errorf("met een conflict: %v, %q", failed, text)
	}
	// Half opgelost en toch gestaged: de markeringen mogen niet in een commit.
	r.write("a.txt", "<<<<<<< HEAD\nvan main\n=======\nvan clash\n>>>>>>> clash\n")
	r.git("add", "a.txt")
	if text, failed := r.call("continue_operation", `{}`); !failed || !strings.Contains(text, "conflict markers") {
		t.Errorf("met markeringen: %v, %q", failed, text)
	}
	if text, failed := r.call("skip_commit", `{}`); !failed || !strings.Contains(text, "no commit to skip") {
		t.Errorf("skip bij een merge: %v, %q", failed, text)
	}
	if len(r.app.asked) != asked {
		t.Errorf("een geweigerde aanroep kwam toch als vraag: %+v", r.app.asked[asked:])
	}

	r.write("a.txt", "samen\n")
	r.git("add", "a.txt")
	r.app.actions = settings.MCPActions{}
	if text, failed := r.call("continue_operation", `{}`); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("groep uit: %v, %q", failed, text)
	}
	r.app.actions = settings.MCPActions{Operation: true}
	if text := r.ok("continue_operation", `{}`); !strings.Contains(text, "finished") {
		t.Errorf("continue = %q", text)
	}
	if parents := strings.Fields(r.git("log", "-1", "--format=%P")); len(parents) != 2 {
		t.Errorf("geen merge-commit: %v", parents)
	}
	if text, failed := r.call("continue_operation", `{}`); !failed || !strings.Contains(text, "Nothing is in progress") {
		t.Errorf("zonder bewerking: %v, %q", failed, text)
	}
}

func TestAbortOperationAsksAsDangerousAndRestores(t *testing.T) {
	t.Parallel()

	r := conflictedMerge(t)
	before := r.git("rev-parse", "HEAD")

	r.ok("abort_operation", `{}`)

	if question := r.app.asked[len(r.app.asked)-1]; !question.Danger {
		t.Errorf("vraag = %+v", question)
	}
	if after := r.git("rev-parse", "HEAD"); after != before {
		t.Errorf("HEAD verschoof: %s", after)
	}
	if status := r.git("status", "--porcelain", "--untracked-files=no"); strings.TrimSpace(status) != "" {
		t.Errorf("niet schoon na afbreken: %q", status)
	}
}
