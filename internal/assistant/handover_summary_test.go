package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
)

func summaryHandover() services.Handover {
	return services.Handover{
		Path:   "/repo/one",
		Name:   "one",
		Branch: "agent/one",
		Parts: []services.HandoverPart{
			{Title: "The task", Text: "- Add rate limiting to the login"},
			{Title: "What failed", Text: "The tests failed.\n```\n## not a heading\n```"},
			{Title: "Uncommitted changes", Text: "- modified b.txt"},
		},
	}
}

func TestBuildHandoverSummaryPromptHasAStrikablePartPerSection(t *testing.T) {
	t.Parallel()

	prompt, err := BuildHandoverSummaryPrompt("/repo", summaryHandover(), DefaultModel)
	if err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, part := range prompt.Parts {
		ids = append(ids, part.ID)
		if part.ID != "intro" && !part.Optional {
			t.Errorf("het stuk %q kan niet doorgestreept worden", part.ID)
		}
	}
	if got, want := strings.Join(ids, ","), "intro,section:The task,section:What failed,section:Uncommitted changes"; got != want {
		t.Fatalf("parts = %s, want %s", got, want)
	}

	all := prompt.User(nil)
	for _, want := range []string{"on the branch agent/one", "## The task\n<data-", "- Add rate limiting", "## not a heading"} {
		if !strings.Contains(all, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, all)
		}
	}
	if without := prompt.User([]string{"section:What failed"}); strings.Contains(without, "The tests failed") || !strings.Contains(without, "modified b.txt") {
		t.Errorf("the struck part is still sent, or too much is gone:\n%s", without)
	}

	if _, err := BuildHandoverSummaryPrompt("/repo", services.Handover{Path: "/repo/one"}, DefaultModel); !errors.Is(err, ErrNoHandoverSummary) {
		t.Errorf("a handover without parts gave %v, want ErrNoHandoverSummary", err)
	}
}

func TestCompleteHandoverSummaryCleansTheAnswer(t *testing.T) {
	t.Parallel()

	prompt, err := BuildHandoverSummaryPrompt("/repo", summaryHandover(), DefaultModel)
	if err != nil {
		t.Fatal(err)
	}

	long := strings.Repeat("lang ", 100)
	api := &storyAPI{reply: `Here you go: {"done":["Added the bucket.","Added the bucket.","  ","` + long + `"],` +
		`"failing":["TestLogin fails\non the trial merge."],"tried":["a","b","c","d","e","f","g"]} and some more text {"x":1}`}

	summary, err := CompleteHandoverSummary(context.Background(), git.NewRunner(), prompt, "key", []string{"section:Uncommitted changes"}, api.client(t)...)
	if err != nil {
		t.Fatal(err)
	}

	if len(summary.Done) != 2 || summary.Done[0] != "Added the bucket." || len([]rune(summary.Done[1])) > maxHandoverSummaryItem {
		t.Errorf("done = %q, want the duplicate and the empty point gone and the long one cut", summary.Done)
	}
	if len(summary.Failing) != 1 || strings.Contains(summary.Failing[0], "\n") {
		t.Errorf("failing = %q, want one point on one line", summary.Failing)
	}
	if len(summary.Tried) != maxHandoverSummaryItems {
		t.Errorf("tried has %d points, want at most %d", len(summary.Tried), maxHandoverSummaryItems)
	}
	for _, want := range []string{"## " + HandoverSummaryTitle + "\nDone:\n- Added the bucket.", "\nStill failing:\n- TestLogin fails on the trial merge.", "\nAlready tried:\n- a\n- b"} {
		if !strings.Contains(summary.Text, want) {
			t.Errorf("the text lacks %q:\n%s", want, summary.Text)
		}
	}
	if strings.Contains(api.userText(), "modified b.txt") {
		t.Errorf("the excluded part was sent:\n%s", api.userText())
	}

	// Een lijst zonder punten krijgt geen kop.
	only := &storyAPI{reply: `{"done":[],"failing":["The build breaks."],"tried":[]}`}
	summary, err = CompleteHandoverSummary(context.Background(), git.NewRunner(), prompt, "key", nil, only.client(t)...)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(summary.Text, "Done:") || strings.Contains(summary.Text, "Already tried:") || summary.Done == nil || summary.Tried == nil {
		t.Errorf("summary = %+v, want only the failing list in the text and lists that are never nil", summary)
	}

	for _, reply := range []string{`{"done":[],"failing":[],"tried":[]}`, `not json at all`, `{"done":`} {
		nothing := &storyAPI{reply: reply}
		if _, err := CompleteHandoverSummary(context.Background(), git.NewRunner(), prompt, "key", nil, nothing.client(t)...); !errors.Is(err, ErrNoHandoverSummary) {
			t.Errorf("the answer %q gave %v, want ErrNoHandoverSummary", reply, err)
		}
	}
}

func TestHandoverSummaryRoutes(t *testing.T) {
	ctx := context.Background()
	answer := `{"done":["Added the bucket."],"failing":[],"tried":["A global lock."]}`

	handover := func(_ context.Context, _, path string) (services.Handover, error) {
		result := summaryHandover()
		result.Path = path

		return result, nil
	}

	t.Run("preview then send", func(t *testing.T) {
		s, api, dir := routeService(t, answer)
		s.options.Handover = handover

		preview, err := s.PreviewHandoverSummary(ctx, dir, "/repo/one")
		if err != nil || preview.Prompt.ID == "" || api.hits.Load() != 0 {
			t.Fatalf("PreviewHandoverSummary = %+v, %v (%d requests)", preview, err, api.hits.Load())
		}

		summary, err := s.SendHandoverSummary(ctx, dir, preview.Prompt.ID, []string{"section:What failed"})
		if err != nil || len(summary.Tried) != 1 {
			t.Fatalf("SendHandoverSummary = %+v, %v", summary, err)
		}
		if strings.Contains(api.userText(), "The tests failed") {
			t.Errorf("the struck part was sent:\n%s", api.userText())
		}
		if entries := claudeEntries(s.options.Runner); len(entries) != 1 || !strings.Contains(entries[0].Sent, api.userText()) {
			t.Errorf("log = %+v", entries)
		}

		// Een preview is één keer te versturen.
		if _, err := s.SendHandoverSummary(ctx, dir, preview.Prompt.ID, nil); code(err) != CodeNoPreview {
			t.Errorf("a second send gave %q, want %q", code(err), CodeNoPreview)
		}
	})

	t.Run("direct without confirmation", func(t *testing.T) {
		s, api, dir := routeService(t, answer)
		s.options.Handover = handover

		summary, err := s.SummarizeHandover(ctx, dir, "/repo/one")
		if err != nil || len(summary.Done) != 1 {
			t.Fatalf("SummarizeHandover = %+v, %v", summary, err)
		}
		if entries := claudeEntries(s.options.Runner); len(entries) != 1 || !strings.Contains(entries[0].Sent, api.userText()) {
			t.Errorf("log = %+v", entries)
		}
	})

	t.Run("direct refuses while confirming", func(t *testing.T) {
		s, api, dir := routeService(t, answer)
		s.options.Handover = handover

		if err := s.SetConfirmBeforeSending(ctx, dir, true); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SummarizeHandover(ctx, dir, "/repo/one"); code(err) != CodeConfirmRequired {
			t.Errorf("SummarizeHandover with confirm on = %q, want %q", code(err), CodeConfirmRequired)
		}
		if api.hits.Load() != 0 {
			t.Errorf("the API got %d requests while confirming", api.hits.Load())
		}
	})

	t.Run("nothing to summarize", func(t *testing.T) {
		s, _, dir := routeService(t, answer)
		s.options.Handover = func(context.Context, string, string) (services.Handover, error) {
			return services.Handover{Path: "/repo/one"}, nil
		}

		if _, err := s.PreviewHandoverSummary(ctx, dir, "/repo/one"); code(err) != CodeNoHandoverSummary {
			t.Errorf("an empty handover gave %q, want %q", code(err), CodeNoHandoverSummary)
		}
	})

	t.Run("not available", func(t *testing.T) {
		s, _, dir := routeService(t, answer)

		if _, err := s.PreviewHandoverSummary(ctx, dir, "/repo/one"); code(err) != services.CodeUnsupported {
			t.Errorf("without a handover source gave %q, want %q", code(err), services.CodeUnsupported)
		}
	})
}
