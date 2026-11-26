package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// conflictRepo maakt main en feature die allebei regel 2 van a.txt veranderen. HEAD staat op main.
func conflictRepo(t *testing.T) (dir, feature string) {
	t.Helper()

	dir = newRepo(t)
	commit(t, dir, "a.txt", "een\ntwee\ndrie\n")
	git(t, dir, "switch", "--quiet", "-c", "feature")
	feature = commit(t, dir, "a.txt", "een\nTWEE van feature\ndrie\n")
	git(t, dir, "switch", "--quiet", "main")
	commit(t, dir, "a.txt", "een\ntwee van main\ndrie\n")

	return dir, feature
}

func TestMergeStopsAtConflict(t *testing.T) {
	t.Parallel()

	dir, feature := conflictRepo(t)
	r := NewRunner()
	ctx := context.Background()

	var gitErr *Error
	if err := r.Merge(ctx, dir, "feature", false); !errors.As(err, &gitErr) {
		t.Fatalf("Merge = %v, want a git error", err)
	}

	op, err := r.Operation(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if op.Kind != OperationMerge || op.Incoming != feature || op.Message != "Merge branch 'feature'" {
		t.Errorf("Operation = %+v", op)
	}
	if name, _ := r.RefNameFor(ctx, dir, op.Incoming); name != "feature" {
		t.Errorf("RefNameFor = %q, want feature", name)
	}

	stages, err := r.ConflictStages(ctx, dir, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !stages.Base.Exists() || !stages.Ours.Exists() || !stages.Theirs.Exists() || stages.Ours.Mode != "100644" {
		t.Errorf("stages = %+v", stages)
	}
}

func TestMergeFileShowsBaseAndLabels(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	r := NewRunner()

	merged, conflicts, err := r.MergeFile(context.Background(), dir,
		[]byte("een\ntwee van main\ndrie\n"), []byte("een\ntwee\ndrie\n"), []byte("een\nTWEE van feature\ndrie\n"),
		MergeLabels{Ours: "main", Base: "basis", Theirs: "feature"})
	if err != nil {
		t.Fatal(err)
	}

	want := "een\n<<<<<<< main\ntwee van main\n||||||| basis\ntwee\n=======\nTWEE van feature\n>>>>>>> feature\ndrie\n"
	if conflicts != 1 || string(merged) != want {
		t.Errorf("MergeFile = %d,\n%q\nwant 1,\n%q", conflicts, merged, want)
	}
}

func TestMergeFileWithoutConflicts(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)

	merged, conflicts, err := NewRunner().MergeFile(context.Background(), dir,
		[]byte("A\n2\n3\n"), []byte("1\n2\n3\n"), []byte("1\n2\nC\n"), MergeLabels{Ours: "a", Base: "b", Theirs: "c"})
	if err != nil || conflicts != 0 || string(merged) != "A\n2\nC\n" {
		t.Errorf("MergeFile = %q, %d, %v", merged, conflicts, err)
	}
}

func TestResolveToAndContinueMerge(t *testing.T) {
	t.Parallel()

	dir, _ := conflictRepo(t)
	r := NewRunner()
	ctx := context.Background()
	_ = r.Merge(ctx, dir, "feature", false)
	stages, _ := r.ConflictStages(ctx, dir, "a.txt")

	object, err := r.WriteBlob(ctx, dir, []byte("een\nbeide\ndrie\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.ResolveTo(ctx, dir, "a.txt", stages.Ours.Mode, object); err != nil {
		t.Fatal(err)
	}

	if _, err := r.ConflictStages(ctx, dir, "a.txt"); !errors.Is(err, ErrNotConflicted) {
		t.Errorf("ConflictStages after ResolveTo = %v, want ErrNotConflicted", err)
	}
	assertWorktree(t, dir, "a.txt", "een\nbeide\ndrie\n")

	if err := r.ContinueOperation(ctx, dir, OperationMerge); err != nil {
		t.Fatal(err)
	}
	if op, _ := r.Operation(ctx, dir); op.Kind != OperationNone {
		t.Errorf("Operation after continue = %+v", op)
	}
	if parents := strings.Fields(trim(git(t, dir, "log", "-1", "--format=%P"))); len(parents) != 2 {
		t.Errorf("parents = %v, want a merge commit", parents)
	}
}

func TestResolveToWritesCheckoutLineEndings(t *testing.T) {
	t.Parallel()

	dir, _ := conflictRepo(t)
	git(t, dir, "config", "core.autocrlf", "true")
	r := NewRunner()
	ctx := context.Background()
	_ = r.Merge(ctx, dir, "feature", false)

	object, _ := r.WriteBlob(ctx, dir, []byte("een\nbeide\ndrie\n"))
	if err := r.ResolveTo(ctx, dir, "a.txt", "100644", object); err != nil {
		t.Fatal(err)
	}

	assertIndex(t, dir, "a.txt", "een\nbeide\ndrie\n")
	assertWorktree(t, dir, "a.txt", "een\r\nbeide\r\ndrie\r\n")
}

func TestCommitFinishesMergeWithoutChanges(t *testing.T) {
	t.Parallel()

	dir, _ := conflictRepo(t)
	r := NewRunner()
	ctx := context.Background()
	_ = r.Merge(ctx, dir, "feature", false)
	stages, _ := r.ConflictStages(ctx, dir, "a.txt")

	// Het conflict oplossen met de eigen versie: de index is dan gelijk aan HEAD.
	if err := r.ResolveTo(ctx, dir, "a.txt", stages.Ours.Mode, stages.Ours.Object); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit(ctx, dir, "Merge feature, main wint", false); err != nil {
		t.Fatal(err)
	}

	if parents := strings.Fields(trim(git(t, dir, "log", "-1", "--format=%P"))); len(parents) != 2 {
		t.Errorf("parents = %v, want a merge commit", parents)
	}
}

func TestAbortMerge(t *testing.T) {
	t.Parallel()

	dir, _ := conflictRepo(t)
	r := NewRunner()
	ctx := context.Background()
	_ = r.Merge(ctx, dir, "feature", false)

	if err := r.AbortOperation(ctx, dir, OperationMerge); err != nil {
		t.Fatal(err)
	}
	if op, _ := r.Operation(ctx, dir); op.Kind != OperationNone {
		t.Errorf("Operation after abort = %+v", op)
	}
	assertWorktree(t, dir, "a.txt", "een\ntwee van main\ndrie\n")

	if err := r.SkipOperation(ctx, dir, OperationMerge); !errors.Is(err, ErrOperationUnsupported) {
		t.Errorf("SkipOperation(merge) = %v", err)
	}
	if err := r.ContinueOperation(ctx, dir, OperationNone); !errors.Is(err, ErrNoOperation) {
		t.Errorf("ContinueOperation(none) = %v", err)
	}
}

func TestMergeNoFastForward(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "1\n")
	git(t, dir, "switch", "--quiet", "-c", "feature")
	commit(t, dir, "b.txt", "2\n")
	git(t, dir, "switch", "--quiet", "main")
	r := NewRunner()

	if err := r.Merge(context.Background(), dir, "feature", true); err != nil {
		t.Fatal(err)
	}

	if parents := strings.Fields(trim(git(t, dir, "log", "-1", "--format=%P"))); len(parents) != 2 {
		t.Errorf("parents = %v, want a merge commit despite fast-forward", parents)
	}
}

func TestRebaseStopsAndContinues(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	base := commit(t, dir, "a.txt", "een\ntwee\ndrie\n")
	git(t, dir, "switch", "--quiet", "-c", "feature")
	commit(t, dir, "b.txt", "eigen bestand\n")
	second := commit(t, dir, "a.txt", "een\nTWEE van feature\ndrie\n")
	git(t, dir, "switch", "--quiet", "main")
	main := commit(t, dir, "a.txt", "een\ntwee van main\ndrie\n")
	git(t, dir, "switch", "--quiet", "feature")
	r := NewRunner()
	ctx := context.Background()

	if err := r.Rebase(ctx, dir, "main"); err == nil {
		t.Fatal("Rebase = nil, want a conflict")
	}

	op, err := r.Operation(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if op.Kind != OperationRebase || op.HeadName != "feature" || op.Onto != main || op.Incoming != second || op.Step != 2 || op.Total != 2 {
		t.Errorf("Operation = %+v (main %s, second %s, base %s)", op, main, second, base)
	}
	if subject, _ := r.CommitSubject(ctx, dir, op.Incoming); subject != "commit a.txt" {
		t.Errorf("CommitSubject = %q", subject)
	}

	// Bij een rebase is "ons" de branch waarop opgebouwd wordt.
	stages, _ := r.ConflictStages(ctx, dir, "a.txt")
	if ours, _ := r.Blob(ctx, dir, stages.Ours.Object); string(ours) != "een\ntwee van main\ndrie\n" {
		t.Errorf("ours = %q", ours)
	}

	object, _ := r.WriteBlob(ctx, dir, []byte("een\nbeide\ndrie\n"))
	if err := r.ResolveTo(ctx, dir, "a.txt", stages.Ours.Mode, object); err != nil {
		t.Fatal(err)
	}
	if err := r.ContinueOperation(ctx, dir, OperationRebase); err != nil {
		t.Fatal(err)
	}

	if op, _ := r.Operation(ctx, dir); op.Kind != OperationNone {
		t.Errorf("Operation after continue = %+v", op)
	}
	if got := trim(git(t, dir, "log", "--format=%s", "main..feature")); got != "commit a.txt\ncommit b.txt" {
		t.Errorf("rebased commits =\n%s", got)
	}
	if got := trim(git(t, dir, "log", "-1", "--format=%B")); got != "commit a.txt" {
		t.Errorf("message after continue = %q, want the original", got)
	}
}

func TestRebaseSkip(t *testing.T) {
	t.Parallel()

	dir, _ := conflictRepo(t)
	git(t, dir, "switch", "--quiet", "feature")
	r := NewRunner()
	ctx := context.Background()
	_ = r.Rebase(ctx, dir, "main")

	if err := r.SkipOperation(ctx, dir, OperationRebase); err != nil {
		t.Fatal(err)
	}

	// De enige commit van feature is overgeslagen: feature staat nu op main.
	if trim(git(t, dir, "rev-parse", "feature")) != trim(git(t, dir, "rev-parse", "main")) {
		t.Error("feature != main after skipping its only commit")
	}
}

func TestCherryPickIsRecognised(t *testing.T) {
	t.Parallel()

	dir, feature := conflictRepo(t)
	r := NewRunner()
	ctx := context.Background()

	if _, err := r.Run(ctx, dir, "cherry-pick", feature); err == nil {
		t.Fatal("cherry-pick = nil, want a conflict")
	}
	if op, _ := r.Operation(ctx, dir); op.Kind != OperationCherryPick || op.Incoming != feature {
		t.Errorf("Operation = %+v", op)
	}

	if err := r.AbortOperation(ctx, dir, OperationCherryPick); err != nil {
		t.Fatal(err)
	}
}

func TestConflictStagesWithDeletedSide(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\n")
	git(t, dir, "switch", "--quiet", "-c", "feature")
	git(t, dir, "rm", "--quiet", "a.txt")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "weg")
	git(t, dir, "switch", "--quiet", "main")
	commit(t, dir, "a.txt", "een, aangepast\n")
	r := NewRunner()
	ctx := context.Background()
	_ = r.Merge(ctx, dir, "feature", false)

	stages, err := r.ConflictStages(ctx, dir, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !stages.Ours.Exists() || stages.Theirs.Exists() || !stages.Base.Exists() {
		t.Errorf("stages = %+v, want theirs missing", stages)
	}

	if _, err := r.ConflictStages(ctx, dir, "bestaat-niet.txt"); !errors.Is(err, ErrNotConflicted) {
		t.Errorf("ConflictStages(other) = %v", err)
	}
}

func TestReadOperationWithoutRepository(t *testing.T) {
	t.Parallel()

	if op := ReadOperation(filepath.Join(t.TempDir(), "nergens")); op.Kind != OperationNone {
		t.Errorf("ReadOperation = %+v", op)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "MERGE_MSG"), []byte("Merge branch 'x'\n\n# Conflicts:\n#\ta.txt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "MERGE_HEAD"), []byte("abc\ndef\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if op := ReadOperation(dir); op.Kind != OperationMerge || op.Incoming != "abc" || op.Message != "Merge branch 'x'" {
		t.Errorf("ReadOperation = %+v", op)
	}
}

func TestHasConflictMarkers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		content string
		want    bool
	}{
		{"<<<<<<< ons\na\n=======\nb\n>>>>>>> hun\n", true},
		{"<<<<<<< ons\r\na\r\n||||||| basis\r\nx\r\n=======\r\nb\r\n>>>>>>> hun\r\n", true},
		{"<<<<<<<\na\n=======\nb\n>>>>>>>\n", true},
		{"a\n=======\nb\n", false},
		{"<<<<<<<< te lang\n=======\n>>>>>>> hun\n", false},
		{"<<<<<<< ons\na\n======= niet alleen\nb\n>>>>>>> hun\n", false},
		{"gewoon\n", false},
	}

	for _, tt := range tests {
		if got := HasConflictMarkers([]byte(tt.content)); got != tt.want {
			t.Errorf("HasConflictMarkers(%q) = %v, want %v", tt.content, got, tt.want)
		}
	}
}

func TestReadRewrittenMapsNewCommitsToTheirOriginals(t *testing.T) {
	t.Parallel()

	gitDir := t.TempDir()
	old1, new1 := strings.Repeat("a", 40), strings.Repeat("b", 40)
	old2, new2 := strings.Repeat("c", 40), strings.Repeat("d", 40)

	if got := ReadRewritten(gitDir); len(got) != 0 {
		t.Errorf("without a rebase = %v, want nothing", got)
	}

	if err := os.MkdirAll(filepath.Join(gitDir, "rebase-merge"), 0o750); err != nil {
		t.Fatal(err)
	}
	// Een regel met extra velden, een kapotte regel, en een commit die niet veranderde, horen er niet in.
	list := old1 + " " + new1 + "\n" + old2 + " " + new2 + " extra\nkapot\n" + old1 + " " + old1 + "\n"
	if err := os.WriteFile(filepath.Join(gitDir, "rebase-merge", "rewritten-list"), []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}

	got := ReadRewritten(gitDir)
	if len(got) != 2 || got[new1] != old1 || got[new2] != old2 {
		t.Errorf("ReadRewritten = %v", got)
	}

	if err := os.WriteFile(filepath.Join(gitDir, "rebase-merge", "orig-head"), []byte(old2+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "rebase-merge", "onto"), []byte(new1+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if op := ReadOperation(gitDir); op.Kind != OperationRebase || op.OrigHead != old2 || op.Onto != new1 {
		t.Errorf("ReadOperation = %+v, want a rebase with orig-head %s and onto %s", op, old2, new1)
	}
}

func TestRewrittenCommitsDuringARealRebase(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\ntwee\ndrie\n")
	git(t, dir, "switch", "--quiet", "-c", "feature")
	first := commit(t, dir, "a.txt", "EEN\ntwee\ndrie\n")
	commit(t, dir, "a.txt", "EEN\ntwee\nDRIE van feature\n")
	git(t, dir, "switch", "--quiet", "main")
	commit(t, dir, "a.txt", "een\ntwee\ndrie van main\n")
	git(t, dir, "switch", "--quiet", "feature")

	if err := NewRunner().Rebase(context.Background(), dir, "main"); err == nil {
		t.Fatal("de rebase moest op een conflict stoppen")
	}

	origins := NewRunner().RewrittenCommits(context.Background(), dir)
	var found bool
	for rewritten, original := range origins {
		if original == first && rewritten != first {
			found = true
		}
	}
	if !found {
		t.Errorf("RewrittenCommits = %v, want the first commit (%s) as the original of its replayed copy", origins, first)
	}
}
