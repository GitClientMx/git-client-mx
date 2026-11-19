package services

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

func TestRecordIntentShowsInHistoryAndBlame(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	w.commitIn(one, "b.txt", "regel van one\n")
	head, err := git.NewRunner().Head(ctx, one)
	if err != nil {
		t.Fatal(err)
	}
	reporter := NewAgentReporter(w.workspace, w.statuses)
	history := NewHistoryService(w.workspace)

	// Zonder commit: de HEAD van de worktree; vanuit een submap mag ook.
	recorded, err := reporter.RecordIntent(ctx, filepath.Join(one, "src"), "", "  Voeg een retry toe aan fetch  ", "Exponential backoff,\r\ndrie pogingen.")
	if err != nil {
		t.Fatal(err)
	}
	if recorded.Commit != head.Commit || recorded.Subject != "commit b.txt" || !samePath(recorded.Worktree, one) {
		t.Errorf("RecordIntent = %+v", recorded)
	}

	details, err := history.Commit(ctx, w.root, head.Commit)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Request: Voeg een retry toe aan fetch\nApproach: Exponential backoff,\ndrie pogingen."; details.Intent != want {
		t.Errorf("Intent = %q, hoort %q te zijn", details.Intent, want)
	}

	// Blame op de commit van de agent: de regel weet waarom hij er staat.
	blame, err := history.Blame(ctx, w.root, "b.txt", head.Commit)
	if err != nil {
		t.Fatal(err)
	}
	var intent string
	for _, c := range blame.Commits {
		if c.Hash == head.Commit {
			intent = c.Intent
		}
	}
	if !strings.HasPrefix(intent, "Request: Voeg een retry toe aan fetch") {
		t.Errorf("Intent in blame = %q", intent)
	}

	// Een tweede vraag bij dezelfde commit, met een korte hash, komt eronder.
	if _, err := reporter.RecordIntent(ctx, one, head.Commit[:8], "En log de pogingen", ""); err != nil {
		t.Fatal(err)
	}
	details, _ = history.Commit(ctx, w.root, head.Commit)
	if !strings.HasSuffix(details.Intent, "\n\nRequest: En log de pogingen") {
		t.Errorf("Intent na een tweede vraag = %q", details.Intent)
	}

	// Een commit zonder vraag heeft een lege Intent.
	base, _ := git.NewRunner().Head(ctx, w.root)
	if details, err := history.Commit(ctx, w.root, base.Commit); err != nil || details.Intent != "" {
		t.Errorf("Intent zonder vraag = %q, %v", details.Intent, err)
	}
}

func TestRecordIntentRefusesBadInput(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	w.commitIn(one, "b.txt", "b\n")
	reporter := NewAgentReporter(w.workspace, w.statuses)

	for name, call := range map[string]struct{ path, commit, request, approach string }{
		"geen vraag":         {one, "", "   ", ""},
		"vraag te lang":      {one, "", strings.Repeat("x", MaxIntentRequest+1), ""},
		"aanpak te lang":     {one, "", "x", strings.Repeat("y", MaxIntentApproach+1)},
		"stuurteken":         {one, "", "x\x1b[31m", ""},
		"relatief pad":       {"one", "", "x", ""},
		"geen open repo":     {t.TempDir(), "", "x", ""},
		"geen hash":          {one, "HEAD~1", "x", ""},
		"onbekende commit":   {one, strings.Repeat("ab", 20), "x", ""},
		"optie als commit":   {one, "--all", "x", ""},
		"vraag te lang utf8": {one, "", strings.Repeat("é", MaxIntentRequest+1), ""},
	} {
		if _, err := reporter.RecordIntent(ctx, call.path, call.commit, call.request, call.approach); err == nil {
			t.Errorf("%s: RecordIntent lukte", name)
		}
	}

	// Een vraag van precies de grens, in tekens en niet in bytes, mag.
	if _, err := reporter.RecordIntent(ctx, one, "", strings.Repeat("é", MaxIntentRequest), ""); err != nil {
		t.Errorf("vraag van %d tekens: %v", MaxIntentRequest, err)
	}
}
