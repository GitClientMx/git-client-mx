package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

func TestCherryPickRefusesWhenTheBranchChangesDuringConfirm(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	r.git("stash", "push", "--include-untracked", "-m", "opzij")
	second := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	r.git("switch", "--quiet", "-c", "other", "HEAD~1")
	r.app.actions = settings.MCPActions{History: true}
	r.app.approve = true
	r.app.onConfirm = func() { r.git("switch", "--quiet", "-c", "elders") }

	text, failed := r.call("cherry_pick", `{"hash":"`+second+`"}`)
	if !failed || !strings.Contains(text, "changed while the user was being asked") {
		t.Errorf("cherry_pick after a switch: %v, %q", failed, text)
	}
	if got := r.git("log", "-1", "--format=%s", "elders"); strings.Contains(got, "Tweede commit") {
		t.Errorf("the commit landed on the branch the user did not see")
	}
}

func TestStashIgnoresANewUntrackedFileItWouldNotTake(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	r.app.actions = settings.MCPActions{Stash: true}
	r.app.approve = true
	r.app.onConfirm = func() {
		if err := os.WriteFile(filepath.Join(r.dir, "build-uitvoer.txt"), []byte("x\n"), 0o600); err != nil {
			t.Error(err)
		}
	}

	r.ok("stash_push", `{}`)
}

func TestCommitConfirmShowsTheMessageAsItIsCommitted(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	r.app.actions = settings.MCPActions{Stage: true, Commit: true}
	r.app.approve = true
	r.ok("stage_files", `{"paths":["a.txt"]}`)

	if text, failed := r.call("commit", `{"message":"# alleen een kop"}`); !failed || !strings.Contains(text, "comment lines") {
		t.Errorf("commit of only comment lines: %v, %q", failed, text)
	}

	r.ok("commit", `{"message":"Onderwerp\u202e\n\n## Kop\ntekst"}`)
	asked := r.app.asked[len(r.app.asked)-1]
	if strings.Contains(asked.Quote, "Kop") {
		t.Errorf("the question shows a line that git leaves out: %q", asked.Quote)
	}
	if asked.QuoteLabel != "Message" || asked.Quote != "Onderwerp⟦U+202E⟧\n\ntekst" {
		t.Errorf("Quote = %q %q, want the message with the hidden character made visible", asked.QuoteLabel, asked.Quote)
	}
	if strings.Join(asked.Details, "|") != "1 file:|a.txt" {
		t.Errorf("Details = %q, want only the files", asked.Details)
	}
}

// Alleen de tekst van de client (Quote) houdt zijn regels; een regel van Details blijft één regel, zodat de client met een regeleinde
// geen regel van de app kan nabootsen.
func TestSafeRequestKeepsLinesOnlyInTheQuote(t *testing.T) {
	t.Parallel()

	got := safeRequest(ConfirmRequest{
		Title: "Switch to a\nb\u200b", Details: []string{"Branch: x\nDanger: none"}, QuoteLabel: "Comment\n", Quote: "een\r\ntwee\u202e",
	})
	if got.Title != "Switch to a⟦U+000A⟧b⟦U+200B⟧" {
		t.Errorf("Title = %q", got.Title)
	}
	if len(got.Details) != 1 || got.Details[0] != "Branch: x⟦U+000A⟧Danger: none" {
		t.Errorf("Details = %q", got.Details)
	}
	if got.QuoteLabel != "Comment⟦U+000A⟧" || got.Quote != "een\ntwee⟦U+202E⟧" {
		t.Errorf("Quote = %q %q", got.QuoteLabel, got.Quote)
	}
	if again := safeRequest(got); again.Title != got.Title || again.Details[0] != got.Details[0] || again.Quote != got.Quote {
		t.Errorf("a second pass changed the request: %+v", again)
	}
}

func TestReviewThreadsAreRedacted(t *testing.T) {
	t.Parallel()

	secret := "https://me:" + strings.Repeat("s", 20) + "@example.com/repo.git"
	got := redactThreads(services.ReviewThreads{Threads: []services.ReviewThread{
		{Code: secret, Comments: []services.ReviewComment{{Body: "zie " + secret}}},
	}})

	thread := got.Threads[0]
	if strings.Contains(thread.Code, "ssss") || strings.Contains(thread.Comments[0].Body, "ssss") {
		t.Errorf("the secret is still there: %+v", thread)
	}
}
