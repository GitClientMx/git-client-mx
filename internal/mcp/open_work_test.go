package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"git-client-mx/internal/services"
)

// fakeWork is de forge: de issues en requests die hij geeft, en welk aantal hem gevraagd werd.
type fakeWork struct {
	detail   services.IssueDetails
	issues   services.OpenIssues
	requests services.OpenRequests
	asked    []int
	number   int
	err      error
}

func (f *fakeWork) Details(_ context.Context, _ string, number int) (services.IssueDetails, error) {
	f.number = number

	return f.detail, f.err
}

func (f *fakeWork) OpenIssues(_ context.Context, _ string, limit int) (services.OpenIssues, error) {
	f.asked = append(f.asked, limit)

	return f.issues, f.err
}

func (f *fakeWork) OpenRequests(_ context.Context, _ string, limit int) (services.OpenRequests, error) {
	f.asked = append(f.asked, limit)

	return f.requests, f.err
}

func withWork(r *repo, work *fakeWork) {
	svc := r.tools.services
	svc.IssueLookup, svc.OpenWork = work, work
	r.tools = NewTools(r.app, svc)
}

func TestGetIssueTool(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	if r.tools.Has("get_issue") || r.tools.Has("list_issues") || r.tools.Has("list_pull_requests") {
		t.Fatal("de tools horen er zonder forge niet te zijn")
	}

	work := &fakeWork{detail: services.IssueDetails{
		Supported: true, Found: true, Number: 12, URL: "https://forge.example/team/app/issues/12", Title: "Retry on 503", State: "open", Author: "ann",
		Key: "PROJ-1", Status: "In Progress",
		Body: "Steps: git clone https://ann:ghp_abcdefghijklmnopqrstuvwx@forge.example/team/app.git",
	}}
	withWork(r, work)

	text := r.ok("get_issue", `{"number":12}`)
	var issue issueResult
	if err := json.Unmarshal([]byte(text), &issue); err != nil {
		t.Fatal(err)
	}
	if work.number != 12 || !issue.Found || issue.Number != 12 || issue.Title != "Retry on 503" || issue.State != "open" || issue.Author != "ann" {
		t.Errorf("issue = %+v (asked for %d)", issue, work.number)
	}
	if strings.Contains(text, "ghp_abc") || !strings.Contains(issue.Body, "<redacted>") {
		t.Errorf("een geheim in de tekst van de issue is niet weggehaald: %s", text)
	}
	// De velden van een tracker buiten de forge horen er niet in.
	if strings.Contains(text, "PROJ-1") || strings.Contains(text, "In Progress") {
		t.Errorf("trackervelden in de uitkomst: %s", text)
	}

	for _, args := range []string{`{}`, `{"number":0}`, `{"number":-3}`} {
		if text, failed := r.call("get_issue", args); !failed || !strings.Contains(text, "number must be") {
			t.Errorf("get_issue(%s) = %q, failed=%v", args, text, failed)
		}
	}
	if text, failed := r.call("get_issue", `{"number":1,"key":"PROJ-1"}`); !failed || !strings.Contains(text, "Invalid arguments") {
		t.Errorf("een trackersleutel hoort niet te kunnen: %q, failed=%v", text, failed)
	}
}

func TestListIssuesFiltersOutOfTheListedOnes(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	work := &fakeWork{issues: services.OpenIssues{Supported: true, Issues: []services.IssueItem{
		{Number: 3, Title: "A", Author: "Ann", Assignees: []string{"bob"}},
		{Number: 2, Title: "B token https://x:ghp_abcdefghijklmnopqrstuvwx@h.example/a", Author: "carol", Assignees: []string{"Bob", "dave"}},
		{Number: 1, Title: "C", Author: "ann"},
	}}}
	withWork(r, work)

	list := func(args string) issuesResult {
		t.Helper()

		var result issuesResult
		if err := json.Unmarshal([]byte(r.ok("list_issues", args)), &result); err != nil {
			t.Fatal(err)
		}

		return result
	}

	all := list(`{}`)
	if len(all.Issues) != 3 || all.Fetched != 3 || !all.Supported || all.Reason != "" {
		t.Fatalf("all = %+v", all)
	}
	if strings.Contains(all.Issues[1].Title, "ghp_abc") {
		t.Errorf("een geheim in een titel: %q", all.Issues[1].Title)
	}

	// Zonder letten op hoofdletters, en alleen binnen wat de forge gaf: fetched blijft het aantal van de forge.
	byAssignee := list(`{"assignee":"BOB"}`)
	if len(byAssignee.Issues) != 2 || byAssignee.Fetched != 3 || byAssignee.Issues[0].Number != 3 || byAssignee.Issues[1].Number != 2 {
		t.Errorf("assignee = %+v", byAssignee)
	}
	if byAuthor := list(`{"author":"ann"}`); len(byAuthor.Issues) != 2 {
		t.Errorf("author = %+v", byAuthor)
	}
	if both := list(`{"author":"ann","assignee":"bob"}`); len(both.Issues) != 1 || both.Issues[0].Number != 3 {
		t.Errorf("author en assignee = %+v", both)
	}
	if none := list(`{"assignee":"niemand"}`); none.Issues == nil || len(none.Issues) != 0 {
		t.Errorf("niemand = %+v (hoort een lege lijst te zijn, geen null)", none)
	}

	// Het aantal gaat naar de service, die er de standaard en het grootste van maakt.
	list(`{"limit":7}`)
	if got := work.asked[len(work.asked)-1]; got != 7 {
		t.Errorf("limit naar de service = %d, want 7", got)
	}
}

func TestListIssuesSaysWhyItIsEmpty(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	withWork(r, &fakeWork{issues: services.OpenIssues{Supported: true, Reason: services.ActivityRateLimited, Issues: []services.IssueItem{}}})

	text := r.ok("list_issues", `{}`)
	if !strings.Contains(text, `"reason":"rate-limited"`) || !strings.Contains(text, `"issues":[]`) {
		t.Errorf("list_issues = %s", text)
	}

	// Zonder forge: supported false, en geen reden die er niet is.
	withWork(r, &fakeWork{issues: services.OpenIssues{Reason: services.ActivityNoForge, Issues: []services.IssueItem{}}})
	if text := r.ok("list_issues", `{}`); !strings.Contains(text, `"supported":false`) || !strings.Contains(text, `"reason":"no-forge"`) {
		t.Errorf("list_issues zonder forge = %s", text)
	}
}

func TestListPullRequestsFilters(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	work := &fakeWork{requests: services.OpenRequests{Supported: true, Name: "merge request", Requests: []services.RequestItem{
		{Number: 9, Title: "One", Author: "ann", Base: "main", Reviewers: []string{"bob"}},
		{Number: 8, Title: "Two", Author: "Carol", Base: "release", Reviewers: []string{"Dave", "bob"}},
		{Number: 7, Title: "Three", Author: "ann", Base: "main"},
	}}}
	withWork(r, work)

	list := func(args string) requestsResult {
		t.Helper()

		var result requestsResult
		if err := json.Unmarshal([]byte(r.ok("list_pull_requests", args)), &result); err != nil {
			t.Fatal(err)
		}

		return result
	}

	all := list(`{}`)
	if len(all.Requests) != 3 || all.Fetched != 3 || all.Name != "merge request" {
		t.Fatalf("all = %+v", all)
	}
	if got := list(`{"author":"CAROL"}`); len(got.Requests) != 1 || got.Requests[0].Number != 8 || got.Fetched != 3 {
		t.Errorf("author = %+v", got)
	}
	if got := list(`{"reviewer":"bob"}`); len(got.Requests) != 2 {
		t.Errorf("reviewer = %+v", got)
	}
	if got := list(`{"base":"main"}`); len(got.Requests) != 2 {
		t.Errorf("base = %+v", got)
	}
	if got := list(`{"base":"MAIN"}`); len(got.Requests) != 0 {
		t.Errorf("een branch is hoofdlettergevoelig: %+v", got)
	}
	if got := list(`{"author":"ann","reviewer":"bob","base":"main"}`); len(got.Requests) != 1 || got.Requests[0].Number != 9 {
		t.Errorf("alles samen = %+v", got)
	}
}

func TestOpenWorkToolsRefuseBadArguments(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	work := &fakeWork{}
	withWork(r, work)

	for _, name := range []string{"list_issues", "list_pull_requests"} {
		for _, args := range []string{`{"limit":-1}`, `{"limit":51}`, `{"nope":1}`, `{"limit":"5"}`} {
			if text, failed := r.call(name, args); !failed || (!strings.Contains(text, "limit must be") && !strings.Contains(text, "Invalid arguments")) {
				t.Errorf("%s(%s) = %q, failed=%v", name, args, text, failed)
			}
		}
	}
	if len(work.asked) != 0 {
		t.Errorf("de forge werd gevraagd ondanks foute argumenten: %v", work.asked)
	}
}
