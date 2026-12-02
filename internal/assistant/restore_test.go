package assistant

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// newRepo maakt een repository met twee commits op main en een branch feature, los van de
// git-config van de ontwikkelaar.
func newRepo(t *testing.T) string {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is niet geïnstalleerd")
	}

	dir := t.TempDir()
	global := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(global, []byte("[user]\n\tname = Test\n\temail = test@example.invalid\n[commit]\n\tgpgsign = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))

	run(t, dir, "init", "--quiet", "--initial-branch=main")
	write(t, dir, "een\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "--quiet", "-m", "eerste")
	run(t, dir, "branch", "feature")
	write(t, dir, "twee\n")
	run(t, dir, "commit", "--quiet", "-am", "tweede")

	return dir
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()

	out, err := git.NewRunner().Run(context.Background(), dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}

	return strings.TrimSpace(string(out))
}

// write en read gaan over a.txt, het enige bestand van de testrepository.
func write(t *testing.T, dir, content string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func TestRestorePointUndoesEverythingLocal(t *testing.T) {
	dir := newRepo(t)
	runner := git.NewRunner()
	ctx := context.Background()

	// Werk dat niet verloren mag gaan: iets gestaged, iets alleen in de werkmap.
	write(t, dir, "drie\n")
	run(t, dir, "add", "a.txt")
	write(t, dir, "vier\n")
	main, feature := run(t, dir, "rev-parse", "main"), run(t, dir, "rev-parse", "feature")

	point, err := CreateRestorePoint(ctx, runner, dir, "test")
	if err != nil {
		t.Fatal(err)
	}
	if point.Branch != "main" || point.Head != main || point.Worktree == "" || point.Incomplete || point.Branches["feature"] != feature {
		t.Fatalf("point = %+v", point)
	}

	// Alles wat de assistent zou kunnen doen: weggooien, een commit weghalen, een branch
	// verwijderen, wisselen.
	run(t, dir, "reset", "--hard", "HEAD~1")
	run(t, dir, "branch", "-D", "feature")
	run(t, dir, "switch", "--quiet", "-c", "elders")

	if err := Restore(ctx, runner, dir, point.ID); err != nil {
		t.Fatal(err)
	}

	if got := run(t, dir, "branch", "--show-current"); got != "main" {
		t.Errorf("branch = %q", got)
	}
	if got := run(t, dir, "rev-parse", "HEAD"); got != main {
		t.Errorf("HEAD = %s, want %s", got, main)
	}
	if got := run(t, dir, "rev-parse", "feature"); got != feature {
		t.Errorf("feature = %s, want %s", got, feature)
	}
	if got := read(t, dir); got != "vier\n" {
		t.Errorf("working tree = %q", got)
	}
	if got := run(t, dir, "show", ":a.txt"); got != "drie" {
		t.Errorf("index = %q", got)
	}

	points, _ := RestorePoints(ctx, runner, dir)
	if len(points) != 1 || points[0].Note != "test" {
		t.Errorf("RestorePoints = %+v", points)
	}
	if err := Restore(ctx, runner, dir, "bestaat-niet"); !errors.Is(err, ErrNoRestorePoint) {
		t.Errorf("Restore(unknown) = %v", err)
	}
}

// Het bestand met herstelpunten staat in .git en kan aangepast zijn. Restore geeft Branch en Head
// zonder --end-of-options aan checkout en reset (dat kennen ze pas sinds git 2.44); iets wat git als
// optie zou lezen, weigert Restore daarom voordat er iets verandert.
func TestRestoreRefusesABranchOrHeadThatLooksLikeAnOption(t *testing.T) {
	dir := newRepo(t)
	runner := git.NewRunner()
	ctx := context.Background()
	head := run(t, dir, "rev-parse", "HEAD")

	for _, tc := range []struct {
		point RestorePoint
		want  error
	}{
		{RestorePoint{ID: "branch", Branch: "--orphan=x", Head: head}, git.ErrInvalidBranchName},
		{RestorePoint{ID: "head", Head: "--orphan=x"}, git.ErrInvalidRevision},
	} {
		if err := saveRestorePoint(ctx, runner, dir, tc.point); err != nil {
			t.Fatal(err)
		}
		if err := Restore(ctx, runner, dir, tc.point.ID); !errors.Is(err, tc.want) {
			t.Errorf("Restore(%s) = %v, want %v", tc.point.ID, err, tc.want)
		}
	}

	if got := run(t, dir, "branch", "--show-current"); got != "main" {
		t.Errorf("branch = %q", got)
	}
	if got := run(t, dir, "rev-parse", "HEAD"); got != head {
		t.Errorf("HEAD = %s, want %s", got, head)
	}
}

func TestRestorePointDuringAConflict(t *testing.T) {
	dir := newRepo(t)
	run(t, dir, "switch", "--quiet", "feature")
	write(t, dir, "van feature\n")
	run(t, dir, "commit", "--quiet", "-am", "feature")
	run(t, dir, "switch", "--quiet", "main")
	before := run(t, dir, "rev-parse", "HEAD")
	if _, err := git.NewRunner().Run(context.Background(), dir, "merge", "feature"); err == nil {
		t.Fatal("merge = nil, want a conflict")
	}

	runner := git.NewRunner()
	ctx := context.Background()
	point, err := CreateRestorePoint(ctx, runner, dir, "tijdens een merge")
	if err != nil {
		t.Fatal(err)
	}
	// Met conflicten kan git geen stash maken; het herstelpunt zegt dat.
	if !point.Incomplete || point.Worktree != "" {
		t.Errorf("point = %+v, want incomplete", point)
	}

	if err := Restore(ctx, runner, dir, point.ID); err != nil {
		t.Fatal(err)
	}
	if op, _ := runner.Operation(ctx, dir); op.Kind != git.OperationNone {
		t.Errorf("operation after restore = %+v", op)
	}
	if got := run(t, dir, "rev-parse", "HEAD"); got != before {
		t.Errorf("HEAD = %s, want %s", got, before)
	}
}

// stash create slaat niet-gevolgde bestanden over; `add -A` gevolgd door `reset --hard` mag ze toch
// niet kwijtmaken. Een bestand dat intussen anders is, blijft zoals het is.
func TestRestorePointBringsBackUntrackedFiles(t *testing.T) {
	dir := newRepo(t)
	runner := git.NewRunner()
	ctx := context.Background()

	put := func(name, content string) {
		t.Helper()

		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := func(name string) string {
		t.Helper()

		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}

		return string(data)
	}
	put("nieuw/b.txt", "nieuw\n")
	put("c.txt", "oud\n")
	put("d.txt", "zelfde\n")

	point, err := CreateRestorePoint(ctx, runner, dir, "test")
	if err != nil {
		t.Fatal(err)
	}
	if point.Untracked == "" || len(point.Skipped) != 0 {
		t.Fatalf("point = %+v", point)
	}
	if staged := run(t, dir, "diff", "--cached", "--name-only"); staged != "" {
		t.Errorf("de index is aangeraakt: %q", staged)
	}

	run(t, dir, "add", "nieuw/b.txt")
	run(t, dir, "reset", "--hard")
	put("c.txt", "later\n")

	err = Restore(ctx, runner, dir, point.ID)
	if err == nil || !strings.Contains(err.Error(), "c.txt") || strings.Contains(err.Error(), "d.txt") {
		t.Errorf("Restore = %v, want an error that names only c.txt", err)
	}
	if content := got("nieuw/b.txt"); content != "nieuw\n" {
		t.Errorf("nieuw/b.txt = %q", content)
	}
	if content := got("c.txt"); content != "later\n" {
		t.Errorf("c.txt = %q, want the newer content", content)
	}
	if saved := run(t, dir, "show", point.Untracked+":c.txt"); saved != "oud" {
		t.Errorf("saved c.txt = %q", saved)
	}
}
