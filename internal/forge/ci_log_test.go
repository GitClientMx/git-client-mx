package forge

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestGitHubFailedJobReadsTheLogOfAnActionsJob(t *testing.T) {
	t.Parallel()

	runs := `{"check_runs":[
		{"id":1,"name":"lint","status":"completed","conclusion":"success","app":{"slug":"github-actions"}},
		{"id":42,"name":"test (ubuntu)","status":"completed","conclusion":"failure","html_url":"https://github.com/iemand/app/actions/runs/9/job/42","app":{"slug":"github-actions"},"output":{"title":"Failed","summary":"1 error"}}
	]}`
	a := newAPI(t, map[string]answer{
		"/repos/iemand/app/commits/" + sha + "/check-runs?per_page=100": {body: runs},
		"/repos/iemand/app/actions/jobs/42/logs":                        {body: "step 1\nFAIL: TestThing\n"},
	})
	adapter := &GitHubAdapter{Client: a.client(), API: a.server.URL, Owner: "iemand", Repo: "app"}

	got, err := adapter.FailedJob(context.Background(), sha)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "test (ubuntu)" || got.URL == "" || got.Log != "step 1\nFAIL: TestThing\n" || got.Summary != "Failed\n\n1 error" {
		t.Errorf("FailedJob = %+v", got)
	}
}

func TestGitHubFailedJobFallsBackToTheCheckTextWithoutAccessToTheLog(t *testing.T) {
	t.Parallel()

	runs := `{"check_runs":[{"id":42,"name":"test","status":"completed","conclusion":"failure","app":{"slug":"github-actions"},"output":{"title":"Failed","summary":"exit code 1"}}]}`
	a := newAPI(t, map[string]answer{
		"/repos/iemand/app/commits/" + sha + "/check-runs?per_page=100": {body: runs},
		"/repos/iemand/app/actions/jobs/42/logs":                        {status: http.StatusForbidden},
	})
	adapter := &GitHubAdapter{Client: a.client(), API: a.server.URL, Owner: "iemand", Repo: "app"}

	got, err := adapter.FailedJob(context.Background(), sha)
	if err != nil || got.Log != "" || got.Summary != "Failed\n\nexit code 1" {
		t.Errorf("FailedJob = %+v, %v, want the summary and no log", got, err)
	}
}

func TestGitHubFailedJobUsesAnExternalStatusAndSaysWhenNothingFailed(t *testing.T) {
	t.Parallel()

	a := newAPI(t, map[string]answer{
		"/repos/iemand/app/commits/" + sha + "/check-runs?per_page=100": {body: `{"check_runs":[]}`},
		"/repos/iemand/app/commits/" + sha + "/statuses?per_page=100": {body: `[
			{"state":"success","context":"build"},
			{"state":"failure","context":"ci/jenkins","description":"Build 12 failed","target_url":"https://jenkins.example/12"}]`},
	})
	adapter := &GitHubAdapter{Client: a.client(), API: a.server.URL, Owner: "iemand", Repo: "app"}

	got, err := adapter.FailedJob(context.Background(), sha)
	if err != nil || got.Name != "ci/jenkins" || got.URL != "https://jenkins.example/12" || got.Summary != "Build 12 failed" {
		t.Errorf("FailedJob = %+v, %v", got, err)
	}

	passed := newAPI(t, map[string]answer{
		"/repos/iemand/app/commits/" + sha + "/check-runs?per_page=100": {body: checkRuns("completed/success")},
		"/repos/iemand/app/commits/" + sha + "/statuses?per_page=100":   {body: `[]`},
	})
	adapter = &GitHubAdapter{Client: passed.client(), API: passed.server.URL, Owner: "iemand", Repo: "app"}
	if _, err := adapter.FailedJob(context.Background(), sha); !errors.Is(err, ErrNoFailure) {
		t.Errorf("error = %v, want ErrNoFailure", err)
	}
}

func TestGitLabFailedJobReadsTheTraceOfTheFirstFailedJob(t *testing.T) {
	t.Parallel()

	a := newAPI(t, map[string]answer{
		"/projects/groep%2Fsub%2Fapp/pipelines?sha=" + sha + "&order_by=id&sort=desc&per_page=50": {body: `[{"id":7,"status":"failed"},{"id":3,"status":"success"}]`},
		"/projects/groep%2Fsub%2Fapp/pipelines/7/jobs?scope[]=failed&per_page=20":                 {body: `[{"id":99,"name":"rspec","web_url":"https://gitlab.example/jobs/99"}]`},
		"/projects/groep%2Fsub%2Fapp/jobs/99/trace":                                               {body: "Running rspec\n1 example, 1 failure\n"},
	})
	adapter := &GitLabAdapter{Client: a.client(), API: a.server.URL, Project: "groep/sub/app"}

	got, err := adapter.FailedJob(context.Background(), sha)
	if err != nil || got.Name != "rspec" || got.URL != "https://gitlab.example/jobs/99" || !strings.Contains(got.Log, "1 failure") {
		t.Errorf("FailedJob = %+v, %v", got, err)
	}
}

func TestGitLabFailedJobKeepsTheJobWhenTheTraceIsPrivate(t *testing.T) {
	t.Parallel()

	a := newAPI(t, map[string]answer{
		"/projects/groep%2Fapp/pipelines?sha=" + sha + "&order_by=id&sort=desc&per_page=50": {body: `[{"id":7,"status":"failed"}]`},
		"/projects/groep%2Fapp/pipelines/7/jobs?scope[]=failed&per_page=20":                 {body: `[{"id":99,"name":"rspec","web_url":"https://gitlab.example/jobs/99"}]`},
		"/projects/groep%2Fapp/jobs/99/trace":                                               {status: http.StatusForbidden},
	})
	adapter := &GitLabAdapter{Client: a.client(), API: a.server.URL, Project: "groep/app"}

	got, err := adapter.FailedJob(context.Background(), sha)
	if err != nil || got.Name != "rspec" || got.Log != "" {
		t.Errorf("FailedJob = %+v, %v, want the job without a log", got, err)
	}
}

func TestForgejoFailedJobGivesTheFailedStatus(t *testing.T) {
	t.Parallel()

	a := newAPI(t, map[string]answer{
		"/repos/iemand/app/commits/" + sha + "/statuses": {body: `[
			{"status":"success","context":"lint"},
			{"status":"failure","context":"ci/test","description":"Failing after 2m","target_url":"https://codeberg.example/runs/5"}]`},
	})
	adapter := &ForgejoAdapter{Client: a.client(), API: a.server.URL, Owner: "iemand", Repo: "app"}

	got, err := adapter.FailedJob(context.Background(), sha)
	if err != nil || got.Name != "ci/test" || got.Summary != "Failing after 2m" || got.Log != "" {
		t.Errorf("FailedJob = %+v, %v", got, err)
	}
}

func TestGetTextKeepsTheEndOfALongLog(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("x", maxLogBytes) + "THE END"
	a := newAPI(t, map[string]answer{"/log": {body: long}})

	got, err := a.client().getText(context.Background(), a.server.URL+"/log", textHeader)
	if err != nil || len(got) != maxLogBytes || !strings.HasSuffix(got, "THE END") {
		t.Errorf("len = %d, err = %v, want the last %d bytes", len(got), err, maxLogBytes)
	}
}
