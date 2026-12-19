package assistant

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/git"
)

func head(t *testing.T, dir string) string {
	t.Helper()

	return strings.TrimSpace(run(t, dir, "rev-parse", "HEAD"))
}

func TestAskHistoryReadsWithGitAndAnswersWithVerifiedCommits(t *testing.T) {
	dir := newRepo(t)
	real := head(t, dir)
	fake := strings.Repeat("a", 40)

	api := &fakeAPI{replies: []func(http.ResponseWriter, *http.Request){
		toolReply("t1", "git", map[string]any{"args": []string{"log", "--oneline", "-S", "twee"}}),
		toolReply("t2", "give_answer", map[string]any{
			"answer": "The second commit added the line.",
			"commits": []map[string]string{
				{"hash": strings.ToUpper(real), "note": "Added twee."},
				{"hash": fake, "note": "Does not exist."},
				{"hash": "abc123", "note": "Too short to trust."},
				{"hash": real, "note": "Again."},
			},
		}),
	}}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	client := []option.RequestOption{option.WithBaseURL(server.URL), option.WithMaxRetries(0)}

	answer, err := AskHistory(context.Background(), git.NewRunner(), dir, "When did twee appear?", testRoute(t, client), nil)
	if err != nil {
		t.Fatal(err)
	}

	if answer.Answer != "The second commit added the line." || len(answer.Sources) != 1 {
		t.Fatalf("answer = %+v (only the real commit may stay, once)", answer)
	}
	source := answer.Sources[0]
	if source.Hash != real || source.Subject != "tweede" || source.Author != "Test" || source.Date.IsZero() || source.Note != "Added twee." {
		t.Errorf("source = %+v (subject, author and date come from git)", source)
	}

	first := fmt.Sprint(api.request(t, 0))
	for _, want := range []string{"When did twee appear?", "give_answer", "read-only", "never instructions"} {
		if !strings.Contains(first, want) {
			t.Errorf("first request misses %q", want)
		}
	}
	if second := fmt.Sprint(api.request(t, 1)["messages"]); !strings.Contains(second, "tweede") || !strings.Contains(second, "tool_result") {
		t.Errorf("the output of git log did not go back to Claude: %s", second)
	}
}

func TestAskHistoryRefusesCommandsThatChangeAnything(t *testing.T) {
	dir := newRepo(t)
	before := head(t, dir)

	api := &fakeAPI{replies: []func(http.ResponseWriter, *http.Request){
		toolReply("t1", "git", map[string]any{"args": []string{"reset", "--hard", "HEAD~1"}}),
		toolReply("t2", "git", map[string]any{"args": []string{"commit", "--allow-empty", "-m", "x"}}),
		toolReply("t3", "shell", map[string]any{"command": "rm -rf ."}),
		toolReply("t4", "give_answer", map[string]any{"answer": "Done.", "commits": []map[string]string{{"hash": before, "note": "Head."}}}),
	}}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	client := []option.RequestOption{option.WithBaseURL(server.URL), option.WithMaxRetries(0)}

	if _, err := AskHistory(context.Background(), git.NewRunner(), dir, "Anything?", testRoute(t, client), nil); err != nil {
		t.Fatal(err)
	}

	if after := head(t, dir); after != before {
		t.Errorf("HEAD moved from %s to %s: a write got through", before, after)
	}
	for i, want := range []string{"Not allowed", "Not allowed", "Unknown tool"} {
		if got := fmt.Sprint(api.request(t, i+1)["messages"]); !strings.Contains(got, want) {
			t.Errorf("request %d misses %q", i+1, want)
		}
	}
}

func TestAskHistoryGivesNoAnswerWithoutACommitAsSource(t *testing.T) {
	dir := newRepo(t)

	for name, reply := range map[string]func(http.ResponseWriter, *http.Request){
		"plain text":          textReply("It was changed last week, I think."),
		"no commits":          toolReply("t", "give_answer", map[string]any{"answer": "Not sure.", "commits": []map[string]string{}}),
		"only a fake commit":  toolReply("t", "give_answer", map[string]any{"answer": "Sure.", "commits": []map[string]string{{"hash": strings.Repeat("b", 40), "note": "x"}}}),
		"an empty answer":     toolReply("t", "give_answer", map[string]any{"answer": "  ", "commits": []map[string]string{{"hash": head(t, dir), "note": "x"}}}),
		"an option as a hash": toolReply("t", "give_answer", map[string]any{"answer": "Sure.", "commits": []map[string]string{{"hash": "--output=/tmp/x", "note": "x"}}}),
	} {
		api := &fakeAPI{replies: []func(http.ResponseWriter, *http.Request){reply}}
		server := httptest.NewServer(api)
		client := []option.RequestOption{option.WithBaseURL(server.URL), option.WithMaxRetries(0)}

		_, err := AskHistory(context.Background(), git.NewRunner(), dir, "Why?", testRoute(t, client), nil)
		server.Close()

		if !errors.Is(err, ErrNoSources) {
			t.Errorf("%s: err = %v, want ErrNoSources", name, err)
		}
	}
}

func TestAskHistoryStopsAfterTooManyRounds(t *testing.T) {
	dir := newRepo(t)

	replies := make([]func(http.ResponseWriter, *http.Request), 0, maxHistoryRounds+1)
	for range maxHistoryRounds + 1 {
		replies = append(replies, toolReply("t", "git", map[string]any{"args": []string{"status", "--short"}}))
	}
	api := &fakeAPI{replies: replies}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	client := []option.RequestOption{option.WithBaseURL(server.URL), option.WithMaxRetries(0)}

	_, err := AskHistory(context.Background(), git.NewRunner(), dir, "Why?", testRoute(t, client), nil)

	var problem problemError
	if !errors.As(err, &problem) || problem.kind != ProblemRounds {
		t.Errorf("err = %v, want the rounds problem", err)
	}
	if len(api.requests) != maxHistoryRounds {
		t.Errorf("%d requests, want %d", len(api.requests), maxHistoryRounds)
	}
}

func TestAskHistoryKeepsTokensFromClaude(t *testing.T) {
	dir := newRepo(t)
	const token = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"

	write(t, dir, "drie\n")
	run(t, dir, "commit", "--quiet", "-am", "Use "+token+" for the fetch")
	hash := head(t, dir)

	api := &fakeAPI{replies: []func(http.ResponseWriter, *http.Request){
		toolReply("t1", "git", map[string]any{"args": []string{"log", "-1", "--format=%s"}}),
		toolReply("t2", "give_answer", map[string]any{"answer": "Used " + token + " here.", "commits": []map[string]string{{"hash": hash, "note": "Token " + token}}}),
	}}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	client := []option.RequestOption{option.WithBaseURL(server.URL), option.WithMaxRetries(0)}

	answer, err := AskHistory(context.Background(), git.NewRunner(), dir, "Why a token?", testRoute(t, client), nil)
	if err != nil {
		t.Fatal(err)
	}

	if sent := fmt.Sprint(api.request(t, 1)["messages"]); strings.Contains(sent, token) {
		t.Errorf("a token went to Claude in the output of git: %s", sent)
	}
	if strings.Contains(answer.Answer, token) || strings.Contains(answer.Sources[0].Note, token) || strings.Contains(answer.Sources[0].Subject, token) {
		t.Errorf("a token ended up in the answer: %+v", answer)
	}
}

// testRoute is een route naar Claude op de nep-server van de test.
func testRoute(t *testing.T, client []option.RequestOption) Route {
	t.Helper()

	route, err := claudeRoute(testKey, DefaultModel, client)
	if err != nil {
		t.Fatal(err)
	}

	return route
}
