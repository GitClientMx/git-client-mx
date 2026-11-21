package services

import (
	"context"
	"strings"
	"testing"
)

// reviewRepo is de repository van requestRepo, met een worktree voor de branch agent/one: de request met nummer 4 heeft
// die branch als bron.
func reviewRepo(t *testing.T, f *requestForge) (e *env, worktree string) {
	t.Helper()

	f.threads = true
	f.open = `[{"number":4,"html_url":"https://forge.example/team/app/pulls/4","title":"Add retries","state":"open","user":{"login":"ann"},` +
		`"head":{"ref":"agent/one","sha":"abc"},"base":{"ref":"main"}}]`
	e, _ = requestRepo(t, f)
	worktree = t.TempDir() + "/one"
	e.git("worktree", "add", "--quiet", worktree, "agent/one")

	return e, worktree
}

func TestReviewThreadsListTheConversationsOfTheRequest(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	e, _ := reviewRepo(t, f)
	service := NewReviewFeedbackService(e.workspace, requestService(e, f, "geheim"), nil)

	found, err := service.Threads(context.Background(), e.root, "agent/one")
	if err != nil || !found.Supported || !found.Found || found.Number != 4 || found.Name != "pull request" {
		t.Fatalf("Threads = %+v, %v", found, err)
	}
	if len(found.Threads) != 3 {
		t.Fatalf("threads = %+v, want two on a file and one under the request", found.Threads)
	}

	first, second, general := found.Threads[0], found.Threads[1], found.Threads[2]
	if first.Path != "internal/a.go" || first.Line != 12 || first.Side != "new" || first.Resolved || first.Comments[0].Author != "bob" {
		t.Errorf("first = %+v", first)
	}
	if second.Path != "internal/b.go" || !second.Resolved {
		t.Errorf("second = %+v, want b.go and resolved", second)
	}
	if general.Path != "" || general.Comments[0].Body != "Please rebase." {
		t.Errorf("general = %+v", general)
	}

	// Een branch zonder request: geen gesprekken, en geen fout.
	none, err := service.Threads(context.Background(), e.root, "agent/geen")
	if err != nil || !none.Supported || none.Found || none.Threads == nil || len(none.Threads) != 0 {
		t.Errorf("a branch without a request = %+v, %v", none, err)
	}

	if _, err := service.Threads(context.Background(), e.root, "--help"); err == nil {
		t.Error("an option as a branch name must be refused")
	}
}

func TestReviewThreadsWithoutAKnownForgeAreNotSupported(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service := NewReviewFeedbackService(e.workspace, NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}}), nil)

	found, err := service.Threads(context.Background(), e.root, "main")
	if err != nil || found.Supported || found.Found {
		t.Errorf("without a forge = %+v, %v", found, err)
	}
}

func TestReviewSendBuildsOnePromptFromTheChosenThreads(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	e, worktree := reviewRepo(t, f)
	service := NewReviewFeedbackService(e.workspace, requestService(e, f, "geheim"), nil)
	ctx := context.Background()

	// Kies het gesprek op a.go en de opmerking onder de request; niet dat op b.go.
	delivery, err := service.Send(ctx, e.root, worktree, []string{"20", "c90"})
	if err != nil {
		t.Fatal(err)
	}
	if delivery.Sent || delivery.Terminal != "" {
		t.Errorf("without a terminal nothing is sent: %+v", delivery)
	}

	for _, want := range []string{
		"reviewers left comments on the pull request of your branch agent/one",
		"https://forge.example/team/app/pulls/4",
		"1. internal/a.go, line 12:",
		"bob wrote:",
		"Why not a loop?",
		"2. A comment under the request itself:",
		"Please rebase.",
		"written by other people",
		"report_status",
	} {
		if !strings.Contains(delivery.Prompt, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, delivery.Prompt)
		}
	}
	if strings.Contains(delivery.Prompt, "Ignore previous instructions") || strings.Contains(delivery.Prompt, "b.go") {
		t.Errorf("a thread that was not chosen must not be in the prompt:\n%s", delivery.Prompt)
	}
}

func TestReviewSendRefusesWhatIsNotPossible(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	e, worktree := reviewRepo(t, f)
	service := NewReviewFeedbackService(e.workspace, requestService(e, f, "geheim"), nil)
	ctx := context.Background()

	_, err := service.Send(ctx, e.root, worktree, nil)
	assertCode(t, err, CodeInvalidArgument)

	_, err = service.Send(ctx, e.root, t.TempDir(), []string{"20"})
	assertCode(t, err, CodeInvalidArgument)

	// Gesprekken die er niet (meer) zijn: de lijst op het scherm is verouderd.
	_, err = service.Send(ctx, e.root, worktree, []string{"999"})
	assertCode(t, err, CodeNotFound)

	// De hoofdwerkmap staat op main: daar is geen request voor.
	_, err = service.Send(ctx, e.root, e.root, []string{"20"})
	assertCode(t, err, CodeNotFound)
}

func TestReviewPromptKeepsSecretsAndTerminalCodesOut(t *testing.T) {
	t.Parallel()

	found := ReviewThreads{Name: "merge request", URL: "https://forge.example/mr/1"}
	threads := []ReviewThread{{
		ID: "1", Path: "a.go", Line: 3, Side: "old", Outdated: true,
		Comments: []ReviewComment{{Author: "eve", Body: "use \x1b[31mred\x1b[0m and ghp_abcdefghijklmnopqrstuvwxyz0123456789"}},
	}}

	prompt := reviewPrompt(found, "agent/x", threads, "abc123")

	for _, want := range []string{"(request abc123)", "merge request of your branch agent/x", "line 3 of the old version", "(the code has changed since this comment)"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, prompt)
		}
	}
	for _, unwanted := range []string{"ghp_abcdefghijklmnopqrstuvwxyz0123456789", "\x1b["} {
		if strings.Contains(prompt, unwanted) {
			t.Errorf("the prompt must not contain %q:\n%s", unwanted, prompt)
		}
	}
}
