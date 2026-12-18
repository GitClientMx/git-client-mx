package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// stateLines is een bestand van 20 genummerde regels ("regel 1" ...).
func stateLines() string {
	var b strings.Builder
	for i := 1; i <= 20; i++ {
		fmt.Fprintf(&b, "regel %d\n", i)
	}

	return b.String()
}

// stateRepo is een repository met een worktree voor agent/one, met f.txt van 20 regels op de branch.
func stateRepo(t *testing.T) (e *env, worktree string, service *LocalReviewService) {
	t.Helper()

	e, worktree = localReviewRepo(t)
	reviewCommit(t, worktree, "f.txt", stateLines(), "add f.txt")

	return e, worktree, NewLocalReviewService(e.workspace, nil)
}

// stateComment schrijft een gesprek bij regel line van f.txt en geeft zijn kenmerk.
func stateComment(t *testing.T, e *env, service *LocalReviewService, path string, line int) string {
	t.Helper()

	thread, err := service.Add(context.Background(), e.root, "agent/one", path, line, 0, "new", fmt.Sprintf("regel %d", line), "Check this.")
	if err != nil {
		t.Fatal(err)
	}

	return thread.ID
}

func threadState(t *testing.T, e *env, service *LocalReviewService, id string) LocalThreadStatus {
	t.Helper()

	statuses, err := service.Statuses(context.Background(), e.root, "agent/one")
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range statuses {
		if status.ID == id {
			return status
		}
	}
	t.Fatalf("geen stand voor %s", id)

	return LocalThreadStatus{}
}

func worktreeHead(t *testing.T, worktree string) string {
	t.Helper()

	out, err := git.NewRunner().Run(context.Background(), worktree, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}

	return strings.TrimSpace(string(out))
}

func TestLocalReviewStateUnchangedLineStaysOpenWhenItShifts(t *testing.T) {
	t.Parallel()

	e, worktree, service := stateRepo(t)
	id := stateComment(t, e, service, "f.txt", 10)

	if got := threadState(t, e, service, id); got.State != ThreadOpen || got.Auto != ThreadOpen {
		t.Fatalf("zonder nieuwe commits = %+v", got)
	}

	// Drie regels erbovenop en een wijziging eronder: de regel schuift, maar blijft zoals hij was.
	reviewCommit(t, worktree, "f.txt", "nieuw\nnieuw\nnieuw\n"+stateLines(), "add lines on top")
	reviewCommit(t, worktree, "f.txt", "nieuw\nnieuw\nnieuw\n"+strings.Replace(stateLines(), "regel 15\n", "veranderd\n", 1), "change 15")

	if got := threadState(t, e, service, id); got.State != ThreadOpen || got.Commit != "" {
		t.Fatalf("na het schuiven = %+v, wil open", got)
	}
}

func TestLocalReviewStateChangedLineIsAddressedByThatCommit(t *testing.T) {
	t.Parallel()

	e, worktree, service := stateRepo(t)
	id := stateComment(t, e, service, "f.txt", 10)

	reviewCommit(t, worktree, "g.txt", "los\n", "unrelated")
	reviewCommit(t, worktree, "f.txt", strings.Replace(stateLines(), "regel 10\n", "tien\n", 1), "change 10")
	fix := worktreeHead(t, worktree)
	reviewCommit(t, worktree, "g.txt", "los\nnog\n", "unrelated again")

	got := threadState(t, e, service, id)
	if got.State != ThreadAddressed || got.Commit != fix || got.Subject != "change 10" {
		t.Fatalf("stand = %+v, wil addressed door %s", got, fix)
	}
}

func TestLocalReviewStateInsertionInsideARangeCountsAsChange(t *testing.T) {
	t.Parallel()

	e, worktree, service := stateRepo(t)
	thread, err := service.Add(context.Background(), e.root, "agent/one", "f.txt", 5, 8, "new", "regel 5..8", "Range.")
	if err != nil {
		t.Fatal(err)
	}

	reviewCommit(t, worktree, "f.txt", strings.Replace(stateLines(), "regel 6\n", "regel 6\nextra\n", 1), "insert in range")

	if got := threadState(t, e, service, thread.ID); got.State != ThreadAddressed {
		t.Fatalf("stand = %+v, wil addressed", got)
	}
}

// Een blok dat alleen van plek verandert is geen oplossing: het gesprek loopt mee en blijft open, tot de regel
// op zijn nieuwe plek verandert.
func TestLocalReviewStateFollowsAMovedBlock(t *testing.T) {
	t.Parallel()

	e, worktree, service := stateRepo(t)
	id := stateComment(t, e, service, "f.txt", 5)

	var moved strings.Builder
	for i := 1; i <= 20; i++ {
		if i < 4 || i > 9 {
			fmt.Fprintf(&moved, "regel %d\n", i)
		}
	}
	for i := 4; i <= 9; i++ {
		fmt.Fprintf(&moved, "regel %d\n", i)
	}
	reviewCommit(t, worktree, "f.txt", moved.String(), "move 4-9 to the end")

	if got := threadState(t, e, service, id); got.State != ThreadOpen || got.Commit != "" {
		t.Fatalf("na het verplaatsen = %+v, wil open", got)
	}

	// Op zijn nieuwe plek (regel 16) verandert de regel nu echt.
	reviewCommit(t, worktree, "f.txt", strings.Replace(moved.String(), "regel 5\n", "vijf\n", 1), "change 5")
	fix := worktreeHead(t, worktree)

	if got := threadState(t, e, service, id); got.State != ThreadAddressed || got.Commit != fix {
		t.Fatalf("na het wijzigen op de nieuwe plek = %+v, wil addressed door %s", got, fix)
	}
}

func TestLocalReviewStateRemovedLineAndFileAreAddressed(t *testing.T) {
	t.Parallel()

	e, worktree, service := stateRepo(t)
	line := stateComment(t, e, service, "f.txt", 10)
	file := stateComment(t, e, service, "b.txt", 5)

	reviewCommit(t, worktree, "f.txt", strings.Replace(stateLines(), "regel 10\n", "", 1), "drop 10")
	if _, err := git.NewRunner().Run(context.Background(), worktree, "rm", "--quiet", "b.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := git.NewRunner().Run(context.Background(), worktree, "commit", "--quiet", "-m", "remove b.txt"); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{line, file} {
		if got := threadState(t, e, service, id); got.State != ThreadAddressed || got.Commit == "" {
			t.Fatalf("stand van %s = %+v, wil addressed", id, got)
		}
	}
}

func TestLocalReviewStateFollowsARenamedFile(t *testing.T) {
	t.Parallel()

	e, worktree, service := stateRepo(t)
	kept := stateComment(t, e, service, "f.txt", 4)
	changed := stateComment(t, e, service, "f.txt", 12)

	runner := git.NewRunner()
	for _, args := range [][]string{{"mv", "f.txt", "h.txt"}, {"commit", "--quiet", "-m", "rename"}} {
		if _, err := runner.Run(context.Background(), worktree, args...); err != nil {
			t.Fatal(err)
		}
	}
	if got := threadState(t, e, service, kept); got.State != ThreadOpen {
		t.Fatalf("na alleen hernoemen = %+v, wil open", got)
	}

	reviewCommit(t, worktree, "h.txt", strings.Replace(stateLines(), "regel 12\n", "twaalf\n", 1), "change 12")

	if got := threadState(t, e, service, kept); got.State != ThreadOpen {
		t.Fatalf("ongewijzigde regel in hernoemd bestand = %+v, wil open", got)
	}
	if got := threadState(t, e, service, changed); got.State != ThreadAddressed {
		t.Fatalf("gewijzigde regel in hernoemd bestand = %+v, wil addressed", got)
	}
}

func TestLocalReviewStateUnknownWhenTheLineCannotBeFollowed(t *testing.T) {
	t.Parallel()

	e, worktree, service := stateRepo(t)
	old, err := service.Add(context.Background(), e.root, "agent/one", "f.txt", 3, 0, "old", "regel 3", "Old side.")
	if err != nil {
		t.Fatal(err)
	}
	binary := stateComment(t, e, service, "bin.dat", 1)
	// Het gesprek bij een binair bestand: de commit waarop het stond heeft het al; de tip heeft een andere versie.
	reviewCommit(t, worktree, "bin.dat", "a\x00b\n", "add binary")
	service2 := NewLocalReviewService(e.workspace, nil)
	late, err := service2.Add(context.Background(), e.root, "agent/one", "bin.dat", 1, 0, "new", "a", "Binary.")
	if err != nil {
		t.Fatal(err)
	}
	reviewCommit(t, worktree, "bin.dat", "c\x00d\n", "change binary")

	if got := threadState(t, e, service, old.ID); got.State != ThreadUnknown || got.Reason == "" {
		t.Fatalf("oude kant = %+v, wil unknown met reden", got)
	}
	if got := threadState(t, e, service, late.ID); got.State != ThreadUnknown || !strings.Contains(got.Reason, "binary") {
		t.Fatalf("binair = %+v, wil unknown (binary)", got)
	}
	// Een gesprek bij een bestand dat nog niet bestond op zijn commit: er is geen regel om te volgen.
	if got := threadState(t, e, service, binary); got.State != ThreadUnknown {
		t.Fatalf("bestand dat later kwam = %+v, wil unknown", got)
	}

	// Het gesprek blijft zichtbaar, met de tekst van de regel.
	threads, err := service.Threads(context.Background(), e.root, "agent/one")
	if err != nil || len(threads) != 3 || threads[0].Code != "regel 3" {
		t.Fatalf("gesprekken = %+v, %v", threads, err)
	}
}

func TestLocalReviewStateSurvivesARewrittenCommit(t *testing.T) {
	t.Parallel()

	e, worktree, service := stateRepo(t)
	id := stateComment(t, e, service, "f.txt", 10)

	// De agent schrijft de commit van het gesprek om: die zit niet meer in de keten van de branch.
	runner := git.NewRunner()
	if _, err := runner.Run(context.Background(), worktree, "commit", "--amend", "--quiet", "-m", "add f.txt (amended)"); err != nil {
		t.Fatal(err)
	}
	reviewCommit(t, worktree, "f.txt", strings.Replace(stateLines(), "regel 10\n", "tien\n", 1), "change 10")

	got := threadState(t, e, service, id)
	if got.State != ThreadAddressed || got.Commit != "" {
		t.Fatalf("stand = %+v, wil addressed zonder één commit", got)
	}
}

func TestLocalReviewMarkOverridesAndClearsTheStatus(t *testing.T) {
	t.Parallel()

	e, worktree, service := stateRepo(t)
	ctx := context.Background()
	id := stateComment(t, e, service, "f.txt", 10)

	if err := service.Mark(ctx, e.root, "agent/one", id, "nonsense"); err == nil {
		t.Fatal("een onbekende stand hoort een fout te zijn")
	}
	if err := service.Mark(ctx, e.root, "agent/one", "gone", ThreadOpen); err == nil {
		t.Fatal("een gesprek dat er niet is hoort een fout te zijn")
	}

	if err := service.Mark(ctx, e.root, "agent/one", id, ThreadAddressed); err != nil {
		t.Fatal(err)
	}
	if got := threadState(t, e, service, id); got.State != ThreadAddressed || !got.Manual || got.Auto != ThreadOpen {
		t.Fatalf("na Mark addressed = %+v", got)
	}

	// Zegt de keuze hetzelfde als de commits, dan is er niets handmatigs meer.
	if err := service.Mark(ctx, e.root, "agent/one", id, ThreadOpen); err != nil {
		t.Fatal(err)
	}
	if got := threadState(t, e, service, id); got.State != ThreadOpen || got.Manual {
		t.Fatalf("na Mark open = %+v", got)
	}

	// Heropenen van wat de commits oplosten.
	reviewCommit(t, worktree, "f.txt", strings.Replace(stateLines(), "regel 10\n", "tien\n", 1), "change 10")
	if err := service.Mark(ctx, e.root, "agent/one", id, ThreadOpen); err != nil {
		t.Fatal(err)
	}
	if got := threadState(t, e, service, id); got.State != ThreadOpen || !got.Manual || got.Auto != ThreadAddressed {
		t.Fatalf("na Reopen = %+v", got)
	}

	// De handmatige stand staat bij de branch, niet in de repository.
	if _, err := os.Stat(filepath.Join(worktree, "git-client-mx")); err == nil {
		t.Fatal("het review-bestand hoort niet in de werkmap te staan")
	}
}

// Het antwoord van een agent staat naast het gesprek, zonder geheimen, en verandert de stand niet.
func TestLocalReviewReplyStoresTheAgentsAnswer(t *testing.T) {
	t.Parallel()

	e, worktree, service := stateRepo(t)
	ctx := context.Background()
	id := stateComment(t, e, service, "f.txt", 10)

	thread, err := service.Reply(ctx, worktree, "Claude Code", id, "  I kept it: ghp_abcdefghijklmnopqrstuvwxyz0123456789 is only a test value.  ")
	if err != nil {
		t.Fatal(err)
	}
	if len(thread.Replies) != 1 || strings.Contains(thread.Replies[0].Body, "ghp_abc") || !strings.HasPrefix(thread.Replies[0].Body, "I kept it:") {
		t.Fatalf("replies = %+v", thread.Replies)
	}

	threads, err := service.Threads(ctx, e.root, "agent/one")
	if err != nil || len(threads) != 1 || len(threads[0].Replies) != 1 || threads[0].Replies[0].Created.IsZero() || threads[0].Replies[0].Agent != "Claude Code" {
		t.Fatalf("threads = %+v, %v", threads, err)
	}
	if got := threadState(t, e, service, id); got.State != ThreadOpen {
		t.Errorf("a reply must not change the state: %+v", got)
	}
}

func TestLocalReviewReplyRefusesWhatItCannotPlace(t *testing.T) {
	t.Parallel()

	e, worktree, service := stateRepo(t)
	ctx := context.Background()
	id := stateComment(t, e, service, "f.txt", 10)

	cases := map[string]struct{ path, id, body string }{
		"no text":          {worktree, id, "   "},
		"too long":         {worktree, id, strings.Repeat("x", MaxLocalReply+1)},
		"unknown comment":  {worktree, "nergens", "ok"},
		"relative path":    {"agent/one", id, "ok"},
		"not our worktree": {filepath.Join(worktree, "..", "elders"), id, "ok"},
	}
	for name, c := range cases {
		if _, err := service.Reply(ctx, c.path, "", c.id, c.body); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}

	for i := range maxLocalReplies {
		if _, err := service.Reply(ctx, worktree, "", id, fmt.Sprintf("antwoord %d", i)); err != nil {
			t.Fatalf("reply %d: %v", i, err)
		}
	}
	if _, err := service.Reply(ctx, worktree, "", id, "one too many"); err == nil {
		t.Error("a comment has a limit on replies")
	}
}

func TestLocalReviewPromptNamesTheIdsForReplies(t *testing.T) {
	t.Parallel()

	thread := LocalThread{ID: "abcd1234abcd1234", Path: "a.go", Line: 1, Side: "new", Body: "Why?"}
	prompt := localReviewPrompt("agent/x", []ReviewThread{thread.asReview()}, "abc123")

	for _, want := range []string{"reply_to_comment", "1. abcd1234abcd1234"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, prompt)
		}
	}
}
