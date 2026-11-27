package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"git-client-mx/internal/services"
)

// fakeReader is de forge, alleen lezen: het onthoudt naar welke branch en worktree gevraagd werd.
type fakeReader struct {
	branch   string
	worktree string
	err      error
}

func (f *fakeReader) PullRequestStatus(_ context.Context, _, branch string) (services.RequestInfo, error) {
	f.branch = branch
	if f.err != nil {
		return services.RequestInfo{}, f.err
	}

	return services.RequestInfo{Supported: true, Found: true, Name: "pull request", Number: 7, Title: "Voeg iets toe", State: "open", CI: "failed", Reviewers: []services.RequestReviewer{}}, nil
}

func (f *fakeReader) Threads(_ context.Context, _, branch string) (services.ReviewThreads, error) {
	f.branch = branch

	return services.ReviewThreads{Supported: true, Found: true, Number: 7, Threads: []services.ReviewThread{{ID: "t1", Path: "a.txt", Line: 2, Comments: []services.ReviewComment{{Author: "reviewer", Body: "Waarom?"}}}}}, f.err
}

func (f *fakeReader) Failure(_ context.Context, _, path string) (services.CIFailureReport, error) {
	f.worktree = path
	if f.err != nil {
		return services.CIFailureReport{}, f.err
	}

	return services.CIFailureReport{Branch: "main", Commit: "abc", Job: "test", HasLog: true, Prompt: "FAIL TestX"}, nil
}

func TestForgeReadTools(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	for _, name := range []string{"get_pull_request", "get_review_threads", "get_ci_failure"} {
		if r.tools.Has(name) {
			t.Fatalf("%s hoort er zonder forge niet te zijn", name)
		}
	}

	reader := &fakeReader{}
	svc := r.tools.services
	svc.PullRequests, svc.Threads, svc.CI = reader, reader, reader
	r.tools = NewTools(r.app, svc)

	// Zonder branch: de branch die uitgecheckt is.
	var info services.RequestInfo
	if err := json.Unmarshal([]byte(r.ok("get_pull_request", `{}`)), &info); err != nil {
		t.Fatal(err)
	}
	if reader.branch != "main" || info.Number != 7 || info.CI != "failed" {
		t.Errorf("get_pull_request: branch %q, info %+v", reader.branch, info)
	}

	if text := r.ok("get_review_threads", `{"branch":"feature"}`); reader.branch != "feature" || !strings.Contains(text, `"body":"Waarom?"`) {
		t.Errorf("get_review_threads: branch %q, %s", reader.branch, text)
	}

	// Zonder worktree: de open repository.
	if text := r.ok("get_ci_failure", `{}`); reader.worktree != r.app.state.Root || !strings.Contains(text, `"details":"FAIL TestX"`) {
		t.Errorf("get_ci_failure: worktree %q, %s", reader.worktree, text)
	}

	for _, tool := range r.tools.List() {
		if strings.HasPrefix(tool.Name, "get_pull") || strings.HasPrefix(tool.Name, "get_review") || tool.Name == "get_ci_failure" {
			if !tool.ReadOnly || !tool.OpenWorld {
				t.Errorf("%s: ReadOnly %v, OpenWorld %v", tool.Name, tool.ReadOnly, tool.OpenWorld)
			}
		}
	}

	if text, failed := r.call("get_pull_request", `{"branche":"x"}`); !failed || !strings.Contains(text, "Invalid arguments") {
		t.Errorf("onbekend veld: %v, %q", failed, text)
	}
}

func TestForgeReadToolsReportServiceErrors(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	reader := &fakeReader{err: &services.Error{Code: services.CodeNoCIFailure}}
	svc := r.tools.services
	svc.CI = reader
	r.tools = NewTools(r.app, svc)

	if text, failed := r.call("get_ci_failure", `{}`); !failed || !strings.Contains(text, "no_ci_failure") {
		t.Errorf("get_ci_failure: %v, %q", failed, text)
	}
}
