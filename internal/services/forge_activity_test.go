package services

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

const activityTasks = `{"workflow_runs":[` +
	`{"name":"Go","status":"running","head_sha":"aaa","head_branch":"main","url":"https://forge.example/team/app/actions/runs/2","workflow_id":"ci.yml","event":"push"},` +
	`{"name":"Go","status":"success","head_sha":"bbb","head_branch":"main","url":"https://forge.example/team/app/actions/runs/1","workflow_id":"ci.yml","event":"push"}]}`

const activityIssues = `[{"number":7,"html_url":"https://forge.example/team/app/issues/7","title":"Crash on start","user":{"login":"ann"},"comments":2}]`

const activityPulls = `[{"number":4,"html_url":"https://forge.example/team/app/pulls/4","title":"Add retries","user":{"login":"bob"},"head":{"ref":"agent/one"},"base":{"ref":"main"}}]`

func TestRepositoryActivityGivesRunsIssuesAndRequests(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.tasks, f.issues, f.open = activityTasks, activityIssues, activityPulls
	e, _ := requestRepo(t, f)
	service := requestService(e, f, "geheim")

	activity, err := service.RepositoryActivity(context.Background(), e.root)
	if err != nil || !activity.Supported || activity.Reason != "" || activity.Name != "pull request" {
		t.Fatalf("RepositoryActivity = %+v, %v", activity, err)
	}
	if len(activity.Runs) != 2 || activity.Runs[0].State != "running" || activity.Runs[0].Name != "ci.yml" || activity.Runs[1].State != "passed" {
		t.Errorf("runs = %+v", activity.Runs)
	}
	if !activity.Running {
		t.Error("een run loopt, maar Running is onwaar")
	}
	if len(activity.Issues) != 1 || activity.Issues[0].Number != 7 || activity.Issues[0].Author != "ann" || activity.Issues[0].Comments != 2 {
		t.Errorf("issues = %+v", activity.Issues)
	}
	if len(activity.Requests) != 1 || activity.Requests[0].Head != "agent/one" || activity.Requests[0].Base != "main" {
		t.Errorf("requests = %+v", activity.Requests)
	}
}

func TestRepositoryActivityIsCachedBetweenAsks(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.tasks, f.issues, f.open = activityTasks, activityIssues, activityPulls
	e, _ := requestRepo(t, f)
	service := requestService(e, f, "")

	for range 3 {
		if _, err := service.RepositoryActivity(context.Background(), e.root); err != nil {
			t.Fatal(err)
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listed != 2 {
		t.Errorf("de forge kreeg %d vragen om issues en taken, want 2 (één keer elk, de rest uit de cache)", f.listed)
	}
}

func TestRepositoryActivityOfARepositoryWithoutIssuesOrActionsIsEmptyWithoutAReason(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	e, _ := requestRepo(t, f)

	activity, err := requestService(e, f, "").RepositoryActivity(context.Background(), e.root)
	if err != nil || !activity.Supported || activity.Reason != "" {
		t.Fatalf("RepositoryActivity = %+v, %v", activity, err)
	}
	if len(activity.Runs) != 0 || len(activity.Issues) != 0 || len(activity.Requests) != 0 || activity.Running {
		t.Errorf("activity = %+v, want empty", activity)
	}
}

func TestRepositoryActivitySaysWhetherThereIsATokenEvenFromTheCache(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.tasks, f.issues, f.open = activityTasks, activityIssues, activityPulls
	e, _ := requestRepo(t, f)
	host := strings.TrimPrefix(f.server.URL, "https://")
	service := NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}, HTTP: f.server.Client(), Vault: &memoryVault{}})
	ctx := context.Background()

	// Een publieke repository is zonder token te lezen, maar een issue maken kan dan niet: de tab moet dat vooraf weten.
	before, err := service.RepositoryActivity(ctx, e.root)
	if err != nil || !before.Supported || before.HasToken || before.Host != host || len(before.Issues) != 1 {
		t.Fatalf("zonder token = %+v, %v; want supported, zonder token, host %q", before, err, host)
	}

	if err := service.SetForgeToken(host, "geheim"); err != nil {
		t.Fatal(err)
	}

	// De lijsten komen nog uit de cache, maar het token telt meteen.
	after, err := service.RepositoryActivity(ctx, e.root)
	if err != nil || !after.HasToken || after.Host != host {
		t.Fatalf("met token = %+v, %v", after, err)
	}
	if data, _ := json.Marshal(after); strings.Contains(string(data), "geheim") { //nolint:errcheck // Een test.
		t.Errorf("het token zit in wat de frontend krijgt: %s", data)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listed != 2 {
		t.Errorf("de forge kreeg %d vragen om issues en taken, want 2: het token hoort de cache niet te legen", f.listed)
	}
}

func TestRepositoryActivityWithoutAKnownForgeSaysSo(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service := NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}})

	activity, err := service.RepositoryActivity(context.Background(), e.root)
	if err != nil || activity.Supported || activity.Reason != ActivityNoForge {
		t.Errorf("RepositoryActivity = %+v, %v", activity, err)
	}
	if activity.Runs == nil || activity.Issues == nil || activity.Requests == nil {
		t.Errorf("de lijsten moeten leeg zijn, niet nil (de frontend krijgt anders null): %+v", activity)
	}
}

func TestRepositoryActivityKeepsAListThatFailsAndSaysWhy(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.tasks, f.issues, f.open = activityTasks, activityIssues, activityPulls
	e, _ := requestRepo(t, f)
	service := requestService(e, f, "")

	first, err := service.repositoryActivity(context.Background(), e.root, true)
	if err != nil || first.Reason != "" || len(first.Issues) != 1 {
		t.Fatalf("eerste antwoord = %+v, %v", first, err)
	}

	f.mu.Lock()
	f.failIssues = true
	f.tasks = `{"workflow_runs":[]}`
	f.mu.Unlock()

	second, err := service.repositoryActivity(context.Background(), e.root, true)
	if err != nil {
		t.Fatal(err)
	}
	if second.Reason != ActivityUnreachable {
		t.Errorf("Reason = %q, want %q", second.Reason, ActivityUnreachable)
	}
	if len(second.Issues) != 1 || second.Issues[0].Number != 7 {
		t.Errorf("issues = %+v, want de vorige lijst", second.Issues)
	}
	if len(second.Runs) != 0 {
		t.Errorf("runs = %+v: de lijst die wel lukte moet bijwerken", second.Runs)
	}
	if len(second.Requests) != 1 {
		t.Errorf("requests = %+v", second.Requests)
	}

	// Een mislukt antwoord komt niet in de cache: de volgende vraag probeert het opnieuw.
	f.mu.Lock()
	f.failIssues = false
	f.mu.Unlock()

	third, err := service.RepositoryActivity(context.Background(), e.root)
	if err != nil || third.Reason != "" {
		t.Errorf("derde antwoord = %+v, %v, want zonder reden", third, err)
	}
}

func TestRepositoryActivityWithoutAnAnswerAtAllSaysUnreachable(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.tasks, f.issues, f.open = activityTasks, activityIssues, activityPulls
	f.failIssues = true
	e, _ := requestRepo(t, f)

	activity, err := requestService(e, f, "").RepositoryActivity(context.Background(), e.root)
	if err != nil || activity.Reason != ActivityUnreachable || !activity.Supported {
		t.Errorf("activity = %+v, %v, want supported met reden %q", activity, err, ActivityUnreachable)
	}
	if len(activity.Issues) != 0 || len(activity.Runs) != 2 {
		t.Errorf("issues = %d, runs = %d: de lijsten die lukten horen er te zijn", len(activity.Issues), len(activity.Runs))
	}
}
