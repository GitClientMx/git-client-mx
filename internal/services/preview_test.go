package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"git-client-mx/internal/git"
)

// preview vraagt een voorvertoning en controleert dat die niets veranderde: refs, reflog, index en werkmap.
func (e *env) preview(req PreviewRequest) ActionPreview {
	e.t.Helper()

	read := func(args ...string) string {
		out, err := git.NewRunner().Read(context.Background(), e.dir, args...)
		if err != nil {
			e.t.Fatal(err)
		}

		return string(out)
	}
	state := func() string {
		status := read("status", "--porcelain")
		index, err := os.ReadFile(filepath.Join(e.dir, ".git", "index"))
		if err != nil {
			e.t.Fatal(err)
		}

		return read("for-each-ref") + read("reflog", "--all") + e.rev("HEAD") + status + string(index)
	}
	before := state()
	preview, err := e.operations.Preview(context.Background(), e.root, req)
	if err != nil {
		e.t.Fatal(err)
	}
	if after := state(); after != before {
		e.t.Errorf("preview changed the repository:\n%q\n%q", before, after)
	}

	return preview
}

// diverged maakt main en feature die elk verder gingen; feature heeft twee commits.
func diverged(t *testing.T) *env {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.git("switch", "--quiet", "-c", "feature")
	e.commit("f.txt", "f\n")
	e.commit("a.txt", "van feature\n")
	e.git("switch", "--quiet", "main")
	e.commit("b.txt", "b\n")

	return e
}

func TestPreviewRebase(t *testing.T) {
	e := diverged(t)
	e.git("switch", "--quiet", "feature")

	p := e.preview(PreviewRequest{Kind: PreviewRebase, Ref: "main"})
	if p.Outcome != OutcomeCommits || p.Base != e.rev("main") || len(p.Commits) != 2 || p.Commits[0].State != StateNew || p.Commits[0].Source != e.rev("feature") || len(p.Leaving) != 2 {
		t.Fatalf("preview = %+v", p)
	}

	// Botst de eerste commit, dan is wat erna komt onbekend.
	e.git("switch", "--quiet", "main")
	e.commit("f.txt", "botst\n")
	e.git("switch", "--quiet", "feature")
	p = e.preview(PreviewRequest{Kind: PreviewRebase, Ref: "main"})
	if p.Outcome != OutcomeConflict || !slices.Equal(p.Files, []string{"f.txt"}) || len(p.Commits) != 2 || p.Commits[1].State != StateConflict || p.Commits[0].State != StateUnknown {
		t.Fatalf("preview = %+v", p)
	}
}

func TestPreviewRebaseSkipsWhatIsThere(t *testing.T) {
	e := diverged(t)
	e.git("cherry-pick", "feature~1")
	e.git("switch", "--quiet", "feature")

	p := e.preview(PreviewRequest{Kind: PreviewRebase, Ref: "main"})
	if p.Outcome != OutcomeCommits || p.Skipped != 1 || len(p.Commits) != 1 {
		t.Fatalf("preview = %+v", p)
	}
}

func TestPreviewRebaseWithoutWork(t *testing.T) {
	e := diverged(t)

	if p := e.preview(PreviewRequest{Kind: PreviewRebase, Ref: e.rev("main~1")}); p.Outcome != OutcomeNothing {
		t.Fatalf("on top already: %+v", p)
	}
	e.git("switch", "--quiet", "-c", "old", "main~1")
	if p := e.preview(PreviewRequest{Kind: PreviewRebase, Ref: "main"}); p.Outcome != OutcomeFastForward || p.Tip != e.rev("main") || len(p.Commits) != 1 {
		t.Fatalf("behind: %+v", p)
	}
}

func TestPreviewMerge(t *testing.T) {
	e := diverged(t)

	p := e.preview(PreviewRequest{Kind: PreviewMerge, Ref: "feature"})
	if p.Outcome != OutcomeCommits || len(p.Commits) != 1 || p.Commits[0].Subject != "Merge feature into main" {
		t.Fatalf("preview = %+v", p)
	}

	e.commit("a.txt", "van main\n")
	p = e.preview(PreviewRequest{Kind: PreviewMerge, Ref: "feature"})
	if p.Outcome != OutcomeConflict || !slices.Equal(p.Files, []string{"a.txt"}) {
		t.Fatalf("conflict = %+v", p)
	}
	p = e.preview(PreviewRequest{Kind: PreviewMerge, Ref: "feature", Favor: "ours"})
	if p.Outcome != OutcomeUnknown || p.Reason != reasonFavors {
		t.Fatalf("favor = %+v", p)
	}
}

func TestPreviewMergeFastForward(t *testing.T) {
	e := diverged(t)
	e.git("switch", "--quiet", "-c", "old", "main~1")

	if p := e.preview(PreviewRequest{Kind: PreviewMerge, Ref: "main"}); p.Outcome != OutcomeFastForward || p.Tip != e.rev("main") {
		t.Fatalf("ff = %+v", p)
	}
	if p := e.preview(PreviewRequest{Kind: PreviewMerge, Ref: "main", NoFF: true}); p.Outcome != OutcomeCommits || p.Commits[0].State != StateNew {
		t.Fatalf("no-ff = %+v", p)
	}
	e.git("config", "merge.ff", "false")
	if p := e.preview(PreviewRequest{Kind: PreviewMerge, Ref: "main"}); p.Outcome != OutcomeCommits {
		t.Fatalf("merge.ff=false: %+v", p)
	}
}

func TestPreviewCherryPick(t *testing.T) {
	e := diverged(t)
	pick := e.rev("feature~1")

	p := e.preview(PreviewRequest{Kind: PreviewCherryPick, Ref: pick})
	if p.Outcome != OutcomeCommits || p.Base != e.rev("HEAD") || len(p.Commits) != 1 || p.Commits[0].Source != pick {
		t.Fatalf("preview = %+v", p)
	}
	e.git("cherry-pick", pick)
	if p := e.preview(PreviewRequest{Kind: PreviewCherryPick, Ref: pick}); p.Outcome != OutcomeEmpty || len(p.Commits) != 0 {
		t.Fatalf("again = %+v", p)
	}
}

func TestPreviewReset(t *testing.T) {
	e := diverged(t)

	p := e.preview(PreviewRequest{Kind: PreviewReset, Ref: e.rev("HEAD~1")})
	if p.Outcome != OutcomeMove || !slices.Equal(p.Leaving, []string{e.rev("HEAD")}) || len(p.Commits) != 0 {
		t.Fatalf("back = %+v", p)
	}
	p = e.preview(PreviewRequest{Kind: PreviewReset, Ref: e.rev("feature")})
	if p.Outcome != OutcomeMove || len(p.Leaving) != 1 || len(p.Commits) != 2 || p.Commits[0].State != StateArrives {
		t.Fatalf("sideways = %+v", p)
	}
}
