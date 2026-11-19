package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/git"
	"git-client-mx/internal/rebaseedit"
)

// TestMain laat deze testbinary ook de editor van een interactieve rebase zijn: zo start git hem
// in de tests, net als de app in het echt (zie useHelper).
func TestMain(m *testing.M) {
	if rebaseedit.HelperMode(os.Args[1:]) {
		os.Exit(rebaseedit.Run(os.Args[1:], os.Stderr))
	}

	os.Exit(m.Run())
}

// rebaseRepo maakt een repository met vier commits op main ("one" tot "four", elk een eigen
// bestand) en de testbinary als editor. hashes staan van oud naar nieuw.
func rebaseRepo(t *testing.T) (e *env, hashes []string) {
	t.Helper()

	e = openRepo(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	e.workspace.SetHelper(executable)

	for _, name := range []string{"one", "two", "three", "four"} {
		e.write(name+".txt", name+"\n")
		e.git("add", name+".txt")
		e.git("commit", "--quiet", "-m", name)
		hashes = append(hashes, e.rev("HEAD"))
	}

	return e, hashes
}

// messages geeft de berichten van de commits op HEAD, van oud naar nieuw.
func (e *env) messages() []string {
	e.t.Helper()

	out, err := e.repos.workspace.git.Read(context.Background(), e.dir, "log", "--reverse", "--format=%B%x00", "HEAD")
	if err != nil {
		e.t.Fatal(err)
	}

	var messages []string
	for _, message := range strings.Split(string(out), "\x00") {
		if message = strings.TrimSpace(message); message != "" {
			messages = append(messages, message)
		}
	}

	return messages
}

// request maakt een RebaseRequest vanaf plan met deze stappen.
func request(plan RebasePlan, steps ...RebaseStep) RebaseRequest {
	return RebaseRequest{From: plan.Commits[0].Hash, Head: plan.Head, Steps: steps}
}

func (e *env) plan(from string) RebasePlan {
	e.t.Helper()

	plan, err := e.operations.InteractiveRebasePlan(context.Background(), e.root, from)
	if err != nil {
		e.t.Fatal(err)
	}

	return plan
}

func (e *env) assertMessages(want ...string) {
	e.t.Helper()

	if got := e.messages(); !slices.Equal(got, want) {
		e.t.Errorf("messages = %q, want %q", got, want)
	}
}

func (e *env) assertNoOperation() {
	e.t.Helper()

	status, err := e.changes.Status(context.Background(), e.root)
	if err != nil {
		e.t.Fatal(err)
	}
	if status.Operation.Kind != OperationNone {
		e.t.Errorf("operation = %+v, want none", status.Operation)
	}
}

func TestInteractiveRebasePlan(t *testing.T) {
	e, h := rebaseRepo(t)

	plan := e.plan(h[1])
	if plan.Branch != "main" || plan.Head != h[3] || plan.Base != h[0] || plan.Upstream != "" || len(plan.Commits) != 3 {
		t.Fatalf("plan = %+v", plan)
	}
	for i, c := range plan.Commits {
		if c.Hash != h[i+1] || c.Pushed || c.Author != "Test" || c.Date.IsZero() {
			t.Errorf("commit %d = %+v", i, c)
		}
	}
	if plan.Commits[0].Subject != "two" || plan.Commits[0].Message != "two" {
		t.Errorf("first commit = %+v", plan.Commits[0])
	}

	// Vanaf de eerste commit van de repository: geen basis (--root).
	if root := e.plan(h[0][:7]); root.Base != "" || len(root.Commits) != 4 || root.Commits[0].Hash != h[0] {
		t.Errorf("plan from the root = %+v", root)
	}

	_, err := e.operations.InteractiveRebasePlan(context.Background(), e.root, "--help")
	assertCode(t, err, CodeInvalidArgument)
}

func TestInteractiveRebaseTodo(t *testing.T) {
	e, h := rebaseRepo(t)
	plan := e.plan(h[1])

	rng, err := e.workspace.git.RebaseRange(context.Background(), e.root, h[1], maxRebaseCommits)
	if err != nil {
		t.Fatal(err)
	}
	todo, err := buildRebasePlan(rng, request(plan,
		RebaseStep{Hash: h[3], Action: RebaseReword, Message: "vier\r\n\r\nmet regels  "},
		RebaseStep{Hash: h[1], Action: RebasePick, Message: "telt niet"},
		RebaseStep{Hash: h[2], Action: RebaseSquash, Message: "eerste squash telt niet"},
	))
	if err != nil {
		t.Fatal(err)
	}

	want := "reword " + h[3] + "\npick " + h[1] + "\nsquash " + h[2] + "\n"
	if got := todo.Todo(); got != want {
		t.Errorf("todo = %q, want %q", got, want)
	}

	// Met een squash aan het eind moet dáár het bericht van het geheel staan.
	_, err = buildRebasePlan(rng, request(plan,
		RebaseStep{Hash: h[1], Action: RebasePick},
		RebaseStep{Hash: h[2], Action: RebaseSquash, Message: "samen"},
		RebaseStep{Hash: h[3], Action: RebaseFixup},
	))
	assertCode(t, err, CodeInvalidArgument)

	todo, err = buildRebasePlan(rng, request(plan,
		RebaseStep{Hash: h[1], Action: RebasePick, Message: "telt niet"},
		RebaseStep{Hash: h[2], Action: RebaseSquash, Message: "telt niet"},
		RebaseStep{Hash: h[3], Action: RebaseFixup, Message: "samen"},
	))
	if err != nil {
		t.Fatal(err)
	}
	if messages := []string{todo.Steps[0].Message, todo.Steps[1].Message, todo.Steps[2].Message}; !slices.Equal(messages, []string{"", "", "samen"}) {
		t.Errorf("messages = %q", messages)
	}
	if todo.CommentChar != "#" {
		t.Errorf("comment char = %q", todo.CommentChar)
	}

	invalid := [][]RebaseStep{
		// Een squash bovenaan heeft niets om mee samen te gaan, ook niet na een drop.
		{{Hash: h[1], Action: RebaseDrop}, {Hash: h[2], Action: RebaseSquash, Message: "x"}, {Hash: h[3], Action: RebasePick}},
		// Reword zonder bericht.
		{{Hash: h[1], Action: RebaseReword, Message: "  "}, {Hash: h[2], Action: RebasePick}, {Hash: h[3], Action: RebasePick}},
		// Alles weg.
		{{Hash: h[1], Action: RebaseDrop}, {Hash: h[2], Action: RebaseDrop}, {Hash: h[3], Action: RebaseDrop}},
		// Een commit twee keer, een andere niet.
		{{Hash: h[1], Action: RebasePick}, {Hash: h[1], Action: RebasePick}, {Hash: h[3], Action: RebasePick}},
		// Een commit buiten het bereik.
		{{Hash: h[0], Action: RebasePick}, {Hash: h[2], Action: RebasePick}, {Hash: h[3], Action: RebasePick}},
		// Te weinig stappen.
		{{Hash: h[1], Action: RebasePick}, {Hash: h[2], Action: RebasePick}},
		// Een onbekende stap: exec zou een shell-opdracht zijn.
		{{Hash: h[1], Action: "exec"}, {Hash: h[2], Action: RebasePick}, {Hash: h[3], Action: RebasePick}},
	}
	for i, steps := range invalid {
		_, err := buildRebasePlan(rng, request(plan, steps...))
		var serviceErr *Error
		if !errors.As(err, &serviceErr) || serviceErr.Code != CodeInvalidArgument {
			t.Errorf("plan %d: error = %v, want invalid_argument", i, err)
		}
	}
}

func TestInteractiveRebaseRewordKeepsCommentLines(t *testing.T) {
	e, h := rebaseRepo(t)
	plan := e.plan(h[1])

	err := e.operations.InteractiveRebase(context.Background(), e.root, request(plan,
		RebaseStep{Hash: h[1], Action: RebasePick},
		RebaseStep{Hash: h[2], Action: RebaseReword, Message: "drie\n\n#12 is opgelost\n; en dit ook"},
		RebaseStep{Hash: h[3], Action: RebasePick},
	))
	if err != nil {
		t.Fatal(err)
	}

	e.assertMessages("one", "two", "drie\n\n#12 is opgelost\n; en dit ook", "four")
	// Wat ongewijzigd voorop staat, laat git staan.
	if got := e.rev("HEAD~2"); got != h[1] {
		t.Errorf("HEAD~2 = %s, want the unchanged %s", got, h[1])
	}
	e.assertContent("three.txt", "three\n")
	e.assertNoOperation()
}

func TestInteractiveRebaseSquashFixupDropAndOrder(t *testing.T) {
	tests := []struct {
		name  string
		steps func(h []string) []RebaseStep
		want  []string
		files []string
	}{
		{
			name: "squash",
			steps: func(h []string) []RebaseStep {
				return []RebaseStep{{Hash: h[1], Action: RebasePick}, {Hash: h[2], Action: RebaseSquash, Message: "twee en drie"}, {Hash: h[3], Action: RebasePick}}
			},
			want:  []string{"one", "twee en drie", "four"},
			files: []string{"one.txt", "two.txt", "three.txt", "four.txt"},
		},
		{
			name: "fixup",
			steps: func(h []string) []RebaseStep {
				return []RebaseStep{{Hash: h[1], Action: RebasePick}, {Hash: h[2], Action: RebaseFixup}, {Hash: h[3], Action: RebaseFixup}}
			},
			want:  []string{"one", "two"},
			files: []string{"one.txt", "two.txt", "three.txt", "four.txt"},
		},
		{
			name: "drop",
			steps: func(h []string) []RebaseStep {
				return []RebaseStep{{Hash: h[1], Action: RebasePick}, {Hash: h[2], Action: RebaseDrop}, {Hash: h[3], Action: RebasePick}}
			},
			want:  []string{"one", "two", "four"},
			files: []string{"one.txt", "two.txt", "four.txt"},
		},
		{
			name: "order",
			steps: func(h []string) []RebaseStep {
				return []RebaseStep{{Hash: h[3], Action: RebasePick}, {Hash: h[1], Action: RebasePick}, {Hash: h[2], Action: RebasePick}}
			},
			want:  []string{"one", "four", "two", "three"},
			files: []string{"one.txt", "two.txt", "three.txt", "four.txt"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, h := rebaseRepo(t)
			plan := e.plan(h[1])

			if err := e.operations.InteractiveRebase(context.Background(), e.root, request(plan, tt.steps(h)...)); err != nil {
				t.Fatal(err)
			}

			e.assertMessages(tt.want...)
			for _, name := range []string{"one.txt", "two.txt", "three.txt", "four.txt"} {
				_, err := os.Stat(filepath.Join(e.dir, name))
				if exists := err == nil; exists != slices.Contains(tt.files, name) {
					t.Errorf("%s exists = %v", name, exists)
				}
			}
			e.assertNoOperation()

			// Het geheel kan terug met Undo.
			e.undoFirst(UndoRebase)
			if got := e.rev("HEAD"); got != h[3] {
				t.Errorf("HEAD after undo = %s, want %s", got, h[3])
			}
			e.assertMessages("one", "two", "three", "four")
		})
	}
}

func TestInteractiveRebaseFromTheRoot(t *testing.T) {
	e, h := rebaseRepo(t)
	plan := e.plan(h[0])

	err := e.operations.InteractiveRebase(context.Background(), e.root, request(plan,
		RebaseStep{Hash: h[0], Action: RebaseReword, Message: "één"},
		RebaseStep{Hash: h[1], Action: RebaseFixup},
		RebaseStep{Hash: h[2], Action: RebasePick},
		RebaseStep{Hash: h[3], Action: RebasePick},
	))
	if err != nil {
		t.Fatal(err)
	}

	e.assertMessages("één", "three", "four")
}

// conflictingRebase maakt een repository waarin "two" en "three" dezelfde regel van a.txt
// veranderen; omdraaien geeft dus twee keer een conflict.
func conflictingRebase(t *testing.T) (e *env, hashes []string) {
	t.Helper()

	e, _ = rebaseRepo(t)
	for _, text := range []string{"twee", "drie"} {
		e.write("a.txt", text+"\n")
		e.git("add", "a.txt")
		e.git("commit", "--quiet", "-m", "a.txt "+text)
		hashes = append(hashes, e.rev("HEAD"))
	}

	return e, hashes
}

func TestInteractiveRebaseStopsForConflictsAndContinues(t *testing.T) {
	e, h := conflictingRebase(t)
	ctx := context.Background()
	before := e.rev("HEAD")
	plan := e.plan(h[0])

	err := e.operations.InteractiveRebase(ctx, e.root, request(plan,
		RebaseStep{Hash: h[1], Action: RebaseReword, Message: "drie, nu eerst"},
		RebaseStep{Hash: h[0], Action: RebasePick},
	))
	assertCode(t, err, CodeConflict)

	status, err := e.changes.Status(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if op := status.Operation; op.Kind != OperationRebase || !op.Interactive || op.Edit || op.Branch != "main" || op.Step != 1 || op.Total != 2 {
		t.Errorf("operation = %+v", op)
	}
	// Tijdens de rebase kan er geen tweede starten.
	assertCode(t, e.operations.InteractiveRebase(ctx, e.root, request(plan)), CodeOperationInProgress)

	// Oplossen en verder: de reword krijgt zijn nieuwe bericht ook na het conflict, en dan komt
	// het tweede conflict.
	e.write("a.txt", "drie\n")
	e.git("add", "a.txt")
	assertCode(t, e.operations.Continue(ctx, e.root), CodeConflict)

	e.write("a.txt", "twee\n")
	e.git("add", "a.txt")
	if err := e.operations.Continue(ctx, e.root); err != nil {
		t.Fatal(err)
	}

	e.assertNoOperation()
	e.assertMessages("one", "two", "three", "four", "drie, nu eerst", "a.txt twee")

	// Undo zet alles terug zoals het voor de rebase was.
	e.undoFirst(UndoRebase)
	if got := e.rev("HEAD"); got != before {
		t.Errorf("HEAD after undo = %s, want %s", got, before)
	}
	e.assertContent("a.txt", "drie\n")
}

func TestInteractiveRebaseSkipAndAbort(t *testing.T) {
	e, h := conflictingRebase(t)
	ctx := context.Background()
	before := e.rev("HEAD")
	plan := e.plan(h[0])
	steps := []RebaseStep{
		{Hash: h[1], Action: RebasePick},
		{Hash: h[0], Action: RebaseReword, Message: "twee, als laatste"},
	}

	assertCode(t, e.operations.InteractiveRebase(ctx, e.root, request(plan, steps...)), CodeConflict)
	// Overslaan: de eerste commit valt weg, de tweede past dan zonder conflict en krijgt zijn bericht.
	if err := e.operations.Skip(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	e.assertNoOperation()
	e.assertMessages("one", "two", "three", "four", "twee, als laatste")
	e.undoFirst(UndoRebase)

	// Afbreken zet alles terug, zonder dat er iets van de app achterblijft.
	assertCode(t, e.operations.InteractiveRebase(ctx, e.root, request(e.plan(h[0]), steps...)), CodeConflict)
	if err := e.operations.Abort(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	e.assertNoOperation()
	if got := e.rev("HEAD"); got != before {
		t.Errorf("HEAD after abort = %s, want %s", got, before)
	}
	gitDir, _ := e.workspace.gitDir(ctx, e.root)
	if _, err := os.Stat(filepath.Join(gitDir, "rebase-merge")); !os.IsNotExist(err) {
		t.Errorf("rebase-merge after abort: %v", err)
	}
	// Een afgebroken rebase komt niet in Ongedaan maken.
	items, _ := e.undo.List(ctx, e.root)
	if len(items) != 0 {
		t.Errorf("undo list = %+v", items)
	}
}

func TestInteractiveRebaseStopsForEdit(t *testing.T) {
	e, h := rebaseRepo(t)
	ctx := context.Background()
	plan := e.plan(h[1])

	err := e.operations.InteractiveRebase(ctx, e.root, request(plan,
		RebaseStep{Hash: h[1], Action: RebaseEdit},
		RebaseStep{Hash: h[3], Action: RebasePick},
		RebaseStep{Hash: h[2], Action: RebaseReword, Message: "drie, na vier"},
	))
	if err != nil {
		t.Fatal(err)
	}

	status, err := e.changes.Status(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if op := status.Operation; op.Kind != OperationRebase || !op.Interactive || !op.Edit || op.Commit != h[1] {
		t.Errorf("operation = %+v", op)
	}

	// Zoals in de app: een wijziging stagen en verder. git voegt hem toe aan de commit waar hij
	// stopte, met hetzelfde bericht; de reword daarna krijgt zijn nieuwe bericht.
	e.write("two.txt", "two, aangepast\n")
	if err := e.changes.Stage(ctx, e.root, []string{"two.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := e.operations.Continue(ctx, e.root); err != nil {
		t.Fatal(err)
	}

	e.assertNoOperation()
	e.assertMessages("one", "two", "four", "drie, na vier")
	e.assertContent("two.txt", "two, aangepast\n")
	e.undoFirst(UndoRebase)
	e.assertContent("two.txt", "two\n")
}

func TestInteractiveRebasePushedCommits(t *testing.T) {
	e, h := rebaseRepo(t)
	ctx := context.Background()
	// "two" staat al op origin/main, de upstream van main; "three" en "four" nog niet.
	// Zonder netwerk: de remote is alleen configuratie, de remote branch zetten we zelf.
	e.git("remote", "add", "origin", "https://example.invalid/repo.git")
	e.git("update-ref", "refs/remotes/origin/main", h[1])
	e.git("config", "branch.main.remote", "origin")
	e.git("config", "branch.main.merge", "refs/heads/main")

	plan := e.plan(h[1])
	if plan.Upstream != "origin/main" {
		t.Errorf("upstream = %q", plan.Upstream)
	}
	if pushed := []bool{plan.Commits[0].Pushed, plan.Commits[1].Pushed, plan.Commits[2].Pushed}; !slices.Equal(pushed, []bool{true, false, false}) {
		t.Errorf("pushed = %v", pushed)
	}

	// "two" herschrijven kan alleen als de gebruiker weet dat hij geforceerd moet pushen.
	rewordTwo := request(plan,
		RebaseStep{Hash: h[1], Action: RebaseReword, Message: "twee"},
		RebaseStep{Hash: h[2], Action: RebasePick},
		RebaseStep{Hash: h[3], Action: RebasePick},
	)
	assertCode(t, e.operations.InteractiveRebase(ctx, e.root, rewordTwo), CodePushedCommits)

	// Alleen wat nog niet gepusht is: dat mag zonder meer, en "two" blijft dezelfde commit.
	err := e.operations.InteractiveRebase(ctx, e.root, request(plan,
		RebaseStep{Hash: h[1], Action: RebasePick},
		RebaseStep{Hash: h[3], Action: RebasePick},
		RebaseStep{Hash: h[2], Action: RebasePick},
	))
	if err != nil {
		t.Fatal(err)
	}
	if got := e.rev("HEAD~2"); got != h[1] {
		t.Errorf("HEAD~2 = %s, want the pushed %s", got, h[1])
	}

	plan = e.plan(h[1])
	rewordTwo = request(plan,
		RebaseStep{Hash: plan.Commits[0].Hash, Action: RebaseReword, Message: "twee"},
		RebaseStep{Hash: plan.Commits[1].Hash, Action: RebasePick},
		RebaseStep{Hash: plan.Commits[2].Hash, Action: RebasePick},
	)
	rewordTwo.AllowPushed = true
	if err := e.operations.InteractiveRebase(ctx, e.root, rewordTwo); err != nil {
		t.Fatal(err)
	}
	e.assertMessages("one", "twee", "four", "three")
}

func TestInteractiveRebaseRefusals(t *testing.T) {
	e, h := rebaseRepo(t)
	ctx := context.Background()

	// Een commit van een andere branch.
	e.git("switch", "--quiet", "-c", "side", h[1])
	e.commit("side.txt", "zij\n")
	side := e.rev("HEAD")
	e.git("switch", "--quiet", "main")
	_, err := e.operations.InteractiveRebasePlan(ctx, e.root, side)
	assertCode(t, err, CodeNotInHistory)

	// De branch is verschoven sinds het plan.
	plan := e.plan(h[2])
	keep := request(plan, RebaseStep{Hash: h[2], Action: RebaseReword, Message: "drie"}, RebaseStep{Hash: h[3], Action: RebasePick})
	e.commit("five.txt", "five\n")
	assertCode(t, e.operations.InteractiveRebase(ctx, e.root, keep), CodeRebaseStale)

	// Lokale wijzigingen staan in de weg.
	plan = e.plan(h[2])
	e.write("one.txt", "gewijzigd\n")
	assertCode(t, e.operations.InteractiveRebase(ctx, e.root, request(plan,
		RebaseStep{Hash: plan.Commits[0].Hash, Action: RebaseReword, Message: "drie"},
		RebaseStep{Hash: plan.Commits[1].Hash, Action: RebasePick},
		RebaseStep{Hash: plan.Commits[2].Hash, Action: RebasePick},
	)), CodeLocalChanges)
	e.git("checkout", "--", "one.txt")

	// Zonder de app als editor kan het niet.
	e.workspace.SetHelper("")
	plan = e.plan(e.rev("HEAD"))
	assertCode(t, e.operations.InteractiveRebase(ctx, e.root, request(plan, RebaseStep{Hash: plan.Commits[0].Hash, Action: RebasePick})), CodeUnsupported)

	// Een merge-commit in het bereik: de app bouwt geen merges opnieuw op.
	e.git("merge", "--quiet", "--no-ff", "-m", "merge side", "side")
	_, err = e.operations.InteractiveRebasePlan(ctx, e.root, h[2])
	assertCode(t, err, CodeRebaseMerge)
	_, err = e.operations.InteractiveRebasePlan(ctx, e.root, e.rev("HEAD"))
	assertCode(t, err, CodeRebaseMerge)
}

// TestRebaseEditorRefusesOtherCommits laat de sequence editor een plan krijgen dat niet past bij
// wat git voorstelt: dan breekt git af en verandert er niets.
func TestRebaseEditorRefusesOtherCommits(t *testing.T) {
	e, h := rebaseRepo(t)
	ctx := context.Background()

	planDir := t.TempDir()
	planPath := filepath.Join(planDir, "plan.json")
	if err := rebaseedit.WritePlan(planPath, rebaseedit.Plan{Steps: []rebaseedit.Step{{Action: rebaseedit.Drop, Commit: h[3]}}, CommentChar: "#"}); err != nil {
		t.Fatal(err)
	}
	gitDir, _ := e.workspace.gitDir(ctx, e.root)
	editor := git.Editor{Env: rebaseedit.Env(e.workspace.helperPath(), planPath, filepath.Join(gitDir, "rebase-merge")), CommentChar: "#"}

	if err := e.workspace.git.InteractiveRebase(ctx, e.root, h[1], editor); err == nil {
		t.Fatal("expected the rebase to fail")
	}
	e.assertNoOperation()
	if got := e.rev("HEAD"); got != h[3] {
		t.Errorf("HEAD = %s, want %s", got, h[3])
	}
}
