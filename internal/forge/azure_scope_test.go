package forge

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// azureWithout is een Azure DevOps waar het token een recht mist: elk verzoek met part in het pad krijgt status. De andere
// verzoeken willen het token, zoals bij een besloten project.
func azureWithout(t *testing.T, part string, status int, state string) *AzureAdapter {
	t.Helper()

	return azureServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("Authorization") == "":
			w.WriteHeader(http.StatusUnauthorized)
		case strings.Contains(r.URL.Path, part):
			w.WriteHeader(status)
		case strings.HasSuffix(r.URL.Path, "/repositories/app"):
			_, _ = io.WriteString(w, `{"id":"abc"}`)
		case strings.HasSuffix(r.URL.Path, "/statuses"):
			_, _ = io.WriteString(w, `{"value":[{"state":"`+state+`","context":{"name":"extern"}}]}`)
		default:
			_, _ = io.WriteString(w, `{"value":[]}`)
		}
	})
}

// tokenStillWorks: een gewone vraag gaat nog met het token, en een handeling ook.
func tokenStillWorks(t *testing.T, adapter *AzureAdapter) {
	t.Helper()

	if _, err := adapter.ListPullRequests(context.Background(), 5); err != nil {
		t.Errorf("lijst na de weigering: %v", err)
	}
	if err := adapter.RetargetPullRequest(context.Background(), 1, "main"); err != nil {
		t.Errorf("handeling na de weigering: %v", err)
	}
}

func TestAzureMissingScopeKeepsTheToken(t *testing.T) {
	ctx := context.Background()

	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNonAuthoritativeInfo} {
		adapter := azureWithout(t, "/_apis/wit/", status, "succeeded")
		if list, _, err := adapter.ListIssuesAt(ctx, 0, 5); err != nil || len(list) != 0 {
			t.Errorf("%d: work items %v, %v", status, list, err)
		}
		tokenStillWorks(t, adapter)

		adapter = azureWithout(t, "/_apis/build/", status, "succeeded")
		if runs, err := adapter.ListRuns(ctx, 5); err != nil || len(runs) != 0 {
			t.Errorf("%d: runs %v, %v", status, runs, err)
		}
		tokenStillWorks(t, adapter)

		adapter = azureWithout(t, "/teams", status, "succeeded")
		if _, warnings := adapter.reviewers(ctx, []string{"Iemand"}); len(warnings) != 1 {
			t.Errorf("%d: reviewers %v", status, warnings)
		}
		tokenStillWorks(t, adapter)
	}
}

// Zonder het recht op builds blijven de commit statuses van andere CI over. Geslaagd is daar niet genoeg: een gefaalde
// pipeline is niet te zien.
func TestAzureCIStatusWithoutBuildScope(t *testing.T) {
	ctx := context.Background()

	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		for state, want := range map[string]CIState{"failed": CIFailed, "pending": CIRunning, "succeeded": CINone} {
			adapter := azureWithout(t, "/_apis/build/", status, state)
			if got, err := adapter.CIStatus(ctx, "aaa"); err != nil || got != want {
				t.Errorf("%d %s: %q, %v; want %q", status, state, got, err, want)
			}
		}

		adapter := azureWithout(t, "/_apis/build/", status, "failed")
		if failure, err := adapter.FailedJob(ctx, "aaa"); err != nil || failure.Name != "extern" {
			t.Errorf("%d: %+v, %v", status, failure, err)
		}
		adapter = azureWithout(t, "/_apis/build/", status, "succeeded")
		if _, err := adapter.FailedJob(ctx, "aaa"); !errors.Is(err, ErrNoAccess) {
			t.Errorf("%d: zonder gefaalde status: %v", status, err)
		}
	}
}

// Een push-build en de PR-build van dezelfde pipeline zijn verschillende runs: de geslaagde verbergt de gefaalde niet.
// Een nieuwe run op dezelfde branch vervangt de oude wel.
func TestAzurePullRequestBuildDoesNotHideThePushBuild(t *testing.T) {
	adapter := azureServer(t, func(w http.ResponseWriter, r *http.Request) {
		body := `{"value":[]}`
		switch {
		case strings.HasSuffix(r.URL.Path, "/repositories/app"):
			body = `{"id":"abc"}`
		case strings.HasSuffix(r.URL.Path, "/_apis/build/builds"):
			body = `{"value":[
				{"id":2,"status":"completed","result":"succeeded","reason":"pullRequest","sourceBranch":"refs/pull/1/merge",
				 "sourceVersion":"merge","definition":{"id":1},"triggerInfo":{"pr.sourceSha":"aaa"}},
				{"id":1,"status":"completed","result":"failed","reason":"individualCI","sourceBranch":"refs/heads/x",
				 "sourceVersion":"aaa","definition":{"id":1}},
				{"id":4,"status":"completed","result":"succeeded","reason":"manual","sourceBranch":"refs/heads/x",
				 "sourceVersion":"bbb","definition":{"id":1}},
				{"id":3,"status":"completed","result":"failed","reason":"individualCI","sourceBranch":"refs/heads/x",
				 "sourceVersion":"bbb","definition":{"id":1}}]}`
		case strings.HasSuffix(r.URL.Path, "/builds/1/timeline"):
			body = `{"records":[]}`
		}
		_, _ = io.WriteString(w, body)
	})
	ctx := context.Background()

	for sha, want := range map[string]CIState{"aaa": CIFailed, "bbb": CIPassed} {
		if got, err := adapter.CIStatus(ctx, sha); err != nil || got != want {
			t.Errorf("CIStatus(%s) = %q, %v; want %q", sha, got, err, want)
		}
	}
	if _, err := adapter.FailedJob(ctx, "aaa"); err != nil {
		t.Errorf("de gefaalde push-build: %v", err)
	}
	if _, err := adapter.FailedJob(ctx, "bbb"); !errors.Is(err, ErrNoFailure) {
		t.Errorf("opnieuw gedraaid en geslaagd: %v", err)
	}
}

// De nummers van work items gelden voor de hele organisatie: dat van een ander project is hier niet te lezen of te sluiten.
func TestAzureWorkItemOfAnotherProject(t *testing.T) {
	adapter := azureServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/wit/workitems/12" {
			t.Errorf("onverwacht %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"id":12,"fields":{"System.TeamProject":"Ander","System.WorkItemType":"Task","System.State":"To Do"}}`)
	})
	ctx := context.Background()

	if issue, found, err := adapter.ReadIssue(ctx, 12); err != nil || found {
		t.Errorf("lezen: %+v %v, %v", issue, found, err)
	}

	var rejected *RejectedError
	if _, err := adapter.CloseIssue(ctx, 12, "klaar"); !errors.As(err, &rejected) || !strings.Contains(rejected.Message, "Ander") {
		t.Errorf("sluiten: %v", err)
	}
}

// Het ssh-adres van Azure codeert spaties en letters buiten ASCII in project en repository.
func TestAzureSSHDecodesNames(t *testing.T) {
	for raw, want := range map[string][2]string{
		"git@ssh.dev.azure.com:v3/org/My%20Project/my%20app": {"My Project", "my app"},
		"org@vs-ssh.visualstudio.com:v3/org/Caf%C3%A9/app":   {"Café", "app"},
		"ssh://git@ssh.dev.azure.com/v3/org/My%2520/app":     {"My%20", "app"},
	} {
		remote, ok := ParseRemote(raw)
		adapter, err := newAzureAdapter(remote, nil)
		if !ok || err != nil || adapter.Project != want[0] || adapter.Repo != want[1] {
			t.Errorf("%q: %+v %v, %v", raw, remote, ok, err)
		}
	}

	for _, raw := range []string{
		"git@ssh.dev.azure.com:v3/org/%2E%2E/app", "git@ssh.dev.azure.com:v3/org/a%2Fb/app", "git@ssh.dev.azure.com:v3/org/p%3F/app",
	} {
		if remote, ok := ParseRemote(raw); ok {
			t.Errorf("%q werd %+v", raw, remote)
		}
	}
}
