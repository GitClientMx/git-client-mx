package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/services"
)

// fakeQueue is de merge-wachtrij met vaste items.
type fakeQueue struct{ list services.MergeQueueList }

func (f fakeQueue) List(context.Context, string) (services.MergeQueueList, error) { return f.list, nil }

func TestListTags(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	r.git("tag", "v0.1.0", "HEAD~1")
	r.git("tag", "-a", "v0.2.0", "-m", "Tweede", "HEAD")
	r.git("tag", "oud-1", "HEAD~1")

	read := func(args string) tagsResult {
		t.Helper()

		var result tagsResult
		if err := json.Unmarshal([]byte(r.ok("list_tags", args)), &result); err != nil {
			t.Fatal(err)
		}

		return result
	}

	all := read(`{}`)
	if len(all.Tags) != 3 || all.Tags[0].Name != "v0.2.0" || !all.Tags[0].Annotated || all.Tags[0].Subject != "Tweede" || all.Tags[0].Commit != r.git("rev-parse", "HEAD") || all.Tags[1].Subject != "Eerste commit" || all.HasMore {
		t.Errorf("tags = %+v", all)
	}

	if only := read(`{"prefix":"v0."}`); len(only.Tags) != 2 || only.Tags[0].Name != "v0.2.0" {
		t.Errorf("prefix v0. = %+v", only)
	}
	if one := read(`{"limit":1}`); len(one.Tags) != 1 || !one.HasMore {
		t.Errorf("limit 1 = %+v", one)
	}

	for _, args := range []string{`{"limit":-1}`, `{"limit":501}`} {
		if text, failed := r.call("list_tags", args); !failed || !strings.Contains(text, "limit must be between") {
			t.Errorf("list_tags(%s) = %q, failed=%v", args, text, failed)
		}
	}
}

func TestListRemotesAndSubmodules(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	for _, name := range []string{"list_remotes", "list_submodules", "get_merge_queue"} {
		if r.tools.Has(name) {
			t.Fatalf("%s hoort er zonder service niet te zijn", name)
		}
	}

	svc := r.tools.services
	svc.Remotes = services.NewRemoteService(r.workspace)
	svc.Submodules = services.NewSubmoduleService(r.workspace, nil)
	r.tools = NewTools(r.app, svc)

	if text := r.ok("list_remotes", `{}`); strings.TrimSpace(text) != "[]" {
		t.Errorf("list_remotes zonder remotes = %s", text)
	}

	r.git("remote", "add", "origin", "https://forge.example/team/app.git")
	r.git("remote", "add", "upstream", "https://forge.example/other/app.git")
	r.git("remote", "set-url", "--push", "upstream", "https://forge.example/other/app-push.git")

	var remotes []services.Remote
	if err := json.Unmarshal([]byte(r.ok("list_remotes", `{}`)), &remotes); err != nil {
		t.Fatal(err)
	}
	if len(remotes) != 2 || remotes[0].Name != "origin" || remotes[0].URL != "https://forge.example/team/app.git" ||
		remotes[1].Name != "upstream" || remotes[1].PushURL != "https://forge.example/other/app-push.git" {
		t.Errorf("remotes = %+v", remotes)
	}

	if text := r.ok("list_submodules", `{}`); strings.TrimSpace(text) != "[]" {
		t.Errorf("list_submodules zonder submodules = %s", text)
	}
	if text, failed := r.call("list_remotes", `{"x":1}`); !failed || !strings.Contains(text, "Invalid arguments") {
		t.Errorf("onbekend veld: %v, %q", failed, text)
	}
}

func TestGetMergeQueueHidesOutputAndPaths(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	queue := fakeQueue{list: services.MergeQueueList{
		Base:        "main",
		TestCommand: "go test ./...",
		Items: []services.QueueItem{
			{
				Path: `C:\geheim\pad\agent-1`, Name: "agent-1", Branch: "agent/one", State: services.QueueFailed,
				Conflicts: nil, Test: &services.QueueTest{Passed: false, Output: "SECRET-TESTUITVOER"}, Rounds: 2,
				Review: &services.QueueReview{Summary: "SECRET-REVIEW"}, ReviewState: services.ReviewDone, Smells: make([]services.QueueSmell, 1),
				Feedback: "SECRET-OPDRACHT", QueuedAt: time.Unix(1700000000, 0).UTC(),
			},
			{Name: "agent-2", Branch: "agent/two", State: services.QueueWaiting, Conflicts: []string{"a.txt"}},
		},
	}}

	svc := r.tools.services
	svc.MergeQueue = queue
	r.tools = NewTools(r.app, svc)

	text := r.ok("get_merge_queue", `{}`)
	for _, hidden := range []string{"SECRET", `geheim`, `"path"`} {
		if strings.Contains(text, hidden) {
			t.Errorf("get_merge_queue lekt %q:\n%s", hidden, text)
		}
	}

	var result mergeQueueResult
	if err := json.Unmarshal([]byte(text), &result); err != nil {
		t.Fatal(err)
	}
	if result.Base != "main" || !result.HasTestCommand || len(result.Items) != 2 {
		t.Fatalf("queue = %+v", result)
	}

	first, second := result.Items[0], result.Items[1]
	if first.Position != 1 || first.Branch != "agent/one" || first.TestsPassed == nil || *first.TestsPassed || first.Smells != 1 || first.Rounds != 2 || first.Conflicts == nil {
		t.Errorf("first = %+v", first)
	}
	if second.Position != 2 || second.TestsPassed != nil || len(second.Conflicts) != 1 {
		t.Errorf("second = %+v", second)
	}
}
