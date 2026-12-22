package services

import (
	"context"
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeWriter schrijft een vast merge-bericht, en onthoudt welke dossiers hij kreeg.
type fakeWriter struct {
	mu       sync.Mutex
	message  string
	err      error
	dossiers []MergeDossier
}

func (f *fakeWriter) WriteMergeMessage(_ context.Context, _ string, dossier MergeDossier) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.dossiers = append(f.dossiers, dossier)

	return f.message, f.err
}

func (f *fakeWriter) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.dossiers)
}

// newDossierEnv is een wachtrij met een DossierService erop.
func newDossierEnv(t *testing.T, run CommandRunner, writer MergeMessageWriter) (*queueEnv, *DossierService) {
	t.Helper()

	q := newQueueEnv(t, run)

	return q, NewDossierService(q.workspace, q.service, q.statuses, q.queue, writer)
}

// countingRunner draait elk testcommando als geslaagd, en telt hoe vaak.
func countingRunner(count *atomic.Int32) CommandRunner {
	return func(_ context.Context, _, _ string, _ io.Writer) (int, error) {
		count.Add(1)

		return 0, nil
	}
}

func TestDossierKnowsWhichRequestsAreOfTheAgentBelow(t *testing.T) {
	t.Parallel()

	var runs atomic.Int32
	q, dossiers := newDossierEnv(t, countingRunner(&runs), nil)
	ctx := context.Background()
	reporter := NewAgentReporter(q.workspace, q.statuses)
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")
	if _, err := reporter.RecordIntent(ctx, one, "", "Lay a safety net", ""); err != nil {
		t.Fatal(err)
	}
	two, err := q.service.Create(ctx, q.root, "two", "agent/one")
	if err != nil {
		t.Fatal(err)
	}
	q.commitIn(two, "c.txt", "c\n")
	if _, err := reporter.RecordIntent(ctx, two, "", "Add free shipping", ""); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		path string
		want map[string]bool
	}{
		{one, map[string]bool{"Lay a safety net": false}},
		{two, map[string]bool{"Lay a safety net": true, "Add free shipping": false}},
	} {
		dossier, err := dossiers.Dossier(ctx, q.root, test.path)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, request := range dossier.Requests {
			got[request.Request] = request.Inherited
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("inherited in %s = %v, want %v", dossier.Name, got, test.want)
		}
	}
}

func TestDossierCollectsRequestsStatusAndQueueResults(t *testing.T) {
	t.Parallel()

	var runs atomic.Int32
	q, dossiers := newDossierEnv(t, countingRunner(&runs), nil)
	ctx := context.Background()
	one := q.create("one")
	reporter := NewAgentReporter(q.workspace, q.statuses)

	q.commitIn(one, "b.txt", "b\n")
	if _, err := reporter.RecordIntent(ctx, one, "", "Add rate limiting to the login", "A token bucket per IP"); err != nil {
		t.Fatal(err)
	}
	q.commitIn(one, "c.txt", "c\nc\n")
	if _, err := reporter.RecordIntent(ctx, one, "", "Add rate limiting to the login", "Tests for the bucket"); err != nil {
		t.Fatal(err)
	}
	if _, err := reporter.RecordIntent(ctx, one, "", "Also for API keys", ""); err != nil {
		t.Fatal(err)
	}
	q.commitIn(one, "d.txt", "d\n")
	if _, err := reporter.Report(ctx, one, AgentWorking, "Rate limiting works, tests pass"); err != nil {
		t.Fatal(err)
	}

	// Buiten de wachtrij: een voorstel uit het sjabloon.
	dossier, err := dossiers.Dossier(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	if dossier.Branch != "agent/one" || dossier.Name != "one" || dossier.Base != "main" || dossier.Queue != nil || dossier.More != 0 {
		t.Errorf("dossier = %+v", dossier)
	}
	subjects := []string{}
	for _, commit := range dossier.Commits {
		subjects = append(subjects, commit.Subject)
	}
	if !reflect.DeepEqual(subjects, []string{"commit b.txt", "commit c.txt", "commit d.txt"}) || !dossier.Commits[0].Intent || dossier.Commits[2].Intent {
		t.Errorf("Commits = %+v", dossier.Commits)
	}
	want := []DossierRequest{
		{Request: "Add rate limiting to the login", Approaches: []string{"A token bucket per IP", "Tests for the bucket"}, Commits: []string{dossier.Commits[0].Hash, dossier.Commits[1].Hash}},
		{Request: "Also for API keys", Approaches: []string{}, Commits: []string{dossier.Commits[1].Hash}},
	}
	if !reflect.DeepEqual(dossier.Requests, want) {
		t.Errorf("Requests = %+v", dossier.Requests)
	}
	if dossier.Files != 3 || dossier.Insertions != 4 || dossier.Deletions != 0 {
		t.Errorf("stat = %d %d %d", dossier.Files, dossier.Insertions, dossier.Deletions)
	}
	if dossier.Status == nil || dossier.Status.Message != "Rate limiting works, tests pass" {
		t.Errorf("Status = %+v", dossier.Status)
	}
	if !strings.HasPrefix(dossier.Message, "Merge branch 'agent/one': Add rate limiting to the login\n\nWhy:\n") || dossier.CustomMessage {
		t.Errorf("Message = %q", dossier.Message)
	}

	// In de wachtrij: het dossier loopt over wat getest is, met het bericht van de proef-merge.
	if err := q.queue.SetTestCommand(ctx, q.root, "go test"); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	item := itemOf(t, q.waitFor("klaar", itemState("one", QueueReady)), "one")
	dossier, err = dossiers.Dossier(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	if dossier.Queue == nil || dossier.Queue.Test == nil || !dossier.Queue.Test.Passed || dossier.Queue.Review == nil {
		t.Errorf("Queue = %+v", dossier.Queue)
	}
	if dossier.BaseCommit != item.Base || dossier.Head != item.Head || dossier.Message != item.Message {
		t.Errorf("dossier in de wachtrij = %+v, item %+v", dossier, item)
	}
	if body := strings.TrimSpace(q.out("log", "-1", "--format=%B", item.Merge)); body != item.Message {
		t.Errorf("bericht van de proef-merge = %q, item.Message %q", body, item.Message)
	}

	assertCode(t, func() error { _, err := dossiers.Dossier(ctx, q.root, q.root); return err }(), CodeInvalidArgument)
	assertCode(t, func() error { _, err := dossiers.SuggestMessage(ctx, q.root, one); return err }(), CodeUnsupported)
}

func TestQueueLandsTheTestedMergeWithItsMessage(t *testing.T) {
	t.Parallel()

	var runs atomic.Int32
	writer := &fakeWriter{message: "Merge branch 'agent/one': rate limiting for the login\n\nThe user asked for it."}
	q, dossiers := newDossierEnv(t, countingRunner(&runs), writer)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")
	if err := q.queue.SetTestCommand(ctx, q.root, "go test"); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	// Het bericht van Claude zit in de commit die getest is.
	first := itemOf(t, q.waitFor("klaar", itemState("one", QueueReady)), "one")
	if first.Message != writer.message || runs.Load() != 1 || writer.calls() != 1 {
		t.Errorf("Message = %q, %d testruns, %d berichten", first.Message, runs.Load(), writer.calls())
	}
	if got := writer.dossiers[0]; got.Branch != "agent/one" || got.BaseCommit != first.Base || got.Head != first.Head || len(got.Commits) != 1 {
		t.Errorf("dossier voor Claude = %+v", got)
	}

	// Een ander bericht is een andere commit: een nieuwe proef-merge, en opnieuw de tests.
	chosen := "Merge branch 'agent/one': my own words"
	if err := q.queue.SetMessage(ctx, q.root, one, "  "+chosen+"\r\n"); err != nil {
		t.Fatal(err)
	}
	second := itemOf(t, q.waitFor("opnieuw klaar", func(l MergeQueueList) bool {
		return itemState("one", QueueReady)(l) && itemOf(t, l, "one").Message == chosen
	}), "one")
	if second.Merge == first.Merge || runs.Load() != 2 || writer.calls() != 1 {
		t.Errorf("na SetMessage: merge %s (eerst %s), %d testruns, %d berichten", second.Merge, first.Merge, runs.Load(), writer.calls())
	}
	if dossier, err := dossiers.Dossier(ctx, q.root, one); err != nil || !dossier.CustomMessage || dossier.Message != chosen {
		t.Errorf("dossier = %+v, %v", dossier, err)
	}

	// Hetzelfde bericht nog eens: geen nieuwe proef-merge.
	if err := q.queue.SetMessage(ctx, q.root, one, chosen); err != nil {
		t.Fatal(err)
	}
	if again := itemOf(t, q.waitFor("klaar", itemState("one", QueueReady)), "one"); again.Merge != second.Merge {
		t.Errorf("hetzelfde bericht maakte een nieuwe proef-merge: %s", again.Merge)
	}

	// Land zet precies de geteste commit in main, met dat bericht.
	if err := q.queue.Land(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	if head := strings.TrimSpace(q.out("rev-parse", "HEAD")); head != second.Merge {
		t.Errorf("HEAD na Land = %s, hoort de geteste %s te zijn", head, second.Merge)
	}
	if body := strings.TrimSpace(q.out("log", "-1", "--format=%B")); body != chosen {
		t.Errorf("bericht na Land = %q", body)
	}

	assertCode(t, q.queue.SetMessage(ctx, q.root, one, chosen), CodeNotFound)
	assertCode(t, q.queue.SetMessage(ctx, q.root, one, "a\x00b"), CodeInvalidArgument)
}

func TestQueueAsksClaudeOnlyForACleanMerge(t *testing.T) {
	t.Parallel()

	writer := &fakeWriter{message: "Merge it"}
	q, _ := newDossierEnv(t, nil, writer)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "a.txt", "one\n")
	q.commit("a.txt", "main\n")

	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	item := itemOf(t, q.waitFor("conflict", itemState("one", QueueConflict)), "one")
	if writer.calls() != 0 || item.Message != "" || item.Merge != "" {
		t.Errorf("bij een conflict: %d berichten, item %+v", writer.calls(), item)
	}
}

func TestQueueFallsBackToTheTemplate(t *testing.T) {
	t.Parallel()

	writer := &fakeWriter{err: &Error{Code: "assistant_no_key"}}
	q, _ := newDossierEnv(t, nil, writer)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")
	if _, err := NewAgentReporter(q.workspace, q.statuses).RecordIntent(ctx, one, "", "Fix the login", ""); err != nil {
		t.Fatal(err)
	}

	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	item := itemOf(t, q.waitFor("klaar", itemState("one", QueueReady)), "one")
	if !strings.HasPrefix(item.Message, "Merge branch 'agent/one': Fix the login\n") || writer.calls() != 1 {
		t.Errorf("Message = %q", item.Message)
	}
	if subject := strings.TrimSpace(q.out("log", "-1", "--format=%s", item.Merge)); subject != "Merge branch 'agent/one': Fix the login" {
		t.Errorf("onderwerp = %q", subject)
	}
}

func TestMergeWithMessage(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	w.commitIn(one, "b.txt", "b\n")
	operations := NewOperationService(w.workspace)

	assertCode(t, operations.MergeWithMessage(ctx, w.root, "agent/one", " \n "), CodeInvalidArgument)
	message := "-Merge branch 'agent/one': why\n\nBecause the user asked."
	if err := operations.MergeWithMessage(ctx, w.root, "agent/one", message); err != nil {
		t.Fatal(err)
	}
	out, err := w.workspace.git.Run(ctx, w.root, "log", "-1", "--format=%B%x00%P")
	if err != nil {
		t.Fatal(err)
	}
	body, parents, _ := strings.Cut(string(out), "\x00")
	if strings.TrimSpace(body) != message || len(strings.Fields(parents)) != 2 {
		t.Errorf("merge-commit = %q, ouders %q", body, parents)
	}
}

func TestMergeMessageTemplate(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	dossier := MergeDossier{
		Branch: "agent/login",
		Requests: []DossierRequest{
			{Request: "Add rate limiting to the login form, so that guessing passwords is no longer possible\nand log it", Approaches: []string{"A token bucket per IP", strings.Repeat("x", 500)}},
			{Request: "Also for API keys", Approaches: []string{}},
		},
		Status:  &AgentStatus{State: AgentDone, Message: "All done, tests pass", At: at},
		Commits: []DossierCommit{{Hash: "1234567890abcdef", Subject: "Add a token bucket"}, {Hash: "abcdef1234567890", Subject: "Test the bucket"}},
		More:    20,
	}

	got := mergeMessageTemplate(dossier)
	lines := strings.Split(got, "\n")
	if lines[0] != "Merge branch 'agent/login': Add rate limiting to the login form, so tha…" {
		t.Errorf("onderwerp = %q", lines[0])
	}
	for _, want := range []string{
		"\n\nWhy:\n- Add rate limiting to the login form, so that guessing passwords is no longer possible\n  and log it\n  Approach: A token bucket per IP\n  Approach: xxx",
		"x…\n- Also for API keys\n\nAgent reported (done): All done, tests pass",
		"\n\nCommits (22):\n- 1234567 Add a token bucket\n- abcdef1 Test the bucket\n- … and 2 more",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("sjabloon mist %q:\n%s", want, got)
		}
	}

	// Zonder vragen: het onderwerp van git, en de commits.
	plain := mergeMessageTemplate(MergeDossier{Branch: "agent/x", Commits: []DossierCommit{{Hash: "1234567890", Subject: "Fix"}}})
	if plain != "Merge branch 'agent/x'\n\nCommits (1):\n- 1234567 Fix" {
		t.Errorf("sjabloon zonder vragen = %q", plain)
	}
}

func TestParseIntents(t *testing.T) {
	t.Parallel()

	note := "Request: Fix the login\nApproach: Check the token\nfirst, then the session\n\nRequest: Second\nquestion\n\nApproach: Later"
	want := []intent{
		{request: "Fix the login", approach: "Check the token\nfirst, then the session"},
		{request: "Second\nquestion", approach: "Later"},
	}
	if got := parseIntents(note); !reflect.DeepEqual(got, want) {
		t.Errorf("parseIntents = %+v", got)
	}
	if got := parseIntents("Written by hand\n"); !reflect.DeepEqual(got, []intent{{request: "Written by hand"}}) {
		t.Errorf("parseIntents van een eigen note = %+v", got)
	}
	if got := parseIntents(""); len(got) != 0 {
		t.Errorf("parseIntents van niets = %+v", got)
	}
}

func TestDossierListsTheHotspotsOfTheMerge(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, nil, nil)
	ctx := context.Background()

	// Zonder HotspotService blijft de lijst leeg, maar wel een lijst en geen nil.
	for i := range 8 {
		q.commit("busy.go", fmt.Sprintf("v%d\n", i))
	}
	commitFix(q.env, "fix1\n")
	commitFix(q.env, "fix2\n")
	one := q.create("one")
	q.commitIn(one, "busy.go", "agent\n")
	q.commitIn(one, "new.go", "new\n")

	plain, err := dossiers.Dossier(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	if plain.Hotspots.Files == nil || len(plain.Hotspots.Files) != 0 {
		t.Errorf("Hotspots zonder service = %+v", plain.Hotspots)
	}

	dossiers.SetHotspots(NewHotspotService(q.workspace))
	dossier, err := dossiers.Dossier(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	if len(dossier.Hotspots.Files) != 1 || dossier.Hotspots.Files[0].Path != "busy.go" {
		t.Errorf("Hotspots = %+v", dossier.Hotspots)
	}
}
