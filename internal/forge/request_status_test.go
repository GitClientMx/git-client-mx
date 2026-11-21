package forge

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// pathServer is een https-server die op pad (zonder query) antwoordt; een onbekend pad geeft 404.
func pathServer(t *testing.T, routes map[string]string) *httptest.Server {
	t.Helper()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)

			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(server.Close)

	return server
}

func reviewerMap(status RequestStatus) map[string]Verdict {
	out := map[string]Verdict{}
	for _, reviewer := range status.Reviewers {
		out[reviewer.Name] = reviewer.Verdict
	}

	return out
}

func TestGitHubReadsThePullRequestOfABranch(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/repos/o/r/pulls":   `[{"number":9},{"number":7}]`,
		"/repos/o/r/pulls/9": `{"number":9,"html_url":"https://github.com/o/r/pull/9","title":"Old","state":"closed","merged":false,"head":{"ref":"agent/x","sha":"s9"},"base":{"ref":"main"},"user":{"login":"ann"}}`,
		"/repos/o/r/pulls/7": `{"number":7,"html_url":"https://github.com/o/r/pull/7","title":"Add retries","state":"open","draft":true,"mergeable_state":"blocked",` +
			`"comments":2,"review_comments":3,"user":{"login":"ann"},"head":{"ref":"agent/x","sha":"abc"},"base":{"ref":"main"},` +
			`"requested_reviewers":[{"login":"carol"},{"login":"bob"}]}`,
		"/repos/o/r/pulls/7/reviews": `[{"user":{"login":"bob"},"state":"COMMENTED"},{"user":{"login":"bob"},"state":"APPROVED"},` +
			`{"user":{"login":"dave"},"state":"CHANGES_REQUESTED"},{"user":{"login":"dave"},"state":"COMMENTED"},{"user":{"login":"eve"},"state":"DISMISSED"}]`,
		"/repos/o/r/commits/abc/status":     `{"state":"success","total_count":1,"statuses":[{"state":"success"}]}`,
		"/repos/o/r/commits/abc/check-runs": `{"check_runs":[]}`,
	})
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	status, found, err := adapter.ReadPullRequest(context.Background(), "agent/x")
	if err != nil || !found {
		t.Fatalf("ReadPullRequest = %+v, %v, %v", status, found, err)
	}

	if status.Number != 7 || status.State != RequestOpen || !status.Draft || status.Title != "Add retries" || status.Author != "ann" || status.Base != "main" {
		t.Errorf("status = %+v (the open request goes before the newer closed one)", status)
	}
	if status.Mergeable != MergeBlocked || status.Comments != 5 || status.HeadSHA != "abc" {
		t.Errorf("mergeable %q, comments %d, sha %q", status.Mergeable, status.Comments, status.HeadSHA)
	}
	want := map[string]Verdict{"carol": VerdictPending, "bob": VerdictApproved, "dave": VerdictChanges}
	got := reviewerMap(status)
	for name, verdict := range want {
		if got[name] != verdict {
			t.Errorf("%s = %q, want %q (all: %v)", name, got[name], verdict, got)
		}
	}
	if _, ok := got["eve"]; ok {
		t.Errorf("a dismissed review is no verdict: %v", got)
	}
}

func TestGitHubSaysWhenABranchHasNoPullRequestAndReadsMergedOnes(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/repos/o/r/pulls":   `[{"number":3}]`,
		"/repos/o/r/pulls/3": `{"number":3,"title":"Done","state":"closed","merged":true,"head":{"ref":"b","sha":""},"base":{"ref":"main"}}`,
	})
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	status, found, err := adapter.ReadPullRequest(context.Background(), "b")
	if err != nil || !found || status.State != RequestMerged || status.Mergeable != MergeUnknown {
		t.Errorf("merged = %+v, %v, %v", status, found, err)
	}

	empty := pathServer(t, map[string]string{"/repos/o/r/pulls": `[]`})
	adapter = &GitHubAdapter{Client: &Client{HTTP: empty.Client(), UserAgent: "test"}, API: empty.URL, Owner: "o", Repo: "r"}
	if _, found, err := adapter.ReadPullRequest(context.Background(), "b"); err != nil || found {
		t.Errorf("empty: found %v, %v", found, err)
	}
}

func TestGitLabReadsTheMergeRequestOfABranch(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/projects/g/s/r/merge_requests":             `[{"iid":5,"state":"merged"},{"iid":4,"state":"opened"}]`,
		"/projects/g/s/r/merge_requests/4":           `{"iid":4,"web_url":"https://gitlab.example/g/s/r/-/merge_requests/4","title":"Fix it","state":"opened","draft":false,"sha":"def","source_branch":"b","target_branch":"main","user_notes_count":4,"detailed_merge_status":"not_approved","author":{"username":"ann"},"reviewers":[{"username":"bob"},{"username":"carol"}]}`,
		"/projects/g/s/r/merge_requests/4/approvals": `{"approved_by":[{"user":{"username":"bob"}}]}`,
		"/projects/g/s/r/repository/commits/def":     `{}`,
	})
	adapter := &GitLabAdapter{Client: &Client{HTTP: server.Client()}, API: server.URL, Project: "g/s/r"}

	status, found, err := adapter.ReadPullRequest(context.Background(), "b")
	if err != nil || !found {
		t.Fatalf("ReadPullRequest = %+v, %v, %v", status, found, err)
	}

	if status.Number != 4 || status.State != RequestOpen || status.Mergeable != MergeBlocked || status.Comments != 4 || status.Author != "ann" || status.Base != "main" {
		t.Errorf("status = %+v", status)
	}
	if got := reviewerMap(status); got["bob"] != VerdictApproved || got["carol"] != VerdictPending {
		t.Errorf("reviewers = %v", got)
	}
}

func TestForgejoReadsThePullRequestOfABranch(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/repos/o/r/pulls": `[{"number":2,"html_url":"https://codeberg.org/o/r/pulls/2","title":"WIP: Retry","state":"open","mergeable":true,"comments":1,` +
			`"user":{"login":"ann"},"head":{"ref":"b","sha":"f00"},"base":{"ref":"main"},"requested_reviewers":[{"login":"bob"}]},` +
			`{"number":1,"title":"Other","state":"open","head":{"ref":"other","sha":"x"},"base":{"ref":"main"}}]`,
		"/repos/o/r/pulls/2/reviews": `[{"user":{"login":"bob"},"state":"REQUEST_CHANGES"}]`,
	})
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client()}, API: server.URL, Owner: "o", Repo: "r"}

	status, found, err := adapter.ReadPullRequest(context.Background(), "b")
	if err != nil || !found {
		t.Fatalf("ReadPullRequest = %+v, %v, %v", status, found, err)
	}

	if status.Number != 2 || !status.Draft || status.Mergeable != MergeBlocked || status.Comments != 1 || !strings.Contains(status.URL, "/pulls/2") {
		t.Errorf("status = %+v (a WIP title is a draft, and a draft is not ready)", status)
	}
	if got := reviewerMap(status); got["bob"] != VerdictChanges {
		t.Errorf("reviewers = %v", got)
	}

	if _, found, err := adapter.ReadPullRequest(context.Background(), "geen-branch"); err != nil || found {
		t.Errorf("no request: found %v, %v", found, err)
	}
}

func TestMergeabilityFollowsEachForgesWords(t *testing.T) {
	t.Parallel()

	for state, want := range map[string]Mergeability{"clean": MergeReady, "dirty": MergeConflicts, "behind": MergeBlocked, "unknown": MergeUnknown, "": MergeUnknown} {
		if got := githubMergeability(state); got != want {
			t.Errorf("github %q = %q, want %q", state, got, want)
		}
	}
	for status, want := range map[string]Mergeability{"mergeable": MergeReady, "conflict": MergeConflicts, "ci_must_pass": MergeBlocked, "checking": MergeUnknown} {
		if got := gitlabMergeability(status, false); got != want {
			t.Errorf("gitlab %q = %q, want %q", status, got, want)
		}
	}
	if gitlabMergeability("mergeable", true) != MergeConflicts {
		t.Error("has_conflicts wins")
	}
}

// Zo geeft Codeberg een gemerged request waarvan de branch is weggehaald (gezien op pull 1 van deze repository): ref is
// refs/pull/1/head, en de naam van de branch staat alleen nog in label.
func TestForgejoFindsAMergedRequestWhoseBranchWasDeleted(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/repos/o/r/pulls": `[{"number":1,"html_url":"https://codeberg.org/o/r/pulls/1","title":"agent/laatste_punten","state":"closed","merged":true,` +
			`"user":{"login":"ann"},"head":{"label":"agent/laatste_punten","ref":"refs/pull/1/head","sha":"006650c"},"base":{"label":"main","ref":"main"}},` +
			`{"number":2,"title":"From a fork","state":"open","head":{"label":"someone:agent/laatste_punten","ref":"refs/pull/2/head","sha":"x"},"base":{"ref":"main"}}]`,
	})
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client()}, API: server.URL, Owner: "o", Repo: "r"}

	status, found, err := adapter.ReadPullRequest(context.Background(), "agent/laatste_punten")
	if err != nil || !found {
		t.Fatalf("ReadPullRequest = %+v, %v, %v, want the merged request", status, found, err)
	}
	if status.Number != 1 || status.State != RequestMerged || status.Head != "agent/laatste_punten" || status.Base != "main" {
		t.Errorf("status = %+v, want request 1, merged, with the branch name as head (not refs/pull/1/head)", status)
	}
}
