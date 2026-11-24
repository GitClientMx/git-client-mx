package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/askpass"
	"git-client-mx/internal/git"
)

// syncEnv is een geopende kloon (e) van een bare remote, plus een tweede kloon (other) om de
// remote vanuit "iemand anders" te veranderen.
type syncEnv struct {
	*env
	other    string
	notifier *fakeNotifier
	sync     *SyncService
	branches *BranchService
}

func newSyncEnv(t *testing.T) *syncEnv {
	t.Helper()

	e := newEnv(t)
	base := filepath.Dir(e.dir)
	bare := filepath.Join(base, "remote.git")
	other := filepath.Join(base, "other")
	if err := os.Remove(e.dir); err != nil {
		t.Fatal(err)
	}

	runIn(t, base, "init", "--quiet", "--bare", "--initial-branch=main", bare)
	runIn(t, base, "clone", "--quiet", bare, e.dir)
	e.commit("a.txt", "a\n")
	e.git("push", "--quiet", "--set-upstream", "origin", "main")
	runIn(t, base, "clone", "--quiet", bare, other)

	repo, err := e.repos.Open(context.Background(), e.dir)
	if err != nil {
		t.Fatal(err)
	}
	e.root = repo.Root

	notifier := &fakeNotifier{}
	workspace := e.repos.workspace

	return &syncEnv{env: e, other: other, notifier: notifier, sync: NewSyncService(workspace, notifier), branches: NewBranchService(workspace)}
}

// otherCommit maakt in de andere kloon een commit en pusht die.
func (s *syncEnv) otherCommit(file string) {
	s.t.Helper()

	if err := os.WriteFile(filepath.Join(s.other, file), []byte(file+"\n"), 0o600); err != nil {
		s.t.Fatal(err)
	}
	runIn(s.t, s.other, "add", file)
	runIn(s.t, s.other, "commit", "--quiet", "-m", "other "+file)
	runIn(s.t, s.other, "push", "--quiet")
}

func TestPullFastForwardAndUpToDate(t *testing.T) {
	t.Parallel()

	s := newSyncEnv(t)
	ctx := context.Background()
	s.otherCommit("b.txt")

	outcome, err := s.sync.Pull(ctx, s.root, PullAuto, false)
	if err != nil || outcome != PullFastForward {
		t.Fatalf("Pull() = %q, %v", outcome, err)
	}
	s.assertContent("b.txt", "b.txt\n")

	outcome, err = s.sync.Pull(ctx, s.root, PullAuto, false)
	if err != nil || outcome != PullUpToDate {
		t.Errorf("tweede Pull() = %q, %v", outcome, err)
	}
}

func TestPullDivergedNeedsStrategyThenRemembers(t *testing.T) {
	t.Parallel()

	s := newSyncEnv(t)
	ctx := context.Background()
	s.otherCommit("b.txt")
	s.commit("c.txt", "c\n")

	_, err := s.sync.Pull(ctx, s.root, PullAuto, false)
	assertCode(t, err, CodeNeedsStrategy)

	outcome, err := s.sync.Pull(ctx, s.root, PullRebase, true)
	if err != nil || outcome != PullRebased {
		t.Fatalf("Pull(rebase) = %q, %v", outcome, err)
	}
	if value, _ := s.repos.workspace.git.PullRebase(ctx, s.root); value != "true" {
		t.Errorf("pull.rebase = %q, want true", value)
	}

	// Daarna volgt Pull de config zonder te vragen.
	s.otherCommit("d.txt")
	s.commit("e.txt", "e\n")
	if outcome, err := s.sync.Pull(ctx, s.root, PullAuto, false); err != nil || outcome != PullRebased {
		t.Errorf("Pull() met config = %q, %v", outcome, err)
	}
}

func TestPullConflict(t *testing.T) {
	t.Parallel()

	s := newSyncEnv(t)
	ctx := context.Background()
	s.otherCommit("x.txt")
	s.commit("x.txt", "lokaal anders\n")

	_, err := s.sync.Pull(ctx, s.root, PullMerge, false)
	assertCode(t, err, CodeConflict)
}

func TestPushAndProgress(t *testing.T) {
	t.Parallel()

	s := newSyncEnv(t)
	ctx := context.Background()
	s.commit("c.txt", "c\n")

	if err := s.sync.Push(ctx, s.root); err != nil {
		t.Fatal(err)
	}

	// Een nieuwe branch zonder upstream gaat naar origin en krijgt daar een upstream.
	s.git("switch", "--quiet", "--create", "nieuw")
	if err := s.sync.Push(ctx, s.root); err != nil {
		t.Fatal(err)
	}
	if upstream, _, err := s.repos.workspace.git.Upstream(ctx, s.root); err != nil || upstream != "origin/nieuw" {
		t.Errorf("upstream = %q, %v", upstream, err)
	}

	for _, p := range s.notifier.progressEvents() {
		if p.Root != s.root || p.Operation != SyncPush {
			t.Errorf("voortgang = %+v", p)
		}
	}
}

func TestPushRejected(t *testing.T) {
	t.Parallel()

	s := newSyncEnv(t)
	s.otherCommit("b.txt")
	s.commit("c.txt", "c\n")

	assertCode(t, s.sync.Push(context.Background(), s.root), CodePushRejected)
}

func TestSyncIsOneAtATime(t *testing.T) {
	t.Parallel()

	s := newSyncEnv(t)

	release, err := s.sync.acquire(s.root)
	if err != nil {
		t.Fatal(err)
	}
	assertCode(t, s.sync.Fetch(context.Background(), s.root), CodeBusy)
	release()

	if err := s.sync.Fetch(context.Background(), s.root); err != nil {
		t.Errorf("Fetch() na vrijgeven = %v", err)
	}
}

func TestBranchServiceFlow(t *testing.T) {
	t.Parallel()

	s := newSyncEnv(t)
	ctx := context.Background()
	runIn(t, s.other, "switch", "--quiet", "--create", "feature/remote")
	s.otherCommitOn("feature/remote", "r.txt")
	if err := s.sync.Fetch(ctx, s.root); err != nil {
		t.Fatal(err)
	}

	list, err := s.branches.List(ctx, s.root)
	if err != nil {
		t.Fatal(err)
	}
	names := func(list BranchList) []string {
		var result []string
		for _, b := range list.Branches {
			result = append(result, b.Name)
		}

		return result
	}
	if got := names(list); !slices.Equal(got, []string{"main", "origin/feature/remote", "origin/main"}) {
		t.Errorf("branches = %v", got)
	}
	if !slices.Equal(list.Remotes, []string{"origin"}) {
		t.Errorf("remotes = %v", list.Remotes)
	}

	local, err := s.branches.CheckoutRemote(ctx, s.root, "origin/feature/remote")
	if err != nil || local != "feature/remote" {
		t.Fatalf("CheckoutRemote() = %q, %v", local, err)
	}

	if err := s.branches.Create(ctx, s.root, "werk", "main", false); err != nil {
		t.Fatal(err)
	}
	assertCode(t, s.branches.Create(ctx, s.root, "a..b", "", false), CodeInvalidBranch)
	assertCode(t, s.branches.Create(ctx, s.root, "x", "--orphan", false), CodeInvalidArgument)
	if err := s.branches.Rename(ctx, s.root, "werk", "werk2"); err != nil {
		t.Fatal(err)
	}
	assertCode(t, s.branches.Rename(ctx, s.root, "bestaat-niet", "y"), CodeInvalidArgument)

	if err := s.branches.Switch(ctx, s.root, "werk2"); err != nil {
		t.Fatal(err)
	}
	s.commit("w.txt", "w\n")
	if err := s.branches.Switch(ctx, s.root, "main"); err != nil {
		t.Fatal(err)
	}
	assertCode(t, s.branches.Delete(ctx, s.root, "werk2", false), CodeNotMerged)
	if err := s.branches.Delete(ctx, s.root, "werk2", true); err != nil {
		t.Errorf("Delete(force) = %v", err)
	}
}

func TestAskpassBroker(t *testing.T) {
	t.Parallel()

	notifier := &fakeNotifier{}
	broker := NewAskpassBroker(notifier)
	service := NewAskpassService(broker)

	done := make(chan string, 1)
	go func() {
		answer, ok := broker.Prompt(context.Background(), askpass.Request{Prompt: "Password: ", Secret: true})
		if !ok {
			answer = "<geannuleerd>"
		}
		done <- answer
	}()

	var request AskpassRequest
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if requests := notifier.askpass(); len(requests) == 1 {
			request = requests[0]

			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if request.ID == "" || !request.Secret || request.Prompt != "Password: " {
		t.Fatalf("verzoek = %+v", request)
	}

	assertCode(t, service.Answer("onbekend", "x", true), CodeInvalidArgument)
	if err := service.Answer(request.ID, "geheim", true); err != nil {
		t.Fatal(err)
	}
	if got := <-done; got != "geheim" {
		t.Errorf("antwoord = %q", got)
	}

	// Na afloop van de context zonder antwoord: geannuleerd.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, ok := broker.Prompt(ctx, askpass.Request{Prompt: "Username: "}); ok {
		t.Error("zonder antwoord hoort ok onwaar te zijn")
	}
}

func (s *syncEnv) otherCommitOn(branch, file string) {
	s.t.Helper()

	if err := os.WriteFile(filepath.Join(s.other, file), []byte(file+"\n"), 0o600); err != nil {
		s.t.Fatal(err)
	}
	runIn(s.t, s.other, "add", file)
	runIn(s.t, s.other, "commit", "--quiet", "-m", "other "+file)
	runIn(s.t, s.other, "push", "--quiet", "--set-upstream", "origin", branch)
}

func runIn(t *testing.T, dir string, args ...string) {
	t.Helper()

	if _, err := git.NewRunner().Run(context.Background(), dir, args...); err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
}

type fakeNotifier struct {
	mu     sync.Mutex
	events []any
}

func (f *fakeNotifier) Emit(_ string, data any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, data)
}

// count is het aantal events tot nu toe.
func (f *fakeNotifier) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.events)
}

// waitForMore wacht tot er meer dan seen events zijn, of tot max voorbij is.
func (f *fakeNotifier) waitForMore(seen int, max time.Duration) {
	deadline := time.Now().Add(max)
	for f.count() <= seen && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
}

func (f *fakeNotifier) progressEvents() []SyncProgress {
	f.mu.Lock()
	defer f.mu.Unlock()

	var result []SyncProgress
	for _, e := range f.events {
		if p, ok := e.(SyncProgress); ok {
			result = append(result, p)
		}
	}

	return result
}

func (f *fakeNotifier) askpass() []AskpassRequest {
	f.mu.Lock()
	defer f.mu.Unlock()

	var result []AskpassRequest
	for _, e := range f.events {
		if r, ok := e.(AskpassRequest); ok {
			result = append(result, r)
		}
	}

	return result
}

func TestFetchInBackground(t *testing.T) {
	t.Parallel()

	s := newSyncEnv(t)
	ctx := context.Background()
	s.otherCommit("b.txt")

	if result, err := s.sync.FetchInBackground(ctx, s.root); err != nil || !result.Fetched || len(result.Offline) != 0 {
		t.Fatalf("FetchInBackground = %+v, %v", result, err)
	}
	ahead, behind, err := s.repos.workspace.git.AheadBehind(ctx, s.root, "origin/main")
	if err != nil || ahead != 0 || behind != 1 {
		t.Errorf("after fetch: ahead %d, behind %d, %v", ahead, behind, err)
	}

	// Een server die niet antwoordt (hier: niets op poort 1) is offline, geen fout; de andere
	// remote wordt nog steeds opgehaald, zonder te vragen of te blijven hangen.
	s.git("remote", "add", "weg", "https://"+closedAddress(s.t)+"/bestaat-niet.git")
	s.otherCommit("c.txt")
	result, err := s.sync.FetchInBackground(ctx, s.root)
	if err != nil || !result.Fetched || !slices.Equal(result.Offline, []string{"weg"}) {
		t.Fatalf("FetchInBackground with a server that is off = %+v, %v; want fetched, weg offline", result, err)
	}
	if _, behind, _ := s.repos.workspace.git.AheadBehind(ctx, s.root, "origin/main"); behind != 2 {
		t.Errorf("after fetch with weg offline: behind %d, want 2", behind)
	}

	// Een remote met skipFetchAll doet niet mee, net als bij fetch --all.
	s.git("config", "remote.weg.skipFetchAll", "true")
	if result, err := s.sync.FetchInBackground(ctx, s.root); err != nil || len(result.Offline) != 0 {
		t.Errorf("FetchInBackground with weg skipped = %+v, %v", result, err)
	}
}

func TestFetchInBackgroundReportsOtherFailures(t *testing.T) {
	t.Parallel()

	s := newSyncEnv(t)

	// Wel een antwoord, maar geen repository: dat is een fout om te melden, niet offline.
	s.git("remote", "add", "kapot", filepath.Join(t.TempDir(), "bestaat-niet"))
	result, err := s.sync.FetchInBackground(context.Background(), s.root)
	assertCode(t, err, CodeRemoteNotFound)
	if !result.Fetched {
		t.Errorf("origin hoort toch opgehaald te zijn: %+v", result)
	}
}

func TestFetchInBackgroundWithoutRemotes(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")

	if result, err := NewSyncService(e.repos.workspace, &fakeNotifier{}).FetchInBackground(context.Background(), e.root); err != nil || result.Fetched || result.Offline == nil {
		t.Errorf("FetchInBackground without remotes = %+v, %v", result, err)
	}
}
