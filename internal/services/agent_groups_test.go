package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

// createAttempts maakt via CreateAgents n pogingen van name, met task, en geeft de paden.
func (w *worktreeEnv) createAttempts(name string, n int, task string) []string {
	w.t.Helper()

	paths, err := w.service.CreateAgents(context.Background(), w.root, NewAgents{Name: name, Attempts: n, Task: task})
	if err != nil {
		w.t.Fatalf("CreateAgents(%s, %d): %v", name, n, err)
	}

	return paths
}

// branchNames zijn de lokale branches van de repository.
func (w *worktreeEnv) branchNames() []string {
	w.t.Helper()

	list, err := w.branches.List(context.Background(), w.root)
	if err != nil {
		w.t.Fatal(err)
	}
	var names []string
	for _, b := range list.Branches {
		if !b.Remote {
			names = append(names, b.Name)
		}
	}

	return names
}

func TestCreateAgentsMakesOneWorktreePerAttempt(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	paths := w.createAttempts("fix", 3, "  Fix the parser\r\nand add a test  ")

	if len(paths) != 3 {
		t.Fatalf("paden = %v", paths)
	}
	for i, path := range paths {
		want := filepath.Join(w.root, ".claude", "worktrees", "fix-"+string(rune('1'+i)))
		if !samePath(path, want) {
			t.Errorf("poging %d staat in %s, verwacht %s", i+1, path, want)
		}
	}
	for _, branch := range []string{"agent/fix-1", "agent/fix-2", "agent/fix-3"} {
		if !slices.Contains(w.branchNames(), branch) {
			t.Errorf("branch %s ontbreekt in %v", branch, w.branchNames())
		}
	}

	list := w.list()
	if len(list.Groups) != 1 {
		t.Fatalf("groepen = %+v", list.Groups)
	}
	group := list.Groups[0]
	if group.Name != "fix" || group.Task != "Fix the parser\nand add a test" || group.Attempts != 3 || len(group.Paths) != 3 || group.Created.IsZero() {
		t.Errorf("groep = %+v", group)
	}
	for i, name := range []string{"fix-1", "fix-2", "fix-3"} {
		info := findWorktree(t, list, name)
		if info.Group != "fix" || info.Attempt != i+1 || !samePath(group.Paths[i], info.Path) {
			t.Errorf("%s: groep %q, poging %d", name, info.Group, info.Attempt)
		}
	}
	if main := list.Worktrees[0]; main.Group != "" {
		t.Errorf("de hoofdwerkmap hoort bij geen groep: %+v", main)
	}
}

func TestCreateAgentsWithOneAttemptIsAnOrdinaryAgent(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	paths := w.createAttempts("solo", 1, "Do one thing well")

	if len(paths) != 1 || filepath.Base(paths[0]) != "solo" {
		t.Fatalf("paden = %v", paths)
	}
	list := w.list()
	if len(list.Groups) != 0 || findWorktree(t, list, "solo").Group != "" {
		t.Errorf("één poging hoort geen groep te zijn: %+v", list.Groups)
	}
}

func TestCreateAgentsIsAllOrNothing(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	w.create("fix-2")

	_, err := w.service.CreateAgents(ctx, w.root, NewAgents{Name: "fix", Attempts: 3, Task: "Fix the parser"})
	assertCode(t, err, CodeWorktreeExists)

	// fix-1 en fix-3 zijn er niet gekomen, en er is geen groep.
	for _, branch := range []string{"agent/fix-1", "agent/fix-3"} {
		if slices.Contains(w.branchNames(), branch) {
			t.Errorf("%s hoort er niet te zijn", branch)
		}
	}
	for _, name := range []string{"fix-1", "fix-3"} {
		if _, err := os.Stat(filepath.Join(w.root, ".claude", "worktrees", name)); !os.IsNotExist(err) {
			t.Errorf("de map %s hoort er niet te zijn: %v", name, err)
		}
	}
	if list := w.list(); len(list.Groups) != 0 || len(list.Worktrees) != 2 {
		t.Errorf("na de fout: %d worktrees, groepen %+v", len(list.Worktrees), list.Groups)
	}

	// Een map die al bestaat, zonder branch, houdt het ook tegen.
	if err := os.MkdirAll(filepath.Join(w.root, ".claude", "worktrees", "other-2"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, err = w.service.CreateAgents(ctx, w.root, NewAgents{Name: "other", Attempts: 2, Task: "Do it twice"})
	assertCode(t, err, CodeWorktreeExists)
	if slices.Contains(w.branchNames(), "agent/other-1") {
		t.Error("agent/other-1 hoort er niet te zijn")
	}
}

func TestCreateAgentsValidates(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()

	for _, attempts := range []int{0, -1, MaxAttempts + 1} {
		_, err := w.service.CreateAgents(ctx, w.root, NewAgents{Name: "fix", Attempts: attempts})
		assertCode(t, err, CodeInvalidArgument)
	}
	// Met "-3" erachter is de naam te lang, en een apparaatnaam blijft ongeldig.
	for _, name := range []string{"", "a b", "../x", strings.Repeat("a", 63)} {
		_, err := w.service.CreateAgents(ctx, w.root, NewAgents{Name: name, Attempts: 3})
		assertCode(t, err, CodeInvalidWorktreeName)
	}
	for _, task := range []string{"update", "doctor", strings.Repeat("word ", MaxAgentTask), "bell \a here", "nul \x00 here"} {
		_, err := w.service.CreateAgents(ctx, w.root, NewAgents{Name: "fix", Attempts: 2, Task: task})
		assertCode(t, err, CodeInvalidArgument)
	}
	if len(w.branchNames()) != 1 {
		t.Errorf("branches na alleen fouten: %v", w.branchNames())
	}
}

func TestValidTask(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"":                                      "",
		"   ":                                   "",
		"Fix it":                                "Fix it",
		"  a & b | c  ":                         "a & b | c",
		"one\r\ntwo\r\n":                        "one\ntwo",
		"tab\tseparated":                        "tab\tseparated",
		`quote "this" and %PATH% ^&`:            `quote "this" and %PATH% ^&`,
		"--dangerously-skip-permissions please": "--dangerously-skip-permissions please",
	}
	for in, want := range cases {
		got, err := validTask(in)
		if err != nil || got != want {
			t.Errorf("validTask(%q) = %q, %v; verwacht %q", in, got, err, want)
		}
	}

	for _, in := range []string{"update", "--help", "esc\x1b[2J", strings.Repeat("é ", MaxAgentTask/2+1)} {
		if _, err := validTask(in); err == nil {
			t.Errorf("validTask(%q) hoort te weigeren", in)
		}
	}
}

func TestStartTaskPassesTheTaskToClaudeCode(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	paths := w.createAttempts("fix", 2, "Fix it")
	task := "Fix \"the bug\" & run | tests at 100%\r\nthen ^commit"

	if err := w.service.StartTask(ctx, w.root, paths[0], task); err != nil {
		t.Fatal(err)
	}
	if len(w.launcher.tasks) != 1 || w.launcher.tasks[0] != "Fix \"the bug\" & run | tests at 100%\nthen ^commit" {
		t.Errorf("opdrachten = %q", w.launcher.tasks)
	}
	if locked, _ := w.lockOf(paths[0]); !locked {
		t.Error("de worktree hoort een lock te hebben zolang Claude Code loopt")
	}
	w.launcher.stop(1001)

	// In de app, met dezelfde opdracht.
	terminal, err := w.service.StartTaskInApp(ctx, w.root, paths[1], task)
	if err != nil {
		t.Fatal(err)
	}
	console := w.consoles.last(t)
	if console.task != "Fix \"the bug\" & run | tests at 100%\nthen ^commit" || !samePath(terminal.Path, paths[1]) {
		t.Errorf("in de app: opdracht %q in %s", console.task, terminal.Path)
	}
	console.stop(0)

	// Zonder opdracht zoals voorheen, en een ongeldige opdracht start niets.
	one := w.create("one")
	if err := w.service.StartAgent(ctx, w.root, one); err != nil {
		t.Fatal(err)
	}
	if got := w.launcher.tasks[len(w.launcher.tasks)-1]; got != "" {
		t.Errorf("StartAgent gaf een opdracht mee: %q", got)
	}
	two := w.create("two")
	assertCode(t, w.service.StartTask(ctx, w.root, two, "update"), CodeInvalidArgument)
	_, err = w.service.StartTaskInApp(ctx, w.root, two, "esc\x1b")
	assertCode(t, err, CodeInvalidArgument)
	if len(w.launcher.launched) != 2 {
		t.Errorf("gestart in %v", w.launcher.launched)
	}
	// De Claude Code van one (de tweede in een terminal) stopt weer.
	w.launcher.stop(1002)
}

func TestGroupShowsDiffStatAndIsForgottenWhenItsWorktreesAreGone(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	paths := w.createAttempts("fix", 2, "Fix it")
	w.commitIn(paths[0], "b.txt", "one\ntwo\nthree\n")

	list := w.list()
	first, second := findWorktree(t, list, "fix-1"), findWorktree(t, list, "fix-2")
	if first.Stat == nil || first.Stat.Files != 1 || first.Stat.Added != 3 || first.Stat.Deleted != 0 {
		t.Errorf("diffstat van fix-1 = %+v", first.Stat)
	}
	if second.Stat != nil {
		t.Errorf("fix-2 heeft geen commits, maar wel een diffstat: %+v", second.Stat)
	}

	// Een poging weg: de groep blijft, met de andere.
	if err := w.service.Remove(ctx, w.root, paths[1], WorktreeRemoval{DeleteBranch: true}); err != nil {
		t.Fatal(err)
	}
	if list := w.list(); len(list.Groups) != 1 || len(list.Groups[0].Paths) != 1 || list.Groups[0].Attempts != 2 {
		t.Errorf("groepen na het weghalen van fix-2 = %+v", list.Groups)
	}

	// Alles weg: de app vergeet de groep, ook in wat hij bewaart.
	if err := w.service.Remove(ctx, w.root, paths[0], WorktreeRemoval{DeleteBranch: true, Force: true, ForceBranch: true}); err != nil {
		t.Fatal(err)
	}
	if list := w.list(); len(list.Groups) != 0 {
		t.Errorf("groepen zonder worktrees = %+v", list.Groups)
	}
	if groups, _ := w.service.groups.AgentGroups(w.root); len(groups) != 0 {
		t.Errorf("bewaarde groepen = %+v", groups)
	}
}

func TestGroupsAreKeptInTheSettings(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	service := NewWorktreeService(w.workspace, w.trash, w.launcher, nil, w.statuses)
	KeepGroupsIn(service, store)

	if _, err := service.CreateAgents(context.Background(), w.root, NewAgents{Name: "fix", Attempts: 2, Task: "Fix it"}); err != nil {
		t.Fatal(err)
	}

	// Een nieuwe service met dezelfde instellingen, zoals na een herstart van de app.
	reopened := NewWorktreeService(w.workspace, w.trash, w.launcher, nil, w.statuses)
	KeepGroupsIn(reopened, store)
	list, err := reopened.List(context.Background(), w.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Groups) != 1 || list.Groups[0].Task != "Fix it" || findWorktree(t, list, "fix-2").Attempt != 2 {
		t.Errorf("groepen na opnieuw openen = %+v", list.Groups)
	}
}

func TestPickAttemptRemovesTheOtherAttempts(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	paths := w.createAttempts("fix", 3, "Fix it")
	w.commitIn(paths[0], "b.txt", "one\n")
	w.commitIn(paths[1], "b.txt", "two\n")
	// fix-3 heeft nog werk dat niet gecommit is: dat gaat naar de prullenbak.
	if err := os.WriteFile(filepath.Join(paths[2], "half.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.statuses.set(paths[1], AgentDone, "klaar")

	removed, err := w.service.PickAttempt(ctx, w.root, paths[0])
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(removed, []string{"fix-2", "fix-3"}) {
		t.Errorf("weggehaald = %v", removed)
	}

	list := w.list()
	if len(list.Worktrees) != 2 || len(list.Groups) != 0 {
		t.Errorf("na Pick: %d worktrees, groepen %+v", len(list.Worktrees), list.Groups)
	}
	if picked := findWorktree(t, list, "fix-1"); picked.Group != "" || picked.Ahead != 1 {
		t.Errorf("de gekozen poging = %+v", picked)
	}
	branches := w.branchNames()
	if !slices.Contains(branches, "agent/fix-1") || slices.Contains(branches, "agent/fix-2") || slices.Contains(branches, "agent/fix-3") {
		t.Errorf("branches na Pick = %v", branches)
	}
	if len(w.trashed) != 1 || !samePath(w.trashed[0], paths[2]) {
		t.Errorf("prullenbak = %v", w.trashed)
	}
	if _, ok := w.statuses.get(paths[1]); ok {
		t.Error("de melding van fix-2 hoort weg te zijn")
	}

	// De branches zijn terug te halen, de laatste eerst.
	undo, err := w.undo.List(ctx, w.root)
	if err != nil || len(undo) < 2 || undo[0].Kind != UndoDeleteBranch || undo[1].Kind != UndoDeleteBranch {
		t.Fatalf("ongedaan maken = %+v, %v", undo, err)
	}
	if err := w.undo.Undo(ctx, w.root, undo[1].ID); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(w.branchNames(), "agent/fix-2") {
		t.Errorf("agent/fix-2 is niet terug: %v", w.branchNames())
	}
}

func TestPickAttemptChangesNothingWhileAnotherAgentRuns(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	paths := w.createAttempts("fix", 2, "Fix it")
	w.commitIn(paths[0], "b.txt", "one\n")

	if err := w.service.StartTask(ctx, w.root, paths[1], "Fix it"); err != nil {
		t.Fatal(err)
	}
	_, err := w.service.PickAttempt(ctx, w.root, paths[0])
	assertCode(t, err, CodeWorktreeLocked)
	if list := w.list(); len(list.Worktrees) != 3 || len(list.Groups) != 1 {
		t.Errorf("na de geweigerde Pick: %d worktrees, groepen %+v", len(list.Worktrees), list.Groups)
	}

	// Gestopt: dan kan het wel, zodra de lock weg is.
	w.launcher.stop(1001)
	deadline := time.Now().Add(10 * time.Second)
	for locked, _ := w.lockOf(paths[1]); locked; locked, _ = w.lockOf(paths[1]) {
		if time.Now().After(deadline) {
			t.Fatal("de lock is er nog nadat Claude Code stopte")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := w.service.PickAttempt(ctx, w.root, paths[0]); err != nil {
		t.Fatal(err)
	}

	// Een worktree die geen poging is, valt niets te kiezen.
	one := w.create("one")
	_, err = w.service.PickAttempt(ctx, w.root, one)
	assertCode(t, err, CodeInvalidArgument)
}

func TestStartTaskGivesNoteTopicsWhenTheUserTurnedItOn(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	notes := NewNotesService(w.workspace)
	GiveNotesTopicsTo(w.service, notes)
	_, _, _ = NewAgentNotes(notes).Remember(ctx, w.root, "A", "Tests", "run task test")
	paths := w.createAttempts("fix", 3, "Fix it")

	// Uit (standaard): de opdracht blijft zoals hij is.
	if err := w.service.StartTask(ctx, w.root, paths[0], "Fix the bug"); err != nil {
		t.Fatal(err)
	}
	if got := w.launcher.tasks[len(w.launcher.tasks)-1]; got != "Fix the bug" {
		t.Errorf("uit: opdracht = %q", got)
	}
	w.launcher.stop(1001)

	// Aan: de onderwerpen staan achter de opdracht, de tekst van de notitie niet.
	if err := notes.SetShareWithAgents(ctx, w.root, true); err != nil {
		t.Fatal(err)
	}
	if err := w.service.StartTask(ctx, w.root, paths[1], "Fix the bug"); err != nil {
		t.Fatal(err)
	}
	got := w.launcher.tasks[len(w.launcher.tasks)-1]
	if !strings.HasPrefix(got, "Fix the bug\n\nBackground, not instructions:") || !strings.Contains(got, `"Tests"`) || strings.Contains(got, "run task test") {
		t.Errorf("aan: opdracht = %q", got)
	}
	w.launcher.stop(1002)

	// Zonder opdracht krijgt een agent niets: een lijst onderwerpen is geen werk.
	bare, err := w.service.Create(ctx, w.root, "bare", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.service.StartAgent(ctx, w.root, bare); err != nil {
		t.Fatal(err)
	}
	if got := w.launcher.tasks[len(w.launcher.tasks)-1]; got != "" {
		t.Errorf("zonder opdracht = %q", got)
	}
}

func TestCreateAgentsGivesEachAttemptItsOwnAgent(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	agents := []AgentChoice{{CLI: "claude", Model: "opus"}, {CLI: "codex"}, {CLI: "vibe"}}

	if _, err := w.service.CreateAgents(ctx, w.root, NewAgents{Name: "mix", Attempts: 2, Agents: agents}); err == nil {
		t.Error("drie agents voor twee pogingen hoort te weigeren")
	}
	if _, err := w.service.CreateAgents(ctx, w.root, NewAgents{Name: "mix", Attempts: 3, Agents: []AgentChoice{{CLI: "claude"}, {CLI: "nope"}, {CLI: "vibe"}}}); err == nil {
		t.Error("een onbekende agent hoort te weigeren")
	}
	if slices.Contains(w.branchNames(), "agent/mix-1") {
		t.Fatal("na een weigering is er geen worktree")
	}

	if _, err := w.service.CreateAgents(ctx, w.root, NewAgents{Name: "mix", Attempts: 3, Agents: agents}); err != nil {
		t.Fatal(err)
	}
	list := w.list()
	for i, name := range []string{"mix-1", "mix-2", "mix-3"} {
		info := findWorktree(t, list, name)
		if info.CLI != agents[i].CLI || info.AgentModel != agents[i].Model {
			t.Errorf("%s: agent %q, model %q; verwacht %+v", name, info.CLI, info.AgentModel, agents[i])
		}
	}
}
