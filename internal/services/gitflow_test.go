package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// flowEnv is een repository met main, develop en git-flow ingesteld (versietag "v").
func flowEnv(t *testing.T) (*env, *GitFlowService) {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "een\ntwee\ndrie\n")
	e.git("branch", "develop")

	flow := NewGitFlowService(e.workspace, e.branches, e.operations)
	settings, err := flow.Config(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	settings.VersionTag = "v"
	if err := flow.Init(context.Background(), e.root, settings); err != nil {
		t.Fatal(err)
	}

	return e, flow
}

func (e *env) branchExists(name string) bool {
	e.t.Helper()

	_, err := git.NewRunner().Read(context.Background(), e.dir, "rev-parse", "--verify", "--quiet", "refs/heads/"+name)

	return err == nil
}

func (e *env) isAncestor(ancestor, of string) bool {
	e.t.Helper()

	ok, err := git.NewRunner().IsAncestor(context.Background(), e.dir, ancestor, of)
	if err != nil {
		e.t.Fatal(err)
	}

	return ok
}

func (e *env) currentBranch() string {
	e.t.Helper()

	head, err := git.NewRunner().Head(context.Background(), e.dir)
	if err != nil {
		e.t.Fatal(err)
	}

	return head.Branch
}

func TestGitFlowConfigWithoutSetupSuggestsDefaults(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	flow := NewGitFlowService(e.workspace, e.branches, e.operations)

	settings, err := flow.Config(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Configured || settings.Master != "main" || settings.Develop != "develop" || settings.Feature != "feature/" || settings.DevelopExists {
		t.Errorf("Config = %+v", settings)
	}

	// Zonder configuratie doet geen enkele actie iets.
	_, err = flow.Start(context.Background(), e.root, "feature", "x")
	assertCode(t, err, CodeInvalidArgument)
	_, err = flow.Finish(context.Background(), e.root, "feature/x", false)
	assertCode(t, err, CodeInvalidArgument)
	if e.branchExists("feature/x") {
		t.Error("the branch was made without configuration")
	}
}

func TestGitFlowInitWritesKeysAndCreatesDevelop(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	flow := NewGitFlowService(e.workspace, e.branches, e.operations)
	ctx := context.Background()

	settings, err := flow.Config(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	settings.Master = "--delete"
	assertCode(t, flow.Init(ctx, e.root, settings), CodeInvalidArgument)
	settings.Master = "nope"
	assertCode(t, flow.Init(ctx, e.root, settings), CodeInvalidArgument)
	if e.branchExists("develop") {
		t.Fatal("develop exists after a refused init")
	}

	settings.Master = "main"
	if err := flow.Init(ctx, e.root, settings); err != nil {
		t.Fatal(err)
	}
	if !e.branchExists("develop") {
		t.Error("develop was not created")
	}
	config, err := git.NewRunner().GitFlow(ctx, e.dir)
	if err != nil || !config.Configured || config.Master != "main" || config.Release != "release/" {
		t.Errorf("config = %+v, %v", config, err)
	}
	assertCode(t, flow.Init(ctx, e.root, settings), CodeInvalidArgument)
}

func TestGitFlowFeatureStartAndFinish(t *testing.T) {
	t.Parallel()

	e, flow := flowEnv(t)
	ctx := context.Background()

	branch, err := flow.Start(ctx, e.root, "feature", "login")
	if err != nil || branch != "feature/login" || e.currentBranch() != "feature/login" {
		t.Fatalf("Start = %q, %v (on %s)", branch, err, e.currentBranch())
	}
	_, err = flow.Start(ctx, e.root, "feature", "login")
	assertCode(t, err, CodeInvalidArgument)
	_, err = flow.Start(ctx, e.root, "feature", "a..b")
	assertCode(t, err, CodeInvalidArgument)

	e.commit("login.txt", "login\n")

	result, err := flow.Finish(ctx, e.root, "feature/login", true)
	if err != nil || result.Conflict || len(result.Remaining) != 0 {
		t.Fatalf("Finish = %+v, %v", result, err)
	}
	if e.branchExists("feature/login") || e.currentBranch() != "develop" {
		t.Errorf("branch exists = %v, on %s", e.branchExists("feature/login"), e.currentBranch())
	}
	if _, err := os.Stat(filepath.Join(e.dir, "login.txt")); err != nil {
		t.Errorf("login.txt is not on develop: %v", err)
	}
	// Een merge-commit, ook al kon het fast-forward: twee ouders.
	parents, err := git.NewRunner().Read(ctx, e.dir, "rev-list", "--parents", "-n", "1", "HEAD")
	if err != nil || len(strings.Fields(string(parents))) != 3 {
		t.Errorf("HEAD parents = %q, %v", parents, err)
	}
	// Het is ongedaan te maken met de gewone regel in Ongedaan maken.
	if list, err := e.undo.List(ctx, e.root); err != nil || len(list) == 0 || !strings.Contains(list[0].Title, "Merged") && !strings.Contains(list[0].Title, "Deleted") {
		t.Errorf("undo list = %+v, %v", list, err)
	}
}

func TestGitFlowFeatureFinishKeepsBranch(t *testing.T) {
	t.Parallel()

	e, flow := flowEnv(t)
	ctx := context.Background()

	if _, err := flow.Start(ctx, e.root, "feature", "keep"); err != nil {
		t.Fatal(err)
	}
	e.commit("keep.txt", "keep\n")
	if _, err := flow.Finish(ctx, e.root, "feature/keep", false); err != nil {
		t.Fatal(err)
	}
	if !e.branchExists("feature/keep") || !e.isAncestor("feature/keep", "develop") {
		t.Error("the feature should stay and be merged")
	}
}

func TestGitFlowReleaseStartAndFinish(t *testing.T) {
	t.Parallel()

	e, flow := flowEnv(t)
	ctx := context.Background()

	e.git("switch", "--quiet", "develop")
	e.commit("dev.txt", "dev\n")
	if _, err := flow.Start(ctx, e.root, "release", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	e.commit("notes.txt", "notes\n")

	result, err := flow.Finish(ctx, e.root, "release/1.0.0", true)
	if err != nil || result.Conflict || len(result.Done) != 4 {
		t.Fatalf("Finish = %+v, %v", result, err)
	}

	runner := git.NewRunner()
	tagType, err := runner.Read(ctx, e.dir, "cat-file", "-t", "refs/tags/v1.0.0")
	if err != nil || strings.TrimSpace(string(tagType)) != "tag" {
		t.Errorf("tag type = %q, %v (want an annotated tag)", tagType, err)
	}
	if !e.isAncestor("v1.0.0", "develop") || !e.isAncestor("v1.0.0", "main") {
		t.Error("the tag should be in main and in develop")
	}
	main, _ := runner.Read(ctx, e.dir, "rev-parse", "main")
	if !runner.TagPointsTo(ctx, e.dir, "v1.0.0", strings.TrimSpace(string(main))) {
		t.Error("the tag should point at the tip of main")
	}
	if e.branchExists("release/1.0.0") || e.currentBranch() != "develop" {
		t.Errorf("branch exists = %v, on %s", e.branchExists("release/1.0.0"), e.currentBranch())
	}
	// Er is geen editor aan te pas gekomen: het bericht staat in de tag.
	message, err := runner.Read(ctx, e.dir, "tag", "-n1", "v1.0.0")
	if err != nil || !strings.Contains(string(message), "Release 1.0.0") {
		t.Errorf("tag message = %q, %v", message, err)
	}
}

func TestGitFlowHotfixStartsFromMasterAndFinishes(t *testing.T) {
	t.Parallel()

	e, flow := flowEnv(t)
	ctx := context.Background()

	e.git("switch", "--quiet", "develop")
	e.commit("dev.txt", "dev\n")
	if _, err := flow.Start(ctx, e.root, "hotfix", "1.0.1"); err != nil {
		t.Fatal(err)
	}
	if e.isAncestor("develop", "hotfix/1.0.1") {
		t.Error("a hotfix starts at main, not at develop")
	}
	e.commit("fix.txt", "fix\n")

	result, err := flow.Finish(ctx, e.root, "hotfix/1.0.1", false)
	if err != nil || result.Conflict {
		t.Fatalf("Finish = %+v, %v", result, err)
	}
	if !e.isAncestor("v1.0.1", "main") || !e.isAncestor("v1.0.1", "develop") || !e.branchExists("hotfix/1.0.1") {
		t.Error("the hotfix should be in main and develop, tagged, and the branch kept")
	}
	if !strings.Contains(strings.Join(result.Done, ","), "Tagged v1.0.1") {
		t.Errorf("Done = %v", result.Done)
	}
}

func TestGitFlowFinishRefusesDirtyTreeAndExistingTag(t *testing.T) {
	t.Parallel()

	e, flow := flowEnv(t)
	ctx := context.Background()

	if _, err := flow.Start(ctx, e.root, "release", "2.0"); err != nil {
		t.Fatal(err)
	}
	e.commit("r.txt", "r\n")

	e.write("loose.txt", "x\n")
	_, err := flow.Finish(ctx, e.root, "release/2.0", false)
	assertCode(t, err, CodeInvalidArgument)
	if err := os.Remove(filepath.Join(e.dir, "loose.txt")); err != nil {
		t.Fatal(err)
	}

	// Een tag met dezelfde naam op een andere commit: niets gebeurt, ook geen merge in main.
	e.git("tag", "v2.0", "main")
	before := branchTip(t, e, "main")
	_, err = flow.Finish(ctx, e.root, "release/2.0", false)
	assertCode(t, err, CodeInvalidArgument)
	if branchTip(t, e, "main") != before || e.currentBranch() != "release/2.0" {
		t.Error("a refused finish changed something")
	}

	// Een doelbranch die er niet is.
	e.git("tag", "--delete", "v2.0")
	e.git("branch", "--move", "develop", "elsewhere")
	_, err = flow.Finish(ctx, e.root, "release/2.0", false)
	assertCode(t, err, CodeInvalidArgument)
	if branchTip(t, e, "main") != before {
		t.Error("main changed although develop is missing")
	}

	// Geen git-flow-branch.
	_, err = flow.Finish(ctx, e.root, "main", false)
	assertCode(t, err, CodeInvalidArgument)
}

func branchTip(t *testing.T, e *env, name string) string {
	t.Helper()

	out, err := git.NewRunner().Read(context.Background(), e.dir, "rev-parse", "refs/heads/"+name)
	if err != nil {
		t.Fatal(err)
	}

	return strings.TrimSpace(string(out))
}

func TestGitFlowFinishStopsAtConflictAndResumes(t *testing.T) {
	t.Parallel()

	e, flow := flowEnv(t)
	ctx := context.Background()

	if _, err := flow.Start(ctx, e.root, "release", "3.0"); err != nil {
		t.Fatal(err)
	}
	e.commit("a.txt", "een\ntwee van release\ndrie\n")
	// main krijgt een hotfix die hetzelfde regeltje verandert.
	e.git("switch", "--quiet", "main")
	e.commit("a.txt", "een\ntwee van main\ndrie\n")
	e.git("switch", "--quiet", "release/3.0")

	result, err := flow.Finish(ctx, e.root, "release/3.0", true)
	if err != nil || !result.Conflict || len(result.Done) != 0 || len(result.Remaining) != 4 {
		t.Fatalf("Finish = %+v, %v", result, err)
	}
	status, err := e.changes.Status(ctx, e.root)
	if err != nil || status.Operation.Kind != OperationMerge {
		t.Fatalf("status = %+v, %v", status, err)
	}
	// Niets half: geen tag, de branch staat er nog, develop is onaangeroerd.
	if e.branchTags("v3.0") || !e.branchExists("release/3.0") {
		t.Error("a tag or a deleted branch after a conflict")
	}
	// Een tweede Finish tijdens de merge weigert.
	_, err = flow.Finish(ctx, e.root, "release/3.0", true)
	assertCode(t, err, CodeOperationInProgress)

	// De gebruiker lost het op met de gewone conflictafhandeling...
	e.write("a.txt", "een\nopgelost\ndrie\n")
	e.git("add", "a.txt")
	if err := e.operations.Continue(ctx, e.root); err != nil {
		t.Fatal(err)
	}

	// ...en Finish gaat verder: de merge in main is klaar, de rest volgt.
	result, err = flow.Finish(ctx, e.root, "release/3.0", true)
	if err != nil || result.Conflict {
		t.Fatalf("resume = %+v, %v", result, err)
	}
	if !slices.Contains(result.Done, "Tagged v3.0") || !e.branchTags("v3.0") || e.branchExists("release/3.0") || e.currentBranch() != "develop" {
		t.Errorf("after resume: %+v, on %s", result, e.currentBranch())
	}
	if !e.isAncestor("v3.0", "develop") {
		t.Error("develop does not have the tag")
	}
}

func (e *env) branchTags(tag string) bool {
	e.t.Helper()

	out, err := git.NewRunner().Read(context.Background(), e.dir, "tag", "--list", tag)

	return err == nil && strings.TrimSpace(string(out)) == tag
}
