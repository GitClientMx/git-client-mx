package services

import (
	"context"
	"strings"
	"testing"
)

func TestCloseIssuePutsTheCommentThereAndClosesIt(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.issues = activityIssues
	e, _ := requestRepo(t, f)
	service := requestService(e, f, "geheim")
	ctx := context.Background()

	// Eerst een antwoord in de cache: na het sluiten hoort de tab het opnieuw te vragen.
	if _, err := service.RepositoryActivity(ctx, e.root); err != nil {
		t.Fatal(err)
	}

	result, err := service.CloseIssue(ctx, e.root, 7, "  Fixed in 1a2b3c4.  ")
	if err != nil || result.Number != 7 || result.URL != "https://forge.example/team/app/issues/7" {
		t.Fatalf("CloseIssue = %+v, %v", result, err)
	}

	f.mu.Lock()
	changed := strings.Join(f.changed, "\n")
	f.mu.Unlock()
	want := `POST /api/v1/repos/team/app/issues/7/comments {"body":"Fixed in 1a2b3c4."}` + "\n" + `PATCH /api/v1/repos/team/app/issues/7 {"state":"closed"}`
	if changed != want {
		t.Errorf("verzoeken =\n%s\nwant\n%s", changed, want)
	}

	if _, err := service.RepositoryActivity(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listed != 4 {
		t.Errorf("de forge kreeg %d vragen om de lijsten, want 4: na het sluiten hoort het antwoord in de cache niet meer te gelden", f.listed)
	}
}

func TestCloseIssueRefusesWithoutATokenOrANumber(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	e, _ := requestRepo(t, f)
	ctx := context.Background()

	if _, err := requestService(e, f, "").CloseIssue(ctx, e.root, 7, ""); errorCode(err) != CodeForgeNoToken {
		t.Errorf("zonder token = %v; want %s", err, CodeForgeNoToken)
	}
	if _, err := requestService(e, f, "geheim").CloseIssue(ctx, e.root, 0, ""); errorCode(err) != CodeInvalidArgument {
		t.Errorf("issue 0 = %v; want %s", err, CodeInvalidArgument)
	}
	if _, err := requestService(e, f, "geheim").CloseIssue(ctx, e.root, 7, "a\x00b"); errorCode(err) != CodeInvalidArgument {
		t.Errorf("met een NUL = %v; want %s", err, CodeInvalidArgument)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.changed) != 0 {
		t.Errorf("de forge kreeg %v, want niets", f.changed)
	}
}

func TestCloseIssueWithoutAKnownForgeIsUnsupported(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service := NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}})

	if _, err := service.CloseIssue(context.Background(), e.root, 7, ""); errorCode(err) != CodeForgeUnsupported {
		t.Errorf("zonder forge = %v; want %s", err, CodeForgeUnsupported)
	}
}

func TestCommentOnIssuePostsTheTextAndRefreshesTheTab(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.issues = activityIssues
	e, _ := requestRepo(t, f)
	service := requestService(e, f, "geheim")
	ctx := context.Background()

	if _, err := service.RepositoryActivity(ctx, e.root); err != nil {
		t.Fatal(err)
	}

	if _, err := service.CommentOnIssue(ctx, e.root, 7, "  Voortgang: de adapters staan.  "); err != nil {
		t.Fatal(err)
	}

	f.mu.Lock()
	changed := strings.Join(f.changed, "\n")
	f.mu.Unlock()
	want := `POST /api/v1/repos/team/app/issues/7/comments {"body":"Voortgang: de adapters staan."}`
	if changed != want {
		t.Errorf("verzoeken =\n%s\nwant\n%s", changed, want)
	}

	if _, err := service.RepositoryActivity(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listed != 4 {
		t.Errorf("de forge kreeg %d vragen om de lijsten, want 4: na een reactie hoort het antwoord in de cache niet meer te gelden", f.listed)
	}
}

func TestCommentOnIssueRefusesWithoutATokenATextOrANumber(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	e, _ := requestRepo(t, f)
	ctx := context.Background()

	if _, err := requestService(e, f, "").CommentOnIssue(ctx, e.root, 7, "x"); errorCode(err) != CodeForgeNoToken {
		t.Errorf("zonder token = %v; want %s", err, CodeForgeNoToken)
	}
	if _, err := requestService(e, f, "geheim").CommentOnIssue(ctx, e.root, 0, "x"); errorCode(err) != CodeInvalidArgument {
		t.Errorf("issue 0 = %v; want %s", err, CodeInvalidArgument)
	}
	if _, err := requestService(e, f, "geheim").CommentOnIssue(ctx, e.root, 7, "  "); errorCode(err) != CodeInvalidArgument {
		t.Errorf("lege tekst = %v; want %s", err, CodeInvalidArgument)
	}
	if _, err := requestService(e, f, "geheim").CommentOnIssue(ctx, e.root, 7, "a\x00b"); errorCode(err) != CodeInvalidArgument {
		t.Errorf("met een NUL = %v; want %s", err, CodeInvalidArgument)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.changed) != 0 {
		t.Errorf("de forge kreeg %v, want niets", f.changed)
	}
}

func TestCommentOnIssueWithoutAKnownForgeIsUnsupported(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service := NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}})

	if _, err := service.CommentOnIssue(context.Background(), e.root, 7, "x"); errorCode(err) != CodeForgeUnsupported {
		t.Errorf("zonder forge = %v; want %s", err, CodeForgeUnsupported)
	}
}

func TestCreateIssueAssignsItToTheUserOfTheToken(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.user = "martijn"
	e, _ := requestRepo(t, f)
	service := requestService(e, f, "geheim")

	result, err := service.CreateIssue(context.Background(), e.root, IssueInput{Title: "  Crash on start ", Body: "Steps"})
	if err != nil || result.Number != 8 || result.URL != "https://forge.example/team/app/issues/8" || result.Assignee != "martijn" {
		t.Fatalf("CreateIssue = %+v, %v", result, err)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if want := `{"assignees":["martijn"],"body":"Steps","title":"Crash on start"}`; len(f.created) != 1 || f.created[0] != want {
		t.Errorf("de forge kreeg %v, want %s", f.created, want)
	}
}

func TestCreateIssueWithoutAKnownUserStaysUnassigned(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	e, _ := requestRepo(t, f)
	service := requestService(e, f, "geheim")

	result, err := service.CreateIssue(context.Background(), e.root, IssueInput{Title: "Crash on start"})
	if err != nil || result.Number != 8 || result.Assignee != "" {
		t.Fatalf("CreateIssue = %+v, %v", result, err)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if want := `{"body":"","title":"Crash on start"}`; len(f.created) != 1 || f.created[0] != want {
		t.Errorf("de forge kreeg %v, want %s", f.created, want)
	}
}

func TestCreateIssueStillCreatesItWhenTheForgeRefusesTheAssignee(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.user, f.refuseAssignee = "martijn", true
	e, _ := requestRepo(t, f)
	service := requestService(e, f, "geheim")

	result, err := service.CreateIssue(context.Background(), e.root, IssueInput{Title: "Crash on start"})
	if err != nil || result.Number != 8 || result.Assignee != "" {
		t.Fatalf("CreateIssue = %+v, %v", result, err)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.created) != 2 || !strings.Contains(f.created[0], "assignees") || strings.Contains(f.created[1], "assignees") {
		t.Errorf("de forge kreeg %v, want eerst met en dan zonder toewijzing", f.created)
	}
}

func TestCreateIssueRefusesWithoutATokenOrATitle(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.user = "martijn"
	e, _ := requestRepo(t, f)
	ctx := context.Background()

	if _, err := requestService(e, f, "").CreateIssue(ctx, e.root, IssueInput{Title: "x"}); errorCode(err) != CodeForgeNoToken {
		t.Errorf("zonder token = %v; want %s", err, CodeForgeNoToken)
	}
	if _, err := requestService(e, f, "geheim").CreateIssue(ctx, e.root, IssueInput{Title: "  "}); errorCode(err) != CodeInvalidArgument {
		t.Errorf("zonder titel = %v; want %s", err, CodeInvalidArgument)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.created) != 0 {
		t.Errorf("de forge kreeg %v, want niets", f.created)
	}
}
