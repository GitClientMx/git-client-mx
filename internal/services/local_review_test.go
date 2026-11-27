package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"git-client-mx/internal/git"
)

// localReviewRepo is een repository met main en een worktree voor agent/one, met één eigen commit.
func localReviewRepo(t *testing.T) (e *env, worktree string) {
	t.Helper()

	e = openRepo(t)
	e.commit("a.txt", strings.Repeat("regel\n", 20)+"zes\n")
	e.git("branch", "agent/one")
	worktree = filepath.Join(t.TempDir(), "one")
	e.git("worktree", "add", "--quiet", worktree, "agent/one")
	reviewCommit(t, worktree, "b.txt", strings.Repeat("regel\n", 20)+"drie\n", "commit b.txt")

	return e, worktree
}

// commitIn maakt in dir een commit met file en message.
func reviewCommit(t *testing.T, dir, file, content, message string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := git.NewRunner()
	for _, args := range [][]string{{"add", file}, {"commit", "--quiet", "-m", message}} {
		if _, err := runner.Run(context.Background(), dir, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
}

func TestLocalReviewKeepsConversationsWithTheBranch(t *testing.T) {
	t.Parallel()

	e, _ := localReviewRepo(t)
	service := NewLocalReviewService(e.workspace, nil)
	ctx := context.Background()

	threads, err := service.Threads(ctx, e.root, "agent/one")
	if err != nil || threads == nil || len(threads) != 0 {
		t.Fatalf("zonder gesprekken = %v, %v", threads, err)
	}

	one, err := service.Add(ctx, e.root, "agent/one", "b.txt", 21, 0, "new", "drie", "Why three?")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Add(ctx, e.root, "agent/one", "b.txt", 3, 3, "old", "regel", "Second."); err != nil {
		t.Fatal(err)
	}
	if one.Commit == "" || one.Created.IsZero() || one.ID == "" {
		t.Errorf("het gesprek mist de tip, de tijd of het kenmerk: %+v", one)
	}

	// Een nieuwe service leest uit het bestand: het staat er echt.
	again, err := NewLocalReviewService(e.workspace, nil).Threads(ctx, e.root, "agent/one")
	if err != nil || len(again) != 2 || again[0].Body != "Why three?" || again[1].EndLine != 0 {
		t.Fatalf("na het opnieuw lezen = %+v, %v", again, err)
	}

	// Het bestand staat in de .git-map, niet in de werkmap: een commit raakt het nooit.
	if _, err := os.Stat(filepath.Join(e.dir, ".git", "git-client-mx", "review")); err != nil {
		t.Errorf("de gesprekken staan niet in de .git-map: %v", err)
	}
	status, err := e.workspace.git.Read(ctx, e.dir, "status", "--porcelain")
	if err != nil || len(status) != 0 {
		t.Errorf("de gesprekken zijn zichtbaar in git status: %q, %v", status, err)
	}

	// Een andere branch heeft ze niet.
	if other, _ := service.Threads(ctx, e.root, "main"); len(other) != 0 {
		t.Errorf("main heeft gesprekken van agent/one: %+v", other)
	}

	if err := service.Delete(ctx, e.root, "agent/one", one.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, e.root, "agent/one", one.ID); err != nil {
		t.Errorf("een gesprek dat er niet meer is moet geen fout geven: %v", err)
	}
	if left, _ := service.Threads(ctx, e.root, "agent/one"); len(left) != 1 {
		t.Errorf("na Delete = %+v", left)
	}
}

func TestLocalReviewRefusesWhatIsNotAComment(t *testing.T) {
	t.Parallel()

	e, _ := localReviewRepo(t)
	service := NewLocalReviewService(e.workspace, nil)
	ctx := context.Background()

	for name, call := range map[string]func() error{
		"lege tekst": func() error {
			_, err := service.Add(ctx, e.root, "agent/one", "b.txt", 1, 0, "new", "", "  ")
			return err
		},
		"geen bestand": func() error { _, err := service.Add(ctx, e.root, "agent/one", "", 1, 0, "new", "", "x"); return err },
		"regel 0": func() error {
			_, err := service.Add(ctx, e.root, "agent/one", "b.txt", 0, 0, "new", "", "x")
			return err
		},
		"einde voor begin": func() error {
			_, err := service.Add(ctx, e.root, "agent/one", "b.txt", 5, 3, "new", "", "x")
			return err
		},
		"andere kant": func() error {
			_, err := service.Add(ctx, e.root, "agent/one", "b.txt", 1, 0, "both", "", "x")
			return err
		},
		"een optie": func() error { _, err := service.Add(ctx, e.root, "--help", "b.txt", 1, 0, "new", "", "x"); return err },
		"onbekende branch": func() error {
			_, err := service.Add(ctx, e.root, "agent/geen", "b.txt", 1, 0, "new", "", "x")
			return err
		},
	} {
		if err := call(); err == nil {
			t.Errorf("%s: geen fout", name)
		}
	}
}

func TestLocalReviewSendBuildsOnePromptFromTheChosenThreads(t *testing.T) {
	t.Parallel()

	e, worktree := localReviewRepo(t)
	service := NewLocalReviewService(e.workspace, nil)
	ctx := context.Background()

	first, err := service.Add(ctx, e.root, "agent/one", "b.txt", 21, 22, "new", "drie\nvier ghp_abcdefghijklmnopqrstuvwxyz0123456789", "Use a loop.\x1b[31m")
	if err != nil {
		t.Fatal(err)
	}
	skipped, err := service.Add(ctx, e.root, "agent/one", "a.txt", 2, 0, "old", "regel", "Not this one.")
	if err != nil {
		t.Fatal(err)
	}

	delivery, err := service.Send(ctx, e.root, worktree, []string{first.ID})
	if err != nil {
		t.Fatal(err)
	}
	if delivery.Sent || delivery.Terminal != "" {
		t.Errorf("zonder terminal wordt er niets verstuurd: %+v", delivery)
	}

	for _, want := range []string{
		"the user went through the changes of your branch agent/one",
		"1. b.txt, lines 21 to 22:",
		"The code it is about:",
		"the user wrote:",
		"Use a loop.",
		"report_status",
	} {
		if !strings.Contains(delivery.Prompt, want) {
			t.Errorf("de opdracht mist %q:\n%s", want, delivery.Prompt)
		}
	}
	for _, unwanted := range []string{"Not this one.", "ghp_abcdefghijklmnopqrstuvwxyz0123456789", "\x1b["} {
		if strings.Contains(delivery.Prompt, unwanted) {
			t.Errorf("de opdracht mag %q niet bevatten:\n%s", unwanted, delivery.Prompt)
		}
	}

	// Het gesprek dat ging is gemarkeerd; het andere niet.
	threads, _ := service.Threads(ctx, e.root, "agent/one")
	for _, thread := range threads {
		if (thread.ID == first.ID) == thread.Sent.IsZero() {
			t.Errorf("Sent van %s = %v", thread.ID, thread.Sent)
		}
	}
	if skipped.ID == "" {
		t.Error("kenmerk ontbreekt")
	}

	_, err = service.Send(ctx, e.root, worktree, nil)
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.Send(ctx, e.root, worktree, []string{"bestaat-niet"})
	assertCode(t, err, CodeNotFound)
	_, err = service.Send(ctx, e.root, t.TempDir(), []string{first.ID})
	assertCode(t, err, CodeInvalidArgument)
}

func TestLocalReviewPromptCutsLongComments(t *testing.T) {
	t.Parallel()

	threads := make([]ReviewThread, 0, 30)
	for range 30 {
		thread := LocalThread{ID: "x", Path: "a.go", Line: 1, Side: "new", Code: strings.Repeat("c", 2000), Body: strings.Repeat("b", 2000)}
		threads = append(threads, thread.asReview())
	}

	prompt := localReviewPrompt("agent/x", threads, "abc123")
	if utf8.RuneCountInString(prompt) > maxReviewPrompt+1 {
		t.Errorf("de opdracht is %d tekens; de grens is %d", utf8.RuneCountInString(prompt), maxReviewPrompt)
	}
	if !strings.Contains(prompt, "(review abc123)") {
		t.Errorf("het kenmerk ontbreekt:\n%.200s", prompt)
	}
}

func TestRoundDiffComparesWithTheRoundThatWasSent(t *testing.T) {
	t.Parallel()

	e, worktree := localReviewRepo(t)
	service := NewLocalReviewService(e.workspace, nil)
	ctx := context.Background()

	// Zonder eerdere stand (de branch kreeg maar één commit): niets om te vergelijken.
	first, err := service.RoundDiff(ctx, e.root, worktree)
	if err != nil || first.Found {
		t.Fatalf("zonder vorige ronde = %+v, %v", first, err)
	}

	// De gebruiker stuurt een gesprek; de agent past daarna zijn commit aan en voegt er een toe.
	thread, err := service.Add(ctx, e.root, "agent/one", "b.txt", 21, 0, "new", "drie", "Say four.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Send(ctx, e.root, worktree, []string{thread.ID}); err != nil {
		t.Fatal(err)
	}
	runner := git.NewRunner()
	reviewCommit(t, worktree, "b.txt", strings.Repeat("regel\n", 20)+"vier\n", "fix b.txt")
	if _, err := runner.Run(ctx, worktree, "reset", "--quiet", "--soft", "HEAD~2"); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Run(ctx, worktree, "commit", "--quiet", "-m", "commit b.txt"); err != nil {
		t.Fatal(err)
	}
	reviewCommit(t, worktree, "c.txt", "nieuw\n", "commit c.txt")

	diff, err := service.RoundDiff(ctx, e.root, worktree)
	if err != nil {
		t.Fatal(err)
	}
	if !diff.Found || diff.Source != RoundFromReview || diff.Old == diff.New || !diff.Matched {
		t.Fatalf("RoundDiff = %+v", diff)
	}
	if diff.Changed != 1 || diff.Added != 1 || diff.Output == "" {
		t.Errorf("verwacht een veranderde en een nieuwe commit: changed %d, added %d\n%s", diff.Changed, diff.Added, diff.Output)
	}
}

func TestRoundDiffFallsBackToTheReflogAndSaysWhenNothingMatches(t *testing.T) {
	t.Parallel()

	e, worktree := localReviewRepo(t)
	service := NewLocalReviewService(e.workspace, nil)
	ctx := context.Background()

	reviewCommit(t, worktree, "c.txt", "nieuw\n", "commit c.txt")
	diff, err := service.RoundDiff(ctx, e.root, worktree)
	if err != nil || !diff.Found || diff.Source != RoundFromReflog || diff.Added != 1 || diff.Same != 1 {
		t.Fatalf("uit de reflog = %+v, %v", diff, err)
	}

	// Een herschrijving die niets overhoudt: git koppelt niets, en de app zegt dat.
	runner := git.NewRunner()
	if _, err := runner.Run(ctx, worktree, "reset", "--quiet", "--hard", "main"); err != nil {
		t.Fatal(err)
	}
	reviewCommit(t, worktree, "z.txt", "heel iets anders\n", "iets anders")
	none, err := service.RoundDiff(ctx, e.root, worktree)
	if err != nil || !none.Found || none.Matched {
		t.Errorf("zonder overeenkomst = %+v, %v", none, err)
	}
}

func TestRoundCounterReadsTheHeaders(t *testing.T) {
	t.Parallel()

	result := RoundDiffResult{Output: "1:  abc1234 = 1:  abc1234 one\n" +
		"2:  abc1235 ! 2:  abc1236 two\n    @@ Metadata\n    ## b.txt ##\n     -1:  abc ! 2:  def not a header\n" +
		"3:  abc1237 < -:  ------- three\n" +
		"-:  ------- > 3:  abc1238 four\n"}
	result.count()

	if result.Same != 1 || result.Changed != 1 || result.Removed != 1 || result.Added != 1 || !result.Matched {
		t.Errorf("count = %+v", result)
	}
}

func TestRoundDiffAgainstAChosenRoundAndCompareTips(t *testing.T) {
	t.Parallel()

	e, worktree := localReviewRepo(t)
	service := NewLocalReviewService(e.workspace, nil)
	ctx := context.Background()
	runner := git.NewRunner()

	first, err := runner.ResolveCommit(ctx, worktree, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	reviewCommit(t, worktree, "c.txt", "nieuw\n", "commit c.txt")

	// De gekozen ronde is de eerste tip, tegenover de branch van nu.
	diff, err := service.RoundDiffAgainst(ctx, e.root, worktree, first)
	if err != nil || !diff.Found || diff.Source != RoundFromQueue || diff.Old != first || diff.Added != 1 || diff.Same != 1 {
		t.Fatalf("RoundDiffAgainst = %+v, %v", diff, err)
	}

	// Dezelfde tip is niets om te vergelijken.
	now := diff.New
	if same, err := service.RoundDiffAgainst(ctx, e.root, worktree, now); err != nil || same.Found {
		t.Errorf("dezelfde tip = %+v, %v", same, err)
	}
	// Geen hash is een fout, en een hash die niet bestaat ook.
	if _, err := service.CompareTips(ctx, e.root, "--output=x", now); err == nil {
		t.Error("een argument als tip hoort een fout te zijn")
	}
	if _, err := service.CompareTips(ctx, e.root, strings.Repeat("a", 40), now); err == nil {
		t.Error("een tip die niet bestaat hoort een fout te zijn")
	}

	both, err := service.CompareTips(ctx, e.root, first, now)
	if err != nil || both.Source != RoundFromTips || both.Added != 1 {
		t.Errorf("CompareTips = %+v, %v", both, err)
	}
}
