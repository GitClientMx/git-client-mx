package forge

import (
	"context"
	"errors"
	"testing"
	"time"
)

func runsAdapter(t *testing.T, routes map[string]string) *ForgejoAdapter {
	t.Helper()

	server := pathServer(t, routes)

	return &ForgejoAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}
}

func TestForgejoListsRunsWithTheJobsOfOneRunTogether(t *testing.T) {
	t.Parallel()

	adapter := runsAdapter(t, map[string]string{"/repos/o/r/actions/tasks": `{"workflow_runs":[` +
		`{"name":"Windows-installer","status":"running","head_sha":"bbb","head_branch":"main","url":"https://codeberg.org/o/r/actions/runs/125","workflow_id":"release.yml","event":"push"},` +
		`{"name":"End-to-end","status":"success","head_sha":"aaa","head_branch":"feature","url":"https://codeberg.org/o/r/actions/runs/117","workflow_id":"ci.yml","display_title":"CI opnieuw laten draaien","event":"push","run_started_at":"2026-11-23T10:00:00Z"},` +
		`{"name":"Go","status":"failure","head_sha":"aaa","head_branch":"feature","url":"https://codeberg.org/o/r/actions/runs/117","workflow_id":"ci.yml","event":"push"},` +
		`{"name":"Frontend","status":"success","head_sha":"aaa","head_branch":"feature","url":"https://codeberg.org/o/r/actions/runs/117","workflow_id":"ci.yml","event":"push"}]}`})

	runs, err := adapter.ListRuns(context.Background(), DefaultRunLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("got %d runs, want 2 (three jobs of run 117 are one run): %+v", len(runs), runs)
	}

	if got := runs[0]; got.Name != "release.yml" || got.State != CIRunning || got.Branch != "main" || got.SHA != "bbb" {
		t.Errorf("first run = %+v", got)
	}

	second := runs[1]
	if second.State != CIFailed {
		t.Errorf("state = %q, want failed (one job of the run failed)", second.State)
	}
	if second.Title != "CI opnieuw laten draaien" || second.Branch != "feature" || second.Event != "push" {
		t.Errorf("second run = %+v", second)
	}
	if want := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC); !second.Started.Equal(want) {
		t.Errorf("started = %v, want %v", second.Started, want)
	}
}

func TestForgejoListRunsStopsAtTheLimit(t *testing.T) {
	t.Parallel()

	adapter := runsAdapter(t, map[string]string{"/repos/o/r/actions/tasks": `{"workflow_runs":[` +
		`{"status":"success","head_sha":"a","url":"u/1"},{"status":"success","head_sha":"b","url":"u/2"},{"status":"success","head_sha":"c","url":"u/3"}]}`})

	runs, err := adapter.ListRuns(context.Background(), 2)
	if err != nil || len(runs) != 2 {
		t.Errorf("ListRuns = %d runs, %v, want 2", len(runs), err)
	}
}

func TestForgejoWithoutActionsListsNoRuns(t *testing.T) {
	t.Parallel()

	// Geen Actions-API (404): geen runs en geen fout.
	runs, err := runsAdapter(t, map[string]string{}).ListRuns(context.Background(), DefaultRunLimit)
	if err != nil || len(runs) != 0 {
		t.Errorf("ListRuns = %v, %v", runs, err)
	}
}

func TestForgejoIsARunLister(t *testing.T) {
	t.Parallel()

	var _ RunLister = (*ForgejoAdapter)(nil)
}

func TestForgejoCountsOnlyTheNewestAttemptOfAJob(t *testing.T) {
	t.Parallel()

	// site.yml faalde, en Re-run slaagde: de nieuwe poging staat bovenaan, de oude blijft in de lijst.
	adapter := runsAdapter(t, map[string]string{"/repos/o/r/actions/tasks": `{"workflow_runs":[` +
		`{"name":"publish","status":"success","head_sha":"aaa","url":"https://f/o/r/actions/runs/40","workflow_id":"site.yml"},` +
		`{"name":"publish","status":"failure","head_sha":"aaa","url":"https://f/o/r/actions/runs/40","workflow_id":"site.yml"},` +
		`{"name":"test","status":"success","head_sha":"aaa","url":"https://f/o/r/actions/runs/39","workflow_id":"ci.yml"}]}`})

	runs, err := adapter.ListRuns(context.Background(), DefaultRunLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].State != CIPassed {
		t.Errorf("runs = %+v, want site.yml passed after its re-run", runs)
	}

	state, err := adapter.actionsState(context.Background(), "aaa")
	if err != nil || state != CIPassed {
		t.Errorf("actionsState = %q, %v, want passed", state, err)
	}
	if _, err := adapter.failedAction(context.Background(), "aaa"); !errors.Is(err, ErrNoFailure) {
		t.Errorf("failedAction = %v, want ErrNoFailure", err)
	}
}
