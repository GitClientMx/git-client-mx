package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/services"
)

func TestStrikingSingleLines(t *testing.T) {
	prompt := Prompt{Parts: []PromptPart{
		{ID: "head", Text: "kop", Optional: false},
		{ID: "diff", Text: "een\ntwee\ndrie", Optional: true},
		{ID: "other", Text: "x\ny", Optional: true},
	}}

	cases := []struct {
		name     string
		excluded []string
		want     string
		left     bool
	}{
		{"nothing", nil, "kop\n\neen\ntwee\ndrie\n\nx\ny", true},
		{"one line", []string{"diff#1"}, "kop\n\neen\ndrie\n\nx\ny", true},
		{"two lines of two parts", []string{"diff#0", "diff#2", "other#1"}, "kop\n\ntwee\n\nx", true},
		{"all lines of a part", []string{"diff#0", "diff#1", "diff#2"}, "kop\n\nx\ny", true},
		{"a whole part and a line", []string{"diff", "other#0"}, "kop\n\ny", true},
		{"a line of a part that cannot be struck", []string{"head#0"}, "kop\n\neen\ntwee\ndrie\n\nx\ny", true},
		{"a line that does not exist", []string{"diff#9", "diff#-1", "diff#x"}, "kop\n\neen\ntwee\ndrie\n\nx\ny", true},
		{"everything optional", []string{"diff", "other#0", "other#1"}, "kop", false},
	}

	for _, c := range cases {
		if got := prompt.User(c.excluded); got != c.want {
			t.Errorf("%s: User = %q, want %q", c.name, got, c.want)
		}
		if got := prompt.remaining(c.excluded); got != c.left {
			t.Errorf("%s: remaining = %v, want %v", c.name, got, c.left)
		}
	}
}

func TestSendingWithEveryLineStruckSendsNothing(t *testing.T) {
	prompt := Prompt{Parts: []PromptPart{{ID: "diff", Text: "een\ntwee", Optional: true}}}

	if _, err := prompt.Complete(context.Background(), nil, testKey, []string{"diff#0", "diff#1"}); !errors.Is(err, ErrNothingSelected) {
		t.Errorf("Complete = %v, want ErrNothingSelected", err)
	}
}

// approvalService is routeService met een Emit die de events bewaart, zodat een test de preview kan beantwoorden.
func approvalService(t *testing.T, answer string) (*Service, *routeAPI, string, chan Event) {
	t.Helper()

	s, api, dir := routeService(t, answer)
	events := make(chan Event, 32)
	s.options.Emit = func(event Event) { events <- event }
	s.manager = NewManager(Options{Runner: s.options.Runner, Key: s.currentKey, Model: s.currentModel, Client: s.options.Client, Approve: s.approve, Emit: s.options.Emit})

	if err := s.SetConfirmBeforeSending(context.Background(), dir, true); err != nil {
		t.Fatal(err)
	}

	return s, api, dir, events
}

// nextApproval wacht op de volgende preview die de backend toont.
func nextApproval(t *testing.T, events chan Event) Event {
	t.Helper()

	for {
		select {
		case event := <-events:
			if event.Type == EventApproval {
				return event
			}
		case <-time.After(10 * time.Second):
			t.Fatal("no approval event")
		}
	}
}

// branchRange maakt een commit met wat gestaged is, zonder de index aan te raken, en geeft base en head.
func branchRange(t *testing.T, dir string) services.MergeDossier {
	t.Helper()

	base := run(t, dir, "rev-parse", "HEAD")
	head := run(t, dir, "commit-tree", run(t, dir, "write-tree"), "-p", base, "-m", "x")

	return services.MergeDossier{Branch: "agent/x", BaseCommit: base, Head: head, Requests: []services.DossierRequest{{Request: "doe iets"}}}
}

func TestBranchReviewWaitsForTheUserAndSendsWhatIsLeft(t *testing.T) {
	s, api, dir, events := approvalService(t, `{"summary":"Goed.","findings":[]}`)
	dossier := branchRange(t, dir)

	type result struct {
		review services.QueueReview
		err    error
	}
	done := make(chan result, 1)
	go func() {
		review, err := s.ReviewBranch(context.Background(), dir, dossier.BaseCommit, dossier.Head, "agent/x", nil)
		done <- result{review, err}
	}()

	event := nextApproval(t, events)
	if api.hits.Load() != 0 {
		t.Fatalf("the API got a request before the user answered")
	}

	preview := event.Approval
	if preview == nil || !preview.Confirm || preview.Prompt.Function != "branch_review" || preview.Prompt.Destination != "api.anthropic.com" || event.Text != preview.Prompt.ID {
		t.Fatalf("approval = %+v", event)
	}

	// Streep het bestand b.txt, en één regel van a.txt.
	var excluded []string
	for _, part := range preview.Prompt.Parts {
		if part.Label == "b.txt" {
			excluded = append(excluded, part.ID)
		}
		if part.Label == "a.txt" {
			excluded = append(excluded, part.ID+LineMark+"1") // regel 0 is de afbakening
		}
	}
	s.ResolveApproval(context.Background(), event.Text, true, excluded)

	got := <-done
	if got.err != nil || got.review.Summary != "Goed." {
		t.Fatalf("ReviewBranch = %+v, %v", got.review, got.err)
	}

	sent := api.userText()
	if strings.Contains(sent, "b.txt") || strings.Contains(sent, previewToken) || !strings.Contains(sent, "a.txt") {
		t.Errorf("sent = %q", sent)
	}
	// De eerste regel van de diff van a.txt is doorgestreept; de rest van dat stuk gaat mee.
	if strings.Contains(sent, "diff --git a/a.txt") || !strings.Contains(sent, "+drie") {
		t.Errorf("the struck line was sent, or the rest was not: %q", sent)
	}

	if entries := claudeEntries(s.options.Runner); len(entries) != 1 || !strings.Contains(entries[0].Sent, api.userText()) {
		t.Errorf("log = %+v", entries)
	}
}

func TestDecliningAnApprovalSendsNothing(t *testing.T) {
	s, api, dir, events := approvalService(t, "{}")
	dossier := branchRange(t, dir)

	errs := make(chan error, 3)
	go func() { _, err := s.WriteMergeMessage(context.Background(), dir, dossier); errs <- err }()
	s.ResolveApproval(context.Background(), nextApproval(t, events).Text, false, nil)

	go func() { _, err := s.CheckScope(context.Background(), dir, dossier); errs <- err }()
	s.ResolveApproval(context.Background(), nextApproval(t, events).Text, false, nil)

	go func() {
		_, err := s.ReviewBranch(context.Background(), dir, dossier.BaseCommit, dossier.Head, "agent/x", nil)
		errs <- err
	}()
	s.ResolveApproval(context.Background(), nextApproval(t, events).Text, false, nil)

	for range 3 {
		if got := code(<-errs); got != CodeDeclined {
			t.Errorf("error code = %q, want %q", got, CodeDeclined)
		}
	}
	if api.hits.Load() != 0 {
		t.Errorf("the API got %d requests after the user declined", api.hits.Load())
	}
}

func TestACancelledContextEndsTheApproval(t *testing.T) {
	s, _, dir, events := approvalService(t, "{}")
	dossier := branchRange(t, dir)

	ctx, cancel := context.WithCancel(context.Background())
	errs := make(chan error, 1)
	go func() { _, err := s.WriteMergeMessage(ctx, dir, dossier); errs <- err }()

	id := nextApproval(t, events).Text
	cancel()

	if got := code(<-errs); got != services.CodeCancelled {
		t.Errorf("error code = %q", got)
	}

	for {
		select {
		case event := <-events:
			if event.Type == EventApprovalEnd && event.Text == id {
				return
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no approvalEnd event")
		}
	}
}

func TestChatAsksPerRoundAndSendsWhatIsLeft(t *testing.T) {
	s, api, dir, events := approvalService(t, "Hallo.")
	id := s.manager.Start(dir, Trouble{Title: "Push failed", Detail: "remote: token " + previewToken})

	if err := s.Ask(context.Background(), id, "Wat nu?"); err != nil {
		t.Fatal(err)
	}

	event := nextApproval(t, events)
	if event.Conversation != id || event.Approval.Prompt.Function != "conversation" || !strings.Contains(event.Approval.Prompt.Label, "round 1") {
		t.Fatalf("approval = %+v", event)
	}

	var contextID string
	for _, part := range event.Approval.Prompt.Parts {
		if part.Optional && part.Label == "What the app knows" {
			contextID = part.ID
		}
	}
	if contextID == "" || strings.Contains(event.Approval.Prompt.Parts[0].Text, previewToken) {
		t.Fatalf("parts = %+v", event.Approval.Prompt.Parts)
	}

	// Streep wat de app weet: alleen de vraag gaat mee.
	s.ResolveApproval(context.Background(), event.Text, true, []string{contextID})

	for {
		select {
		case done := <-events:
			if done.Type == EventDone {
				if sent := api.userText(); sent != "Wat nu?" {
					t.Errorf("sent = %q", sent)
				}
				if entries := claudeEntries(s.options.Runner); len(entries) != 1 || !strings.Contains(entries[0].Sent, "Wat nu?") || strings.Contains(entries[0].Sent, "Push failed") {
					t.Errorf("log = %+v", entries)
				}

				return
			}
			if done.Type == EventError {
				t.Fatalf("error event %+v", done)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the conversation did not finish")
		}
	}
}

func TestHistoryQuestionAsksBeforeTheFirstRound(t *testing.T) {
	s, api, dir, events := approvalService(t, "x")

	errs := make(chan error, 1)
	go func() { _, err := s.AskHistory(context.Background(), dir, "Waarom?"); errs <- err }()

	event := nextApproval(t, events)
	if event.Approval.Prompt.Function != "conversation" || !strings.Contains(event.Approval.Prompt.Label, "history") || event.Approval.Prompt.Parts[0].Text != "Question: Waarom?" {
		t.Fatalf("approval = %+v", event.Approval)
	}

	s.ResolveApproval(context.Background(), event.Text, false, nil)

	if got := code(<-errs); got != CodeDeclined || api.hits.Load() != 0 {
		t.Errorf("code = %q, hits %d", got, api.hits.Load())
	}
}

func TestResolvingAnUnknownApprovalDoesNothing(t *testing.T) {
	s, _, _, _ := approvalService(t, "x")

	s.ResolveApproval(context.Background(), "nope", true, nil)
}

func TestRoundMessageReplacesAStruckToolResult(t *testing.T) {
	r := resultRound([]roundResult{{id: "a", text: "eerste"}, {id: "b", text: "tweede\nregel"}}, []string{"one", "two"})

	prompt := r.prompt("assistant chat", Route{Model: DefaultModel, Label: ProviderClaude, Destination: "api.anthropic.com"}, "sys", "/x", 2)
	if prompt.Label != "assistant chat, round 2" || len(prompt.Parts) != 2 || !prompt.Parts[1].Optional {
		t.Fatalf("prompt = %+v", prompt)
	}

	sent := r.sent("sys", []string{"result:0", "result:1#1"})
	if !strings.Contains(sent, leftOut) || strings.Contains(sent, "eerste") || strings.Contains(sent, "tweede") || !strings.Contains(sent, "regel") {
		t.Errorf("sent = %q", sent)
	}
}
