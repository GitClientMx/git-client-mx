package services

import (
	"context"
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
