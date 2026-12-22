package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

// fakeLessons geeft vaste gebeurtenissen, de oudste eerst zoals de store.
type fakeLessons []settings.LessonEvent

func (f fakeLessons) List(context.Context, string) (services.LessonList, error) {
	return services.LessonsOf(f), nil
}

// dismissals onthoudt de afgezette meldingen.
type dismissals struct{ keys []string }

func (d *dismissals) SecretDismissals(string) ([]string, error) { return d.keys, nil }

func (d *dismissals) SetSecretDismissals(_ string, keys []string) error {
	d.keys = keys

	return nil
}

// fakeToken ziet eruit als een GitHub-token; opgebouwd, zodat de broncode er zelf geen bevat.
func fakeToken() string {
	return "ghp_" + strings.Repeat("a1B2", 9)
}

func argsFor(t *testing.T, worktree string) string {
	t.Helper()

	raw, err := json.Marshal(map[string]string{"worktree": worktree})
	if err != nil {
		t.Fatal(err)
	}

	return string(raw)
}

// agentWorktree maakt een worktree op branch agent/x en geeft zijn map en een functie die er git draait.
func agentWorktree(t *testing.T, r *repo) (string, func(args ...string)) {
	t.Helper()

	dir := filepath.Join(r.dir, ".claude", "worktrees", "x")
	r.git("worktree", "add", "--quiet", "-b", "agent/x", dir)

	return dir, func(args ...string) {
		t.Helper()

		if _, err := git.NewRunner().Run(context.Background(), dir, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
}

func put(t *testing.T, dir, name, content string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGetReviewCommentsGivesOnlyWhatWasSent(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	worktree, gitIn := agentWorktree(t, r)
	put(t, worktree, "x.txt", "een\ntwee\n")
	gitIn("add", "x.txt")
	gitIn("commit", "--quiet", "-m", "x")

	reviews := services.NewLocalReviewService(r.workspace, nil)
	r.tools = NewTools(r.app, Services{Reviews: reviews})
	root := r.app.State().Root
	ctx := context.Background()

	sent, err := reviews.Add(ctx, root, "agent/x", "x.txt", 1, 0, "new", "een", "Noem dit anders, token "+fakeToken())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reviews.Add(ctx, root, "agent/x", "x.txt", 2, 0, "new", "twee", "Nog een concept"); err != nil {
		t.Fatal(err)
	}

	read := func() reviewCommentsResult {
		t.Helper()

		var result reviewCommentsResult
		if err := json.Unmarshal([]byte(r.ok("get_review_comments", argsFor(t, worktree))), &result); err != nil {
			t.Fatal(err)
		}

		return result
	}

	if before := read(); before.Branch != "agent/x" || len(before.Comments) != 0 {
		t.Fatalf("vóór Send hoort er niets te zijn: %+v", before)
	}

	if _, err := reviews.Send(ctx, root, worktree, []string{sent.ID}); err != nil {
		t.Fatal(err)
	}

	after := read()
	if len(after.Comments) != 1 {
		t.Fatalf("alleen de verstuurde opmerking: %+v", after)
	}
	comment := after.Comments[0]
	if comment.ID != sent.ID || comment.Path != "x.txt" || comment.Line != 1 || comment.State != services.ThreadOpen {
		t.Errorf("comment = %+v", comment)
	}
	if strings.Contains(comment.Comment, fakeToken()) || !strings.Contains(comment.Comment, "Noem dit anders") {
		t.Errorf("de tekst hoort er te zijn, zonder het token: %q", comment.Comment)
	}

	// Een antwoord en een gewijzigde regel zijn daarna te zien.
	if _, err := reviews.Reply(ctx, worktree, "Claude Code", sent.ID, "Gedaan."); err != nil {
		t.Fatal(err)
	}
	put(t, worktree, "x.txt", "anders\ntwee\n")
	gitIn("commit", "--quiet", "-am", "anders")

	done := read().Comments[0]
	if done.State != services.ThreadAddressed || len(done.Replies) != 1 || done.Replies[0] != (commentReply{WrittenBy: "agent Claude Code", Text: "Gedaan."}) {
		t.Errorf("na antwoord en commit = %+v", done)
	}

	if text, failed := r.call("get_review_comments", argsFor(t, t.TempDir())); !failed {
		t.Errorf("een map buiten de repository lukte: %s", text)
	}
}

func TestGetLessons(t *testing.T) {
	t.Parallel()

	var events fakeLessons
	for i := range maxLessonsShown + 2 {
		events = append(events, settings.LessonEvent{ID: fmt.Sprint(i), Kind: services.LessonRepair, Branch: fmt.Sprintf("agent/%d", i), Note: "Doe het anders", Files: []string{"a.go"}})
	}
	last := &events[len(events)-1]
	last.Note = "Test overgeslagen, token " + fakeToken()
	for i := range maxLessonFilesShown + 3 {
		last.Files = append(last.Files, fmt.Sprintf("f%d.go", i))
	}

	r := newRepo(t)
	r.tools = NewTools(r.app, Services{Lessons: events})

	var result lessonsResult
	if err := json.Unmarshal([]byte(r.ok("get_lessons", `{}`)), &result); err != nil {
		t.Fatal(err)
	}

	if len(result.Lessons) != maxLessonsShown || result.Older != 2 {
		t.Fatalf("%d lessen, %d ouder", len(result.Lessons), result.Older)
	}
	newest := result.Lessons[0]
	if newest.Branch != fmt.Sprintf("agent/%d", maxLessonsShown+1) {
		t.Errorf("niet de nieuwste eerst: %s", newest.Branch)
	}
	if strings.Contains(newest.Note, fakeToken()) || !strings.Contains(newest.Note, "Test overgeslagen") {
		t.Errorf("note = %q", newest.Note)
	}
	if len(newest.Files) != maxLessonFilesShown || newest.MoreFiles != 4 {
		t.Errorf("%d bestanden, %d meer", len(newest.Files), newest.MoreFiles)
	}
	if len(result.Recurring) == 0 || result.Recurring[0].Label != "a.go" {
		t.Errorf("recurring = %+v", result.Recurring)
	}

	if NewTools(r.app, Services{}).Has("get_lessons") {
		t.Error("get_lessons zonder LessonService")
	}
}

func TestGetLessonsLeavesOutWhatSaysNothing(t *testing.T) {
	t.Parallel()

	line := settings.LessonFinding{Kind: "skipped-test", File: "a_test.go", Line: 3, Text: "t.Skip()"}
	events := fakeLessons{
		// Zoals de oude gebeurtenissen: alleen de soort en welke bestanden de branch raakte.
		{ID: "1", Kind: services.LessonSmell, Branch: "agent/old", Files: []string{"shared.go"}, Smells: []string{"suppressed"}},
		{ID: "2", Kind: services.LessonSmell, Branch: "agent/old2", Files: []string{"shared.go"}, Smells: []string{"suppressed"}},
		{ID: "3", Kind: services.LessonRejected, Branch: "agent/silent", Files: []string{"shared.go"}},
		{ID: "4", Kind: services.LessonSmell, Branch: "agent/new", Files: []string{"shared.go", "a_test.go"}, Smells: []string{"skipped-test"}, Found: []settings.LessonFinding{line}},
		{ID: "5", Kind: services.LessonScope, Branch: "agent/wide", Files: []string{"a", "b", "c", "d", "e", "f", "g"}},
	}
	r := newRepo(t)
	r.tools = NewTools(r.app, Services{Lessons: events})

	var result lessonsResult
	if err := json.Unmarshal([]byte(r.ok("get_lessons", `{}`)), &result); err != nil {
		t.Fatal(err)
	}

	if len(result.Lessons) != 2 || result.Unexplained != 3 {
		t.Fatalf("%d lessons and %d unexplained: %+v", len(result.Lessons), result.Unexplained, result.Lessons)
	}
	if scope := result.Lessons[0]; len(scope.Files) != 7 {
		t.Errorf("the files outside the request are the lesson: %+v", scope)
	}
	if smell := result.Lessons[1]; len(smell.Files) != 0 || len(smell.Found) != 1 || smell.Found[0] != line {
		t.Errorf("a smell gives the line, not the files of the branch: %+v", smell)
	}
	if len(result.Recurring) != 0 {
		t.Errorf("nothing was said twice, so nothing recurs: %+v", result.Recurring)
	}
}

func TestScanSecrets(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	store := &dismissals{}
	secrets := services.NewSecretService(r.workspace, store)
	r.tools = NewTools(r.app, Services{Secrets: secrets})

	scan := func(args string) secretsResult {
		t.Helper()

		text := r.ok("scan_secrets", args)
		if strings.Contains(text, fakeToken()) {
			t.Fatalf("de waarde staat in het antwoord: %s", text)
		}
		var result secretsResult
		if err := json.Unmarshal([]byte(text), &result); err != nil {
			t.Fatal(err)
		}

		return result
	}

	if clean := scan(`{}`); len(clean.Findings) != 0 {
		t.Fatalf("niets gestaged: %+v", clean)
	}

	r.write("conf.go", "package x\n\nvar token = \""+fakeToken()+"\"\n")
	r.git("add", "conf.go")

	staged := scan(`{}`)
	if len(staged.Findings) != 1 || staged.Findings[0].Path != "conf.go" || staged.Findings[0].Line != 3 || staged.Findings[0].Where != "staged" {
		t.Fatalf("staged = %+v", staged)
	}

	// Wat de gebruiker afzette, ontbreekt en wordt geteld.
	found, err := secrets.Scan(context.Background(), r.app.State().Root)
	if err != nil {
		t.Fatal(err)
	}
	store.keys = []string{found.Findings[0].Key}
	if dismissed := scan(`{}`); len(dismissed.Findings) != 0 || dismissed.Dismissed != 1 {
		t.Errorf("afgezet = %+v", dismissed)
	}
	r.git("reset", "--quiet")

	// In een worktree: wat gecommit is en wat gestaged is.
	worktree, gitIn := agentWorktree(t, r)
	put(t, worktree, "one.go", "package x\n\nvar a = \""+fakeToken()+"\"\n")
	gitIn("add", "one.go")
	gitIn("commit", "--quiet", "-m", "een")
	put(t, worktree, "two.go", "package x\n\nvar b = \""+fakeToken()+"\"\n")
	gitIn("add", "two.go")

	both := scan(argsFor(t, worktree))
	if len(both.Findings) != 2 || both.Findings[0].Path != "two.go" || both.Findings[0].Where != "staged" ||
		both.Findings[1].Path != "one.go" || both.Findings[1].Where != "committed" {
		t.Fatalf("worktree = %+v", both)
	}

	// Bekijkt de gebruiker een andere repository, dan vindt de agent zijn worktree toch.
	other := t.TempDir()
	if _, err := git.NewRunner().Run(context.Background(), other, "init", "--quiet", "--initial-branch=main"); err != nil {
		t.Fatal(err)
	}
	opened, err := services.NewRepositoryService(r.workspace, settings.NewStore(filepath.Join(t.TempDir(), "s.json")), nil).Open(context.Background(), other)
	if err != nil {
		t.Fatal(err)
	}
	r.app.mu.Lock()
	active := r.app.state.Root
	r.app.state.Root = opened.Root
	r.app.mu.Unlock()
	if elsewhere := scan(argsFor(t, worktree)); len(elsewhere.Findings) != 2 {
		t.Errorf("worktree with another repository in view = %+v", elsewhere)
	}
	r.app.mu.Lock()
	r.app.state.Root = active
	r.app.mu.Unlock()

	if text, failed := r.call("scan_secrets", argsFor(t, t.TempDir())); !failed {
		t.Errorf("een map die geen worktree is lukte: %s", text)
	}
	if NewTools(r.app, Services{}).Has("scan_secrets") {
		t.Error("scan_secrets zonder SecretService")
	}
}

// De assistent krijgt get_lessons en scan_secrets, maar niet de tool voor een agent in een worktree.
func TestSelfCheckToolsForTheAssistant(t *testing.T) {
	t.Parallel()

	offered := map[string]bool{}
	for _, item := range fullTools(t).ForAssistant() {
		offered[item.Name] = true
	}

	if !offered["get_lessons"] || !offered["scan_secrets"] || offered["get_review_comments"] {
		t.Errorf("get_lessons %v, scan_secrets %v, get_review_comments %v", offered["get_lessons"], offered["scan_secrets"], offered["get_review_comments"])
	}
}

func TestGetOutgoing(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	read := func() outgoingResult {
		t.Helper()

		text := r.ok("get_outgoing", `{}`)
		if strings.Contains(text, fakeToken()) {
			t.Fatalf("de waarde staat in het antwoord: %s", text)
		}
		var result outgoingResult
		if err := json.Unmarshal([]byte(text), &result); err != nil {
			t.Fatal(err)
		}

		return result
	}

	if none := read(); none.Upstream != "" || !strings.Contains(none.Note, "no upstream") {
		t.Fatalf("zonder upstream = %+v", none)
	}

	remote := t.TempDir()
	r.git("init", "--quiet", "--bare", remote)
	r.git("remote", "add", "origin", remote)
	r.git("push", "--quiet", "--set-upstream", "origin", "main")

	if empty := read(); empty.Upstream != "origin/main" || len(empty.Commits) != 0 || empty.Note != "" {
		t.Fatalf("niets te pushen = %+v", empty)
	}

	r.write("conf.go", "package x\n\nvar token = \""+fakeToken()+"\"\n")
	r.git("add", "conf.go")
	r.git("commit", "--quiet", "-m", "Met geheim")

	ahead := read()
	if len(ahead.Commits) != 1 || ahead.Commits[0].Subject != "Met geheim" || len(ahead.Files) != 1 || ahead.Files[0].Path != "conf.go" {
		t.Fatalf("een commit voor = %+v", ahead)
	}
	if len(ahead.Secrets.Findings) != 1 || ahead.Secrets.Findings[0].Path != "conf.go" || ahead.Secrets.Findings[0].Line != 3 {
		t.Errorf("secrets = %+v", ahead.Secrets)
	}

	// Achter op de upstream: de push gaat geweigerd worden.
	r.git("push", "--quiet", "origin", "main")
	r.git("reset", "--quiet", "--soft", "HEAD~1")
	if behind := read(); behind.Behind != 1 || !strings.Contains(behind.Note, "refused") {
		t.Errorf("achter = %+v", behind)
	}
}
