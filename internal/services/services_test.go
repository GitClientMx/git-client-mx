package services

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/rebaseedit"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/trash"
)

// testGitConfig is de globale git-config van de tests: een identiteit om mee te committen, en
// niet ondertekenen. Zonder maintenance.auto start git na elke commit, merge en rebase nog een
// proces (maintenance run --auto) dat in een repository van een paar commits niets doet; op
// Windows kost dat merkbaar tijd.
const testGitConfig = "[user]\n\tname = Test\n\temail = test@example.invalid\n[commit]\n\tgpgsign = false\n[maintenance]\n\tauto = false\n"

// TestMain laat deze testbinary ook de editor van een interactieve rebase zijn: zo start git hem
// in de tests, net als de app in het echt (zie useHelper).
//
// Verder geeft TestMain alle tests één git-omgeving, voor het hele proces: testGitConfig als
// globale config, geen systeemconfig, en geen repository zoeken boven de tijdelijke map. Per test
// kan dat niet: t.Setenv sluit t.Parallel uit, en zonder parallel duurt dit pakket op Windows
// bijna tien minuten, omdat elk git-proces daar veel duurder is dan op Linux. Een test die de
// globale config verandert, krijgt een eigen kopie (ownGlobalConfig) en loopt niet parallel.
func TestMain(m *testing.M) {
	if rebaseedit.HelperMode(os.Args[1:]) {
		os.Exit(rebaseedit.Run(os.Args[1:], os.Stderr))
	}

	os.Exit(runTests(m))
}

// runTests zet de git-omgeving van TestMain klaar en draait de tests. Daarna moet de gedeelde
// globale config nog hetzelfde zijn: schreef een test erin, dan hangen andere tests af van wat er
// tegelijk liep.
func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "services-gitconfig")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}
	defer os.RemoveAll(dir)

	global := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(global, []byte(testGitConfig), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}
	// GIT_CEILING_DIRECTORIES: elke test werkt in zijn eigen map onder os.TempDir (t.TempDir), en
	// een repository daarboven hoort er niet bij.
	for name, value := range map[string]string{
		"GIT_CONFIG_GLOBAL":       global,
		"GIT_CONFIG_NOSYSTEM":     "1",
		"GIT_CEILING_DIRECTORIES": os.TempDir(),
	} {
		if err := os.Setenv(name, value); err != nil {
			fmt.Fprintln(os.Stderr, err)

			return 1
		}
	}

	code := m.Run()

	if got, err := os.ReadFile(global); err != nil || string(got) != testGitConfig {
		fmt.Fprintf(os.Stderr, "een test veranderde de gedeelde globale git-config; gebruik ownGlobalConfig (%v):\n%s\n", err, got)
		code = 1
	}

	return code
}

func TestToError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   error
		code string
	}{
		{git.ErrGitNotFound, CodeGitNotFound},
		{git.ErrNotRepository, CodeNotRepository},
		{git.ErrNothingToCommit, CodeNothingToCommit},
		{trash.ErrUnsupported, CodeUnsupported},
		{trash.ErrAborted, CodeAborted},
		{fmt.Errorf("%w (SHFileOperation code 0x20)", trash.ErrInUse), CodeInUse},
		{fmt.Errorf("stat: %w", fs.ErrNotExist), CodeNotFound},
		{context.Canceled, CodeCancelled},
		{context.DeadlineExceeded, CodeCancelled},
		{&git.Error{ExitCode: 128, Stderr: "fatal: kapot"}, CodeGitFailed},
		{&git.Error{ExitCode: 128, Stderr: "fatal: Authentication failed for 'https://example.invalid/r.git/'"}, CodeAuthFailed},
		{&git.Error{ExitCode: 128, Stderr: "*** Please tell me who you are."}, CodeNoIdentity},
		{invalidArgument("x"), CodeInvalidArgument},
		{errors.New("iets anders"), CodeInternal},
	}

	for _, tt := range tests {
		var got *Error
		if !errors.As(toError(tt.in), &got) {
			t.Fatalf("toError(%v) is geen *Error", tt.in)
		}
		if got.Code != tt.code {
			t.Errorf("toError(%v).Code = %q, want %q", tt.in, got.Code, tt.code)
		}
	}

	if toError(nil) != nil {
		t.Error("toError(nil) hoort nil te zijn")
	}
}

func TestValidPath(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"a.txt", "map/b.txt", "één/twee.txt", "[ab].txt"} {
		if err := validPath(ok); err != nil {
			t.Errorf("validPath(%q) = %v", ok, err)
		}
	}

	invalid := []string{"", "../buiten.txt", "map/../../buiten.txt", "/abs.txt", "a\x00b"}
	// Alleen op Windows een absoluut pad of een apparaat; elders een gewone bestandsnaam.
	if runtime.GOOS == "windows" {
		invalid = append(invalid, "C:/abs.txt", "NUL")
	}

	for _, bad := range invalid {
		if err := validPath(bad); err == nil {
			t.Errorf("validPath(%q): verwachtte een fout", bad)
		}
	}
}

func TestOpenRejectsRelativePath(t *testing.T) {
	t.Parallel()

	env := newEnv(t)

	for _, path := range []string{"", ".", filepath.Join("a", "b")} {
		_, err := env.repos.Open(context.Background(), path)
		assertCode(t, err, CodeInvalidArgument)
	}
}

func TestOpenOutsideRepository(t *testing.T) {
	t.Parallel()

	env := newEnv(t)

	_, err := env.repos.Open(context.Background(), env.dir)
	assertCode(t, err, CodeNotRepository)
	if len(env.recent.list) != 0 || len(env.watcher.watched) != 0 {
		t.Error("een mislukte Open hoort niets te onthouden of te volgen")
	}
}

func TestOpenRegistersRemembersAndWatches(t *testing.T) {
	t.Parallel()

	env := newEnv(t)
	env.git("init", "--quiet", "--initial-branch=main")
	sub := filepath.Join(env.dir, "src")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}

	repo, err := env.repos.Open(context.Background(), sub)
	if err != nil {
		t.Fatal(err)
	}

	if repo.Name != filepath.Base(env.dir) {
		t.Errorf("Name = %q, want %q", repo.Name, filepath.Base(env.dir))
	}
	if want := (Head{Branch: "main", Unborn: true}); repo.Head != want {
		t.Errorf("Head = %+v, want %+v", repo.Head, want)
	}
	if len(env.recent.list) != 1 || env.recent.list[0].Path != repo.Root {
		t.Errorf("recent = %+v", env.recent.list)
	}
	if !slices.Equal(env.watcher.watched, []string{repo.Root}) {
		t.Errorf("watched = %v", env.watcher.watched)
	}
	if _, err := env.changes.Status(context.Background(), repo.Root); err != nil {
		t.Errorf("Status na Open: %v", err)
	}

	env.repos.Close(repo.Root)

	if !env.watcher.stopped {
		t.Error("Close hoort de watcher te stoppen")
	}
	_, err = env.changes.Status(context.Background(), repo.Root)
	assertCode(t, err, CodeNotOpen)
}

func TestServicesRequireAnOpenRepository(t *testing.T) {
	t.Parallel()

	env := newEnv(t)
	ctx := context.Background()

	_, err := env.changes.Status(ctx, env.dir)
	assertCode(t, err, CodeNotOpen)
	assertCode(t, env.changes.Stage(ctx, env.dir, []string{"a.txt"}), CodeNotOpen)
	_, err = env.commits.Commit(ctx, env.dir, "x", false)
	assertCode(t, err, CodeNotOpen)
}

func TestRecentReportsMissingDirectories(t *testing.T) {
	t.Parallel()

	env := newEnv(t)
	gone := filepath.Join(env.dir, "weg")
	env.recent.list = []settings.Recent{{Path: env.dir, Name: "hier"}, {Path: gone, Name: "weg"}}

	recent, err := env.repos.Recent()
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 2 || !recent[0].Exists || recent[1].Exists {
		t.Errorf("Recent() = %+v", recent)
	}

	if err := env.repos.ForgetRecent(gone); err != nil {
		t.Fatal(err)
	}
	if len(env.recent.list) != 1 {
		t.Errorf("na ForgetRecent: %+v", env.recent.list)
	}
}

func TestStageUnstageAndStatus(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	ctx := context.Background()
	env.commit("oud.txt", "inhoud\n")
	env.git("mv", "oud.txt", "nieuw.txt")
	env.write("los.txt", "los\n")

	if err := env.changes.Stage(ctx, env.root, []string{"los.txt"}); err != nil {
		t.Fatal(err)
	}
	// Alleen het nieuwe pad: het oude moet automatisch mee, anders blijft de verwijdering staan.
	if err := env.changes.Unstage(ctx, env.root, []string{"nieuw.txt"}); err != nil {
		t.Fatal(err)
	}

	status, err := env.changes.Status(ctx, env.root)
	if err != nil {
		t.Fatal(err)
	}
	want := []FileStatus{
		{Path: "los.txt", Staged: ChangeAdded},
		{Path: "oud.txt", Unstaged: ChangeDeleted},
		{Path: "nieuw.txt", Unstaged: ChangeUntracked},
	}
	if !slices.Equal(status.Files, want) {
		t.Errorf("Files =\n%+v\nwant\n%+v", status.Files, want)
	}
}

func TestStageRejectsPathsOutsideRoot(t *testing.T) {
	t.Parallel()

	env := openRepo(t)

	assertCode(t, env.changes.Stage(context.Background(), env.root, []string{"../buiten.txt"}), CodeInvalidArgument)
	assertCode(t, env.changes.Stage(context.Background(), env.root, nil), CodeInvalidArgument)
}

func TestDiscardMovesToTrashAndRestores(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	ctx := context.Background()
	env.commit("gewijzigd.txt", "origineel\n")
	env.commit("verwijderd.txt", "terug\n")
	env.write("gewijzigd.txt", "weg te gooien\n")
	env.write("nieuw.txt", "ook weg\n")
	if err := os.Remove(filepath.Join(env.root, "verwijderd.txt")); err != nil {
		t.Fatal(err)
	}

	if err := env.changes.Discard(ctx, env.root, []string{"gewijzigd.txt", "nieuw.txt", "verwijderd.txt"}); err != nil {
		t.Fatal(err)
	}

	wantTrash := []string{filepath.Join(env.root, "gewijzigd.txt"), filepath.Join(env.root, "nieuw.txt")}
	if !slices.Equal(env.trash.moved, wantTrash) {
		t.Errorf("naar prullenbak = %v, want %v", env.trash.moved, wantTrash)
	}
	env.assertContent("gewijzigd.txt", "origineel\n")
	env.assertContent("verwijderd.txt", "terug\n")
	if _, err := os.Stat(filepath.Join(env.root, "nieuw.txt")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("nieuw.txt bestaat nog: %v", err)
	}
}

func TestDiscardChangesNothingWhenTrashFails(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	env.commit("a.txt", "origineel\n")
	env.write("a.txt", "bewaren\n")
	env.trash.err = trash.ErrAborted

	err := env.changes.Discard(context.Background(), env.root, []string{"a.txt"})

	assertCode(t, err, CodeAborted)
	env.assertContent("a.txt", "bewaren\n")
}

func TestDiscardOnlyUnstagedChanges(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	env.commit("a.txt", "a\n")
	env.write("a.txt", "gestaged\n")
	env.git("add", "a.txt")

	err := env.changes.Discard(context.Background(), env.root, []string{"a.txt"})

	assertCode(t, err, CodeInvalidArgument)
	if len(env.trash.moved) != 0 {
		t.Errorf("naar prullenbak = %v", env.trash.moved)
	}
}

func TestDiff(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	ctx := context.Background()
	env.commit("a.txt", "een\n")
	env.write("a.txt", "twee\n")
	env.write("nieuw.txt", "nieuw\n")

	unstaged, err := env.changes.Diff(ctx, env.root, "a.txt", "", AreaUnstaged, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(unstaged.Hunks) != 1 || len(unstaged.Hunks[0].Lines) != 2 || unstaged.Hunks[0].Lines[1].Kind != LineAdded {
		t.Errorf("unstaged = %+v", unstaged)
	}

	untracked, err := env.changes.Diff(ctx, env.root, "nieuw.txt", "", AreaUntracked, false)
	if err != nil {
		t.Fatal(err)
	}
	if untracked.NewPath != "nieuw.txt" || len(untracked.Hunks) != 1 {
		t.Errorf("untracked = %+v", untracked)
	}

	staged, err := env.changes.Diff(ctx, env.root, "a.txt", "", AreaStaged, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(staged.Hunks) != 0 || staged.Hunks == nil {
		t.Errorf("staged hoort leeg (maar geen nil) te zijn: %+v", staged)
	}

	_, err = env.changes.Diff(ctx, env.root, "a.txt", "", "onzin", false)
	assertCode(t, err, CodeInvalidArgument)
	_, err = env.changes.Diff(ctx, env.root, "a.txt", "../oud.txt", AreaStaged, false)
	assertCode(t, err, CodeInvalidArgument)
}

func TestCommit(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	ctx := context.Background()
	env.write("a.txt", "a\n")

	_, err := env.commits.Commit(ctx, env.root, "Eerste", false)
	assertCode(t, err, CodeNothingToCommit)
	_, err = env.commits.Commit(ctx, env.root, "  \n", false)
	assertCode(t, err, CodeInvalidArgument)

	env.git("add", "a.txt")
	head, err := env.commits.Commit(ctx, env.root, "Eerste", false)
	if err != nil {
		t.Fatal(err)
	}
	if head.Branch != "main" || head.Unborn || head.Commit == "" {
		t.Errorf("Head = %+v", head)
	}

	message, err := env.commits.LastMessage(ctx, env.root)
	if err != nil || message != "Eerste" {
		t.Errorf("LastMessage() = %q, %v", message, err)
	}

	amended, err := env.commits.Commit(ctx, env.root, "Beter", true)
	if err != nil {
		t.Fatal(err)
	}
	if amended.Commit == head.Commit {
		t.Error("amend hoort een nieuwe commit te geven")
	}
}

func TestDiffIgnoringWhitespace(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	ctx := context.Background()
	env.commit("a.txt", "if x {\n\treturn\n}\n")
	env.write("a.txt", "if x {\n        return\n}\n")

	if diff, err := env.changes.Diff(ctx, env.root, "a.txt", "", AreaUnstaged, false); err != nil || len(diff.Hunks) != 1 {
		t.Fatalf("Diff = %+v, %v", diff, err)
	}
	if diff, err := env.changes.Diff(ctx, env.root, "a.txt", "", AreaUnstaged, true); err != nil || len(diff.Hunks) != 0 {
		t.Errorf("Diff(ignore whitespace) = %+v, %v; want no hunks", diff, err)
	}
}

// env is een tijdelijke map met services erop, en nep-versies van wat buiten git valt.
type env struct {
	t          *testing.T
	dir        string
	root       string
	recent     *fakeRecent
	watcher    *fakeWatcher
	trash      *fakeTrash
	workspace  *Workspace
	repos      *RepositoryService
	changes    *ChangesService
	commits    *CommitService
	operations *OperationService
	conflicts  *ConflictService
	branches   *BranchService
	stashes    *StashService
	undo       *UndoService
}

// newEnv maakt een env in een lege map. De git-omgeving (identiteit, geen systeemconfig) zette
// TestMain al klaar.
func newEnv(t *testing.T) *env {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is niet geïnstalleerd")
	}

	dir := t.TempDir()
	e := &env{t: t, dir: dir, recent: &fakeRecent{}, watcher: &fakeWatcher{}, trash: &fakeTrash{}}
	workspace := NewWorkspace(git.NewRunner())
	e.workspace = workspace
	e.repos = NewRepositoryService(workspace, e.recent, e.watcher)
	e.changes = NewChangesService(workspace, e.trash.move)
	e.commits = NewCommitService(workspace)
	e.operations = NewOperationService(workspace)
	e.conflicts = NewConflictService(workspace, e.trash.move)
	e.branches = NewBranchService(workspace)
	e.stashes = NewStashService(workspace)
	e.undo = NewUndoService(workspace)

	return e
}

// openRepo maakt een lege repository op branch main en opent die.
func openRepo(t *testing.T) *env {
	t.Helper()

	e := newEnv(t)
	e.git("init", "--quiet", "--initial-branch=main")
	repo, err := e.repos.Open(context.Background(), e.dir)
	if err != nil {
		t.Fatal(err)
	}
	e.root = repo.Root

	return e
}

// ownGlobalConfig geeft de test een eigen globale git-config om in te schrijven, met eerst
// testGitConfig erin. Dat gaat met t.Setenv, dus zo'n test loopt niet parallel (zie TestMain).
func (e *env) ownGlobalConfig() {
	e.t.Helper()

	global := filepath.Join(e.t.TempDir(), "gitconfig")
	if err := os.WriteFile(global, []byte(testGitConfig), 0o600); err != nil {
		e.t.Fatal(err)
	}
	e.t.Setenv("GIT_CONFIG_GLOBAL", global)
}

func (e *env) git(args ...string) {
	e.t.Helper()

	if _, err := git.NewRunner().Run(context.Background(), e.dir, args...); err != nil {
		e.t.Fatalf("git %v: %v", args, err)
	}
}

func (e *env) write(file, content string) {
	e.t.Helper()

	if err := os.WriteFile(filepath.Join(e.dir, file), []byte(content), 0o600); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) commit(file, content string) {
	e.t.Helper()

	e.write(file, content)
	e.git("add", file)
	e.git("commit", "--quiet", "-m", "commit "+file)
}

func (e *env) assertContent(file, want string) {
	e.t.Helper()

	got, err := os.ReadFile(filepath.Join(e.dir, file))
	if err != nil {
		e.t.Fatal(err)
	}
	if string(got) != want {
		e.t.Errorf("%s = %q, want %q", file, got, want)
	}
}

type fakeRecent struct {
	list []settings.Recent
}

func (f *fakeRecent) Recent() ([]settings.Recent, error) {
	return f.list, nil
}

func (f *fakeRecent) AddRecent(path, name string, openedAt time.Time) error {
	f.list = append([]settings.Recent{{Path: path, Name: name, OpenedAt: openedAt}}, f.list...)
	return nil
}

func (f *fakeRecent) RemoveRecent(path string) error {
	f.list = slices.DeleteFunc(f.list, func(r settings.Recent) bool { return r.Path == path })
	return nil
}

type fakeWatcher struct {
	watched []string
	stopped bool
}

func (f *fakeWatcher) Watch(root, _, _ string) error {
	f.watched = append(f.watched, root)
	return nil
}

func (f *fakeWatcher) Stop(string) {
	f.stopped = true
}

// fakeTrash verwijdert bestanden echt, zodat de werkmap eruitziet als na de echte prullenbak.
type fakeTrash struct {
	moved []string
	err   error
	// inspect wordt per bestand aangeroepen vlak voor het verwijderen.
	inspect func(path string)
}

func (f *fakeTrash) move(paths []string) error {
	if f.err != nil {
		return f.err
	}
	for _, path := range paths {
		if f.inspect != nil {
			f.inspect(path)
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	f.moved = append(f.moved, paths...)

	return nil
}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()

	var serviceErr *Error
	if !errors.As(err, &serviceErr) {
		t.Fatalf("error = %v (%T), want *Error met code %q", err, err, code)
	}
	if serviceErr.Code != code {
		t.Fatalf("Code = %q, want %q (%s)", serviceErr.Code, code, serviceErr.Detail)
	}
}

// closedAddress geeft een adres op 127.0.0.1 waar niets luistert. Een vaste poort als 1 weigert niet overal meteen
// (in WSL wordt hij stil weggegooid en duurt het tot de time-out, 134 s per test); een poort die we net zelf
// hebben gesloten weigert direct, op elk systeem.
func closedAddress(t *testing.T) string {
	t.Helper()

	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	return address
}
