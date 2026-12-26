package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/agentcli"
	"git-client-mx/internal/events"
	"git-client-mx/internal/git"
	"git-client-mx/internal/textutil"
)

// worktreeEnv is een open repository met een WorktreeService erop, met een nep-prullenbak en een
// nep-terminal: een test opent nooit echt Claude Code.
type worktreeEnv struct {
	*env
	service  *WorktreeService
	statuses *AgentStatuses
	notifier *fakeNotifier
	trashed  []string
	launcher *fakeLauncher
	consoles *fakeConsoles
	// terminals is de TerminalService van service.
	terminals *TerminalService
}

func newWorktreeEnv(t *testing.T) *worktreeEnv {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "a\n")

	launcher := &fakeLauncher{running: map[int]chan struct{}{}}
	w := &worktreeEnv{env: e, notifier: &fakeNotifier{}, launcher: launcher, consoles: &fakeConsoles{launcher: launcher}}
	w.statuses = NewAgentStatuses(w.notifier)
	w.terminals = NewTerminalService(w.consoles.start, w.notifier)
	w.service = NewWorktreeService(e.workspace, w.trash, w.launcher, w.terminals, w.statuses)

	return w
}

func (w *worktreeEnv) trash(paths []string) error {
	for _, path := range paths {
		if err := os.RemoveAll(path); err != nil {
			return err
		}
	}
	w.trashed = append(w.trashed, paths...)

	return nil
}

// fakeStart is de starttijd van elke Claude Code van fakeLauncher.
var fakeStart = time.Date(2026, 11, 18, 10, 33, 5, 123456700, time.UTC)

// fakeLauncher is een nep-terminal. Elke "Claude Code" heeft pid 1001, 1002, ... en loopt tot de
// test hem stopt.
type fakeLauncher struct {
	mu       sync.Mutex
	launched []string
	// tasks zijn de opdrachten waarmee Launch Claude Code startte, in dezelfde volgorde.
	tasks []string
	// models zijn de modellen waarmee Launch Claude Code startte; leeg is de standaard.
	models  []string
	err     error
	running map[int]chan struct{}
	// desktop zijn de mappen die OpenDesktop in Claude Desktop opende.
	desktop []string
	// clis zijn de agents die Launch startte (agentcli).
	clis []string
	// stopped zijn de pids waarvoor Stop werd aangeroepen; stopErr is wat Stop dan teruggeeft.
	stopped []int
	stopErr error
}

func (f *fakeLauncher) Launch(dir string, start agentcli.Start) (LaunchedAgent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.launched = append(f.launched, dir)
	f.tasks = append(f.tasks, start.Task)
	f.models = append(f.models, start.Model)
	f.clis = append(f.clis, start.CLI)
	if f.err != nil {
		return LaunchedAgent{}, f.err
	}
	pid := 1000 + len(f.launched)
	done := make(chan struct{})
	f.running[pid] = done

	return LaunchedAgent{PID: pid, Started: fakeStart, Wait: func() { <-done }}, nil
}

func (f *fakeLauncher) Running(pid int, started time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	_, ok := f.running[pid]

	return ok && started.Equal(fakeStart)
}

func (f *fakeLauncher) Stop(pid int, started time.Time) error {
	f.mu.Lock()
	f.stopped = append(f.stopped, pid)
	if f.stopErr != nil {
		f.mu.Unlock()

		return f.stopErr
	}
	done, ok := f.running[pid]
	if ok && started.Equal(fakeStart) {
		delete(f.running, pid)
		close(done)
	}
	f.mu.Unlock()

	return nil
}

func (f *fakeLauncher) OpenDesktop(dir string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return f.err
	}
	f.desktop = append(f.desktop, dir)

	return nil
}

// stop laat de Claude Code met pid stoppen, alsof de gebruiker de terminal sloot.
func (f *fakeLauncher) stop(pid int) {
	f.mu.Lock()
	done := f.running[pid]
	delete(f.running, pid)
	f.mu.Unlock()

	close(done)
}

// lockOf geeft de lock van de worktree op path zoals git hem nu kent, buiten de service om.
func (w *worktreeEnv) lockOf(path string) (bool, string) {
	w.t.Helper()

	worktrees, err := w.workspace.git.Worktrees(context.Background(), w.root)
	if err != nil {
		w.t.Fatal(err)
	}
	for _, wt := range worktrees {
		if samePath(wt.Path, path) {
			return wt.Locked, wt.LockReason
		}
	}
	w.t.Fatalf("geen worktree %s", path)

	return false, ""
}

// create maakt een agent-worktree via de service en geeft het pad.
func (w *worktreeEnv) create(name string) string {
	w.t.Helper()

	path, err := w.service.Create(context.Background(), w.root, name, "")
	if err != nil {
		w.t.Fatalf("Create(%s): %v", name, err)
	}

	return path
}

// commitIn maakt een commit in de werkmap dir.
func (w *worktreeEnv) commitIn(dir, file, content string) {
	w.t.Helper()

	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
		w.t.Fatal(err)
	}
	runIn(w.t, dir, "add", "--", file)
	runIn(w.t, dir, "commit", "--quiet", "-m", "commit "+file)
}

func (w *worktreeEnv) list() WorktreeList {
	w.t.Helper()

	list, err := w.service.List(context.Background(), w.root)
	if err != nil {
		w.t.Fatal(err)
	}

	return list
}

func findWorktree(t *testing.T, list WorktreeList, name string) WorktreeInfo {
	t.Helper()

	for _, info := range list.Worktrees {
		if info.Name == name {
			return info
		}
	}
	t.Fatalf("geen worktree %s in %+v", name, list.Worktrees)

	return WorktreeInfo{}
}

func TestCreateMakesAnAgentWorktree(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	path := w.create("one")

	if !samePath(path, filepath.Join(w.root, ".claude", "worktrees", "one")) {
		t.Errorf("pad = %s", path)
	}

	list := w.list()
	one := findWorktree(t, list, "one")
	if one.Branch != "agent/one" || !one.Agent || one.Main || one.Current || one.Ahead != 0 || one.Behind != 0 {
		t.Errorf("one = %+v", one)
	}
	if main := list.Worktrees[0]; !main.Main || !main.Current || main.Agent || list.Base != "main" {
		t.Errorf("hoofdwerkmap = %+v, basis %q", main, list.Base)
	}

	// De nieuwe map staat niet als niet-gevolgd in de hoofdwerkmap.
	status, err := w.changes.Status(context.Background(), w.root)
	if err != nil || len(status.Files) != 0 {
		t.Errorf("status van de hoofdwerkmap = %+v, %v", status.Files, err)
	}
}

func TestCreateInANewRepositoryMakesAnEmptyFirstCommit(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	launcher := &fakeLauncher{running: map[int]chan struct{}{}}
	consoles := &fakeConsoles{launcher: launcher}
	notifier := &fakeNotifier{}
	w := &worktreeEnv{env: e, notifier: notifier, launcher: launcher, consoles: consoles}
	w.statuses = NewAgentStatuses(notifier)
	w.terminals = NewTerminalService(consoles.start, notifier)
	w.service = NewWorktreeService(e.workspace, w.trash, launcher, w.terminals, w.statuses)

	// Een bestand dat nog niet gecommit is, zoals na het maken van een repository in de app.
	if err := os.WriteFile(filepath.Join(w.root, "README.md"), []byte("# nieuw\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.git("add", "--", "README.md")

	path := w.create("one")

	if _, err := os.Stat(filepath.Join(path, "README.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("de agent ziet een ongecommit bestand: %v", err)
	}
	output := func(args ...string) string {
		t.Helper()

		out, err := git.NewRunner().Read(context.Background(), w.dir, args...)
		if err != nil {
			t.Fatal(err)
		}

		return strings.TrimSpace(string(out))
	}

	if got := output("log", "--format=%s", "main"); got != "Initial commit" {
		t.Errorf("log van main = %q", got)
	}
	if output("rev-parse", "main") != output("rev-parse", "agent/one") {
		t.Error("agent/one begint niet op main")
	}

	// De gestagede README staat nog gestaged, en niet in de commit.
	if got := output("status", "--short", "--", "README.md"); !strings.HasPrefix(got, "A  README.md") {
		t.Errorf("status = %q", got)
	}
	if got := output("ls-tree", "-r", "--name-only", "main"); got != "" {
		t.Errorf("de eerste commit bevat bestanden: %q", got)
	}
}

func TestListExcludesTheAgentFolderOfClaudeCode(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()

	// Zoals Claude Code het doet: met git zelf, niet via Create.
	w.git("worktree", "add", "--quiet", "-b", "worktree-agent-x", filepath.Join(w.root, ".claude", "worktrees", "agent-x"))

	status, err := w.changes.Status(ctx, w.root)
	if err != nil || len(status.Files) != 1 {
		t.Fatalf("status voor List = %+v, %v", status.Files, err)
	}

	if got := findWorktree(t, w.list(), "agent-x"); !got.Agent {
		t.Errorf("agent-x = %+v, want een agent", got)
	}

	status, err = w.changes.Status(ctx, w.root)
	if err != nil || len(status.Files) != 0 {
		t.Errorf("status na List = %+v, %v", status.Files, err)
	}
}

func TestCreateValidatesNameAndBase(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()

	for _, name := range []string{"", "../x", "a b", "-x", "a/b", "é", "NUL", "con", "Com1", "lpt9"} {
		_, err := w.service.Create(ctx, w.root, name, "")
		assertCode(t, err, CodeInvalidWorktreeName)
	}

	w.create("one")
	_, err := w.service.Create(ctx, w.root, "one", "")
	assertCode(t, err, CodeWorktreeExists)

	_, err = w.service.Create(ctx, w.root, "two", "bestaat-niet")
	assertCode(t, err, CodeInvalidArgument)

	// Op een andere lokale branch.
	w.git("branch", "feature")
	if _, err := w.service.Create(ctx, w.root, "two", "feature"); err != nil {
		t.Errorf("Create op feature: %v", err)
	}
}

func TestListComparesWorktreesWithTheBase(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	one := w.create("one")

	// main en one veranderen a.txt allebei: conflict bij mergen.
	w.commit("a.txt", "main\n")
	w.commitIn(one, "a.txt", "one\n")
	w.commitIn(one, "b.txt", "b\n")

	// two begint na de commit op main en verandert a.txt anders dan one: geen conflict met main,
	// wel met one.
	two := w.create("two")
	w.commitIn(two, "a.txt", "two\n")
	if err := os.WriteFile(filepath.Join(two, "nieuw.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	list := w.list()
	if len(list.Worktrees) != 3 {
		t.Fatalf("Worktrees = %+v", list.Worktrees)
	}

	gotOne := findWorktree(t, list, "one")
	if gotOne.Ahead != 2 || gotOne.Behind != 1 || !reflect.DeepEqual(gotOne.Conflicts, []string{"a.txt"}) || gotOne.Subject != "commit b.txt" {
		t.Errorf("one = %+v", gotOne)
	}
	if len(gotOne.Overlaps) != 1 || gotOne.Overlaps[0].Name != "two" || !reflect.DeepEqual(gotOne.Overlaps[0].Files, []string{"a.txt"}) {
		t.Errorf("overlap van one = %+v", gotOne.Overlaps)
	}

	gotTwo := findWorktree(t, list, "two")
	if gotTwo.Ahead != 1 || gotTwo.Behind != 0 || len(gotTwo.Conflicts) != 0 || gotTwo.Changed != 1 {
		t.Errorf("two = %+v", gotTwo)
	}
	if len(gotTwo.Overlaps) != 1 || gotTwo.Overlaps[0].Name != "one" {
		t.Errorf("overlap van two = %+v", gotTwo.Overlaps)
	}
	if gotTwo.LastActivity.Before(gotTwo.CommitTime) {
		t.Errorf("LastActivity %v ligt voor de commit %v", gotTwo.LastActivity, gotTwo.CommitTime)
	}

	// De uitkomst van merge-tree wordt onthouden.
	if len(w.service.conflicts) != 2 {
		t.Errorf("onthouden conflicten = %d, want 2", len(w.service.conflicts))
	}
}

func TestOverlapsOnlyCountFilesBothAgentsChanged(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	one := w.create("one")

	w.commit("a.txt", "main\n")
	w.commitIn(one, "a.txt", "one\n")

	// three begint na de commit op main en verandert alleen een eigen bestand. Samen met one zou
	// a.txt conflicteren, maar dat komt door main: dat staat al bij de conflicten van one.
	three := w.create("three")
	w.commitIn(three, "c.txt", "c\n")

	list := w.list()
	if got := findWorktree(t, list, "three"); len(got.Overlaps) != 0 || len(got.Conflicts) != 0 {
		t.Errorf("three = %+v", got)
	}
	if got := findWorktree(t, list, "one"); len(got.Overlaps) != 0 || !reflect.DeepEqual(got.Conflicts, []string{"a.txt"}) {
		t.Errorf("one = %+v", got)
	}
}

func TestWorktreeFilesAndDiff(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	w.commit("c.txt", "main\n")
	w.commitIn(one, "a.txt", "one\n")
	w.commitIn(one, "b.txt", "b\n")

	files, err := w.service.Files(ctx, w.root, one)
	want := []CommitFile{{Path: "a.txt", Change: "modified"}, {Path: "b.txt", Change: "added", Lines: &LineCount{Added: 1}}}
	if err != nil || len(files) != 2 || files[0].Lines == nil || files[0].Lines.Added != 1 {
		t.Fatalf("Files = %+v, %v", files, err)
	}
	// De regels van a.txt hangen af van wat er op main stond; de rest ligt vast.
	files[0].Lines = nil
	if !reflect.DeepEqual(files, want) {
		t.Errorf("Files = %+v", files)
	}

	diff, err := w.service.Diff(ctx, w.root, one, "a.txt", "", false)
	if err != nil || len(diff.Hunks) != 1 {
		t.Fatalf("Diff = %+v, %v", diff, err)
	}

	_, err = w.service.Diff(ctx, w.root, one, "../buiten.txt", "", false)
	assertCode(t, err, CodeInvalidArgument)
}

func TestWorktreeUncommittedFilesAndDiff(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	w.commitIn(one, "b.txt", "b\n")

	if files, err := w.service.Uncommitted(ctx, w.root, one); err != nil || files == nil || len(files) != 0 {
		t.Fatalf("Uncommitted zonder wijzigingen = %+v, %v", files, err)
	}

	w.writeIn(one, "b.txt", "b\nc\n")
	w.writeIn(one, "nieuw.txt", "een\ntwee")

	files, err := w.service.Uncommitted(ctx, w.root, one)
	want := []CommitFile{
		{Path: "b.txt", Change: "modified", Lines: &LineCount{Added: 1}},
		{Path: "nieuw.txt", Change: "added", Lines: &LineCount{Added: 2}},
	}
	if err != nil || !reflect.DeepEqual(files, want) {
		t.Fatalf("Uncommitted = %+v, %v", files, err)
	}
	for _, file := range files {
		if diff, err := w.service.UncommittedDiff(ctx, w.root, one, file.Path, "", false); err != nil || len(diff.Hunks) != 1 {
			t.Errorf("UncommittedDiff(%s) = %+v, %v", file.Path, diff, err)
		}
	}

	_, err = w.service.UncommittedDiff(ctx, w.root, one, "../buiten.txt", "", false)
	assertCode(t, err, CodeInvalidArgument)
}

func TestWorktreeServiceRefusesUnknownPaths(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()

	for _, path := range []string{"", "relatief", filepath.Join(t.TempDir(), "elders")} {
		_, err := w.service.Files(ctx, w.root, path)
		assertCode(t, err, CodeInvalidArgument)
		assertCode(t, w.service.StartAgent(ctx, w.root, path), CodeInvalidArgument)
		assertCode(t, w.service.OpenInClaudeDesktop(ctx, w.root, path), CodeInvalidArgument)
		assertCode(t, w.service.Remove(ctx, w.root, path, WorktreeRemoval{Force: true}), CodeInvalidArgument)
	}
	if len(w.launcher.launched) != 0 || len(w.trashed) != 0 {
		t.Errorf("gestart %v, prullenbak %v", w.launcher.launched, w.trashed)
	}

	// De hoofdwerkmap, en een worktree die open is, blijven staan.
	assertCode(t, w.service.Remove(ctx, w.root, w.root, WorktreeRemoval{Force: true}), CodeInvalidArgument)

	one := w.create("one")
	if _, err := w.repos.Open(ctx, one); err != nil {
		t.Fatal(err)
	}
	assertCode(t, w.service.Remove(ctx, w.root, one, WorktreeRemoval{Force: true}), CodeInvalidArgument)

	_, err := w.service.List(ctx, filepath.Join(t.TempDir(), "niet-open"))
	assertCode(t, err, CodeNotOpen)
}

func TestRemoveWorktree(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	w.commitIn(one, "b.txt", "b\n")

	// Een agent die draait.
	w.git("worktree", "lock", "--reason", "claude agent", one)
	assertCode(t, w.service.Remove(ctx, w.root, one, WorktreeRemoval{Force: true}), CodeWorktreeLocked)
	w.git("worktree", "unlock", one)

	// Wijzigingen die niet gecommit zijn: alleen met Force, en dan naar de prullenbak.
	if err := os.WriteFile(filepath.Join(one, "nog-niet-gecommit.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	assertCode(t, w.service.Remove(ctx, w.root, one, WorktreeRemoval{}), CodeWorktreeDirty)

	w.statuses.set(one, AgentDone, "klaar")
	if err := w.service.Remove(ctx, w.root, one, WorktreeRemoval{Force: true, ForceBranch: true, DeleteBranch: true}); err != nil {
		t.Fatal(err)
	}
	if len(w.trashed) != 1 || !samePath(w.trashed[0], one) {
		t.Errorf("prullenbak = %v", w.trashed)
	}
	if list := w.list(); len(list.Worktrees) != 1 {
		t.Errorf("Worktrees na Remove = %+v", list.Worktrees)
	}
	if _, ok := w.statuses.get(one); ok {
		t.Error("de melding van de agent hoort weg te zijn")
	}

	// De branch is weg, en terug te halen.
	branches, err := w.branches.List(ctx, w.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range branches.Branches {
		if b.Name == "agent/one" {
			t.Error("de branch agent/one bestaat nog")
		}
	}
	undo, err := w.undo.List(ctx, w.root)
	if err != nil || len(undo) == 0 || undo[0].Kind != UndoDeleteBranch {
		t.Errorf("ongedaan maken = %+v, %v", undo, err)
	}
}

func TestRemoveWorktreeWithIgnoredFilesGoesToTheTrash(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")

	if err := os.WriteFile(filepath.Join(w.root, ".gitignore"), []byte(".env\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.git("add", ".gitignore")
	w.git("commit", "-q", "-m", "ignore")
	w.git("-C", one, "merge", "-q", "main")

	// Schoon voor git, maar met een genegeerd bestand: zonder prullenbak zou het verloren gaan.
	if err := os.WriteFile(filepath.Join(one, ".env"), []byte("SECRET=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := w.service.Remove(ctx, w.root, one, WorktreeRemoval{}); err != nil {
		t.Fatal(err)
	}
	if len(w.trashed) != 1 || !samePath(w.trashed[0], one) {
		t.Errorf("prullenbak = %v", w.trashed)
	}
	if list := w.list(); len(list.Worktrees) != 1 {
		t.Errorf("Worktrees na Remove = %+v", list.Worktrees)
	}
}

func TestRemoveCleanWorktreeKeepsAnUnmergedBranch(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	w.commitIn(one, "b.txt", "b\n")

	// Schoon: git haalt hem weg, zonder prullenbak. De branch met een eigen commit blijft zonder Force.
	err := w.service.Remove(ctx, w.root, one, WorktreeRemoval{DeleteBranch: true})
	assertCode(t, err, CodeNotMerged)
	if len(w.trashed) != 0 {
		t.Errorf("prullenbak = %v", w.trashed)
	}
	if _, err := os.Stat(one); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("de map bestaat nog: %v", err)
	}
}

func TestPruneWorktree(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")

	if err := os.RemoveAll(one); err != nil {
		t.Fatal(err)
	}
	if got := findWorktree(t, w.list(), "one"); !got.Prunable {
		t.Errorf("one = %+v, want prunable", got)
	}

	if err := w.service.Prune(ctx, w.root); err != nil {
		t.Fatal(err)
	}
	if list := w.list(); len(list.Worktrees) != 1 {
		t.Errorf("Worktrees na Prune = %+v", list.Worktrees)
	}
}

func TestStartAgent(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")

	if err := w.service.StartAgent(ctx, w.root, one); err != nil {
		t.Fatal(err)
	}
	if len(w.launcher.launched) != 1 || !samePath(w.launcher.launched[0], one) {
		t.Errorf("gestart in %v", w.launcher.launched)
	}
	w.launcher.stop(1001)

	two := w.create("two")
	w.launcher.err = fmt.Errorf("claude: %w", exec.ErrNotFound)
	assertCode(t, w.service.StartAgent(ctx, w.root, two), CodeClaudeNotFound)
	if locked, _ := w.lockOf(two); locked {
		t.Error("een Claude Code die niet startte, hoort geen lock te geven")
	}

	// Zonder terminal, zoals in de servermodus.
	server := NewWorktreeService(w.workspace, w.trash, nil, nil, w.statuses)
	assertCode(t, server.StartAgent(ctx, w.root, two), CodeUnsupported)
}

func TestStartAgentLocksTheWorktreeWhileClaudeRuns(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")

	if err := w.service.StartAgent(ctx, w.root, one); err != nil {
		t.Fatal(err)
	}
	got := findWorktree(t, w.list(), "one")
	if !got.Locked || got.LockReason != "Claude Code, started by Git Client MX (pid 1001, 2026-11-18T10:33:05.1234567Z)" {
		t.Errorf("na StartAgent: Locked %v, LockReason %q", got.Locked, got.LockReason)
	}

	// Zolang hij loopt: niet weghalen, en geen tweede Claude Code ernaast.
	assertCode(t, w.service.Remove(ctx, w.root, one, WorktreeRemoval{Force: true}), CodeWorktreeLocked)
	assertCode(t, w.service.StartAgent(ctx, w.root, one), CodeWorktreeLocked)
	if len(w.launcher.launched) != 1 {
		t.Errorf("gestart in %v", w.launcher.launched)
	}

	// De gebruiker sluit de terminal: de lock gaat weg zonder dat iemand List aanroept.
	w.launcher.stop(1001)
	deadline := time.Now().Add(10 * time.Second)
	for locked, _ := w.lockOf(one); locked; locked, _ = w.lockOf(one) {
		if time.Now().After(deadline) {
			t.Fatal("de lock is er nog nadat Claude Code stopte")
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Een event bij de lock en een bij het weghalen, zodat de cockpit ververst. Het tweede komt
	// net na de unlock (unlockWhenDone): wacht erop, anders hangt het af van hoe druk de machine is.
	w.notifier.waitForMore(1, 10*time.Second)
	w.notifier.mu.Lock()
	seen := slices.Clone(w.notifier.events)
	w.notifier.mu.Unlock()
	if len(seen) != 2 || seen[0] != events.WorktreePath(one) || seen[1] != events.WorktreePath(one) {
		t.Errorf("events = %v", seen)
	}

	if err := w.service.Remove(ctx, w.root, one, WorktreeRemoval{}); err != nil {
		t.Errorf("Remove na afloop: %v", err)
	}
}

func TestRemoveWithUnlockStopsTheAgentFirst(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	running, foreign, stubborn := w.create("running"), w.create("foreign"), w.create("stubborn")

	// Een Claude Code van de app die nog loopt, zoals een routine waarvan de terminal openbleef.
	if err := w.service.StartAgent(ctx, w.root, running); err != nil {
		t.Fatal(err)
	}
	if err := w.service.Remove(ctx, w.root, running, WorktreeRemoval{Unlock: true}); err != nil {
		t.Fatalf("Remove met Unlock: %v", err)
	}
	if !slices.Equal(w.launcher.stopped, []int{1001}) {
		t.Errorf("gestopt: %v, want [1001]", w.launcher.stopped)
	}
	if w.launcher.Running(1001, fakeStart) {
		t.Error("de Claude Code van running loopt nog")
	}

	// Een lock van iemand anders: geen proces om te stoppen, wel weg op verzoek.
	runIn(t, w.root, "worktree", "lock", "--reason", "claude agent foreign (pid 4242)", foreign)
	if err := w.service.Remove(ctx, w.root, foreign, WorktreeRemoval{Unlock: true}); err != nil {
		t.Fatalf("Remove met Unlock van een vreemde lock: %v", err)
	}
	if len(w.launcher.stopped) != 1 {
		t.Errorf("gestopt: %v; een vreemde lock heeft geen proces van de app", w.launcher.stopped)
	}

	// Lukt stoppen niet, dan blijven lock en worktree staan.
	w.launcher.running[77] = make(chan struct{})
	runIn(t, w.root, "worktree", "lock", "--reason", agentLockReason(LaunchedAgent{PID: 77, Started: fakeStart}), stubborn)
	w.launcher.stopErr = errors.New("access denied")
	if err := w.service.Remove(ctx, w.root, stubborn, WorktreeRemoval{Unlock: true}); err == nil {
		t.Fatal("Remove hoort te falen als de agent niet stopt")
	}
	if locked, _ := w.lockOf(stubborn); !locked {
		t.Error("de lock van stubborn hoort te blijven")
	}

	list := w.list()
	if len(list.Worktrees) != 2 {
		t.Errorf("Worktrees = %+v, want de hoofdmap en stubborn", list.Worktrees)
	}
}

func TestOpenInClaudeDesktop(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one, two := w.create("one"), w.create("two")

	if err := w.service.OpenInClaudeDesktop(ctx, w.root, one); err != nil {
		t.Fatal(err)
	}
	if len(w.launcher.desktop) != 1 || !samePath(w.launcher.desktop[0], one) {
		t.Errorf("geopend in %v", w.launcher.desktop)
	}
	// De sessie is geen proces van de app: geen lock, dus ook geen lock die blijft hangen.
	if locked, _ := w.lockOf(one); locked {
		t.Error("een sessie in Claude Desktop hoort geen lock te geven")
	}

	// Waar al een Claude Code van de app loopt, komt er geen tweede agent bij.
	if err := w.service.StartAgent(ctx, w.root, two); err != nil {
		t.Fatal(err)
	}
	assertCode(t, w.service.OpenInClaudeDesktop(ctx, w.root, two), CodeWorktreeLocked)
	w.launcher.stop(1001)

	w.launcher.err = fmt.Errorf("claude:// links: %w", exec.ErrNotFound)
	assertCode(t, w.service.OpenInClaudeDesktop(ctx, w.root, one), CodeClaudeDesktopNotFound)
	w.launcher.err = fmt.Errorf("Claude Desktop: %w", errors.ErrUnsupported)
	assertCode(t, w.service.OpenInClaudeDesktop(ctx, w.root, one), CodeUnsupported)
	if len(w.launcher.desktop) != 1 {
		t.Errorf("geopend in %v", w.launcher.desktop)
	}

	// Zonder desktop, zoals in de servermodus.
	server := NewWorktreeService(w.workspace, w.trash, nil, nil, w.statuses)
	assertCode(t, server.OpenInClaudeDesktop(ctx, w.root, one), CodeUnsupported)
}

func TestListReleasesTheLockOfAClaudeThatStopped(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	gone, alive, own := w.create("gone"), w.create("alive"), w.create("own")

	// Zoals na een herstart van de app: een lock van een Claude Code die intussen stopte, een van
	// een die nog loopt, en een van Claude Code zelf, die de app niet aanraakt.
	w.launcher.running[77] = make(chan struct{})
	runIn(t, w.root, "worktree", "lock", "--reason", agentLockReason(LaunchedAgent{PID: 4242, Started: fakeStart}), gone)
	runIn(t, w.root, "worktree", "lock", "--reason", agentLockReason(LaunchedAgent{PID: 77, Started: fakeStart}), alive)
	runIn(t, w.root, "worktree", "lock", "--reason", "claude agent own (pid 4242)", own)

	// Zonder terminal, zoals in de servermodus, kan de app niet kijken: alles blijft staan.
	server := NewWorktreeService(w.workspace, w.trash, nil, nil, w.statuses)
	if _, err := server.List(context.Background(), w.root); err != nil {
		t.Fatal(err)
	}
	if locked, _ := w.lockOf(gone); !locked {
		t.Error("zonder terminal hoort de lock te blijven")
	}

	list := w.list()
	for name, want := range map[string]bool{"gone": false, "alive": true, "own": true} {
		if got := findWorktree(t, list, name); got.Locked != want {
			t.Errorf("%s: Locked = %v, want %v", name, got.Locked, want)
		}
	}
	if locked, _ := w.lockOf(gone); locked {
		t.Error("git heeft de lock van gone nog")
	}
	if _, reason := w.lockOf(alive); !strings.Contains(reason, "pid 77,") {
		t.Errorf("alive: %q", reason)
	}
	if _, reason := w.lockOf(own); reason != "claude agent own (pid 4242)" {
		t.Errorf("own: %q", reason)
	}
}

func TestListShowsTheStatusOfAnAgent(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	one := w.create("one")

	w.statuses.set(one, AgentWaiting, "Wacht op goedkeuring van het plan")

	got := findWorktree(t, w.list(), "one")
	if got.Status == nil || got.Status.State != AgentWaiting || got.Status.Message != "Wacht op goedkeuring van het plan" {
		t.Errorf("Status = %+v", got.Status)
	}
	if len(w.notifier.events) != 1 || w.notifier.events[0] != events.WorktreePath(one) {
		t.Errorf("events = %v", w.notifier.events)
	}
}

func TestAgentReporter(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	reporter := NewAgentReporter(w.workspace, w.statuses)

	// Een map binnen de worktree telt als de worktree; die in .claude/worktrees ligt ook in de
	// hoofdwerkmap, maar de diepste wint.
	if err := os.MkdirAll(filepath.Join(one, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := reporter.Report(ctx, filepath.Join(one, "src"), AgentWorking, "  Tests schrijven  ")
	if err != nil || !samePath(got, one) {
		t.Fatalf("Report = %q, %v", got, err)
	}
	if status, ok := w.statuses.get(one); !ok || status.State != AgentWorking || status.Message != "Tests schrijven" {
		t.Errorf("status = %+v, %v", status, ok)
	}

	if got, err := reporter.Report(ctx, w.root, AgentDone, ""); err != nil || !samePath(got, w.root) {
		t.Errorf("Report voor de hoofdwerkmap = %q, %v", got, err)
	}

	for _, path := range []string{"", "relatief", t.TempDir()} {
		_, err := reporter.Report(ctx, path, AgentWorking, "x")
		assertCode(t, err, CodeInvalidArgument)
	}
	_, err = reporter.Report(ctx, one, "slapen", "x")
	assertCode(t, err, CodeInvalidArgument)

	// Een repository die niet meer open is, telt niet.
	w.repos.Close(w.root)
	_, err = reporter.Report(ctx, one, AgentWorking, "x")
	assertCode(t, err, CodeInvalidArgument)
}

func TestPathHelpers(t *testing.T) {
	t.Parallel()

	base := filepath.Join(t.TempDir(), "repo")

	cases := []struct {
		path, dir string
		want      bool
	}{
		{filepath.Join(base, ".claude", "worktrees", "a"), filepath.Join(base, ".claude", "worktrees"), true},
		{filepath.Join(base, ".claude", "worktrees"), filepath.Join(base, ".claude", "worktrees"), true},
		{filepath.Join(base, ".claude", "worktrees-x"), filepath.Join(base, ".claude", "worktrees"), false},
		{filepath.Join(base, "..", "elders"), base, false},
	}
	for _, c := range cases {
		if got := insidePath(c.path, c.dir); got != c.want {
			t.Errorf("insidePath(%s, %s) = %v", c.path, c.dir, got)
		}
	}

	if !samePath(base, base+string(filepath.Separator)) {
		t.Error("een afsluitend scheidingsteken maakt geen ander pad")
	}
}

func TestValidAgentStatus(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("é", MaxAgentMessage+1)
	cases := []struct {
		state   AgentState
		message string
		ok      bool
	}{
		{AgentWorking, "Bezig met de tests", true},
		{AgentDone, "", true},
		{"sleeping", "x", false},
		{AgentBlocked, "twee\nregels", false},
		{AgentBlocked, "escape \x1b[31m", false},
		{AgentWorking, long, false},
	}
	for _, c := range cases {
		if err := validAgentStatus(c.state, c.message); (err == nil) != c.ok {
			t.Errorf("validAgentStatus(%q, %q) = %v", c.state, textutil.Clip(c.message, 20), err)
		}
	}
}

func TestInsideRealPathRejectsEscapingFolder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	outside := t.TempDir()

	// Bestaat de map nog niet, dan is er niets aan de hand.
	if err := insideRealPath(root, filepath.Join(root, "nieuw")); err != nil {
		t.Errorf("ontbrekende map: %v", err)
	}

	inner := filepath.Join(root, "inner")
	if err := os.Mkdir(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := insideRealPath(root, inner); err != nil {
		t.Errorf("gewone map: %v", err)
	}

	link := filepath.Join(root, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks niet beschikbaar: %v", err)
	}
	assertCode(t, insideRealPath(root, link), CodeInvalidArgument)
}
