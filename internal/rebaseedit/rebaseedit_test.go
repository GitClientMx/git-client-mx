package rebaseedit

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	hashA = "1111111111111111111111111111111111111111"
	hashB = "2222222222222222222222222222222222222222"
	hashC = "3333333333333333333333333333333333333333"
)

func TestCommentChar(t *testing.T) {
	tests := []struct {
		texts []string
		want  string
	}{
		{[]string{"onderwerp\n\nbody"}, "#"},
		{[]string{"onderwerp\n\n#12 opgelost"}, ";"},
		{[]string{"#1", ";2\n@3"}, "!"},
		// Alleen het allereerste teken telt, zoals bij git.
		{[]string{" #1"}, "#"},
	}
	for _, tt := range tests {
		if got, ok := CommentChar(tt.texts); !ok || got != tt.want {
			t.Errorf("CommentChar(%q) = %q, %v; want %q", tt.texts, got, ok, tt.want)
		}
	}

	var all []string
	for _, r := range commentCandidates {
		all = append(all, string(r)+" regel")
	}
	if got, ok := CommentChar(all); ok {
		t.Errorf("CommentChar(all) = %q, want none", got)
	}
}

func TestEnvQuotesOnlyTheExecutable(t *testing.T) {
	env := Env("/opt/it's/app", "/tmp/plan.json", "/repo/.git/rebase-merge")

	want := []string{
		"GIT_SEQUENCE_EDITOR='/opt/it'\\''s/app' " + SequenceEditorArg,
		"GIT_EDITOR='/opt/it'\\''s/app' " + EditorArg,
		PlanEnv + "=/tmp/plan.json",
		DirEnv + "=/repo/.git/rebase-merge",
	}
	if strings.Join(env, "\n") != strings.Join(want, "\n") {
		t.Errorf("Env = %q, want %q", env, want)
	}

	if got := ContinueEnv("/app", "/dir"); len(got) != 2 || got[0] != "GIT_EDITOR='/app' "+EditorArg || got[1] != DirEnv+"=/dir" {
		t.Errorf("ContinueEnv = %q", got)
	}
}

func TestHelperMode(t *testing.T) {
	t.Setenv(DirEnv, "")
	if HelperMode([]string{EditorArg, "COMMIT_EDITMSG"}) {
		t.Error("helper mode without " + DirEnv)
	}

	t.Setenv(DirEnv, "/repo/.git/rebase-merge")
	for _, args := range [][]string{{EditorArg, "f"}, {SequenceEditorArg, "f"}} {
		if !HelperMode(args) {
			t.Errorf("HelperMode(%q) = false", args)
		}
	}
	// Een vraag van askpass is nooit een editor, ook niet met de variabele in de omgeving.
	for _, args := range [][]string{{"Password for 'https://example.invalid': "}, {EditorArg}, {"-v", "f"}} {
		if HelperMode(args) {
			t.Errorf("HelperMode(%q) = true", args)
		}
	}
}

func TestTodoCommits(t *testing.T) {
	todo := "pick 1111111 onderwerp\r\np 2222222 # empty\n\n  fixup -C 3333333 x\nexec make test\nbreak\n# pick 4444444 commentaar\n"
	got := todoCommits(todo, "#")
	if strings.Join(got, ",") != "1111111,2222222,3333333" {
		t.Errorf("todoCommits = %q", got)
	}

	if got := todoCommits("; pick 1111111\npick 2222222\n", ";"); strings.Join(got, ",") != "2222222" {
		t.Errorf("todoCommits with ; = %q", got)
	}
}

// rebaseDir maakt een map zoals <git-dir>/rebase-merge met de todo-lijst die git voorstelt.
func rebaseDir(t *testing.T, todo string) (dir, todoPath string) {
	t.Helper()

	dir = filepath.Join(t.TempDir(), "rebase-merge")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	todoPath = filepath.Join(dir, "git-rebase-todo")
	if err := os.WriteFile(todoPath, []byte(todo), 0o600); err != nil {
		t.Fatal(err)
	}

	return dir, todoPath
}

func writePlan(t *testing.T, plan Plan) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "plan.json")
	if err := WritePlan(path, plan); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestWriteTodo(t *testing.T) {
	dir, todoPath := rebaseDir(t, "pick 1111111 a\npick 2222222 b\npick 3333333 c\n# Rebase ...\n")
	plan := Plan{
		Steps: []Step{
			{Action: Pick, Commit: hashC},
			{Action: Reword, Commit: hashA, Message: "nieuw a"},
			{Action: Squash, Commit: hashB, Message: "a en b"},
		},
		CommentChar: "#",
	}

	if err := writeTodo(writePlan(t, plan), dir, todoPath); err != nil {
		t.Fatal(err)
	}

	todo, _ := os.ReadFile(todoPath)
	if want := "pick " + hashC + "\nreword " + hashA + "\nsquash " + hashB + "\n"; string(todo) != want {
		t.Errorf("todo = %q, want %q", todo, want)
	}
	if char, ok := Started(dir); !ok || char != "#" {
		t.Errorf("Started = %q, %v", char, ok)
	}
}

func TestWriteTodoRefusesOtherCommits(t *testing.T) {
	plan := Plan{Steps: []Step{{Action: Pick, Commit: hashA}, {Action: Drop, Commit: hashB}}, CommentChar: "#"}

	for _, todo := range []string{
		// Een commit meer dan het plan: de branch is verschoven.
		"pick 1111111 a\npick 2222222 b\npick 3333333 c\n",
		// Een andere commit.
		"pick 1111111 a\npick 3333333 c\n",
		// Dezelfde commit twee keer.
		"pick 1111111 a\npick 1111111 a\n",
	} {
		dir, todoPath := rebaseDir(t, todo)
		if err := writeTodo(writePlan(t, plan), dir, todoPath); err == nil {
			t.Errorf("writeTodo accepted %q", todo)
		}
		if got, _ := os.ReadFile(todoPath); string(got) != todo {
			t.Errorf("todo changed to %q", got)
		}
		if _, ok := Started(dir); ok {
			t.Error("messages written for a refused plan")
		}
	}

	// Een todo-lijst buiten de map van de rebase.
	dir, _ := rebaseDir(t, "")
	_, other := rebaseDir(t, "pick 1111111 a\npick 2222222 b\n")
	if err := writeTodo(writePlan(t, plan), dir, other); err == nil {
		t.Error("writeTodo accepted a todo list in another directory")
	}
}

func TestWriteMessage(t *testing.T) {
	dir, todoPath := rebaseDir(t, "pick 1111111 a\npick 2222222 b\npick 3333333 c\n")
	plan := Plan{
		Steps: []Step{
			{Action: Reword, Commit: hashA, Message: "nieuw a\n\n#1 blijft"},
			{Action: Pick, Commit: hashB},
			{Action: Squash, Commit: hashC, Message: "b en c"},
		},
		CommentChar: ";",
	}
	if err := writeTodo(writePlan(t, plan), dir, todoPath); err != nil {
		t.Fatal(err)
	}

	message := filepath.Join(t.TempDir(), commitMessageFile)
	tests := []struct {
		done string
		want string
	}{
		{"reword " + hashA + "\n", "nieuw a\n\n#1 blijft\n"},
		// Een pick na een conflict: het bericht blijft zoals git het voorstelt.
		{"reword " + hashA + "\npick " + hashB + "\n", "voorstel\n"},
		{"reword " + hashA + "\npick " + hashB + "\nsquash " + hashC + "\n", "b en c\n"},
	}
	for _, tt := range tests {
		if err := os.WriteFile(filepath.Join(dir, "done"), []byte(tt.done), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(message, []byte("voorstel\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		if err := writeMessage(dir, message); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(message); string(got) != tt.want {
			t.Errorf("after %q: message = %q, want %q", tt.done, got, tt.want)
		}
	}

	// Een ander bestand dan het commitbericht (zoals de todo-lijst) blijft ongemoeid.
	other := filepath.Join(t.TempDir(), "git-rebase-todo")
	if err := os.WriteFile(other, []byte("pick x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeMessage(dir, other); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(other); string(got) != "pick x\n" {
		t.Errorf("todo list changed to %q", got)
	}

	// Zonder berichten van de app (een rebase uit de terminal) ook.
	plain, _ := rebaseDir(t, "")
	if err := writeMessage(plain, message); err != nil {
		t.Fatal(err)
	}
}

func TestRunReportsErrors(t *testing.T) {
	dir, todoPath := rebaseDir(t, "pick 1111111 a\n")
	t.Setenv(DirEnv, dir)
	t.Setenv(PlanEnv, "")

	var stderr bytes.Buffer
	if code := Run([]string{SequenceEditorArg, todoPath}, &stderr); code != 1 || !strings.Contains(stderr.String(), "no plan") {
		t.Errorf("Run = %d, %q", code, stderr.String())
	}
}
