package forge

import (
	"context"
	"testing"
)

func TestGitHubListsTheLatestWorkflowRuns(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{"/repos/o/r/actions/runs": `{"workflow_runs":[` +
		`{"name":"CI","display_title":"Fix the thing","head_branch":"main","head_sha":"aaa","event":"push","status":"completed","conclusion":"failure","html_url":"https://github.com/o/r/actions/runs/2","run_started_at":"2026-11-23T10:00:00Z"},` +
		`{"name":"CI","head_branch":"feature","head_sha":"bbb","event":"pull_request","status":"in_progress","conclusion":null,"html_url":"https://github.com/o/r/actions/runs/1"},` +
		`{"name":"Lint","head_sha":"ccc","status":"completed","conclusion":"cancelled"}]}`})
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	runs, err := adapter.ListRuns(context.Background(), DefaultRunLimit)
	if err != nil || len(runs) != 3 {
		t.Fatalf("ListRuns = %d runs, %v, want 3", len(runs), err)
	}

	if got := runs[0]; got.State != CIFailed || got.Title != "Fix the thing" || got.Branch != "main" || got.Event != "push" || got.Started.IsZero() {
		t.Errorf("first run = %+v", got)
	}
	if runs[1].State != CIRunning || runs[1].Event != "pull_request" {
		t.Errorf("second run = %+v, want running", runs[1])
	}
	if runs[2].State != CINone {
		t.Errorf("a cancelled run has state %q, want none", runs[2].State)
	}
}

func TestGitLabListsTheLatestPipelines(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{"/projects/g/s/r/pipelines": `[` +
		`{"id":12,"sha":"aaa","ref":"main","status":"success","source":"push","web_url":"https://gitlab.com/g/s/r/-/pipelines/12","created_at":"2026-11-23T10:00:00Z"},` +
		`{"id":11,"sha":"bbb","ref":"refs/merge-requests/3/head","status":"running","source":"merge_request_event","web_url":"https://gitlab.com/g/s/r/-/pipelines/11"}]`})
	// De server ziet het pad al ontsleuteld: g%2Fs%2Fr wordt g/s/r.
	adapter := &GitLabAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Project: "g/s/r"}

	runs, err := adapter.ListRuns(context.Background(), DefaultRunLimit)
	if err != nil || len(runs) != 2 {
		t.Fatalf("ListRuns = %d runs, %v, want 2", len(runs), err)
	}

	if got := runs[0]; got.Name != "Pipeline #12" || got.State != CIPassed || got.Branch != "main" || got.Event != "push" {
		t.Errorf("first run = %+v", got)
	}
	if got := runs[1]; got.State != CIRunning || got.Name != "Pipeline #11 (merge request !3)" || got.Branch != "!3" {
		t.Errorf("second run = %+v, want a running merge request pipeline", got)
	}
}

func TestForgesWithoutRunsGiveNoRunsAndNoError(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{})
	client := &Client{HTTP: server.Client(), UserAgent: "test"}

	for name, lister := range map[string]RunLister{
		"github": &GitHubAdapter{Client: client, API: server.URL, Owner: "o", Repo: "r"},
		"gitlab": &GitLabAdapter{Client: client, API: server.URL, Project: "o/r"},
	} {
		if runs, err := lister.ListRuns(context.Background(), DefaultRunLimit); err != nil || len(runs) != 0 {
			t.Errorf("%s: ListRuns = %v, %v", name, runs, err)
		}
	}
}
