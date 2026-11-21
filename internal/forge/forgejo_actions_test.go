package forge

import (
	"context"
	"errors"
	"testing"
)

const actionsSHA = "7ba802effa813a804448156971c8bfde00bdf059"

// Zo antwoordt Codeberg voor een push met Forgejo Actions (gezien op deze repository): geen commit-statussen, wel taken in
// de Actions-API, een per job.
func actionsServer(t *testing.T, tasks string) *ForgejoAdapter {
	t.Helper()

	server := pathServer(t, map[string]string{
		"/repos/o/r/commits/" + actionsSHA + "/status":   `{"state":"","total_count":0,"statuses":null}`,
		"/repos/o/r/commits/" + actionsSHA + "/statuses": `[]`,
		"/repos/o/r/actions/tasks":                       tasks,
	})

	return &ForgejoAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}
}

func TestForgejoReadsTheCIOfAPushFromTheActionsTasks(t *testing.T) {
	t.Parallel()

	adapter := actionsServer(t, `{"total_count":4,"workflow_runs":[`+
		`{"name":"Windows-installer","status":"success","head_sha":"c5699309c725ea58536552701bfe51930621f7c0","url":"https://codeberg.org/o/r/actions/runs/125","workflow_id":"release.yml","event":"push"},`+
		`{"name":"End-to-end","status":"success","head_sha":"`+actionsSHA+`","url":"https://codeberg.org/o/r/actions/runs/117","workflow_id":"ci.yml","display_title":"CI opnieuw laten draaien","event":"push"},`+
		`{"name":"Go — tests, lint en Windows-build","status":"failure","head_sha":"`+actionsSHA+`","url":"https://codeberg.org/o/r/actions/runs/117","workflow_id":"ci.yml","display_title":"CI opnieuw laten draaien","event":"push"},`+
		`{"name":"Frontend","status":"success","head_sha":"`+actionsSHA+`","url":"https://codeberg.org/o/r/actions/runs/117","workflow_id":"ci.yml","event":"push"}]}`)

	state, err := adapter.CIStatus(context.Background(), actionsSHA)
	if err != nil || state != CIFailed {
		t.Errorf("CIStatus = %q, %v, want failed (one job of the run failed)", state, err)
	}

	failure, err := adapter.FailedJob(context.Background(), actionsSHA)
	if err != nil {
		t.Fatal(err)
	}
	if failure.Name != "Go — tests, lint en Windows-build" || failure.URL != "https://codeberg.org/o/r/actions/runs/117" || failure.Summary != "ci.yml CI opnieuw laten draaien" {
		t.Errorf("failure = %+v", failure)
	}
}

func TestForgejoActionsTasksGiveAPassedOrRunningState(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name  string
		tasks string
		want  CIState
	}{
		{"all passed", `{"workflow_runs":[{"name":"a","status":"success","head_sha":"` + actionsSHA + `"},{"name":"b","status":"success","head_sha":"` + actionsSHA + `"}]}`, CIPassed},
		{"one still running", `{"workflow_runs":[{"name":"a","status":"success","head_sha":"` + actionsSHA + `"},{"name":"b","status":"running","head_sha":"` + actionsSHA + `"}]}`, CIRunning},
		{"waiting for a runner", `{"workflow_runs":[{"name":"a","status":"waiting","head_sha":"` + actionsSHA + `"}]}`, CIRunning},
		{"cancelled does not count", `{"workflow_runs":[{"name":"a","status":"cancelled","head_sha":"` + actionsSHA + `"}]}`, CINone},
		{"only other commits", `{"workflow_runs":[{"name":"a","status":"failure","head_sha":"0000000000000000000000000000000000000000"}]}`, CINone},
		{"no tasks", `{"workflow_runs":[]}`, CINone},
	} {
		state, err := actionsServer(t, test.tasks).CIStatus(context.Background(), actionsSHA)
		if err != nil || state != test.want {
			t.Errorf("%s: CIStatus = %q, %v, want %q", test.name, state, err, test.want)
		}
	}
}

func TestForgejoWithoutActionsHasNoCIAndNoFailure(t *testing.T) {
	t.Parallel()

	// Geen Actions-API (404): zoals voor de komst van Actions, geen uitslag en geen fout.
	server := pathServer(t, map[string]string{
		"/repos/o/r/commits/" + actionsSHA + "/status":   `{"state":"","total_count":0,"statuses":[]}`,
		"/repos/o/r/commits/" + actionsSHA + "/statuses": `[]`,
	})
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	if state, err := adapter.CIStatus(context.Background(), actionsSHA); err != nil || state != CINone {
		t.Errorf("CIStatus = %q, %v", state, err)
	}
	if _, err := adapter.FailedJob(context.Background(), actionsSHA); !errors.Is(err, ErrNoFailure) {
		t.Errorf("FailedJob err = %v, want ErrNoFailure", err)
	}
}
