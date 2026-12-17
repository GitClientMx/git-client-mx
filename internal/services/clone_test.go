package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"git-client-mx/internal/git"
)

// cloneEnv is een bare repository met één commit (a.txt) als bron voor een clone, en een lege map
// waarin de nieuwe repositories komen.
type cloneEnv struct {
	*env
	bare     string
	parent   string
	notifier *fakeNotifier
	clones   *CloneService
}

func newCloneEnv(t *testing.T) *cloneEnv {
	t.Helper()

	e := newEnv(t)
	base := filepath.Dir(e.dir)
	bare := filepath.Join(base, "remote.git")
	runIn(t, base, "init", "--quiet", "--bare", "--initial-branch=main", bare)
	e.git("init", "--quiet", "--initial-branch=main")
	e.commit("a.txt", "a\n")
	e.git("push", "--quiet", bare, "main")

	notifier := &fakeNotifier{}

	return &cloneEnv{env: e, bare: bare, parent: t.TempDir(), notifier: notifier, clones: NewCloneService(git.NewRunner(), notifier)}
}

// fileURL is het adres van een lokale map als file://-URL. Daarmee kloont git zoals over het
// netwerk, met voortgang; een gewoon pad kopieert git direct.
func fileURL(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	return "file://" + path
}

// assertEntries controleert wat er in dir staat; nil betekent dat dir er niet is.
func assertEntries(t *testing.T, dir string, want []string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if want == nil {
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s hoort er niet te zijn: %d bestanden, %v", dir, len(entries), err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%s bevat %v, want %v", dir, got, want)
	}
}

func TestCloneFromABareRepository(t *testing.T) {
	t.Parallel()

	c := newCloneEnv(t)
	ctx := context.Background()

	dest, err := c.clones.CloneWith(ctx, fileURL(c.bare), c.parent, "kloon", CloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(c.parent, "kloon"); dest != want {
		t.Errorf("Clone() = %q, want %q", dest, want)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "a.txt")); err != nil || string(got) != "a\n" {
		t.Errorf("a.txt = %q, %v", got, err)
	}

	// Daarna te openen zoals elke repository, op de branch van de remote.
	repo, err := c.repos.Open(ctx, dest)
	if err != nil || repo.Head.Branch != "main" {
		t.Errorf("Open na Clone = %+v, %v", repo, err)
	}

	progress := c.notifier.progressEvents()
	measured := false
	for _, p := range progress {
		if p.Root != dest || p.Operation != SyncClone {
			t.Errorf("voortgang = %+v", p)
		}
		if p.Percent >= 0 {
			measured = true
		}
	}
	if !measured {
		t.Errorf("geen voortgang met percentage in %+v", progress)
	}

	// Ook in een lege map die er al was, en met een gewoon pad als adres.
	empty := filepath.Join(c.parent, "leeg")
	if err := os.Mkdir(empty, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := c.clones.CloneWith(ctx, c.bare, c.parent, "leeg", CloneOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(empty, "a.txt")); err != nil {
		t.Error(err)
	}
}

func TestCloneRefusesAnExistingFolderThatIsNotEmpty(t *testing.T) {
	t.Parallel()

	c := newCloneEnv(t)
	ctx := context.Background()

	busy := filepath.Join(c.parent, "bezet")
	if err := os.Mkdir(busy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(busy, "eigen.txt"), []byte("van mij\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.parent, "bestand"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"bezet", "bestand"} {
		_, err := c.clones.CloneWith(ctx, c.bare, c.parent, name, CloneOptions{})
		assertCode(t, err, CodeDestinationExists)
	}

	// Niets aangeraakt.
	assertEntries(t, busy, []string{"eigen.txt"})
	if got, err := os.ReadFile(filepath.Join(c.parent, "bestand")); err != nil || string(got) != "x" {
		t.Errorf("bestand = %q, %v", got, err)
	}
}

func TestFailedCloneLeavesNothingBehind(t *testing.T) {
	t.Parallel()

	c := newCloneEnv(t)
	ctx := context.Background()
	missing := filepath.Join(filepath.Dir(c.bare), "weg.git")

	_, err := c.clones.CloneWith(ctx, missing, c.parent, "kloon", CloneOptions{})
	assertCode(t, err, CodeRemoteNotFound)
	assertEntries(t, filepath.Join(c.parent, "kloon"), nil)

	// Een lege map die er al was, blijft staan, en blijft leeg.
	empty := filepath.Join(c.parent, "leeg")
	if err := os.Mkdir(empty, 0o700); err != nil {
		t.Fatal(err)
	}
	_, err = c.clones.CloneWith(ctx, fileURL(missing), c.parent, "leeg", CloneOptions{})
	assertCode(t, err, CodeRemoteNotFound)
	assertEntries(t, empty, []string{})
}

// cancelNotifier breekt de clone af bij de eerste voortgangsmelding: git loopt dan al en heeft de
// map gevuld.
type cancelNotifier struct {
	once   sync.Once
	cancel context.CancelFunc
}

func (n *cancelNotifier) Emit(string, any) {
	n.once.Do(n.cancel)
}

func TestCancelledCloneLeavesNothingBehind(t *testing.T) {
	t.Parallel()

	c := newCloneEnv(t)

	for _, existing := range []bool{false, true} {
		name := "nieuw"
		if existing {
			name = "bestaand"
			if err := os.Mkdir(filepath.Join(c.parent, name), 0o700); err != nil {
				t.Fatal(err)
			}
		}

		ctx, cancel := context.WithCancel(context.Background())
		clones := NewCloneService(git.NewRunner(), &cancelNotifier{cancel: cancel})

		_, err := clones.CloneWith(ctx, fileURL(c.bare), c.parent, name, CloneOptions{})
		cancel()
		assertCode(t, err, CodeCancelled)

		if existing {
			assertEntries(t, filepath.Join(c.parent, name), []string{})
		} else {
			assertEntries(t, filepath.Join(c.parent, name), nil)
		}
	}
}

func TestCloneRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	c := newCloneEnv(t)
	ctx := context.Background()

	for _, url := range []string{"", "  ", "--upload-pack=touch x", "https://example.invalid/a\nb"} {
		_, err := c.clones.CloneWith(ctx, url, c.parent, "kloon", CloneOptions{})
		assertCode(t, err, CodeInvalidArgument)
	}
	for _, parent := range []string{"", "relatief", filepath.Join("a", "b")} {
		_, err := c.clones.CloneWith(ctx, c.bare, parent, "kloon", CloneOptions{})
		assertCode(t, err, CodeInvalidArgument)
	}
	_, err := c.clones.CloneWith(ctx, c.bare, filepath.Join(c.parent, "bestaat-niet"), "kloon", CloneOptions{})
	assertCode(t, err, CodeNotFound)

	names := []string{"", ".", "..", "a/b", `a\b`, "a:b", "naam.", "naam ", " naam", "a\tb", "a*b"}
	if runtime.GOOS == "windows" {
		names = append(names, "NUL", "con")
	}
	for _, name := range names {
		_, err := c.clones.CloneWith(ctx, c.bare, c.parent, name, CloneOptions{})
		assertCode(t, err, CodeInvalidFolderName)
		_, err = c.clones.InitWith(ctx, c.parent, name, "main", StarterFiles{})
		assertCode(t, err, CodeInvalidFolderName)
	}

	assertEntries(t, c.parent, []string{})
}

func TestInitWithBranch(t *testing.T) {
	c := newCloneEnv(t)
	c.ownGlobalConfig()
	ctx := context.Background()
	runner := git.NewRunner()

	dest, err := c.clones.InitWith(ctx, c.parent, "nieuw", "trunk", StarterFiles{})
	if err != nil {
		t.Fatal(err)
	}
	if head, err := runner.Head(ctx, dest); err != nil || head.Branch != "trunk" || !head.Unborn {
		t.Errorf("Head = %+v, %v", head, err)
	}

	// Zonder branch: init.defaultBranch, of anders main.
	if branch, err := c.clones.DefaultBranch(ctx); err != nil || branch != DefaultInitialBranch {
		t.Errorf("DefaultBranch() = %q, %v", branch, err)
	}
	dest, err = c.clones.InitWith(ctx, c.parent, "standaard", "", StarterFiles{})
	if err != nil {
		t.Fatal(err)
	}
	if head, _ := runner.Head(ctx, dest); head.Branch != DefaultInitialBranch {
		t.Errorf("Head zonder branch = %+v", head)
	}

	c.git("config", "--global", "init.defaultBranch", "ontwikkel")
	if branch, err := c.clones.DefaultBranch(ctx); err != nil || branch != "ontwikkel" {
		t.Errorf("DefaultBranch() met config = %q, %v", branch, err)
	}

	// Een ongeldige branch: geen map erbij.
	_, err = c.clones.InitWith(ctx, c.parent, "fout", "a..b", StarterFiles{})
	assertCode(t, err, CodeInvalidBranch)
	assertEntries(t, filepath.Join(c.parent, "fout"), nil)
}

func TestInitInAnExistingFolder(t *testing.T) {
	t.Parallel()

	c := newCloneEnv(t)
	ctx := context.Background()

	project := filepath.Join(c.parent, "project")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Een map met bestanden mag: die blijven staan.
	dest, err := c.clones.InitWith(ctx, c.parent, "project", "main", StarterFiles{})
	if err != nil || dest != project {
		t.Fatalf("Init() = %q, %v", dest, err)
	}
	assertEntries(t, project, []string{".git", "main.go"})

	// Een tweede keer niet: daar staat al een repository.
	_, err = c.clones.InitWith(ctx, c.parent, "project", "main", StarterFiles{})
	assertCode(t, err, CodeAlreadyRepository)

	// Een bestand met die naam ook niet.
	if err := os.WriteFile(filepath.Join(c.parent, "bestand"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = c.clones.InitWith(ctx, c.parent, "bestand", "main", StarterFiles{})
	assertCode(t, err, CodeDestinationExists)
}

func TestCloneOneAtATimePerFolder(t *testing.T) {
	t.Parallel()

	clones := NewCloneService(nil, nil)
	dest := filepath.Join(t.TempDir(), "kloon")

	release, err := clones.claim(dest)
	if err != nil {
		t.Fatal(err)
	}
	_, err = clones.claim(dest)
	assertCode(t, err, CodeBusy)

	release()
	if _, err := clones.claim(dest); err != nil {
		t.Errorf("claim na release: %v", err)
	}
}

func TestToErrorRecognisesRemoteProblems(t *testing.T) {
	t.Parallel()

	tests := []struct {
		stderr string
		code   string
	}{
		{"fatal: unable to access 'https://nohost.invalid/x.git/': Could not resolve host: nohost.invalid", CodeHostUnknown},
		{"remote: Repository not found.\nfatal: repository 'https://example.invalid/x.git/' not found", CodeRemoteNotFound},
		// Een geweigerde login gaat voor: dat is wat de gebruiker kan oplossen.
		{"remote: Repository not found.\nfatal: Authentication failed for 'https://example.invalid/x.git/'", CodeAuthFailed},
	}

	for _, tt := range tests {
		assertCode(t, toError(&git.Error{ExitCode: 128, Stderr: tt.stderr}), tt.code)
	}

	// Een server die uit staat: de host gaat mee, voor de melding.
	err := toError(&git.Error{ExitCode: 128, Stderr: "ssh: connect to host forgejo.thuisserver.local port 2222: Connection timed out\n" +
		"fatal: Could not read from remote repository.\n\nPlease make sure you have the correct access rights\nand the repository exists."})
	assertCode(t, err, CodeRemoteUnreachable)
	var serviceErr *Error
	if errors.As(err, &serviceErr); serviceErr.Remote != "forgejo.thuisserver.local" {
		t.Errorf("Remote = %q, want the host that did not answer", serviceErr.Remote)
	}
}

func TestInitWithStarterFiles(t *testing.T) {
	t.Parallel()

	c := newCloneEnv(t)
	ctx := context.Background()

	// In een bestaande map met een eigen .gitignore blijft die staan.
	project := filepath.Join(c.parent, "project")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, ".gitignore"), []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	files := StarterFiles{Gitignore: "Go", License: "MIT", Holder: "Ann Example", Year: 2026}
	dest, err := c.clones.InitWith(ctx, c.parent, "project", "main", files)
	if err != nil {
		t.Fatal(err)
	}
	assertEntries(t, dest, []string{".git", ".gitignore", "LICENSE"})

	if got, _ := os.ReadFile(filepath.Join(dest, ".gitignore")); string(got) != "mine\n" { //nolint:errcheck // Een test.
		t.Errorf(".gitignore = %q, want the existing file", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dest, "LICENSE")); !strings.Contains(string(got), "Copyright (c) 2026 Ann Example") { //nolint:errcheck // Een test.
		t.Errorf("LICENSE = %q", got)
	}

	// Een nieuwe map krijgt beide, en een licentie zonder houder hoeft geen naam.
	dest, err = c.clones.InitWith(ctx, c.parent, "fresh", "main", StarterFiles{Gitignore: "Node", License: "GPL-3.0"})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dest, ".gitignore")); !strings.Contains(string(got), "node_modules/") { //nolint:errcheck // Een test.
		t.Errorf(".gitignore = %q", got)
	}

	// Onbekend sjabloon, of MIT zonder naam: een fout, en geen map erbij.
	for _, bad := range []StarterFiles{{Gitignore: "../x"}, {License: "WTFPL"}, {License: "MIT", Year: 2026}, {License: "MIT", Holder: "Ann", Year: 0}} {
		_, err = c.clones.InitWith(ctx, c.parent, "bad", "main", bad)
		assertCode(t, err, CodeInvalidArgument)
	}
	assertEntries(t, filepath.Join(c.parent, "bad"), nil)

	templates, err := c.clones.StarterTemplates(ctx)
	if err != nil || len(templates.Gitignores) != 7 || len(templates.Licenses) != 4 {
		t.Errorf("StarterTemplates = %+v, %v", templates, err)
	}
}
